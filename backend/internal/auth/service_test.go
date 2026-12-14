package auth

import (
	"testing"
	"time"
)

func TestIssueAndParseAndRejectTampering(t *testing.T) {
	s := New([]byte("01234567890123456789012345678901"), time.Minute)
	raw, err := s.Issue("u-1", "a@example.test", "admin", false)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Parse(raw)
	if err != nil || c.UserID != "u-1" {
		t.Fatalf("parse failed: %+v %v", c, err)
	}
	if _, err = s.Parse(raw + "x"); err == nil {
		t.Fatal("tampered token must be rejected")
	}
}
