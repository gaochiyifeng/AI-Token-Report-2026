// Command winres packages the supplied ICO and file version in one deterministic
// AMD64 COFF object. Run "go run ./tools/winres" from the project root, then
// build ./cmd/collector normally. No Windows SDK or external linker is needed.
package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"unicode/utf16"
)

const (
	version    = "2.2.0"
	majorMinor = 2<<16 | 2
	patchBuild = 0
	language   = 0x0804 // Simplified Chinese
	codePage   = 1200   // UTF-16
)

var le = binary.LittleEndian

func pack(values ...any) []byte {
	var b bytes.Buffer
	for _, value := range values {
		if err := binary.Write(&b, le, value); err != nil {
			panic(err)
		}
	}
	return b.Bytes()
}

func align(b []byte) []byte {
	return append(b, make([]byte, -len(b)&3)...)
}

// Each VS_VERSIONINFO node starts on a DWORD boundary. String value lengths
// use UTF-16 code units, while binary values and total lengths use bytes.
func block(key string, kind uint16, value []byte, children ...[]byte) []byte {
	size := len(value)
	if kind == 1 {
		size /= 2
	}
	b := pack(uint16(0), uint16(size), kind, utf16.Encode([]rune(key+"\x00")))
	b = append(align(b), value...)
	for _, child := range children {
		b = append(align(b), child...)
	}
	le.PutUint16(b, uint16(len(b)))
	return b
}

func versionInfo() []byte {
	fixed := pack([]uint32{
		0xfeef04bd, 0x00010000, majorMinor, patchBuild, majorMinor, patchBuild,
		0x3f, 0, 0x00040004, 1, 0, 0, 0, // VOS_NT_WINDOWS32, VFT_APP
	})
	text := func(key, value string) []byte {
		return block(key, 1, pack(utf16.Encode([]rune(value+"\x00"))))
	}
	table := block(fmt.Sprintf("%04X%04X", language, codePage), 1, nil,
		text("FileDescription", "AI Token Report"),
		text("FileVersion", version),
		text("InternalName", "AI-Token-Report"),
		text("OriginalFilename", "AI-Token-Report.exe"),
		text("ProductName", "AI Token Report"),
		text("ProductVersion", version))
	translation := block("Translation", 0, pack(uint16(language), uint16(codePage)))
	return block("VS_VERSION_INFO", 0, fixed,
		block("StringFileInfo", 1, nil, table),
		block("VarFileInfo", 1, nil, translation))
}

// An RT_GROUP_ICON has the ICO directory with each image offset replaced
// by a 16-bit RT_ICON identifier. Payload bytes are copied unchanged.
func icons(ico []byte) ([][]byte, []byte, []int, error) {
	if len(ico) < 6 || le.Uint32(ico) != 0x00010000 {
		return nil, nil, nil, fmt.Errorf("invalid ICO header")
	}
	count := int(le.Uint16(ico[4:]))
	header := 6 + count*16
	if count < 2 || count > 256 || len(ico) < header || len(ico) > 32<<20 {
		return nil, nil, nil, fmt.Errorf("invalid multi-size ICO directory")
	}
	group := bytes.Clone(ico[:6])
	var frames [][]byte
	var sizes []int
	for i := 0; i < count; i++ {
		entry := ico[6+16*i:]
		size, offset := int(le.Uint32(entry[8:])), int(le.Uint32(entry[12:]))
		if entry[0] != entry[1] || offset < header || size <= 0 || size > len(ico)-offset {
			return nil, nil, nil, fmt.Errorf("invalid ICO entry %d", i+1)
		}
		width := int(entry[0])
		if width == 0 {
			width = 256
		}
		sizes = append(sizes, width)
		frames = append(frames, ico[offset:offset+size])
		group = append(group, entry[:12]...)
		group = le.AppendUint16(group, uint16(i+1))
	}
	slices.Sort(sizes)
	sizes = slices.Compact(sizes)
	if len(sizes) < 2 {
		return nil, nil, nil, fmt.Errorf("ICO must contain multiple sizes")
	}
	return frames, group, sizes, nil
}

// Build the three resource directory levels (type, ID and language), then
// the data descriptors and aligned payloads. Only payload RVAs are relocated.
func section(frames [][]byte, group []byte) ([]byte, []pe.Reloc) {
	types := []struct {
		id   uint32
		rows [][]byte
	}{{3, frames}, {14, [][]byte{group}}, {16, [][]byte{versionInfo()}}}
	var data []byte
	dir := func(n int) uint32 {
		start := len(data)
		data = append(data, make([]byte, 16+n*8)...)
		le.PutUint16(data[start+14:], uint16(n))
		return uint32(start)
	}
	entry := func(parent uint32, index int, id, offset uint32) {
		p := parent + 16 + uint32(index)*8
		le.PutUint32(data[p:], id)
		le.PutUint32(data[p+4:], offset)
	}
	const child = 1 << 31
	root := dir(len(types))
	var ids []uint32
	for i, t := range types {
		table := dir(len(t.rows))
		entry(root, i, t.id, child|table)
		ids = append(ids, table)
	}
	var langs []uint32
	var rows [][]byte
	for i, t := range types {
		for j, row := range t.rows {
			lang := dir(1)
			entry(ids[i], j, uint32(j+1), child|lang)
			langs = append(langs, lang)
			rows = append(rows, row)
		}
	}
	descriptors := uint32(len(data))
	data = append(data, make([]byte, 16*len(rows))...)
	var relocs []pe.Reloc
	for i, row := range rows {
		p := descriptors + uint32(i)*16
		entry(langs[i], 0, language, p)
		le.PutUint32(data[p:], uint32(len(data)))
		le.PutUint32(data[p+4:], uint32(len(row)))
		relocs = append(relocs, pe.Reloc{VirtualAddress: p, Type: 3}) // IMAGE_REL_AMD64_ADDR32NB
		data = align(append(data, row...))
	}
	return data, relocs
}

func object(data []byte, relocs []pe.Reloc) []byte {
	h := pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, NumberOfSections: 1, NumberOfSymbols: 2}
	s := pe.SectionHeader32{SizeOfRawData: uint32(len(data)), NumberOfRelocations: uint16(len(relocs)),
		Characteristics: pe.IMAGE_SCN_CNT_INITIALIZED_DATA | pe.IMAGE_SCN_MEM_READ | 0x00300000}
	copy(s.Name[:], ".rsrc")
	s.PointerToRawData = uint32(binary.Size(h) + binary.Size(s))
	s.PointerToRelocations = s.PointerToRawData + s.SizeOfRawData
	h.PointerToSymbolTable = s.PointerToRelocations + uint32(binary.Size(relocs))
	symbol := pe.COFFSymbol{Name: s.Name, SectionNumber: 1, StorageClass: 3, NumberOfAuxSymbols: 1}
	aux := pe.COFFSymbolAuxFormat5{Size: s.SizeOfRawData, NumRelocs: s.NumberOfRelocations, SecNum: 1}
	return pack(h, s, data, relocs, symbol, aux, uint32(4)) // Empty string table.
}

// Compare all linked resource bytes after applying the executable's actual RVA.
func verify(path string, data []byte, relocs []pe.Reloc) error {
	f, err := pe.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	s := f.Section(".rsrc")
	if !ok || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || s == nil ||
		h.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_RESOURCE].VirtualAddress != s.VirtualAddress ||
		s.VirtualSize != uint32(len(data)) {
		return fmt.Errorf("missing or unexpected PE resource section in %s", path)
	}
	raw, err := s.Data()
	if err != nil {
		return err
	}
	want := bytes.Clone(data)
	for _, r := range relocs {
		p := want[r.VirtualAddress:]
		le.PutUint32(p, le.Uint32(p)+s.VirtualAddress)
	}
	if !bytes.HasPrefix(raw, want) {
		return fmt.Errorf("linked resources differ in %s", path)
	}
	return nil
}

func main() {
	log.SetFlags(0)
	input := flag.String("in", "branding/starletter.ico", "multi-size ICO file")
	output := flag.String("out", "cmd/collector/rsrc_windows_amd64.syso", "Go resource object")
	check := flag.Bool("check", false, "verify the existing object without writing")
	exe := flag.String("exe", "", "also verify resources in this compiled executable")
	flag.Parse()
	ico, err := os.ReadFile(*input)
	if err != nil {
		log.Fatal(err)
	}
	frames, group, sizes, err := icons(ico)
	if err != nil {
		log.Fatal(err)
	}
	data, relocs := section(frames, group)
	obj := object(data, relocs)
	if *check {
		existing, err := os.ReadFile(*output)
		if err != nil {
			log.Fatal(err)
		}
		if !bytes.Equal(existing, obj) {
			log.Fatal("outdated resource object: ", *output)
		}
	} else if err := os.WriteFile(*output, obj, 0644); err != nil {
		log.Fatal(err)
	}
	if *exe != "" {
		if err := verify(*exe, data, relocs); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Printf("%s · Windows amd64 · %s · icon sizes %v\n", *output, version, sizes)
}
