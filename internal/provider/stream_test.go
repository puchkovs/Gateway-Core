package provider

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

type singleByte struct{ io.Reader }

func (r singleByte) Read(p []byte) (int, error) { return r.Reader.Read(p[:min(len(p), 1)]) }

const sseSample = "\xef\xbb\xbf: greeting\r\n\rdata: {\"choices\":[{\"index\":0,\rdata: \"delta\":{\"content\":\"猫\"},\"finish_reason\":null}]}\r\r"
const ndSample = "{\"message\":{\"role\":\"assistant\",\"content\":\"猫\"},\"done\":false}\r\n"

func TestIncrementalFraming(t *testing.T) {
	for _, tt := range []struct {
		name, wire string
		sse        bool
	}{
		{"sse", sseSample, true}, {"ndjson", ndSample, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := newDecoder(singleByte{strings.NewReader(tt.wire)}, tt.sse, 256, 256, 512)
			for {
				event, err := d.Next()
				if err != nil {
					t.Fatal(err)
				}
				if event.Text != "" {
					if event.Text != "猫" {
						t.Fatal(event.Text)
					}
					break
				}
			}
			if _, err := d.Next(); err != io.EOF {
				t.Fatal(err)
			}
		})
	}
}

func TestStreamFrameRejection(t *testing.T) {
	for _, tt := range []struct {
		name, wire string
		sse        bool
		limit      int
	}{
		{"line size", sseSample, true, 8},
		{"incomplete", strings.TrimSuffix(sseSample, "\r"), true, 256},
		{"invalid UTF-8", "data: \xff\n\n", true, 256},
		{"unknown event", "event: unsupported\ndata: [DONE]\n\n", true, 256},
		{"duplicate terminal", "data: [DONE]\n\ndata: [DONE]\n\n", true, 256},
		{"incomplete NDJSON", strings.TrimSpace(ndSample), false, 256},
		{"malformed NDJSON", "{\n", false, 256},
		{"oversize NDJSON", ndSample, false, 8},
		{"tool delta", "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[]}}]}\n\n", true, 256},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := newDecoder(singleByte{strings.NewReader(tt.wire)}, tt.sse, tt.limit, 256, 512)
			for {
				event, err := d.Next()
				if err != nil {
					if err == io.EOF {
						t.Fatal("did not reject malformed input")
					}
					return
				}
				if event.Terminal || event.Text != "" {
					t.Fatal("invalid event emitted")
				}
			}
		})
	}
}

func FuzzSSEFraming(f *testing.F) {
	f.Add([]byte(sseSample))
	f.Add([]byte("data: [DONE]\n\n"))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzFrames(t, data, true) })
}
func FuzzNDJSONFraming(f *testing.F) {
	f.Add([]byte(ndSample))
	f.Add([]byte("{\"done\":true}\n"))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzFrames(t, data, false) })
}
func fuzzFrames(t *testing.T, data []byte, sse bool) {
	if len(data) > 8192 {
		return
	}
	d := newDecoder(singleByte{bytes.NewReader(data)}, sse, 512, 1024, 2048)
	terminal := false
	for range len(data) + 1 {
		e, err := d.Next()
		if err != nil {
			return
		}
		if terminal || len(e.Text) > 1024 {
			t.Fatal("invalid bounds or repeated terminal")
		}
		terminal = e.Terminal
	}
	t.Fatal("decoder did not make progress")
}

func FuzzStreamJSON(f *testing.F) {
	f.Add(true, []byte(`{"choices":[{"index":0,"delta":{"content":"hi"}}]}`))
	f.Add(false, []byte(ndSample))
	f.Fuzz(func(t *testing.T, sse bool, b []byte) {
		if len(b) > 8192 {
			return
		}
		decode := decodeNDJSON
		if sse {
			decode = decodeSSE
		}
		e, err := decode(b)
		if err == nil && e.Terminal && e.Finish == "" {
			t.Fatal("terminal without finish")
		}
	})
}
