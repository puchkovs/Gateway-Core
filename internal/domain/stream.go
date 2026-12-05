package domain

import (
	"math"
	"time"
)

// StreamEvent is one atomic normalized input to the lifecycle. A native final
// record can contain text, finish and usage together. Heartbeats yield no event.
type StreamEvent struct {
	Role     bool
	Refusal  bool
	Text     string
	Finish   FinishReason
	Usage    *Usage
	Terminal bool
}

type StreamStart struct {
	RequestID RequestID
	HeadersAt time.Time
	AttemptAt time.Time
}

// EventStream has a single reader. Close ends body ownership and is idempotent.
type EventStream interface {
	Start() StreamStart
	Next() (StreamEvent, error)
	Close() error
}

type DeliveryState uint8

const (
	DeliveryUncommitted DeliveryState = iota
	DeliveryPartial
	DeliveryComplete
)

type StreamOutcome struct {
	Code                                                               Code
	Certainty                                                          ExecutionCertainty
	Delivery                                                           DeliveryState
	Usage                                                              UsageCompleteness
	FirstTextLatency, UpstreamTTFT, UpstreamDuration                   time.Duration
	CleanupFailed                                                      bool
	Cancelled                                                          bool
	HeadersLatency, FirstProviderLatency, FirstPublicLatency, Duration time.Duration
}

// MergeStreamUsage replaces cumulative counters without double counting. Fields
// omitted on an update preserve the last known value.
func MergeStreamUsage(previous *Usage, update Usage, final bool) (Usage, error) {
	var old Usage
	if previous != nil {
		old = *previous
	}
	merge := func(before, after Count) (Count, error) {
		if !after.known {
			return before, nil
		}
		if before.known && after.value < before.value {
			return Count{}, Err(UpstreamProtocol)
		}
		return after, nil
	}
	inputs := [6]Count{old.Input(), old.Output(), old.Cached(), old.Reasoning(), old.InputUncached(), old.CacheWrite()}
	next := [6]Count{update.Input(), update.Output(), update.Cached(), update.Reasoning(), update.InputUncached(), update.CacheWrite()}
	quality := UsageUnknown
	for i, c := range next {
		merged, err := merge(inputs[i], c)
		if err != nil {
			return Usage{}, err
		}
		inputs[i] = merged
		if merged.known {
			quality = UsageReported
		}
	}
	if inputs[0].known && inputs[1].known && inputs[0].value > math.MaxInt64-inputs[1].value {
		return Usage{}, Err(UpstreamProtocol)
	}
	completeness := UsagePartial
	if final && inputs[0].known && inputs[1].known {
		completeness = UsageFinal
	}
	return NewUsageData(UsageData{InputTotal: inputs[0], OutputTotal: inputs[1], InputCached: inputs[2],
		ReasoningIncluded: inputs[3], InputUncached: inputs[4], CacheWrite: inputs[5], Quality: quality,
		Completeness: completeness, Revision: old.Revision() + 1, ContractRevision: update.ContractRevision()})
}
