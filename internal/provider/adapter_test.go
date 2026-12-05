package provider

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/puchkovs/gateway-core/internal/domain"
)

const openAISuccess = `{"model":"served","choices":[{"index":0,"message":{"role":"assistant","content":"answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6,"prompt_tokens_details":{"cached_tokens":2},"completion_tokens_details":{"reasoning_tokens":1}}}`
const ollamaSuccess = `{"model":"served","message":{"role":"assistant","content":"answer"},"done":true,"done_reason":"stop","prompt_eval_count":4,"eval_count":2}`

func TestWireRequests(t *testing.T) {
	user, _ := domain.NewMessage(domain.User, "question")
	system := "system"
	temperature := 0.0
	chat, err := domain.NewChat(domain.ChatInput{Model: "alias", Messages: []domain.Message{user}, SystemInstruction: &system, OutputCap: 8, Temperature: &temperature, Stop: []string{"end"}})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, field, path, want string }{
		{"openai", "max_tokens", "/v1/chat/completions", `{"model":"model-1","messages":[{"role":"system","content":"system"},{"role":"user","content":"question"}],"stream":false,"temperature":0,"stop":["end"],"store":false,"max_tokens":8}`},
		{"openai", "max_completion_tokens", "/v1/chat/completions", `{"model":"model-1","messages":[{"role":"system","content":"system"},{"role":"user","content":"question"}],"stream":false,"temperature":0,"stop":["end"],"store":false,"max_completion_tokens":8}`},
		{"ollama", "", "/api/chat", `{"model":"model-1","messages":[{"role":"system","content":"system"},{"role":"user","content":"question"}],"stream":false,"options":{"temperature":0,"stop":["end"],"num_predict":8}}`},
		{"mock", "", "/mock/chat", `{"model":"model-1","messages":[{"role":"system","content":"system"},{"role":"user","content":"question"}],"stream":false,"temperature":0,"stop":["end"],"store":false,"max_completion_tokens":8}`},
	}
	for _, tt := range tests {
		t.Run(tt.name+tt.field, func(t *testing.T) {
			a, ok := Lookup(tt.name)
			if !ok || a.Path() != tt.path {
				t.Fatal("incorrect adapter")
			}
			body, err := a.Encode(chat, "model-1", tt.field)
			if err != nil || string(body) != tt.want {
				t.Fatalf("unexpected wire data %s: %v", body, err)
			}
		})
	}
	if _, ok := Lookup("unknown"); ok {
		t.Fatal("unexpected adapter")
	}
	if _, err := (openAI{}).Encode(chat, "model-1", ""); err == nil {
		t.Fatal("missing explicit cap field accepted")
	}
}

func TestWireResponses(t *testing.T) {
	tests := []struct {
		name, adapter, raw string
		finish             domain.FinishReason
		known, bad         bool
	}{
		{"success", "openai", openAISuccess, domain.FinishStop, true, false},
		{"success", "ollama", ollamaSuccess, domain.FinishStop, true, false},
		{"success", "mock", openAISuccess, domain.FinishStop, true, false},
		{"unknown", "openai", strings.Replace(openAISuccess, `"stop"`, `"future"`, 1), domain.FinishUnknown, true, false},
		{"refusal", "openai", strings.Replace(openAISuccess, `"content":"answer"`, `"content":null,"refusal":"redaction-canary"`, 1), domain.FinishFilter, true, false},
		{"missing", "ollama", strings.Replace(ollamaSuccess, `,"prompt_eval_count":4,"eval_count":2`, "", 1), domain.FinishStop, false, false},
		{"unsupported", "openai", strings.Replace(openAISuccess, `"content":"answer"`, `"content":"answer","tool_calls":[]`, 1), "", false, true},
		{"new container", "openai", strings.Replace(openAISuccess, `"content":"answer"`, `"content":"answer","new_parts":[{}]`, 1), "", false, true},
		{"invalid totals", "openai", strings.Replace(openAISuccess, `"total_tokens":6`, `"total_tokens":7`, 1), "", false, true},
		{"invalid subset", "openai", strings.Replace(openAISuccess, `"cached_tokens":2`, `"cached_tokens":5`, 1), "", false, true},
		{"negative", "ollama", strings.Replace(ollamaSuccess, `"eval_count":2`, `"eval_count":-2`, 1), "", false, true},
		{"not done", "ollama", strings.Replace(ollamaSuccess, `"done":true`, `"done":false`, 1), "", false, true},
		{"duplicate", "openai", strings.Replace(openAISuccess, `"index":0`, `"index":0,"index":0`, 1), "", false, true},
		{"bad unicode", "ollama", strings.Replace(ollamaSuccess, "answer", `\uD800`, 1), "", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.adapter+"/"+tt.name, func(t *testing.T) {
			a, _ := Lookup(tt.adapter)
			r, err := a.Decode([]byte(tt.raw), "wire-id")
			if tt.bad {
				if err == nil {
					t.Fatal("invalid response accepted")
				}
				return
			}
			if err != nil || r.Finish() != tt.finish || r.ServedModel() != "served" || r.ProviderRequestID() != "wire-id" {
				t.Fatalf("invalid result: %v, %v", r.Finish(), err)
			}
			if strings.Contains(r.Content(), "canary") {
				t.Fatal("refusal content passed through")
			}
			count, known := r.Usage().Input().Value()
			if known != tt.known || known && count != 4 {
				t.Fatal("incorrect usage")
			}
			if tt.adapter == "openai" {
				cached, _ := r.Usage().Cached().Value()
				reasoning, _ := r.Usage().Reasoning().Value()
				if cached != 2 || reasoning != 1 {
					t.Fatal("usage dimensions lost")
				}
			}
		})
	}
}

func FuzzDecode(f *testing.F) {
	f.Add("openai", []byte(openAISuccess))
	f.Add("ollama", []byte(ollamaSuccess))
	f.Add("mock", []byte(`{"choices":[]}`))
	f.Fuzz(func(t *testing.T, name string, data []byte) {
		a, ok := Lookup(name)
		if !ok || len(data) > 1<<20 {
			return
		}
		r, err := a.Decode(data, "")
		if err == nil && (!json.Valid(data) || r.Finish() == "") {
			t.Fatal("invalid canonical result")
		}
	})
}

func TestOpenAIModelErrorCode(t *testing.T) {
	if !OpenAIModelMissing([]byte(`{"error":{"code":"model_not_found","message":"provider-private-value"}}`)) {
		t.Fatal("allowlisted code not recognized")
	}
	for _, body := range []string{
		`{"error":{"message":"model_not_found"}}`,
		`{"error":{"code":"unknown"}}`,
		`{"error":{"code":"model_not_found","code":"model_not_found"}}`,
	} {
		if OpenAIModelMissing([]byte(body)) {
			t.Fatal("non-allowlisted code accepted")
		}
	}
}
