package api

import (
	"math"
	"time"

	"github.com/puchkovs/gateway-core/internal/domain"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type chatChoice struct {
	Index        int                 `json:"index"`
	Message      chatMessage         `json:"message"`
	FinishReason domain.FinishReason `json:"finish_reason"`
}
type chatUsage struct {
	Prompt     int64 `json:"prompt_tokens"`
	Completion int64 `json:"completion_tokens"`
	Total      int64 `json:"total_tokens"`
}
type chatCompletion struct {
	ID      string            `json:"id"`
	Object  string            `json:"object"`
	Created int64             `json:"created"`
	Model   domain.ModelAlias `json:"model"`
	Choices [1]chatChoice     `json:"choices"`
	Usage   *chatUsage        `json:"usage"`
}

func chatResponse(id domain.RequestID, alias domain.ModelAlias, started time.Time, result domain.ChatResult) (chatCompletion, error) {
	switch result.Finish() {
	case domain.FinishStop, domain.FinishLength, domain.FinishFilter:
	case "":
		return chatCompletion{}, domain.Err(domain.Internal)
	default:
		// The public gc-chat-1 schema has no representation for unknown finish.
		return chatCompletion{}, domain.Err(domain.UpstreamProtocol)
	}
	out := chatCompletion{
		ID: "chatcmpl_" + string(id), Object: "chat.completion", Created: max(0, started.Unix()), Model: alias,
		Choices: [1]chatChoice{{Message: chatMessage{Role: "assistant", Content: result.Content()}, FinishReason: result.Finish()}},
	}
	u := result.Usage()
	input, inputKnown := u.Input().Value()
	output, outputKnown := u.Output().Value()
	if inputKnown && outputKnown {
		if input > math.MaxInt64-output {
			return chatCompletion{}, domain.Err(domain.UpstreamProtocol)
		}
		out.Usage = &chatUsage{input, output, input + output}
	}
	return out, nil
}
