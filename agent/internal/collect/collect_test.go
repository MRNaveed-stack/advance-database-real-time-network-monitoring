package collect

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestRateUsesCounterDeltaAndHandlesCounterReset(t *testing.T) {
	if got := rate(300, 100, 2); got != 100 {
		t.Fatalf("rate=%v, want 100", got)
	}
	if got := rate(10, 20, 1); got != 0 {
		t.Fatalf("reset rate=%v, want 0", got)
	}
	if got := rate(10, 0, 0); got != 0 {
		t.Fatalf("zero-duration rate=%v", got)
	}
}

func TestProbeReportsLatencyAndAvailability(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, e := listener.Accept()
		if e == nil {
			_ = conn.Close()
		}
	}()
	latency, loss, availability := probe(context.Background(), listener.Addr().String(), time.Second)
	if latency == nil || *latency < 0 || loss == nil || *loss != 0 || availability == nil || *availability != 100 {
		t.Fatalf("successful probe not measured: %v %v %v", latency, loss, availability)
	}
}
