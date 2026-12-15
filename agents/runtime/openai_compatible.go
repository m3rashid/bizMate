package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const defaultOpenAIBaseURL = "https://api.openai.com/v1"

// OpenAICompatible talks the chat-completions protocol, which covers OpenAI
// itself and most gateways and local servers.
type OpenAICompatible struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

func NewOpenAICompatible(baseURL, apiKey string) *OpenAICompatible {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultOpenAIBaseURL
	}
	return &OpenAICompatible{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Client:  http.DefaultClient,
	}
}

func (p *OpenAICompatible) Name() string { return "openai_compatible" }

func (p *OpenAICompatible) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return http.DefaultClient
}

type openAIFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAIToolCall struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type openAIToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type openAITool struct {
	Type     string        `json:"type"`
	Function openAIToolDef `json:"function"`
}

type openAIRequest struct {
	Model         string          `json:"model"`
	Messages      []openAIMessage `json:"messages"`
	Tools         []openAITool    `json:"tools,omitempty"`
	Stream        bool            `json:"stream"`
	StreamOptions *struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options,omitempty"`
	MaxTokens int `json:"max_tokens,omitempty"`
}

func (p *OpenAICompatible) requestBody(req Request) openAIRequest {
	messages := []openAIMessage{}
	if req.System != "" {
		messages = append(messages, openAIMessage{Role: "system", Content: req.System})
	}
	for _, message := range req.Messages {
		switch message.Role {
		case RoleTool:
			messages = append(messages, openAIMessage{
				Role:       "tool",
				Content:    message.Content,
				ToolCallID: message.ToolCallID,
			})
		case RoleAssistant:
			converted := openAIMessage{Role: "assistant", Content: message.Content}
			for _, call := range message.ToolCalls {
				converted.ToolCalls = append(converted.ToolCalls, openAIToolCall{
					ID:       call.ID,
					Type:     "function",
					Function: openAIFunction{Name: call.Name, Arguments: string(call.Arguments)},
				})
			}
			messages = append(messages, converted)
		default:
			messages = append(messages, openAIMessage{Role: "user", Content: message.Content})
		}
	}

	tools := []openAITool{}
	for _, tool := range req.Tools {
		tools = append(tools, openAITool{
			Type: "function",
			Function: openAIToolDef{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.InputSchema,
			},
		})
	}

	return openAIRequest{
		Model:    req.Model,
		Messages: messages,
		Tools:    tools,
		Stream:   true,
		StreamOptions: &struct {
			IncludeUsage bool `json:"include_usage"`
		}{IncludeUsage: true},
		MaxTokens: req.MaxTokens,
	}
}

func (p *OpenAICompatible) Stream(ctx context.Context, req Request) (<-chan Event, error) {
	body, err := json.Marshal(p.requestBody(req))
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.APIKey)
	}

	resp, err := p.client().Do(httpReq)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("openai-compatible: status %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}

	events := make(chan Event, 16)
	go func() {
		defer close(events)
		defer resp.Body.Close()
		p.consume(resp.Body, events)
	}()
	return events, nil
}

type openAIChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int `json:"prompt_tokens"`
		CompletionTokens    int `json:"completion_tokens"`
		PromptTokensDetails struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
}

func (p *OpenAICompatible) consume(body io.Reader, events chan<- Event) {
	type pendingCall struct {
		id   string
		name string
		args strings.Builder
	}

	pending := map[int]*pendingCall{}
	order := []int{}
	toolsFlushed := false

	flushTools := func() {
		if toolsFlushed {
			return
		}
		toolsFlushed = true
		for _, index := range order {
			call := pending[index]
			if call == nil || call.name == "" {
				continue
			}
			events <- Event{Kind: EventToolCall, ToolCall: &ToolCall{
				ID:        call.id,
				Name:      call.name,
				Arguments: compactArguments(call.args.String()),
			}}
		}
	}

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			flushTools()
			events <- Event{Kind: EventDone}
			return
		}

		var chunk openAIChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			events <- Event{Kind: EventError, Text: "malformed stream chunk: " + err.Error()}
			return
		}

		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" {
				events <- Event{Kind: EventTextDelta, Text: choice.Delta.Content}
			}
			for _, toolCall := range choice.Delta.ToolCalls {
				call := pending[toolCall.Index]
				if call == nil {
					call = &pendingCall{}
					pending[toolCall.Index] = call
					order = append(order, toolCall.Index)
				}
				if toolCall.ID != "" {
					call.id = toolCall.ID
				}
				if toolCall.Function.Name != "" {
					call.name = toolCall.Function.Name
				}
				call.args.WriteString(toolCall.Function.Arguments)
			}
			if choice.FinishReason != nil {
				flushTools()
			}
		}

		if chunk.Usage != nil {
			events <- Event{Kind: EventUsage, Usage: &Usage{
				InputTokens:  chunk.Usage.PromptTokens,
				OutputTokens: chunk.Usage.CompletionTokens,
				CachedTokens: chunk.Usage.PromptTokensDetails.CachedTokens,
			}}
		}
	}

	if err := scanner.Err(); err != nil {
		events <- Event{Kind: EventError, Text: "stream read failed: " + err.Error()}
		return
	}
	flushTools()
	events <- Event{Kind: EventDone}
}
