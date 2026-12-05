package db

import (
	"strings"
	"testing"
	"time"
)

func TestOOBStoreRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer d.Close()

	task, err := d.CreateTask("OOB store roundtrip", "interactsh persistence", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.DeleteTask(task.ID) }()

	const serverURL = "https://oast.example.com"
	const sessionYAML = "correlation-id: abc123\nserver-url: https://oast.example.com\n"
	if err := d.SaveOOBSession(task.ID, serverURL, sessionYAML); err != nil {
		t.Fatal(err)
	}
	session, err := d.LoadOOBSession(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if session == nil || session.ServerURL != serverURL || session.SessionYAML != sessionYAML {
		t.Fatalf("unexpected session: %+v", session)
	}

	if err := d.AddOOBToken(task.ID, "abc123", "http://abc123.oast.example.com", "ssrf"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddOOBToken(task.ID, "abc123", "http://abc123.oast.example.com", "updated note"); err != nil {
		t.Fatal(err)
	}
	if n, err := d.OOBTokenCount(task.ID); err != nil || n != 1 {
		t.Fatalf("token count=%d err=%v, want 1", n, err)
	}
	tokens, err := d.ListOOBTokens(task.ID)
	if err != nil || len(tokens) != 1 || tokens[0] != "abc123" {
		t.Fatalf("tokens=%v err=%v", tokens, err)
	}

	it := &OOBInteraction{
		TaskID:        task.ID,
		Token:         "abc123",
		FullID:        "abc123.oast.example.com",
		Protocol:      "http",
		RemoteAddress: "203.0.113.9:4567",
		Method:        "POST",
		Path:          "/probe",
		Query:         "x=1",
		Headers:       map[string]string{"X-Test": "ok", "Bad": "nul\x00value"},
		Body:          "body\x00text",
		Raw:           `{"raw_request":"POST /probe HTTP/1.1"}`,
		OccurredAt:    time.Now().UTC().Truncate(time.Millisecond),
		DedupeKey:     "dedupe-1",
	}
	if err := d.InsertOOBInteraction(task.ID, it); err != nil {
		t.Fatal(err)
	}
	if err := d.InsertOOBInteraction(task.ID, it); err != nil {
		t.Fatal(err)
	}

	history, err := d.ListOOBInteractions(20)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 {
		t.Fatalf("history interactions=%d, want 1", len(history))
	}
	if history[0].TaskID != task.ID || history[0].Note != "updated note" ||
		history[0].URL != "http://abc123.oast.example.com" ||
		history[0].FullID != "abc123.oast.example.com" {
		t.Fatalf("unexpected history record: %+v", history[0])
	}

	unread, err := d.UnreadOOBInteractions(task.ID, "abc123", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(unread) != 1 {
		t.Fatalf("unread interactions=%d, want 1", len(unread))
	}
	got := unread[0]
	if got.Method != "POST" || got.Path != "/probe" ||
		got.FullID != "abc123.oast.example.com" ||
		strings.ContainsRune(got.Body, '\x00') || got.Headers["X-Test"] != "ok" {
		t.Fatalf("unexpected interaction: %+v", got)
	}
	if err := d.MarkOOBInteractionsDelivered(task.ID, []int64{got.ID}); err != nil {
		t.Fatal(err)
	}
	unread, err = d.UnreadOOBInteractions(task.ID, "abc123", 20)
	if err != nil || len(unread) != 0 {
		t.Fatalf("delivered interactions returned again: %v err=%v", unread, err)
	}

	if err := d.DeleteTask(task.ID); err != nil {
		t.Fatal(err)
	}
	// Count each table on its own: a join would return 0 even if a row survived
	// in only one of the three tables.
	for _, table := range []string{"oob_sessions", "oob_tokens", "oob_interactions"} {
		var rows int
		if err := d.QueryRow(`SELECT count(*) FROM `+table+` WHERE task_id=$1`, task.ID).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if rows != 0 {
			t.Fatalf("%s rows survived task deletion: %d", table, rows)
		}
	}
}
