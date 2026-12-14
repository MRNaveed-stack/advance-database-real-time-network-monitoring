package logs

import (
	"bufio"
	"errors"
	"io"
	"os"
	"rms/shared/telemetry"
	"strings"
	"sync"
	"time"
)

type Tailer struct {
	mu      sync.Mutex
	offsets map[string]int64
}

func NewTailer() *Tailer { return &Tailer{offsets: make(map[string]int64)} }

func (t *Tailer) ReadNew(path, source string, maxLines int) ([]telemetry.LogRecord, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if maxLines <= 0 {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	offset, seen := t.offsets[path]
	if !seen {
		offset = info.Size()
	}
	if info.Size() < offset {
		offset = 0
	}
	if _, err = f.Seek(offset, 0); err != nil {
		return nil, err
	}
	reader := bufio.NewReaderSize(f, 4096)
	records := make([]telemetry.LogRecord, 0)
	var consumed int64
	for len(records) < maxLines {
		line, readErr := reader.ReadString('\n')
		consumed += int64(len(line))
		line = strings.TrimRight(line, "\r\n")
		if len(line) > 64*1024 {
			return nil, errors.New("log line exceeds 64 KiB")
		}
		if line != "" {
			records = append(records, telemetry.LogRecord{Timestamp: time.Now().UTC(), Source: source, Severity: "info", Message: line, Schema: 1})
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return nil, readErr
		}
	}
	// Track consumed bytes, not the buffered reader's underlying file offset, so a
	// capped batch never skips lines that were read ahead into its buffer.
	t.offsets[path] = offset + consumed
	return records, nil
}
