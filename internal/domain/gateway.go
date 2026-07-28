package domain

// GatewayConfig 保存对外 OpenAI 接口的访问凭据。
type GatewayConfig struct {
	APIKey string `json:"api_key"`
}

// GatewayConfigInput 是管理界面允许修改的网关配置。
type GatewayConfigInput struct {
	APIKey string `json:"api_key"`
}
