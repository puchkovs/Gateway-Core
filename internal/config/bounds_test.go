package config

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Every numeric operator override must fail outside the supported F0 envelope.
// This complements cross-field tests, which check relations between valid values.
func TestAllNumericBounds(t *testing.T) {
	groups := map[string]map[string][2]int{
		"request":   {"body_max_bytes": {1, 262144}, "headers_max_bytes": {1, 16384}, "json_max_depth": {1, 32}, "header_timeout_ms": {1, 120000}, "body_timeout_ms": {1, 120000}, "timeout_ms": {100, 120000}, "client_timeout_min_ms": {1, 120000}},
		"attempt":   {"timeout_ms": {1, 120000}},
		"transport": {"dial_timeout_ms": {1, 120000}, "tls_timeout_ms": {1, 120000}, "header_timeout_ms": {1, 120000}},
		"stream":    {"first_meaningful_ms": {1, 120000}, "idle_ms": {1, 120000}, "write_idle_ms": {1, 120000}, "usage_tail_ms": {1, 120000}, "line_max_bytes": {1, 65536}, "frame_max_bytes": {1, 262144}, "buffer_max_bytes": {1, 262144}, "queue_max_events": {1, 16}, "queue_max_bytes": {1, 262144}},
		"response":  {"nonstream_max_bytes": {1, 1048576}},
		"admission": {"active_global": {1, 32}, "per_deployment": {1, 8}, "active_tenant": {1, 8}, "header_slots": {1, 64}, "queue_global": {0, 16}, "queue_tenant": {0, 4}, "queue_wait_ms": {1, 100}},
		"limits":    {"rpm_per_key": {1, 60}}, "catalog": {"max_deployments": {1, 128}, "max_aliases": {1, 128}},
		"policy":   {"max_rules": {1, 64}, "fallback_depth": {1, 8}},
		"store":    {"writer_queue": {1, 64}, "readers": {1, 4}, "busy_timeout_ms": {1, 100}},
		"shutdown": {"drain_ms": {1, 30000}, "cleanup_ms": {1, 2000}, "total_ms": {1, 35000}},
		"cache":    {"ttl_ms": {1, 300000}, "max_bytes": {1, 33554432}}, "retries": {"max_attempts": {1, 3}},
	}
	for group, fields := range groups {
		for field, bounds := range fields {
			for _, v := range []int{bounds[0] - 1, bounds[1] + 1} {
				t.Run(fmt.Sprintf("%s/%s/%d", group, field, v), func(t *testing.T) {
					b, e := json.Marshal(map[string]any{"schema_version": 1, group: map[string]int{field: v}})
					if e != nil {
						t.Fatal(e)
					}
					_, e = Parse(strings.NewReader(string(b)))
					ce, ok := e.(*Error)
					if !ok || ce.Code != "range" {
						t.Fatal("range override accepted", e)
					}
				})
			}
		}
	}
}
