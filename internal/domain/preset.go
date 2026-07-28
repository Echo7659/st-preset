package domain

import (
	"encoding/json"
	"time"
)

// PresetKind 标识当前中间件支持的预设适配器。
type PresetKind string

const (
	PresetKindTG PresetKind = "tg"
	PresetKindV4 PresetKind = "v4"
)

// PresetRecord 表示一个已导入且可以生成不可变快照的预设。
type PresetRecord struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Kind           PresetKind      `json:"kind"`
	Revision       int64           `json:"revision"`
	Active         bool            `json:"active"`
	RawJSON        json.RawMessage `json:"-"`
	NormalizedJSON json.RawMessage `json:"-"`
	SettingsJSON   json.RawMessage `json:"-"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// PresetDocument 保存 SillyTavern Chat Completion preset 中会影响编译的字段。
type PresetDocument struct {
	Temperature         *float64        `json:"temperature,omitempty"`
	FrequencyPenalty    *float64        `json:"frequency_penalty,omitempty"`
	PresencePenalty     *float64        `json:"presence_penalty,omitempty"`
	TopP                *float64        `json:"top_p,omitempty"`
	TopK                *float64        `json:"top_k,omitempty"`
	TopA                *float64        `json:"top_a,omitempty"`
	MinP                *float64        `json:"min_p,omitempty"`
	RepetitionPenalty   *float64        `json:"repetition_penalty,omitempty"`
	OpenAIMaxContext    *int            `json:"openai_max_context,omitempty"`
	OpenAIMaxTokens     *int            `json:"openai_max_tokens,omitempty"`
	StreamOpenAI        *bool           `json:"stream_openai,omitempty"`
	ReasoningEffort     string          `json:"reasoning_effort,omitempty"`
	Verbosity           string          `json:"verbosity,omitempty"`
	Seed                *int64          `json:"seed,omitempty"`
	N                   *int            `json:"n,omitempty"`
	ContinuePostfix     string          `json:"continue_postfix,omitempty"`
	SquashSystemMessage bool            `json:"squash_system_messages,omitempty"`
	Prompts             []Prompt        `json:"prompts"`
	PromptOrder         []PromptOrder   `json:"prompt_order"`
	Extensions          json.RawMessage `json:"extensions,omitempty"`
}

// Prompt 表示可排序、可开关并可注入特定角色的提示词条目。
type Prompt struct {
	Identifier        string          `json:"identifier"`
	Name              string          `json:"name"`
	Role              string          `json:"role"`
	Content           string          `json:"content"`
	SystemPrompt      bool            `json:"system_prompt,omitempty"`
	Marker            bool            `json:"marker,omitempty"`
	ForbidOverrides   bool            `json:"forbid_overrides,omitempty"`
	InjectionPosition *int            `json:"injection_position,omitempty"`
	InjectionDepth    *int            `json:"injection_depth,omitempty"`
	InjectionOrder    *int            `json:"injection_order,omitempty"`
	Triggers          []string        `json:"triggers,omitempty"`
	Enabled           *bool           `json:"enabled,omitempty"`
	InjectionTrigger  json.RawMessage `json:"injection_trigger,omitempty"`
	Extra             json.RawMessage `json:"-"`
}

// PromptOrder 保存一个角色范围内的提示词顺序和启用状态。
type PromptOrder struct {
	CharacterID json.RawMessage   `json:"character_id"`
	Order       []PromptOrderItem `json:"order"`
}

// PromptOrderItem 是提示词顺序列表中的单个引用。
type PromptOrderItem struct {
	Identifier string `json:"identifier"`
	Enabled    bool   `json:"enabled"`
}

// RegexScript 表示 SillyTavern preset regex 的运行配置。
type RegexScript struct {
	ID              string   `json:"id"`
	ScriptName      string   `json:"scriptName"`
	FindRegex       string   `json:"findRegex"`
	ReplaceString   string   `json:"replaceString"`
	TrimStrings     []string `json:"trimStrings"`
	Placement       []int    `json:"placement"`
	Disabled        bool     `json:"disabled"`
	MarkdownOnly    bool     `json:"markdownOnly"`
	PromptOnly      bool     `json:"promptOnly"`
	RunOnEdit       bool     `json:"runOnEdit"`
	SubstituteRegex int      `json:"substituteRegex"`
	MinDepth        *int     `json:"minDepth"`
	MaxDepth        *int     `json:"maxDepth"`
}

// PresetSettings 保存专用设置面板的选择和变量值。
type PresetSettings struct {
	Selections map[string][]string `json:"selections"`
	Variables  map[string]string   `json:"variables"`
}
