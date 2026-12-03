package domain

import "unicode/utf8"

type Count struct {
	value int64
	known bool
}

func KnownCount(v int64) (Count, error) {
	if v < 0 {
		return Count{}, Err(InvalidRequest)
	}
	return Count{v, true}, nil
}
func (c Count) Value() (int64, bool) { return c.value, c.known }

type UsageQuality uint8

const (
	UsageUnknown UsageQuality = iota
	UsageReported
	UsageEstimated
)

type UsageCompleteness uint8

const (
	UsagePartial UsageCompleteness = iota
	UsageFinal
)

type Usage struct {
	uncached, cacheWrite             Count
	revision                         int64
	contract                         string
	input, cached, output, reasoning Count
	quality                          UsageQuality
	completeness                     UsageCompleteness
}

func NewUsage(input, cached, output, reasoning Count, q UsageQuality, c UsageCompleteness) (Usage, error) {
	if q > UsageEstimated || c > UsageFinal || q == UsageUnknown && (input.known || cached.known || output.known || reasoning.known) || input.known && cached.known && cached.value > input.value || output.known && reasoning.known && reasoning.value > output.value {
		return Usage{}, Err(InvalidRequest)
	}
	return Usage{input: input, cached: cached, output: output, reasoning: reasoning, quality: q, completeness: c}, nil
}
func (u Usage) Input() Count                    { return u.input }
func (u Usage) Cached() Count                   { return u.cached }
func (u Usage) Output() Count                   { return u.output }
func (u Usage) Reasoning() Count                { return u.reasoning }
func (u Usage) Quality() UsageQuality           { return u.quality }
func (u Usage) Completeness() UsageCompleteness { return u.completeness }

type FinishReason string

const (
	FinishUnknown FinishReason = "unknown"
	FinishStop    FinishReason = "stop"
	FinishLength  FinishReason = "length"
	FinishFilter  FinishReason = "content_filter"
	FinishError   FinishReason = "error"
)

func ParseFinish(s string) FinishReason {
	switch FinishReason(s) {
	case FinishStop, FinishLength, FinishFilter, FinishError:
		return FinishReason(s)
	default:
		return FinishUnknown
	}
}

type ChatResult struct {
	servedModel, providerRequestID string
	content                        string
	finish                         FinishReason
	usage                          Usage
}

func NewChatResult(content string, finish FinishReason, usage Usage) (ChatResult, error) {
	if !utf8.ValidString(content) || len(content) > 1048576 || ParseFinish(string(finish)) != finish && finish != FinishUnknown {
		return ChatResult{}, Err(InvalidRequest)
	}
	return ChatResult{content: content, finish: finish, usage: usage}, nil
}
func (r ChatResult) Content() string      { return r.content }
func (r ChatResult) Finish() FinishReason { return r.finish }
func (r ChatResult) Usage() Usage         { return r.usage }

// UsageData preserves optional billing dimensions and provider revision identity.
// Cache-write counts have their own provider contract and are not added to totals.
type UsageData struct {
	InputTotal, InputUncached, InputCached, CacheWrite, OutputTotal, ReasoningIncluded Count
	Quality                                                                            UsageQuality
	Completeness                                                                       UsageCompleteness
	Revision                                                                           int64
	ContractRevision                                                                   string
}

func NewUsageData(d UsageData) (Usage, error) {
	u, e := NewUsage(d.InputTotal, d.InputCached, d.OutputTotal, d.ReasoningIncluded, d.Quality, d.Completeness)
	if e != nil {
		return Usage{}, e
	}
	if d.Revision < 0 || len(d.ContractRevision) > 128 || d.ContractRevision != "" && !ValidID(d.ContractRevision) || d.Quality == UsageUnknown && (d.InputUncached.known || d.CacheWrite.known) || d.InputTotal.known && d.InputUncached.known && d.InputUncached.value > d.InputTotal.value {
		return Usage{}, Err(InvalidRequest)
	}
	if d.InputTotal.known && d.InputUncached.known && d.InputCached.known && d.InputCached.value > d.InputTotal.value-d.InputUncached.value {
		return Usage{}, Err(InvalidRequest)
	}
	u.uncached = d.InputUncached
	u.cacheWrite = d.CacheWrite
	u.revision = d.Revision
	u.contract = d.ContractRevision
	return u, nil
}
func (u Usage) InputUncached() Count     { return u.uncached }
func (u Usage) CacheWrite() Count        { return u.cacheWrite }
func (u Usage) Revision() int64          { return u.revision }
func (u Usage) ContractRevision() string { return u.contract }

// ChatResultData is a typed text-result envelope for later single-attempt adapters.
type ChatResultData struct {
	Content           string
	Finish            FinishReason
	Usage             Usage
	ServedModel       string
	ProviderRequestID string
}

func NewChatResultData(d ChatResultData) (ChatResult, error) {
	r, e := NewChatResult(d.Content, d.Finish, d.Usage)
	if e != nil {
		return ChatResult{}, e
	}
	if len(d.ServedModel) > 256 || !utf8.ValidString(d.ServedModel) || d.ProviderRequestID != "" && !ValidID(d.ProviderRequestID) {
		return ChatResult{}, Err(InvalidRequest)
	}
	r.servedModel = d.ServedModel
	r.providerRequestID = d.ProviderRequestID
	return r, nil
}
func (r ChatResult) ServedModel() string       { return r.servedModel }
func (r ChatResult) ProviderRequestID() string { return r.providerRequestID }
