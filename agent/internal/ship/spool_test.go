package ship

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSpoolRetainsFailedAndLaterRecords(t *testing.T) {
	p := filepath.Join(t.TempDir(), "spool.jsonl")
	s := &Spool{Path: p}
	for _, v := range []string{"one", "two", "three"} {
		if err := s.Enqueue([]byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Drain(func(v []byte) error {
		if string(v) == "two" {
			return errors.New("offline")
		}
		return nil
	})
	if got != 1 || err == nil {
		t.Fatalf("sent=%d err=%v", got, err)
	}
	b, readErr := os.ReadFile(p)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(b) != "two\nthree\n" {
		t.Fatalf("records were lost or reordered: %q", b)
	}
	got, err = s.Drain(func([]byte) error { return nil })
	if err != nil || got != 2 {
		t.Fatalf("retry sent=%d err=%v", got, err)
	}
	if _, err = os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("spool should be removed, stat err=%v", err)
	}
}

func TestSpoolDefersSelectedRecordAndDrainsFollowingRecords(t *testing.T) {
	p := filepath.Join(t.TempDir(), "spool.jsonl")
	s := &Spool{Path: p}
	for _, v := range []string{"defer", "send"} {
		if err := s.Enqueue([]byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	var sent []string
	got, err := s.Drain(func(v []byte) error {
		if string(v) == "defer" {
			return ErrDefer
		}
		sent = append(sent, string(v))
		return nil
	})
	if err != nil || got != 1 || len(sent) != 1 || sent[0] != "send" {
		t.Fatalf("sent=%d delivered=%v err=%v", got, sent, err)
	}
	b, readErr := os.ReadFile(p)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(b) != "defer\n" {
		t.Fatalf("deferred record was lost or reordered: %q", b)
	}
}
