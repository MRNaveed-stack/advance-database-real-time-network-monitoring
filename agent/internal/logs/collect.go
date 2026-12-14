package logs

import (
	"bufio"
	"os"
	"strings"
	"time"

	"rms/shared/telemetry"
)

// ReadTail returns at most maxLines recent lines from an allowed log file.
func ReadTail(path string, maxLines int) ([]telemetry.LogRecord, error) {
	if maxLines <= 0 {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	lines := make([]string, 0, maxLines)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if len(lines) == maxLines {
			copy(lines, lines[1:])
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	items := make([]telemetry.LogRecord, 0, len(lines))
	now := time.Now().UTC()
	for _, line := range lines {
		items = append(items, telemetry.LogRecord{Timestamp: now, Source: "syslog", Severity: "info", Message: line, Schema: 1})
	}
	return items, nil
}
