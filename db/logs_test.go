package db

import (
	"strconv"
	"testing"
	"time"
)

func TestServerLogsTagFilter(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer d.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	tagA := "test-log-a-" + suffix
	tagB := "test-log-b-" + suffix
	defer func() {
		_, _ = d.Exec(`DELETE FROM server_logs WHERE tag IN ($1, $2)`, tagA, tagB)
	}()

	for _, entry := range []struct {
		tag  string
		text string
	}{
		{tagA, "a1"},
		{tagB, "b1"},
		{tagA, "a2"},
	} {
		if _, err := d.InsertLog("info", entry.tag, entry.text); err != nil {
			t.Fatal(err)
		}
	}

	rows, err := d.RecentLogsTagged(tagA, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Text != "a1" || rows[1].Text != "a2" {
		t.Fatalf("unexpected tagged rows: %+v", rows)
	}
	if rows[0].Tag != tagA || rows[1].Tag != tagA {
		t.Fatalf("tag filter leaked another tag: %+v", rows)
	}

	older, err := d.ListLogsBeforeTagged(rows[1].ID, tagA, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(older) != 1 || older[0].Text != "a1" {
		t.Fatalf("unexpected paged rows: %+v", older)
	}

	all, err := d.RecentLogsTagged("", 10)
	if err != nil {
		t.Fatal(err)
	}
	foundB := false
	for _, row := range all {
		if row.Tag == tagB {
			foundB = true
			break
		}
	}
	if !foundB {
		t.Fatalf("empty tag filter did not return %s", tagB)
	}
}
