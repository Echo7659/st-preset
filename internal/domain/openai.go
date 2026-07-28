package domain

import "encoding/json"

// ChatCompletionRequest 保存 OpenAI Chat Completions 请求及内部 preset context。
type ChatCompletionRequest struct {
	Model          string                     `json:"model"`
	Messages       []ChatMessage              `json:"messages"`
	Stream         bool                       `json:"stream,omitempty"`
	Temperature    *float64                   `json:"temperature,omitempty"`
	TopP           *float64                   `json:"top_p,omitempty"`
	Frequency      *float64                   `json:"frequency_penalty,omitempty"`
	Presence       *float64                   `json:"presence_penalty,omitempty"`
	MaxTokens      *int                       `json:"max_tokens,omitempty"`
	MaxCompletion  *int                       `json:"max_completion_tokens,omitempty"`
	Stop           json.RawMessage            `json:"stop,omitempty"`
	Seed           *int64                     `json:"seed,omitempty"`
	N              *int                       `json:"n,omitempty"`
	Tools          json.RawMessage            `json:"tools,omitempty"`
	ToolChoice     json.RawMessage            `json:"tool_choice,omitempty"`
	ResponseFormat json.RawMessage            `json:"response_format,omitempty"`
	PresetContext  map[string]any             `json:"preset_context,omitempty"`
	Extra          map[string]json.RawMessage `json:"-"`
}

// ChatMessage 使用 RawMessage 保留文本和多模态 content。
type ChatMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	Name       string          `json:"name,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	ToolCalls  json.RawMessage `json:"tool_calls,omitempty"`
	Partial    bool            `json:"partial,omitempty"`
}

// TextContent 返回消息中的纯文本；非字符串内容返回空字符串。
func (message ChatMessage) TextContent() string {
	var text string
	if err := json.Unmarshal(message.Content, &text); err != nil {
		return ""
	}
	return text
}

// NewTextMessage 创建内容为字符串的消息。
func NewTextMessage(role string, content string) ChatMessage {
	encoded, _ := json.Marshal(content)
	return ChatMessage{Role: role, Content: encoded}
}
