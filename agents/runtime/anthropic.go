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

const (
	defaultAnthropicURL = "https://api.anthropic.com/v1/messages"
	anthropicVersion    = "2023-06-01"
	defaultMaxTokens    = 1024
)

// Anthropic talks the Messages API.
type Anthropic struct {
	URL    string
	APIKey string
	Client *http.Client
}

func NewAnthropic(apiKey string) *Anthropic {
	return &Anthropic{URL: defaultAnthropicURL, APIKey: apiKey, Client: http.DefaultClient}
}

func (p *Anthropic) Name() string { return "anthropic" }

func (p *Anthropic) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return http.DefaultClient
}

type anthropicContent struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
}

type anthropicMessage struct {
	Role    string             `json:"role"`
	Content []anthropicContent `json:"content"`
}

type anthropicTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

type anthropicRequest struct {
	Model     string             `json:"model"`
	System    string             `json:"system,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
	Tools     []anthropicTool    `json:"tools,omitempty"`
	MaxTokens int                `json:"max_tokens"`
	Stream    bool               `json:"stream"`
}

func isToolResultBlock(blocks []anthropicContent) bool {
	return len(blocks) > 0 && blocks[0].Type == "tool_result"
}

// toAnthropicMessages maps normalized turns onto the Messages API shape:
// tool results are user turns with tool_result blocks, and consecutive
// results are grouped into one turn.
func toAnthropicMessages(messages []Message) []anthropicMessage {
	out := []anthropicMessage{}
	for _, message := range messages {
		switch message.Role {
		case RoleTool:
			block := anthropicContent{Type: "tool_result", ToolUseID: message.ToolCallID, Content: message.Content}
			if n := len(out); n > 0 && out[n-1].Role == "user" && isToolResultBlock(out[n-1].Content) {
				out[n-1].Content = append(out[n-1].Content, block)
				continue
			}
			out = append(out, anthropicMessage{Role: "user", Content: []anthropicContent{block}})
		case RoleAssistant:
			blocks := []anthropicContent{}
			if message.Content != "" {
				blocks = append(blocks, anthropicContent{Type: "text", Text: message.Content})
			}
			for _, call := range message.ToolCalls {
				blocks = append(blocks, anthropicContent{Type: "tool_use", ID: call.ID, Name: call.Name, Input: call.Arguments})
			}
			if len(blocks) > 0 {
				out = append(out, anthropicMessage{Role: "assistant", Content: blocks})
			}
		default:
			out = append(out, anthropicMessage{Role: "user", Content: []anthropicContent{{Type: "text", Text: message.Content}}})
		}
	}
	return out
}

func (p *Anthropic) requestBody(req Request) anthropicRequest {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}
	tools := []anthropicTool{}
	for _, tool := range req.Tools {
		tools = append(tools, anthropicTool{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema})
	}
	return anthropicRequest{
		Model:     req.Model,
		System:    req.System,
		Messages:  toAnthropicMessages(req.Messages),
		Tools:     tools,
		MaxTokens: maxTokens,
		Stream:    true,
	}
}

func (p *Anthropic) Stream(ctx context.Context, req Request) (<-chan Event, error) {
	body, err := json.Marshal(p.requestBody(req))
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.APIKey)
	httpReq.Header.Set("anthropic-version", anthropicVersion)

	resp, err := p.client().Do(httpReq)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("anthropic: status %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}

	events := make(chan Event, 16)
	go func() {
		defer close(events)
		defer resp.Body.Close()
		p.consume(resp.Body, events)
	}()
	return events, nil
}

type anthropicStreamEvent struct {
	Type    string `json:"type"`
	Index   int    `json:"index"`
	Message *struct {
		Usage struct {
			InputTokens          int `json:"input_tokens"`
			CacheReadInputTokens int `json:"cache_read_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
	ContentBlock *struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"content_block"`
	Delta *struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage *struct {
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

func (p *Anthropic) consume(body io.Reader, events chan<- Event) {
	type pendingTool struct {
		id   string
		name string
		args strings.Builder
	}

	inputTokens, outputTokens, cachedTokens := 0, 0, 0
	pending := map[int]*pendingTool{}

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}

		var event anthropicStreamEvent
		if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &event); err != nil {
			events <- Event{Kind: EventError, Text: "malformed stream chunk: " + err.Error()}
			return
		}

		switch event.Type {
		case "message_start":
			if event.Message != nil {
				inputTokens = event.Message.Usage.InputTokens
				cachedTokens = event.Message.Usage.CacheReadInputTokens
			}
		case "content_block_start":
			if event.ContentBlock != nil && event.ContentBlock.Type == "tool_use" {
				pending[event.Index] = &pendingTool{id: event.ContentBlock.ID, name: event.ContentBlock.Name}
			}
		case "content_block_delta":
			if event.Delta == nil {
				continue
			}
			if event.Delta.Type == "text_delta" && event.Delta.Text != "" {
				events <- Event{Kind: EventTextDelta, Text: event.Delta.Text}
			}
			if event.Delta.Type == "input_json_delta" {
				if tool := pending[event.Index]; tool != nil {
					tool.args.WriteString(event.Delta.PartialJSON)
				}
			}
		case "content_block_stop":
			if tool := pending[event.Index]; tool != nil {
				events <- Event{Kind: EventToolCall, ToolCall: &ToolCall{
					ID:        tool.id,
					Name:      tool.name,
					Arguments: compactArguments(tool.args.String()),
				}}
				delete(pending, event.Index)
			}
		case "message_delta":
			if event.Usage != nil {
				outputTokens = event.Usage.OutputTokens
			}
		case "message_stop":
			events <- Event{Kind: EventUsage, Usage: &Usage{
				InputTokens:  inputTokens,
				OutputTokens: outputTokens,
				CachedTokens: cachedTokens,
			}}
			events <- Event{Kind: EventDone}
			return
		}
	}

	if err := scanner.Err(); err != nil {
		events <- Event{Kind: EventError, Text: "stream read failed: " + err.Error()}
		return
	}
	events <- Event{Kind: EventDone}
}
