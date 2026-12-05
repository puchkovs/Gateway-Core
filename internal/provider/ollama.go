package provider

import (
	"encoding/json"

	"github.com/puchkovs/gateway-core/internal/domain"
)

type ollama struct{}

func (ollama) Path() string { return "/api/chat" }

type ollamaOptions struct {
	sampling
	NumPredict int `json:"num_predict"`
}

func (ollama) Encode(chat domain.ChatRequest, model, _ string) ([]byte, error) {
	return json.Marshal(struct {
		input
		Options ollamaOptions `json:"options"`
	}{input{Model: model, Messages: messages(chat), Stream: chat.Stream()}, ollamaOptions{samplingFor(chat), chat.OutputCap()}})
}

func (ollama) Decode(body []byte, id string) (domain.ChatResult, error) {
	var r struct {
		Model   string          `json:"model"`
		Message responseMessage `json:"message"`
		Done    bool            `json:"done"`
		Reason  string          `json:"done_reason"`
		Prompt  *int64          `json:"prompt_eval_count"`
		Output  *int64          `json:"eval_count"`
		Error   json.RawMessage `json:"error"`
	}
	if err := decode(body, &r); err != nil {
		return domain.ChatResult{}, err
	}
	if !r.Done || !absent(r.Error) {
		return domain.ChatResult{}, domain.Err(domain.UpstreamProtocol)
	}
	u, err := usage("ollama-chat-nonstream-v1", r.Prompt, r.Output, nil, nil, nil)
	if err != nil {
		return domain.ChatResult{}, err
	}
	return result(r.Message, domain.ParseFinish(r.Reason), u, r.Model, id)
}
