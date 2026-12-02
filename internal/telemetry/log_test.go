package telemetry

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func TestSafeJSONLogs(t *testing.T) {
	for _, level := range []string{"debug", "info", "warn", "error"} {
		t.Run(level, func(t *testing.T) {
			var b bytes.Buffer
			l, e := New(&b, level)
			if e != nil {
				t.Fatal(e)
			}
			l.Record(ConfigurationValidated)
			l.Record(ConfigurationRejected)
			l.Record(Event(200))
			lines := strings.Split(strings.TrimSpace(b.String()), "\n")
			expected := 3
			if level == "warn" {
				expected = 2
			}
			if level == "error" {
				expected = 0
			}
			if expected == 0 {
				if b.Len() != 0 {
					t.Fatal("level ignored")
				}
				return
			}
			if len(lines) != expected {
				t.Fatal("level filter", lines)
			}
			for _, line := range lines {
				var m map[string]any
				if json.Unmarshal([]byte(line), &m) != nil || m["msg"] == nil || m["level"] == nil {
					t.Fatal(line)
				}
				for _, k := range []string{"Authorization", "prompt", "response", "api_key", "secret"} {
					if strings.Contains(line, k) {
						t.Fatal("unsafe field")
					}
				}
			}
		})
	}
	if _, e := New(&bytes.Buffer{}, "secret-canary"); e == nil || strings.Contains(e.Error(), "canary") {
		t.Fatal("unsafe error")
	}
}
func TestConcurrentLogging(t *testing.T) {
	var b bytes.Buffer
	l, e := New(&b, "info")
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Go(func() { l.Record(ConfigurationValidated) })
	}
	wg.Wait()
	if strings.Count(b.String(), "\n") != 20 {
		t.Fatal("lost events")
	}
}
