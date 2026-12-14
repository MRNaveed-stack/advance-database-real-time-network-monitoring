package detect

import (
	"fmt"
	"rms/shared/telemetry"
	"sync"
	"time"
)

type Evaluator struct {
	thresholds map[string]float64
	required   int
	mu         sync.Mutex
	counts     map[string]int
}

func New(thresholds map[string]float64, required int) *Evaluator {
	copyMap := map[string]float64{}
	for k, v := range thresholds {
		copyMap[k] = v
	}
	if required < 1 {
		required = 1
	}
	return &Evaluator{thresholds: copyMap, required: required, counts: map[string]int{}}
}

func (e *Evaluator) UpdateSettings(thresholds map[string]float64, required int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	copyMap := make(map[string]float64, len(thresholds))
	for key, value := range thresholds {
		copyMap[key] = value
	}
	if required < 1 {
		required = 1
	}
	e.thresholds = copyMap
	e.required = required
	e.counts = map[string]int{}
}

func (e *Evaluator) Required() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.required
}

func (e *Evaluator) Evaluate(deviceID string, m telemetry.Metrics) []telemetry.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	events := make([]telemetry.Event, 0)
	for name, p := range m.Values() {
		threshold, configured := e.thresholds[name]
		if !configured || p == nil {
			continue
		}
		breach := (*p > threshold)
		if name == "availability" {
			breach = *p < threshold
		}
		key := deviceID + ":" + name
		if !breach {
			e.counts[key] = 0
			continue
		}
		e.counts[key]++
		if e.counts[key] < e.required {
			continue
		}
		e.counts[key] = 0
		severity := "high"
		if name == "availability" || name == "packetLossPct" && *p >= 10 || name == "latencyMs" && *p >= 1000 {
			severity = "critical"
		}
		id := fmt.Sprintf("evt-%s-%s-%d", deviceID, name, m.Timestamp.UnixNano())
		events = append(events, telemetry.Event{EventID: id, DeviceID: deviceID, Timestamp: m.Timestamp, EventType: "threshold_breach", MetricName: name, Observed: *p, Threshold: threshold, Message: fmt.Sprintf("%s measured %.2f (threshold %.2f)", name, *p, threshold), Source: "backend", Severity: severity, Schema: 1})
	}
	return events
}

const minimumSilentGrace = 15 * time.Second

// SilenceTimeout allows three missed reports while enforcing a minimum grace
// period so a one-second development poll setting does not create three-second
// false alerts during normal scheduling or network jitter.
func SilenceTimeout(pollInterval time.Duration) time.Duration {
	if pollInterval <= 0 {
		pollInterval = 15 * time.Second
	}
	grace := 3 * pollInterval
	if grace < minimumSilentGrace {
		return minimumSilentGrace
	}
	return grace
}

func DeviceSilent(lastSeen, now time.Time, staleAfter time.Duration) bool {
	return !lastSeen.IsZero() && now.Sub(lastSeen) > staleAfter
}
