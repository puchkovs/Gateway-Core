package provider

import (
	"bufio"
	"bytes"
	"io"
	"unicode/utf8"

	"github.com/puchkovs/gateway-core/internal/domain"
)

type framer struct {
	input              *bufio.Reader
	line, frame        int
	sse, first, skipLF bool
}

func (f *framer) readLine(limit int) ([]byte, error) {
	var line []byte
	for {
		b, err := f.input.ReadByte()
		if err != nil {
			if err == io.EOF && len(line) != 0 {
				return nil, protocol()
			}
			return nil, err
		}
		if f.skipLF {
			f.skipLF = false
			if b == '\n' {
				continue
			}
		}
		if b == '\n' || f.sse && b == '\r' {
			f.skipLF = b == '\r'
			if !f.sse {
				line = bytes.TrimSuffix(line, []byte("\r"))
			}
			if !utf8.Valid(line) {
				return nil, protocol()
			}
			return line, nil
		}
		if len(line) >= limit {
			return nil, protocol()
		}
		line = append(line, b)
	}
}

func (f *framer) next() ([]byte, error) {
	if !f.sse {
		return f.readLine(min(f.line, f.frame))
	}
	var data []byte
	var event string
	used := 0
	for {
		line, err := f.readLine(min(f.line, f.frame-used))
		if err != nil {
			if err == io.EOF && used != 0 {
				return nil, protocol()
			}
			return nil, err
		}
		if f.first {
			f.first = false
			line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
		}
		if len(line) == 0 {
			if event != "" && event != "message" && event != "error" {
				return nil, protocol()
			}
			if event == "error" {
				return nil, protocol()
			}
			return bytes.TrimSuffix(data, []byte("\n")), nil
		}
		if line[0] == ':' && used == 0 {
			return nil, nil
		}
		used += len(line) + 1
		if used > f.frame {
			return nil, protocol()
		}
		name, value, _ := bytes.Cut(line, []byte(":"))
		value = bytes.TrimPrefix(value, []byte(" "))
		switch string(name) {
		case "data":
			data = append(append(data, value...), '\n')
		case "event":
			event = string(value)
		}
	}
}

func protocol() error { return domain.Err(domain.UpstreamProtocol) }
