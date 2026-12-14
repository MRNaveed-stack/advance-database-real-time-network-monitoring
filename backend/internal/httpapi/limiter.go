package httpapi

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type bucket struct {
	start time.Time
	count int
}
type limiter struct {
	mu      sync.Mutex
	window  time.Duration
	maximum int
	buckets map[string]bucket
}

func newLimiter(window time.Duration, maximum int) *limiter {
	return &limiter{window: window, maximum: maximum, buckets: map[string]bucket{}}
}
func (l *limiter) allow(r *http.Request) bool {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if strings.Contains(ip, ",") {
		ip = strings.TrimSpace(strings.Split(ip, ",")[0])
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[ip]
	if now.Sub(b.start) >= l.window {
		b = bucket{start: now}
	}
	b.count++
	l.buckets[ip] = b
	return b.count <= l.maximum
}
