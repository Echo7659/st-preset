package preset

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"stpreset/internal/domain"
	"stpreset/internal/ids"
)

var ErrUnsupportedPreset = errors.New("unsupported preset")

// Importer 校验并规范化当前支持的 TG 和 v4 预设。
type Importer struct{}

// Import 解析原始 JSON 并生成数据库记录。
func (Importer) Import(fileName string, raw []byte) (domain.PresetRecord, error) {
	if !json.Valid(raw) {
		return domain.PresetRecord{}, fmt.Errorf("invalid json")
	}

	var document domain.PresetDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		return domain.PresetRecord{}, fmt.Errorf("decode preset: %w", err)
	}
	if err := ValidateDocument(document); err != nil {
		return domain.PresetRecord{}, err
	}

	kind, err := detectKind(document)
	if err != nil {
		return domain.PresetRecord{}, err
	}
	normalized, err := json.Marshal(document)
	if err != nil {
		return domain.PresetRecord{}, err
	}
	inferredSettings := InferSettings(kind, document)
	if _, err := BuildPanel(kind, document, inferredSettings); err != nil {
		return domain.PresetRecord{}, fmt.Errorf("build preset panel: %w", err)
	}
	settings, err := json.Marshal(inferredSettings)
	if err != nil {
		return domain.PresetRecord{}, err
	}

	name := strings.TrimSpace(strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName)))
	if name == "" {
		name = string(kind)
	}
	now := time.Now()
	return domain.PresetRecord{
		ID:             ids.New("preset"),
		Name:           name,
		Kind:           kind,
		Revision:       1,
		RawJSON:        append(json.RawMessage(nil), raw...),
		NormalizedJSON: normalized,
		SettingsJSON:   settings,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

// ValidateDocument 校验编辑后的预设仍可按 prompt_order 编译。
func ValidateDocument(document domain.PresetDocument) error {
	if len(document.Prompts) == 0 {
		return fmt.Errorf("preset has no prompts")
	}
	if len(document.PromptOrder) == 0 {
		return fmt.Errorf("preset has no prompt_order")
	}

	identifiers := make(map[string]struct{}, len(document.Prompts))
	for index, prompt := range document.Prompts {
		if prompt.Identifier == "" {
			return fmt.Errorf("prompt %d has no identifier", index)
		}
		if _, exists := identifiers[prompt.Identifier]; exists {
			return fmt.Errorf("duplicate prompt identifier %q", prompt.Identifier)
		}
		identifiers[prompt.Identifier] = struct{}{}
	}
	for _, group := range document.PromptOrder {
		for _, item := range group.Order {
			if _, exists := identifiers[item.Identifier]; !exists {
				return fmt.Errorf("prompt_order references missing prompt %q", item.Identifier)
			}
		}
	}
	return nil
}

func detectKind(document domain.PresetDocument) (domain.PresetKind, error) {
	var extensions struct {
		TavernHelper struct {
			Scripts []struct {
				Name string `json:"name"`
			} `json:"scripts"`
		} `json:"tavern_helper"`
	}
	_ = json.Unmarshal(document.Extensions, &extensions)

	for _, script := range extensions.TavernHelper.Scripts {
		switch {
		case strings.Contains(script.Name, "梦鲸思客预设助手"):
			return domain.PresetKindV4, nil
		case strings.Contains(script.Name, "悬浮窗"):
			return domain.PresetKindTG, nil
		}
	}
	for _, prompt := range document.Prompts {
		if prompt.Identifier == "SPresetSettings" {
			return domain.PresetKindTG, nil
		}
	}
	return "", ErrUnsupportedPreset
}

// DecodeDocument 读取数据库记录中的规范化预设。
func DecodeDocument(record domain.PresetRecord) (domain.PresetDocument, domain.PresetSettings, error) {
	var document domain.PresetDocument
	if err := json.Unmarshal(record.NormalizedJSON, &document); err != nil {
		return domain.PresetDocument{}, domain.PresetSettings{}, err
	}
	settings := domain.PresetSettings{
		Selections: map[string][]string{},
		Variables:  map[string]string{},
	}
	if len(record.SettingsJSON) > 0 {
		if err := json.Unmarshal(record.SettingsJSON, &settings); err != nil {
			return domain.PresetDocument{}, domain.PresetSettings{}, err
		}
	}
	if settings.Selections == nil {
		settings.Selections = map[string][]string{}
	}
	if settings.Variables == nil {
		settings.Variables = map[string]string{}
	}
	inferred := InferSettings(record.Kind, document)
	for groupID, selected := range inferred.Selections {
		if _, exists := settings.Selections[groupID]; !exists && len(selected) > 0 {
			settings.Selections[groupID] = append([]string(nil), selected...)
		}
	}
	return document, settings, nil
}
