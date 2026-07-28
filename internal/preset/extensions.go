package preset

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"stpreset/internal/domain"
)

type presetExtensions struct {
	RegexScripts []domain.RegexScript `json:"regex_scripts"`
	SPreset      struct {
		RegexBinding struct {
			Regexes []domain.RegexScript `json:"regexes"`
		} `json:"RegexBinding"`
	} `json:"SPreset"`
	TavernHelper struct {
		Scripts []tavernScript `json:"scripts"`
	} `json:"tavern_helper"`
}

type tavernScript struct {
	Name    string          `json:"name"`
	Enabled bool            `json:"enabled"`
	Content string          `json:"content"`
	Data    json.RawMessage `json:"data"`
}

type v4PanelData struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Groups      []v4PanelGroup  `json:"groups"`
	Summary     json.RawMessage `json:"summary"`
}

type v4PanelGroup struct {
	ID           string          `json:"id"`
	Label        string          `json:"label"`
	Description  string          `json:"description"`
	Mode         string          `json:"mode"`
	DisableGroup []promptRef     `json:"disable_group"`
	EnableGroup  []promptRef     `json:"enable_group"`
	Options      []v4PanelOption `json:"options"`
}

type v4PanelOption struct {
	ID          string          `json:"id"`
	Label       string          `json:"label"`
	Description string          `json:"description"`
	Type        string          `json:"type"`
	VariableID  string          `json:"variable_id"`
	Match       *v4BetweenMatch `json:"match"`
	Enable      []promptRef     `json:"enable"`
	Disable     []promptRef     `json:"disable"`
	Effect      []string        `json:"effect"`
}

type v4BetweenMatch struct {
	Below string `json:"below"`
	Above string `json:"above"`
}

type promptRef string

func (reference *promptRef) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*reference = promptRef(text)
		return nil
	}
	var object struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &object); err != nil {
		return err
	}
	if object.Name == "" {
		return fmt.Errorf("prompt reference has no name")
	}
	*reference = promptRef(object.Name)
	return nil
}

func decodeExtensions(document domain.PresetDocument) presetExtensions {
	var extensions presetExtensions
	_ = json.Unmarshal(document.Extensions, &extensions)
	return extensions
}

// RegexScripts 返回预设原生 regex_scripts。SPreset 副本只用于兼容信息。
func RegexScripts(document domain.PresetDocument) []domain.RegexScript {
	return decodeExtensions(document).RegexScripts
}

// SetRegexScripts 更新预设正则，同时保留 extensions 中其他适配器数据。
func SetRegexScripts(document *domain.PresetDocument, scripts []domain.RegexScript) error {
	extensions := map[string]json.RawMessage{}
	if len(document.Extensions) > 0 {
		if err := json.Unmarshal(document.Extensions, &extensions); err != nil {
			return fmt.Errorf("decode preset extensions: %w", err)
		}
	}
	raw, err := json.Marshal(scripts)
	if err != nil {
		return err
	}
	extensions["regex_scripts"] = raw
	document.Extensions, err = json.Marshal(extensions)
	return err
}

func getV4PanelData(document domain.PresetDocument) (v4PanelData, error) {
	extensions := decodeExtensions(document)
	for _, script := range extensions.TavernHelper.Scripts {
		if !strings.Contains(script.Name, "梦鲸思客预设助手") {
			continue
		}
		var data v4PanelData
		if err := json.Unmarshal(script.Data, &data); err != nil {
			return v4PanelData{}, fmt.Errorf("decode v4 panel data: %w", err)
		}
		return data, nil
	}
	return v4PanelData{}, fmt.Errorf("v4 panel script not found")
}

func compileBoundary(input string) (*regexp.Regexp, error) {
	pattern := input
	if strings.HasPrefix(pattern, "/") {
		lastSlash := strings.LastIndex(pattern[1:], "/")
		if lastSlash >= 0 {
			pattern = pattern[1 : lastSlash+1]
		}
	}
	return regexp.Compile(pattern)
}
