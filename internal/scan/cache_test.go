package scan

import (
	"strings"
	"testing"
)

func TestCodexCacheWriteDoesNotIncreaseTotal(t *testing.T) {
	var c = collector{year: 2026, seen: map[string]int{}}
	c.read(strings.NewReader(`{"type":"event_msg","timestamp":"2026-10-21T07:30:00Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":1000,"cached_input_tokens":500,"cache_write_input_tokens":100,"output_tokens":300,"reasoning_output_tokens":100,"total_tokens":1300}}}}`), "codex", "fixture")
	if len(c.Events) != 1 || c.Events[0].Total() != 1300 || c.Events[0].CacheWrite != 100 ||
		c.Events[0].Input != 400 || c.Events[0].CacheRead != 500 || c.Events[0].Output != 300 {
		t.Fatal("cache write or reasoning double-counted")
	}
}
