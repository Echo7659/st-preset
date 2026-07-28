package domain

// PanelDefinition 描述 React 可以渲染的预设专用设置面板。
type PanelDefinition struct {
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	Stats       []PanelStat  `json:"stats,omitempty"`
	Groups      []PanelGroup `json:"groups"`
}

// PanelStat 是面板顶部的统计项。
type PanelStat struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// PanelGroup 表示单选、多选或变量输入设置组。
type PanelGroup struct {
	ID          string        `json:"id"`
	Label       string        `json:"label"`
	Description string        `json:"description,omitempty"`
	Mode        string        `json:"mode"`
	Options     []PanelOption `json:"options"`
}

// PanelOption 表示一个可以改变提示词或变量的设置项。
type PanelOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
	VariableID  string `json:"variable_id,omitempty"`
	Selected    bool   `json:"selected,omitempty"`
	Value       string `json:"value,omitempty"`
}

// PanelSettingsInput 是前端提交的完整面板状态。
type PanelSettingsInput struct {
	Selections map[string][]string `json:"selections"`
	Variables  map[string]string   `json:"variables"`
}
