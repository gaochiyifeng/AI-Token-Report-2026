package scan

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
)

// A bounded in-memory view of committed SQLite pages. The SQLite connection
// still uses the immutable reader VFS. No shared-memory file, checkpoints,
// filesystem copies of the database or write-capable handles are required.
type usageWAL struct {
	file    os.FileInfo
	main    *os.File
	pages   map[int64][]byte
	pageLen int64
	length  int64
}

func (v *usageWAL) matches(s os.FileInfo) bool {
	return os.SameFile(v.file, s) && v.file.ModTime().Equal(s.ModTime()) && v.file.Size() == s.Size()
}

func (v *usageWAL) Size() (int64, error) { return v.length, nil }

func (v *usageWAL) ReadAt(p []byte, off int64) (n int, err error) {
	for n < len(p) {
		if off < 0 || off >= v.length {
			return n, io.EOF
		}
		within := off % v.pageLen
		size := min(len(p)-n, int(v.pageLen-within))
		if page := v.pages[off/v.pageLen+1]; page != nil {
			copy(p[n:n+size], page[within:])
		} else {
			read, err := v.main.ReadAt(p[n:n+size], off)
			if err != nil {
				return n + read, err
			}
		}
		n += size
		off += int64(size)
	}
	return n, nil
}

var invalidUsageWAL = errors.New("invalid or changing SQLite WAL")

func usageSnapshot(dir *os.Root, name string, main *os.File) (*usageWAL, error) {
	name += "-wal"
	info, err := dir.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || isLink(info) || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return nil, invalidUsageWAL
	}
	if info.Size() == 0 {
		return nil, nil
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	view := &usageWAL{file: info, main: main, pages: make(map[int64][]byte)}
	if s, err := f.Stat(); err != nil || !view.matches(s) {
		return nil, invalidUsageWAL
	}
	wal := make([]byte, info.Size())
	if _, err := io.ReadFull(f, wal); err != nil {
		return nil, err
	}
	if err := view.load(wal); err != nil {
		return nil, err
	}
	if s, err := f.Stat(); err != nil || !view.matches(s) {
		return nil, invalidUsageWAL
	}
	return view, nil
}

// SQLite file format, sections 4.1 and 4.2. A valid frame does not become
// visible until a commit frame specifies the new database size. Old frames
// from a previous WAL cycle have different salts and terminate the stream.
func (v *usageWAL) load(wal []byte) error {
	u32 := binary.BigEndian.Uint32
	if len(wal) < 32 || u32(wal[4:]) != 3007000 {
		return invalidUsageWAL
	}
	order := binary.LittleEndian.Uint32
	switch u32(wal) {
	case 0x377f0682:
	case 0x377f0683:
		order = binary.BigEndian.Uint32
	default:
		return invalidUsageWAL
	}
	size := int(u32(wal[8:]))
	var header [20]byte
	if _, err := v.main.ReadAt(header[:], 0); err != nil {
		return err
	}
	baseSize := int(binary.BigEndian.Uint16(header[16:]))
	if baseSize == 1 {
		baseSize = 65536
	}
	if size != baseSize || size < 512 || size > 65536 || size&(size-1) != 0 {
		return invalidUsageWAL
	}
	base, err := v.main.Stat()
	if err != nil {
		return err
	}
	v.pageLen, v.length = int64(size), base.Size()
	if v.length%v.pageLen != 0 {
		return invalidUsageWAL
	}
	var a, b uint32
	update := func(data []byte) {
		for len(data) >= 8 {
			a += order(data) + b
			b += order(data[4:]) + a
			data = data[8:]
		}
	}
	update(wal[:24])
	if a != u32(wal[24:]) || b != u32(wal[28:]) {
		return invalidUsageWAL
	}
	pending := make(map[int64][]byte)
	for frames := wal[32:]; len(frames) >= size+24; frames = frames[size+24:] {
		if !bytes.Equal(wal[16:24], frames[8:16]) {
			break
		}
		pg := int64(u32(frames))
		payload := frames[24 : 24+size]
		update(frames[:8])
		update(payload)
		if pg == 0 || a != u32(frames[16:]) || b != u32(frames[20:]) {
			return invalidUsageWAL
		}
		pending[pg] = payload
		if count := int64(u32(frames[4:])); count != 0 {
			v.length = count * v.pageLen
			if v.length > base.Size()+int64(len(wal)) {
				return invalidUsageWAL
			}
			for page, data := range pending {
				v.pages[page] = data
			}
			clear(pending)
		}
	}
	return nil
}
