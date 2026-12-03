package api

import (
	"encoding/json"
	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/strictjson"
	"io"
	"reflect"
)

type messageDTO struct {
	Role    *string `json:"role"`
	Content *string `json:"content"`
}
type streamDTO struct {
	IncludeUsage *bool `json:"include_usage"`
}
type chatDTO struct {
	Model               *string         `json:"model"`
	Messages            []messageDTO    `json:"messages"`
	MaxTokens           *int            `json:"max_tokens"`
	MaxCompletionTokens *int            `json:"max_completion_tokens"`
	Stream              *bool           `json:"stream"`
	Temperature         *float64        `json:"temperature"`
	N                   *int            `json:"n"`
	Store               *bool           `json:"store"`
	Stop                json.RawMessage `json:"stop"`
	StreamOptions       *streamDTO      `json:"stream_options"`
}

// ParseChat is bounded before any generic or typed decoding allocation.
func ParseChat(r io.Reader, maxBytes, depth int) (domain.ChatRequest, error) {
	if maxBytes < 1 || maxBytes > 262144 || depth < 1 || depth > 32 {
		return domain.ChatRequest{}, domain.Err(domain.Internal)
	}
	b, e := io.ReadAll(io.LimitReader(r, int64(maxBytes)+1))
	if e != nil {
		return domain.ChatRequest{}, domain.Err(domain.InvalidRequest)
	}
	if len(b) > maxBytes {
		return domain.ChatRequest{}, domain.Err(domain.ResourceLimit)
	}
	if strictjson.Check(b, depth) != nil {
		return domain.ChatRequest{}, domain.Err(domain.InvalidRequest)
	}
	var raw any
	if json.Unmarshal(b, &raw) != nil || strictjson.Shape(raw, reflect.TypeFor[chatDTO]()) != nil {
		return domain.ChatRequest{}, domain.Err(domain.InvalidRequest)
	}
	var d chatDTO
	if json.Unmarshal(b, &d) != nil {
		return domain.ChatRequest{}, domain.Err(domain.InvalidRequest)
	}
	if d.Model == nil {
		return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "model")
	}
	if d.Messages == nil || len(d.Messages) < 1 || len(d.Messages) > 256 {
		return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "messages")
	}
	if (d.MaxTokens == nil) == (d.MaxCompletionTokens == nil) {
		return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "max_tokens")
	}
	cap := d.MaxTokens
	if cap == nil {
		cap = d.MaxCompletionTokens
	}
	if *cap < 1 || *cap > 4096 {
		return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "max_tokens")
	}
	stream := d.Stream != nil && *d.Stream
	if d.N != nil && *d.N != 1 {
		return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "n")
	}
	if d.Store != nil && *d.Store {
		return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "store")
	}
	if d.StreamOptions != nil && !stream {
		return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "stream_options")
	}
	messages := make([]domain.Message, 0, len(d.Messages))
	var system *string
	for index, m := range d.Messages {
		if m.Role == nil || m.Content == nil {
			return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "messages")
		}
		if *m.Role == "system" {
			if index != 0 {
				return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "messages")
			}
			v := *m.Content
			system = &v
			continue
		}
		msg, e := domain.NewMessage(domain.MessageRole(*m.Role), *m.Content)
		if e != nil {
			return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "messages")
		}
		messages = append(messages, msg)
	}
	var stops []string
	if d.Stop != nil {
		switch v := raw.(map[string]any)["stop"].(type) {
		case string:
			stops = []string{v}
		case []any:
			if len(v) < 1 || len(v) > 4 {
				return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "stop")
			}
			for _, item := range v {
				str, ok := item.(string)
				if !ok {
					return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "stop")
				}
				stops = append(stops, str)
			}
		default:
			return domain.ChatRequest{}, domain.WithParam(domain.InvalidRequest, "stop")
		}
	}
	usage := d.StreamOptions != nil && d.StreamOptions.IncludeUsage != nil && *d.StreamOptions.IncludeUsage
	c, e := domain.NewChat(domain.ChatInput{SystemInstruction: system, Model: domain.ModelAlias(*d.Model), Messages: messages, OutputCap: *cap, Stream: stream, Temperature: d.Temperature, Stop: stops, IncludeUsage: usage})
	if e != nil {
		return domain.ChatRequest{}, domain.Err(domain.InvalidRequest)
	}
	return c, nil
}
