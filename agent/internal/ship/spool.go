package ship

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const defaultSpoolLimit = 5 * 1024 * 1024

// ErrDefer keeps a record in the spool while allowing later records to drain.
var ErrDefer = errors.New("defer spool record")

type Spool struct {
	Path     string
	MaxBytes int64
	mu       sync.Mutex
}

func (s *Spool) Enqueue(payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Path == "" {
		return errors.New("spool path is required")
	}
	limit := s.MaxBytes
	if limit <= 0 {
		limit = defaultSpoolLimit
	}
	if int64(len(payload)+1) > limit {
		return errors.New("payload exceeds spool capacity")
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0700); err != nil {
		return err
	}
	if info, err := os.Stat(s.Path); err == nil && info.Size()+int64(len(payload)+1) > limit {
		return errors.New("spool capacity reached")
	}
	f, err := os.OpenFile(s.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Write(append(append([]byte(nil), payload...), '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// Drain stops at the first send failure, preserving that record and everything after it.
func (s *Spool) Drain(send func([]byte) error) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.Open(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 2*1024*1024)
	remaining := make([][]byte, 0)
	sent := 0
	failed := false
	for scanner.Scan() {
		record := append([]byte(nil), scanner.Bytes()...)
		if failed {
			remaining = append(remaining, record)
			continue
		}
		if err := send(record); errors.Is(err, ErrDefer) {
			remaining = append(remaining, record)
			continue
		} else if err != nil {
			failed = true
			remaining = append(remaining, record)
		} else {
			sent++
		}
	}
	if err := scanner.Err(); err != nil {
		return sent, err
	}
	if err := f.Close(); err != nil {
		return sent, err
	}
	if len(remaining) == 0 {
		if err := os.Remove(s.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return sent, err
		}
		return sent, nil
	}
	tmp := s.Path + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return sent, err
	}
	for _, record := range remaining {
		if _, err = out.Write(append(record, '\n')); err != nil {
			out.Close()
			return sent, err
		}
	}
	if err = out.Sync(); err != nil {
		out.Close()
		return sent, err
	}
	if err = out.Close(); err != nil {
		return sent, err
	}
	if err = replaceFile(tmp, s.Path); err != nil {
		return sent, err
	}
	if failed {
		return sent, errors.New("spool drain stopped at a failed send")
	}
	return sent, nil
}
