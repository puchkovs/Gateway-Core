package domain

import (
	"math"
	"testing"
)

func FuzzStreamUsage(f *testing.F) {
	f.Add(int64(4), int64(6), int64(8))
	f.Add(int64(-1), int64(0), int64(1))
	f.Fuzz(func(t *testing.T, a, b, c int64) {
		before, err := KnownCount(a)
		if err != nil {
			return
		}
		current, err := KnownCount(b)
		if err != nil {
			return
		}
		out, err := KnownCount(c)
		if err != nil {
			return
		}
		previous, _ := NewUsage(before, Count{}, Count{}, Count{}, UsageReported, UsagePartial)
		update, _ := NewUsage(current, Count{}, out, Count{}, UsageReported, UsagePartial)
		merged, err := MergeStreamUsage(&previous, update, true)
		if a > b || b > math.MaxInt64-c {
			if err == nil {
				t.Fatal("counter regression accepted")
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if got, known := merged.Input().Value(); !known || got != b {
			t.Fatal("cumulative usage double counted")
		}
	})
}
