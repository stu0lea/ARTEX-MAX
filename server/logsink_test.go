package server

import (
	"io"
	"testing"
)

func TestLogSinkRecentTagFilter(t *testing.T) {
	s := &logSinkT{cap: 16, subs: map[chan LogLine]struct{}{}, out: io.Discard}
	s.add(LogLine{Level: "info", Tag: "oob", Text: "[oob] one"})
	s.add(LogLine{Level: "info", Tag: "engine", Text: "two"})
	s.add(LogLine{Level: "warn", Tag: "oob", Text: "[oob] three"})

	lines, cursor := s.recent(0, 10, "oob")
	if len(lines) != 2 || lines[0].Text != "[oob] one" || lines[1].Text != "[oob] three" {
		t.Fatalf("unexpected tagged lines: %+v", lines)
	}
	if cursor != 3 {
		t.Fatalf("cursor = %d, want 3", cursor)
	}

	all, _ := s.recent(0, 10, "")
	if len(all) != 3 {
		t.Fatalf("empty tag should return every line, got %+v", all)
	}
}
