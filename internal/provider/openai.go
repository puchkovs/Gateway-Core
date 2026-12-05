package provider

import (
	"encoding/json"

	"github.com/puchkovs/gateway-core/internal/domain"
)

type openAI struct{}

func (openAI) Path() string { return "/v1/chat/completions" }

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type openAIRequest struct {
	input
	sampling
	Store               bool           `json:"store"`
	StreamOptions       *streamOptions `json:"stream_options,omitempty"`
	MaxTokens           int            `json:"max_tokens,omitempty"`
	MaxCompletionTokens int            `json:"max_completion_tokens,omitempty"`
}

func (openAI) Encode(chat domain.ChatRequest, model, field string) ([]byte, error) {
	in := openAIRequest{input: input{Model: model, Messages: messages(chat), Stream: chat.Stream()}, sampling: samplingFor(chat)}
	if chat.Stream() {
		in.StreamOptions = &streamOptions{true}
	}
	switch field {
	case "max_tokens":
		in.MaxTokens = chat.OutputCap()
	case "max_completion_tokens":
		in.MaxCompletionTokens = chat.OutputCap()
	default:
		return nil, domain.Err(domain.UpstreamProtocol)
	}
	return json.Marshal(in)
}

type openAIResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Index   *int            `json:"index"`
		Message responseMessage `json:"message"`
		Finish  string          `json:"finish_reason"`
	} `json:"choices"`
	Usage openAIUsage     `json:"usage"`
	Error json.RawMessage `json:"error"`
}

func (openAI) Decode(body []byte, id string) (domain.ChatResult, error) {
	return decodeOpenAI(body, id, "openai-chat-nonstream-v1")
}

func decodeOpenAI(body []byte, id, revision string) (domain.ChatResult, error) {
	var r openAIResponse
	if err := decode(body, &r); err != nil {
		return domain.ChatResult{}, err
	}
	if !absent(r.Error) || len(r.Choices) != 1 || r.Choices[0].Index == nil || *r.Choices[0].Index != 0 {
		return domain.ChatResult{}, domain.Err(domain.UpstreamProtocol)
	}
	u, err := usage(revision, r.Usage.Prompt, r.Usage.Completion, r.Usage.PromptDetails.Cached, r.Usage.CompletionDetails.Reasoning, r.Usage.Total)
	if err != nil {
		return domain.ChatResult{}, err
	}
	choice := r.Choices[0]
	return result(choice.Message, domain.ParseFinish(choice.Finish), u, r.Model, id)
}

// Mock uses the same typed result vocabulary and its own fixed local route.
type mock struct{}

func (mock) Path() string { return "/mock/chat" }
func (mock) Encode(chat domain.ChatRequest, model, _ string) ([]byte, error) {
	return (openAI{}).Encode(chat, model, "max_completion_tokens")
}
func (mock) Decode(body []byte, id string) (domain.ChatResult, error) {
	return decodeOpenAI(body, id, "mock-chat-nonstream-v1")
}

// OpenAIModelMissing matches only the allowlisted error code.
func OpenAIModelMissing(body []byte) bool {
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	return decode(body, &envelope) == nil && envelope.Error.Code == "model_not_found"
}

type openAIUsage struct {
	Prompt        *int64 `json:"prompt_tokens"`
	Completion    *int64 `json:"completion_tokens"`
	Total         *int64 `json:"total_tokens"`
	PromptDetails struct {
		Cached *int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionDetails struct {
		Reasoning *int64 `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}
