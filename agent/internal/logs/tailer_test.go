package logs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTailerOnlyReturnsNewLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "syslog")
	if err := os.WriteFile(p, nil, 0600); err != nil {
		t.Fatal(err)
	}
	tailer := NewTailer()
	if a, err := tailer.ReadNew(p, "syslog", 10); err != nil || len(a) != 0 {
		t.Fatalf("baseline read: %#v %v", a, err)
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("first\n")
	_ = f.Close()
	a, err := tailer.ReadNew(p, "syslog", 10)
	if err != nil || len(a) != 1 {
		t.Fatalf("first read: %v %#v", err, a)
	}
	f, err = os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("second\n")
	_ = f.Close()
	b, err := tailer.ReadNew(p, "syslog", 10)
	if err != nil || len(b) != 1 || b[0].Message != "second" {
		t.Fatalf("second read: %v %#v", err, b)
	}
}

func TestTailerDoesNotSkipBufferedLinesWhenBatchIsCapped(t *testing.T) {
	p := filepath.Join(t.TempDir(), "syslog")
	if err := os.WriteFile(p, nil, 0600); err != nil {
		t.Fatal(err)
	}
	tailer := NewTailer()
	if _, err := tailer.ReadNew(p, "syslog", 1); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("one\ntwo\nthree\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := tailer.ReadNew(p, "syslog", 1)
	if err != nil || len(a) != 1 || a[0].Message != "one" {
		t.Fatalf("first: %#v %v", a, err)
	}
	b, err := tailer.ReadNew(p, "syslog", 10)
	if err != nil || len(b) != 2 || b[0].Message != "two" || b[1].Message != "three" {
		t.Fatalf("remaining: %#v %v", b, err)
	}
}
