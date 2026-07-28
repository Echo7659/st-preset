package domain

import (
	"encoding/json"
	"time"
)

// DebugStage 保存一次请求处理阶段的输入、输出和说明。
type DebugStage struct {
	Name   string          `json:"name"`
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after,omitempty"`
	Note   string          `json:"note,omitempty"`
}

// DebugRecord 表示一个 OpenAI 请求的完整处理轨迹。
type DebugRecord struct {
	ID             string          `json:"id"`
	PresetID       string          `json:"preset_id"`
	PresetRevision int64           `json:"preset_revision"`
	Model          string          `json:"model"`
	ConversationID string          `json:"conversation_id,omitempty"`
	RequestJSON    json.RawMessage `json:"request"`
	Stages         []DebugStage    `json:"stages"`
	UpstreamStatus int             `json:"upstream_status,omitempty"`
	Error          string          `json:"error,omitempty"`
	DurationMS     int64           `json:"duration_ms"`
	CreatedAt      time.Time       `json:"created_at"`
}
