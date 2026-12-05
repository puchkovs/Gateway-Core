// Package provider implements the fixed Alpha non-streaming wire profiles.
package provider

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/strictjson"
)

type Adapter interface {
	Path() string
	Encode(domain.ChatRequest, string, string) ([]byte, error)
	Decode([]byte, string) (domain.ChatResult, error)
}

func Lookup(name string) (Adapter, bool) {
	switch name {
	case "openai":
		return openAI{}, true
	case "ollama":
		return ollama{}, true
	case "mock":
		return mock{}, true
	default:
		return nil, false
	}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func messages(chat domain.ChatRequest) []message {
	ordered := chat.Messages()
	out := make([]message, 0, len(ordered)+1)
	if system, ok := chat.SystemInstruction(); ok {
		out = append(out, message{"system", system})
	}
	for _, m := range ordered {
		out = append(out, message{string(m.Role()), m.Content()})
	}
	return out
}

type input struct {
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type sampling struct {
	Temperature *float64 `json:"temperature,omitempty"`
	Stop        []string `json:"stop,omitempty"`
}

func samplingFor(chat domain.ChatRequest) sampling {
	s := sampling{Stop: chat.Stop()}
	if value, ok := chat.Temperature(); ok {
		s.Temperature = &value
	}
	return s
}

func decode(body []byte, dst any) error {
	if strictjson.Check(body, 32) != nil || json.Unmarshal(body, dst) != nil {
		return domain.Err(domain.UpstreamProtocol)
	}
	return nil
}

func usage(revision string, input, output, cached, reasoning, total *int64) (domain.Usage, error) {
	var counts [4]domain.Count
	quality, completeness := domain.UsageUnknown, domain.UsagePartial
	for i, v := range []*int64{input, output, cached, reasoning} {
		if v != nil {
			count, err := domain.KnownCount(*v)
			if err != nil {
				return domain.Usage{}, err
			}
			counts[i], quality = count, domain.UsageReported
		}
	}
	if total != nil && *total < 0 {
		return domain.Usage{}, domain.Err(domain.UpstreamProtocol)
	}
	if input != nil && output != nil {
		if *input > math.MaxInt64-*output || total != nil && *total != *input+*output {
			return domain.Usage{}, domain.Err(domain.UpstreamProtocol)
		}
		completeness = domain.UsageFinal
	}
	return domain.NewUsageData(domain.UsageData{
		InputTotal: counts[0], OutputTotal: counts[1], InputCached: counts[2], ReasoningIncluded: counts[3],
		Quality: quality, Completeness: completeness, ContractRevision: revision,
	})
}

type responseMessage struct {
	Role     string          `json:"role"`
	Content  *string         `json:"content"`
	Refusal  *string         `json:"refusal"`
	Tools    json.RawMessage `json:"tool_calls"`
	Function json.RawMessage `json:"function_call"`
	Audio    json.RawMessage `json:"audio"`
	Images   json.RawMessage `json:"images"`
	Thinking *string         `json:"thinking"`
}

// Accept scalar metadata added by providers while rejecting unrecognized content containers.
func (m *responseMessage) UnmarshalJSON(body []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return err
	}
	for name, value := range fields {
		switch strings.ToLower(name) {
		case "role", "content", "refusal", "tool_calls", "function_call", "audio", "images", "thinking":
			if name != strings.ToLower(name) {
				return domain.Err(domain.UpstreamProtocol)
			}
		default:
			if len(value) != 0 && (value[0] == '{' || value[0] == '[') {
				return domain.Err(domain.UpstreamProtocol)
			}
		}
	}
	type wireMessage responseMessage
	return json.Unmarshal(body, (*wireMessage)(m))
}

func absent(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func result(m responseMessage, finish domain.FinishReason, u domain.Usage, model, id string) (domain.ChatResult, error) {
	if m.Role != "assistant" || !absent(m.Tools) || !absent(m.Function) || !absent(m.Audio) || !absent(m.Images) || m.Thinking != nil {
		return domain.ChatResult{}, domain.Err(domain.UpstreamProtocol)
	}
	var content string
	if m.Refusal != nil || finish == domain.FinishFilter {
		finish, content = domain.FinishFilter, "The model declined to respond."
	} else if m.Content == nil {
		return domain.ChatResult{}, domain.Err(domain.UpstreamProtocol)
	} else {
		content = *m.Content
	}
	return domain.NewChatResultData(domain.ChatResultData{Content: content, Finish: finish, Usage: u, ServedModel: model, ProviderRequestID: id})
}
