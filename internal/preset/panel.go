package preset

import (
	"fmt"
	"slices"
	"strings"

	"stpreset/internal/domain"
)

// BuildPanel 返回当前预设专用面板及实际选择状态。
func BuildPanel(kind domain.PresetKind, document domain.PresetDocument, settings domain.PresetSettings) (domain.PanelDefinition, error) {
	switch kind {
	case domain.PresetKindTG:
		return buildTGPanel(document, settings), nil
	case domain.PresetKindV4:
		return buildV4Panel(document, settings)
	default:
		return domain.PanelDefinition{}, ErrUnsupportedPreset
	}
}

// ApplyPanelSettings 把完整面板状态转换为 prompt order 开关和变量。
func ApplyPanelSettings(kind domain.PresetKind, document *domain.PresetDocument, settings *domain.PresetSettings, input domain.PanelSettingsInput) error {
	if input.Selections == nil {
		input.Selections = map[string][]string{}
	}
	if input.Variables == nil {
		input.Variables = map[string]string{}
	}
	settings.Selections = input.Selections
	settings.Variables = input.Variables

	switch kind {
	case domain.PresetKindTG:
		applyTGSettings(document, *settings)
	case domain.PresetKindV4:
		if err := applyV4Settings(document, *settings); err != nil {
			return err
		}
	default:
		return ErrUnsupportedPreset
	}
	return nil
}

func buildV4Panel(document domain.PresetDocument, settings domain.PresetSettings) (domain.PanelDefinition, error) {
	data, err := getV4PanelData(document)
	if err != nil {
		return domain.PanelDefinition{}, err
	}
	expanded, err := expandV4Groups(data.Groups, document)
	if err != nil {
		return domain.PanelDefinition{}, err
	}

	groups := make([]domain.PanelGroup, 0, len(expanded))
	optionCount := 0
	variableCount := 0
	for _, group := range expanded {
		panelGroup := domain.PanelGroup{
			ID:          group.ID,
			Label:       group.Label,
			Description: group.Description,
			Mode:        group.Mode,
		}
		selected := settings.Selections[group.ID]
		for _, option := range group.Options {
			if option.Type == "check_reasoner_format" {
				continue
			}
			panelOption := domain.PanelOption{
				ID:          option.ID,
				Label:       option.Label,
				Description: option.Description,
				Type:        option.Type,
				VariableID:  option.VariableID,
				Selected:    slices.Contains(selected, option.ID),
				Value:       settings.Variables[option.VariableID],
			}
			if option.Type == "var_input" || option.Type == "global_var_input" {
				variableCount++
			} else {
				optionCount++
			}
			panelGroup.Options = append(panelGroup.Options, panelOption)
		}
		groups = append(groups, panelGroup)
	}

	return domain.PanelDefinition{
		Title:       valueOr(data.Title, "梦鲸思客设置"),
		Description: data.Description,
		Stats: []domain.PanelStat{
			{Label: "组", Value: fmt.Sprintf("%d", len(groups))},
			{Label: "选项", Value: fmt.Sprintf("%d", optionCount)},
			{Label: "变量输入", Value: fmt.Sprintf("%d", variableCount)},
		},
		Groups: groups,
	}, nil
}

func applyV4Settings(document *domain.PresetDocument, settings domain.PresetSettings) error {
	data, err := getV4PanelData(*document)
	if err != nil {
		return err
	}
	groups, err := expandV4Groups(data.Groups, *document)
	if err != nil {
		return err
	}
	for _, group := range groups {
		selected := settings.Selections[group.ID]
		if group.Mode == "single" {
			setPromptRefs(document, group.DisableGroup, false)
			setPromptRefs(document, group.EnableGroup, true)
		}
		for _, option := range group.Options {
			if option.Type == "var_input" || option.Type == "global_var_input" || option.Type == "check_reasoner_format" {
				continue
			}
			setPromptRefs(document, option.Enable, false)
			setPromptRefs(document, option.Disable, true)
		}
		for _, option := range group.Options {
			if slices.Contains(selected, option.ID) {
				setPromptRefs(document, option.Disable, false)
			}
		}
		for _, option := range group.Options {
			if slices.Contains(selected, option.ID) {
				setPromptRefs(document, option.Enable, true)
			}
		}
	}
	return nil
}

func expandV4Groups(groups []v4PanelGroup, document domain.PresetDocument) ([]v4PanelGroup, error) {
	expanded := make([]v4PanelGroup, 0, len(groups))
	for _, group := range groups {
		copyGroup := group
		copyGroup.Options = nil
		for _, option := range group.Options {
			if option.Type != "between" || option.Match == nil {
				copyGroup.Options = append(copyGroup.Options, option)
				continue
			}
			below, err := compileBoundary(option.Match.Below)
			if err != nil {
				return nil, err
			}
			above, err := compileBoundary(option.Match.Above)
			if err != nil {
				return nil, err
			}
			inside := false
			for _, prompt := range orderedPrompts(document) {
				if below.MatchString(prompt.Name) {
					inside = true
					continue
				}
				if inside && above.MatchString(prompt.Name) {
					break
				}
				if !inside {
					continue
				}
				copyGroup.Options = append(copyGroup.Options, v4PanelOption{
					ID:          prompt.Identifier,
					Label:       prompt.Name,
					Description: option.Description,
					Enable:      []promptRef{promptRef(prompt.Identifier)},
				})
			}
		}
		expanded = append(expanded, copyGroup)
	}
	return expanded, nil
}

func orderedPrompts(document domain.PresetDocument) []domain.Prompt {
	byID := make(map[string]domain.Prompt, len(document.Prompts))
	for _, prompt := range document.Prompts {
		byID[prompt.Identifier] = prompt
	}
	ordered := make([]domain.Prompt, 0, len(document.Prompts))
	for _, group := range document.PromptOrder {
		for _, item := range group.Order {
			if prompt, exists := byID[item.Identifier]; exists {
				ordered = append(ordered, prompt)
			}
		}
	}
	return ordered
}

func setPromptRefs(document *domain.PresetDocument, references []promptRef, enabled bool) {
	for _, reference := range references {
		setPrompt(document, string(reference), "exact", enabled)
	}
}

func setPrompt(document *domain.PresetDocument, query string, mode string, enabled bool) {
	matches := make(map[string]bool)
	for _, prompt := range document.Prompts {
		match := prompt.Identifier == query || prompt.Name == query
		switch mode {
		case "contains":
			match = strings.Contains(strings.ToLower(prompt.Name), strings.ToLower(query))
		case "contains_all":
			match = true
			for _, part := range strings.Split(query, "\x00") {
				if !strings.Contains(strings.ToLower(prompt.Name), strings.ToLower(part)) {
					match = false
					break
				}
			}
		}
		if match {
			matches[prompt.Identifier] = true
		}
	}
	for groupIndex := range document.PromptOrder {
		for itemIndex := range document.PromptOrder[groupIndex].Order {
			item := &document.PromptOrder[groupIndex].Order[itemIndex]
			if matches[item.Identifier] {
				item.Enabled = enabled
			}
		}
	}
}

func promptEnabled(document domain.PresetDocument, query string, mode string) bool {
	enabledByID := map[string]bool{}
	for _, group := range document.PromptOrder {
		for _, item := range group.Order {
			enabledByID[item.Identifier] = item.Enabled
		}
	}
	found := false
	for _, prompt := range document.Prompts {
		match := prompt.Identifier == query || prompt.Name == query
		if mode == "contains" {
			match = strings.Contains(strings.ToLower(prompt.Name), strings.ToLower(query))
		}
		if match {
			found = true
			if !enabledByID[prompt.Identifier] {
				return false
			}
		}
	}
	return found
}

func valueOr(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
