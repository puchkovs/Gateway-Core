package provider

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"

	"github.com/puchkovs/gateway-core/internal/domain"
)

type StreamDecoder interface {
	Next() (domain.StreamEvent, error)
}

// StreamingAdapter adds wire framing to the regular provider contract.
type StreamingAdapter interface {
	Adapter
	StreamMedia() string
	OpenStream(io.Reader, string, int, int, int) StreamDecoder
}

func (openAI) StreamMedia() string { return "text/event-stream" }
func (mock) StreamMedia() string   { return "text/event-stream" }
func (ollama) StreamMedia() string { return "application/x-ndjson" }
func (openAI) OpenStream(r io.Reader, _ string, l, f, b int) StreamDecoder {
	return newDecoder(r, true, l, f, b)
}
func (ollama) OpenStream(r io.Reader, _ string, l, f, b int) StreamDecoder {
	return newDecoder(r, false, l, f, b)
}
func (mock) OpenStream(r io.Reader, media string, l, f, b int) StreamDecoder {
	return newDecoder(r, media != "application/x-ndjson", l, f, b)
}

type decoder struct {
	f        framer
	terminal bool
}

func newDecoder(r io.Reader, sse bool, line, frame, buffer int) *decoder {
	readAhead := min(4096, max(16, buffer/4))
	return &decoder{f: framer{input: bufio.NewReaderSize(r, readAhead), line: line, frame: min(frame, max(0, buffer-readAhead)), sse: sse, first: true}}
}

func (d *decoder) Next() (domain.StreamEvent, error) {
	if d.terminal {
		return domain.StreamEvent{}, io.EOF
	}
	body, err := d.f.next()
	if err != nil {
		return domain.StreamEvent{}, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return domain.StreamEvent{}, nil
	}
	var event domain.StreamEvent
	if d.f.sse {
		if bytes.Equal(body, []byte("[DONE]")) {
			event.Terminal = true
		} else {
			event, err = decodeSSE(body)
		}
	} else {
		event, err = decodeNDJSON(body)
	}
	if err == nil && event.Terminal {
		// A terminal record must be the final event, even across read boundaries.
		// The attempt's bounded next-read context also bounds this drain.
		for i := 0; ; i++ {
			b, err := d.f.input.ReadByte()
			if err == io.EOF {
				break
			}
			if err != nil {
				return domain.StreamEvent{}, err
			}
			if i >= d.f.frame || b != ' ' && b != '\t' && b != '\r' && b != '\n' {
				return domain.StreamEvent{}, protocol()
			}
		}

		d.terminal = true
	}
	return event, err
}

func decodeSSE(body []byte) (domain.StreamEvent, error) {
	var wire struct {
		Choices *[]struct {
			Index  *int             `json:"index"`
			Delta  *responseMessage `json:"delta"`
			Finish *string          `json:"finish_reason"`
		} `json:"choices"`
		Usage *openAIUsage    `json:"usage"`
		Error json.RawMessage `json:"error"`
	}
	if decode(body, &wire) != nil || !absent(wire.Error) || wire.Choices == nil || len(*wire.Choices) > 1 {
		return domain.StreamEvent{}, protocol()
	}
	var ev domain.StreamEvent
	if len(*wire.Choices) == 1 {
		choice := (*wire.Choices)[0]
		if choice.Index == nil || *choice.Index != 0 || choice.Delta == nil {
			return ev, protocol()
		}
		delta := *choice.Delta
		if !validDelta(delta) {
			return ev, protocol()
		}
		ev.Role = delta.Role != ""
		ev.Refusal = delta.Refusal != nil
		if delta.Content != nil {
			ev.Text = *delta.Content
		}
		if choice.Finish != nil {
			ev.Finish = domain.ParseFinish(*choice.Finish)
		}
	} else if wire.Usage == nil {
		return ev, protocol()
	}
	if u := wire.Usage; u != nil {
		counts, err := usage("openai-chat-stream-v1", u.Prompt, u.Completion, u.PromptDetails.Cached, u.CompletionDetails.Reasoning, u.Total)
		if err != nil {
			return ev, protocol()
		}
		ev.Usage = &counts
	}
	return ev, nil
}

func decodeNDJSON(body []byte) (domain.StreamEvent, error) {
	var wire struct {
		Message *responseMessage `json:"message"`
		Done    *bool            `json:"done"`
		Reason  *string          `json:"done_reason"`
		Prompt  *int64           `json:"prompt_eval_count"`
		Output  *int64           `json:"eval_count"`
		Error   json.RawMessage  `json:"error"`
	}
	var ev domain.StreamEvent
	if decode(body, &wire) != nil || !absent(wire.Error) || wire.Done == nil || wire.Message == nil || !validDelta(*wire.Message) {
		return ev, protocol()
	}
	ev.Refusal = wire.Message.Refusal != nil
	if wire.Message.Content != nil {
		ev.Text = *wire.Message.Content
	}
	if *wire.Done {
		if wire.Reason == nil {
			return ev, protocol()
		}
		ev.Finish = domain.ParseFinish(*wire.Reason)
		ev.Terminal = true
	} else if wire.Reason != nil && *wire.Reason != "" {
		return ev, protocol()
	}
	if wire.Prompt != nil || wire.Output != nil {
		u, err := usage("ollama-chat-stream-v1", wire.Prompt, wire.Output, nil, nil, nil)
		if err != nil {
			return ev, protocol()
		}
		ev.Usage = &u
	}
	return ev, nil
}

func validDelta(d responseMessage) bool {
	return (d.Role == "" || d.Role == "assistant") && !(d.Refusal != nil && d.Content != nil && *d.Content != "") && d.Thinking == nil && absent(d.Tools) && absent(d.Function) && absent(d.Audio) && absent(d.Images)
}
