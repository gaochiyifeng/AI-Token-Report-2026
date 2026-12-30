package scan

import (
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	MaxCSVFiles = 32
	MaxCSVBytes = 1 << 30
)

// ReadUsageCSV preserves the single-file API. Importing a lone CSV cannot
// remove repeated rows that lack upstream IDs based on counters alone.
func ReadUsageCSV(r io.Reader, year int, auto *Result) (Result, error) {
	return readUsageCSVs(func() (io.Reader, error) {
		if r == nil {
			return nil, io.EOF
		}
		source := r
		r = nil
		return source, nil
	}, year, auto, false)
}

// ReadUsageCSVs consumes each stream before requesting the next. The caller
// supplies io.EOF after the final file. Files may have different headers.
func ReadUsageCSVs(next func() (io.Reader, error), year int, auto *Result) (Result, error) {
	return readUsageCSVs(next, year, auto, true)
}

type csvOccurrence struct {
	file            uint8
	count, maxCount uint32
}

// Only hashed measurements are kept, never a file name or an exported row.
type csvOccurrences map[[32]byte]csvOccurrence

func (seen csvOccurrences) duplicate(file int, multi bool, at time.Time, agent, channel, model string,
	input, output, read, write, reasoning int64, value func(string) string, stats *CSVStats) bool {
	response := value("response_id")
	identified := localID(response) != [32]byte{}
	if !identified && !multi {
		return false
	}
	var id [32]byte
	if identified {
		// A mirror exported by a different gateway can carry a different
		// local app or model alias. Match its upstream response and usage.
		id = sha256.Sum256([]byte(fmt.Sprintf("response|%q|%d|%d|%d|%d|%d", response, at.UnixNano(), input, output, read, write)))
	} else {
		// Never use request_id on its own. Gateways may reuse it. When
		// no response ID exists, require the same instant, complete token
		// partition, and matching application, route and call context.
		if model == "unknown" {
			model = first(value("served_model"), value("model"), value("sent_model"), value("requested_model"))
		}
		if agent == "other" {
			agent = value("agent")
		}
		if channel == "" {
			channel = first(value("platform"), value("channel"), value("平台"), value("渠道"), value("provider"), value("session_provider"))
		}
		id = sha256.Sum256([]byte(fmt.Sprintf("row|%d|%d|%d|%d|%d|%d|%q|%q|%q|%q|%q|%t", at.UnixNano(),
			input, output, read, write, reasoning, agent, model, channel, value("session"), value("request_id"), strings.EqualFold(value("source"), "log"))))
	}
	prev := seen[id]
	if prev.file != uint8(file) {
		prev.file = uint8(file)
		prev.count = 0
	}
	prev.count++
	// Without an upstream ID, retain the greatest multiplicity seen in any
	// single export. Two genuine equal calls in one file survive overlapping
	// exports of either or both, independent of selection order.
	repeated := prev.count <= prev.maxCount || (identified && prev.count > 1)
	cross := repeated && (!identified || prev.count == 1)
	prev.maxCount = max(prev.maxCount, prev.count)
	seen[id] = prev
	if repeated {
		total := input + output + read + write
		stats.Repeated++
		stats.RepeatedTokens += total
		if cross {
			stats.CrossFile++
			stats.CrossFileTokens += total
		}
	}
	return repeated
}
