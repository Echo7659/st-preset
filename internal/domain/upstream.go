package domain

import "time"

// Upstream 表示一个发布单模型别名或全部模型快照的上游服务。
type Upstream struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	ModelAlias      string            `json:"model_alias"`
	BaseURL         string            `json:"base_url"`
	APIKey          string            `json:"-"`
	APIKeySet       bool              `json:"api_key_set"`
	UpstreamModel   string            `json:"upstream_model"`
	PresetID        string            `json:"preset_id,omitempty"`
	Protocol        string            `json:"protocol"`
	TimeoutSeconds  int               `json:"timeout_seconds"`
	Headers         map[string]string `json:"headers"`
	ExposeAllModels bool              `json:"expose_all_models"`
	Models          []UpstreamModel   `json:"models"`
	Enabled         bool              `json:"enabled"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// UpstreamInput 是创建或更新上游配置时允许写入的字段。
type UpstreamInput struct {
	Name            string            `json:"name"`
	ModelAlias      string            `json:"model_alias"`
	BaseURL         string            `json:"base_url"`
	APIKey          string            `json:"api_key"`
	UpstreamModel   string            `json:"upstream_model"`
	PresetID        string            `json:"preset_id"`
	Protocol        string            `json:"protocol"`
	TimeoutSeconds  int               `json:"timeout_seconds"`
	Headers         map[string]string `json:"headers"`
	ExposeAllModels bool              `json:"expose_all_models"`
	Models          []UpstreamModel   `json:"models"`
	Enabled         bool              `json:"enabled"`
}

// UpstreamModel 是从渠道 models 接口发现的可用模型。
type UpstreamModel struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	OwnedBy string `json:"owned_by,omitempty"`
}
