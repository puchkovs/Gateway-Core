package api

import (
	"testing"

	"github.com/puchkovs/gateway-core/internal/domain"
)

func FuzzStreamLifecycle(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3})
	f.Add([]byte{3, 2, 3})
	f.Fuzz(func(t *testing.T, inputs []byte) {
		if len(inputs) > 1024 {
			return
		}
		var state lifecycle
		frames := [4]domain.StreamEvent{{Role: true}, {Text: "delta"}, {Finish: domain.FinishStop}, {Terminal: true}}
		for _, raw := range inputs {
			before := state.phase
			err := state.accept(frames[raw%4])
			if before == closed && err == nil || state.phase < before {
				t.Fatal("invalid lifecycle transition")
			}
		}
	})
}
