package preset

import (
	"slices"

	"stpreset/internal/domain"
)

// InferSettings 从导入预设的实际开关状态推导专用面板初始值。
func InferSettings(kind domain.PresetKind, document domain.PresetDocument) domain.PresetSettings {
	switch kind {
	case domain.PresetKindTG:
		return inferTGSettings(document)
	case domain.PresetKindV4:
		return inferV4Settings(document)
	default:
		return domain.PresetSettings{Selections: map[string][]string{}, Variables: map[string]string{}}
	}
}

func inferV4Settings(document domain.PresetDocument) domain.PresetSettings {
	settings := domain.PresetSettings{Selections: map[string][]string{}, Variables: map[string]string{}}
	data, err := getV4PanelData(document)
	if err != nil {
		return settings
	}
	groups, err := expandV4Groups(data.Groups, document)
	if err != nil {
		return settings
	}
	for _, group := range groups {
		var bestSingle *v4PanelOption
		for _, option := range group.Options {
			if option.Type == "var_input" || option.Type == "global_var_input" || option.Type == "check_reasoner_format" {
				continue
			}
			if refsEnabled(document, option.Enable) && refsDisabled(document, option.Disable) {
				if group.Mode == "single" {
					if bestSingle == nil || len(option.Enable) > len(bestSingle.Enable) {
						copyOption := option
						bestSingle = &copyOption
					}
					continue
				}
				settings.Selections[group.ID] = append(settings.Selections[group.ID], option.ID)
			}
		}
		if bestSingle != nil {
			settings.Selections[group.ID] = []string{bestSingle.ID}
		}
		if len(settings.Selections[group.ID]) == 0 {
			for _, option := range group.Options {
				if optionHasEnabledUniqueRef(document, group, option) && refsDisabled(document, option.Disable) {
					settings.Selections[group.ID] = append(settings.Selections[group.ID], option.ID)
					if group.Mode == "single" {
						break
					}
				}
			}
		}
	}
	return settings
}

func optionHasEnabledUniqueRef(document domain.PresetDocument, group v4PanelGroup, target v4PanelOption) bool {
	counts := map[promptRef]int{}
	for _, option := range group.Options {
		for _, reference := range option.Enable {
			counts[reference]++
		}
	}
	found := false
	for _, reference := range target.Enable {
		if counts[reference] != 1 {
			continue
		}
		found = true
		if !promptEnabled(document, string(reference), "exact") {
			return false
		}
	}
	return found
}

func refsEnabled(document domain.PresetDocument, references []promptRef) bool {
	if len(references) == 0 {
		return false
	}
	for _, reference := range references {
		if !promptEnabled(document, string(reference), "exact") {
			return false
		}
	}
	return true
}

func refsDisabled(document domain.PresetDocument, references []promptRef) bool {
	return !slices.ContainsFunc(references, func(reference promptRef) bool {
		return promptEnabled(document, string(reference), "exact")
	})
}
