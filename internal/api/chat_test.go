package api_test

import (
	"fmt"
	"github.com/puchkovs/gateway-core/internal/api"
	"strings"
	"testing"
)

const validChat = `{"model":"chat-a","messages":[{"role":"user","content":"secret-prompt-canary"}],"max_tokens":32}`

func TestChatValidation(t *testing.T) {
	cases := []struct {
		name, body string
		valid      bool
	}{
		{"basic", validChat, true},
		{"complete", `{"model":"chat-a","messages":[{"role":"system","content":"s"},{"role":"assistant","content":""},{"role":"user","content":"u"}],"max_completion_tokens":4096,"temperature":0,"stop":["","end"],"n":1,"store":false,"stream":true,"stream_options":{"include_usage":true}}`, true},
		{"stop_string", strings.TrimSuffix(validChat, "}") + `,"stop":""}`, true},
		{"messages_absent", `{"model":"a","max_tokens":1}`, false},
		{"messages_empty", `{"model":"a","messages":[],"max_tokens":1}`, false},
		{"missing_content", `{"model":"a","messages":[{"role":"user"}],"max_tokens":1}`, false},
		{"missing_role", `{"model":"a","messages":[{"content":"x"}],"max_tokens":1}`, false},
		{"duplicate", strings.Replace(validChat, `"max_tokens":32`, `"max_tokens":32,"max_tokens":32`, 1), false},
		{"nested_duplicate", strings.Replace(validChat, `"role":"user"`, `"role":"user","role":"user"`, 1), false},
		{"escaped_duplicate", strings.Replace(validChat, `"role":"user"`, `"role":"user","ro\u006ce":"user"`, 1), false},
		{"unknown", strings.TrimSuffix(validChat, "}") + `,"secret-canary":123}`, false},
		{"wrong_case", strings.Replace(validChat, `"model"`, `"Model"`, 1), false},
		{"tools", strings.TrimSuffix(validChat, "}") + `,"tools":[]}`, false},
		{"response_format", strings.TrimSuffix(validChat, "}") + `,"response_format":{"type":"json_object"}}`, false},
		{"tenant_override", strings.TrimSuffix(validChat, "}") + `,"tenant":"tenant-b"}`, false},
		{"vision", strings.Replace(validChat, `"secret-prompt-canary"`, `[{"type":"image_url","image_url":{"url":"http://127.0.0.1"}}]`, 1), false},
		{"both_caps", strings.TrimSuffix(validChat, "}") + `,"max_completion_tokens":32}`, false},
		{"no_cap", strings.Replace(validChat, `,"max_tokens":32`, "", 1), false},
		{"string_cap", strings.Replace(validChat, `:32`, `:"32"`, 1), false},
		{"fractional_cap", strings.Replace(validChat, `:32`, `:32.0`, 1), false},
		{"zero_cap", strings.Replace(validChat, `:32`, `:0`, 1), false},
		{"over_cap", strings.Replace(validChat, `:32`, `:4097`, 1), false},
		{"null_content", strings.Replace(validChat, `"secret-prompt-canary"`, `null`, 1), false},
		{"array_root", `[]`, false},
		{"null_root", `null`, false},
		{"trailing", validChat + ` {}`, false},
		{"malformed", `{"model":`, false},
		{"invalid_utf8", strings.Replace(validChat, "secret-prompt-canary", string([]byte{0xff}), 1), false},
		{"system_not_first", strings.Replace(validChat, `"role":"user"`, `"role":"assistant","content":"s"},{"role":"system"`, 1), false},
		{"tool_role", strings.Replace(validChat, `"user"`, `"tool"`, 1), false},
	}
	for _, suffix := range []string{`"n":2`, `"n":null`, `"n":1.0`, `"stream":1`, `"stream":null`, `"temperature":3`, `"temperature":-1`, `"temperature":"0"`, `"temperature":1e999`, `"store":true`, `"stream_options":{}`, `"stream_options":{"unknown":true}`, `"stop":[]`, `"stop":[null]`, `"stop":[1]`, `"stop":1`, `"stop":null`, `"stop":["1","2","3","4","5"]`, `"stop":"` + strings.Repeat("я", 129) + `"`} {
		cases = append(cases, struct {
			name, body string
			valid      bool
		}{suffix, strings.TrimSuffix(validChat, "}") + "," + suffix + "}", false})
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, e := api.ParseChat(strings.NewReader(tt.body), 262144, 32)
			if (e == nil) != tt.valid {
				t.Fatalf("valid=%v error=%v", tt.valid, e)
			}
		})
	}
	t.Run("depth", func(t *testing.T) {
		if _, e := api.ParseChat(strings.NewReader(strings.Repeat("[", 33)+"0"+strings.Repeat("]", 33)), 262144, 32); e == nil {
			t.Fatal("depth accepted")
		}
	})
	t.Run("oversize", func(t *testing.T) {
		if _, e := api.ParseChat(strings.NewReader(strings.Repeat(" ", 262145)), 262144, 32); e == nil {
			t.Fatal("oversize accepted")
		}
	})
	t.Run("message_count", func(t *testing.T) {
		msgs := strings.TrimSuffix(strings.Repeat(`{"role":"user","content":""},`, 257), ",")
		if _, e := api.ParseChat(strings.NewReader(fmt.Sprintf(`{"model":"a","max_tokens":1,"messages":[%s]}`, msgs)), 262144, 32); e == nil {
			t.Fatal("too many messages")
		}
	})
}
func FuzzChat(f *testing.F) {
	for _, s := range []string{validChat, `{"a":1,"a":2}`, `[]`, `{"stop":[null]}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		c, e := api.ParseChat(strings.NewReader(string(b)), 262144, 32)
		if e == nil && !c.Valid() {
			t.Fatal("invalid canonical request")
		}
	})
}

func TestUnpairedUnicodeInRequest(t *testing.T) {
	if _, e := api.ParseChat(strings.NewReader(strings.Replace(validChat, `"secret-prompt-canary"`, `"\ud800"`, 1)), 262144, 32); e == nil {
		t.Fatal("invalid scalar accepted")
	}
}
