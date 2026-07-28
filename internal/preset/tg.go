package preset

import (
	"slices"

	"stpreset/internal/domain"
)

type tgPromptMatch struct {
	Query string
	Mode  string
}

type tgOption struct {
	ID          string
	Label       string
	Description string
	On          []tgPromptMatch
	Off         []tgPromptMatch
}

type tgGroup struct {
	ID      string
	Label   string
	Mode    string
	Options []tgOption
}

var tgGroups = []tgGroup{
	{
		ID: "sexy", Label: "色色程度", Mode: "single",
		Options: []tgOption{
			{ID: "light", Label: "轻度", Description: "瑟瑟描述", On: exactMatches("瑟瑟描述"), Off: exactMatches("深度瑟瑟", "超级瑟瑟视角")},
			{ID: "medium", Label: "中度", Description: "够用了", On: exactMatches("瑟瑟描述", "深度瑟瑟"), Off: exactMatches("超级瑟瑟视角")},
			{ID: "heavy", Label: "重度", Description: "完整瑟瑟视角", On: exactMatches("瑟瑟描述", "深度瑟瑟", "超级瑟瑟视角")},
		},
	},
	{
		ID: "rob_talk", Label: "可抢话设置", Mode: "single",
		Options: []tgOption{
			{ID: "normal", Label: "可抢话", On: exactMatches("可抢话"), Off: exactMatches("话痨抢话", "防抢话", "超级防抢话")},
			{ID: "heavy", Label: "话痨抢话", On: exactMatches("话痨抢话"), Off: exactMatches("可抢话", "防抢话", "超级防抢话")},
		},
	},
	{
		ID: "no_rob_talk", Label: "不抢话设置", Mode: "single",
		Options: []tgOption{
			{ID: "light", Label: "轻度", On: exactMatches("防抢话", "中字数设定"), Off: exactMatches("超级防抢话", "少字数设定", "多字数设定", "可抢话", "话痨抢话")},
			{ID: "medium", Label: "中度", On: exactMatches("防抢话", "少字数设定"), Off: exactMatches("超级防抢话", "中字数设定", "多字数设定", "可抢话", "话痨抢话")},
			{ID: "heavy", Label: "重度", On: exactMatches("防抢话", "超级防抢话", "少字数设定"), Off: exactMatches("中字数设定", "多字数设定", "可抢话", "话痨抢话")},
		},
	},
	{
		ID: "word_count", Label: "字数设置", Mode: "single",
		Options: []tgOption{
			{ID: "short", Label: "少字数", On: exactMatches("少字数设定"), Off: exactMatches("中字数设定", "多字数设定")},
			{ID: "medium", Label: "中字数", On: exactMatches("中字数设定"), Off: exactMatches("少字数设定", "多字数设定")},
			{ID: "long", Label: "多字数", On: exactMatches("多字数设定"), Off: exactMatches("少字数设定", "中字数设定")},
		},
	},
	{
		ID: "pov", Label: "人称设置", Mode: "single",
		Options: []tgOption{
			{ID: "first", Label: "第一人称", On: exactMatches("第一人称视角"), Off: append(exactMatches("第二人称视角", "第三人称视角"), containsMatch("小说创作视角"))},
			{ID: "second", Label: "第二人称", On: exactMatches("第二人称视角"), Off: append(exactMatches("第一人称视角", "第三人称视角"), containsMatch("小说创作视角"))},
			{ID: "third", Label: "第三人称", On: exactMatches("第三人称视角"), Off: append(exactMatches("第一人称视角", "第二人称视角"), containsMatch("小说创作视角"))},
			{ID: "novel", Label: "小说创作视角", Description: "无主角", On: []tgPromptMatch{containsMatch("小说创作视角")}, Off: exactMatches("第一人称视角", "第二人称视角", "第三人称视角")},
		},
	},
	{
		ID: "paraphrase", Label: "转述与否", Mode: "single",
		Options: []tgOption{
			{ID: "expand", Label: "转述扩写", On: []tgPromptMatch{containsAllMatch("转述", "扩写")}, Off: []tgPromptMatch{containsMatch("不转述")}},
			{ID: "yes", Label: "转述", On: []tgPromptMatch{containsMatch("转述")}, Off: []tgPromptMatch{containsAllMatch("转述", "扩写"), containsMatch("不转述")}},
			{ID: "no", Label: "不转述", On: []tgPromptMatch{containsMatch("不转述")}, Off: []tgPromptMatch{containsAllMatch("转述", "扩写")}},
		},
	},
	{
		ID: "features", Label: "预设功能", Mode: "multiple",
		Options: []tgOption{
			{ID: "omniscience", Label: "防全知", On: exactMatches("防全知")},
			{ID: "worldbook", Label: "读世界书", On: exactMatches("防不读世界书")},
			{ID: "variables", Label: "防变量出错", On: exactMatches("防变量出错")},
			{ID: "flatter", Label: "防媚 user", On: []tgPromptMatch{containsMatch("超级防媚")}},
			{ID: "thinking", Label: "边写边思考", On: exactMatches("边写边思考")},
			{ID: "review", Label: "剧情审视", On: exactMatches("剧情审视")},
			{ID: "alive", Label: "活人感", On: []tgPromptMatch{containsMatch("活人感")}, Off: []tgPromptMatch{containsMatch("同人增强")}},
			{ID: "fanfic", Label: "同人增强", On: []tgPromptMatch{containsMatch("同人增强")}, Off: []tgPromptMatch{containsMatch("活人感")}},
		},
	},
	{
		ID: "pace", Label: "剧情推进速度", Mode: "single",
		Options: []tgOption{
			{ID: "fastest", Label: "超级快进", On: exactMatches("超级快进"), Off: exactMatches("快速", "正常", "慢速")},
			{ID: "fast", Label: "快速", On: exactMatches("快速"), Off: exactMatches("超级快进", "正常", "慢速")},
			{ID: "normal", Label: "正常", On: exactMatches("正常"), Off: exactMatches("超级快进", "快速", "慢速")},
			{ID: "slow", Label: "慢速", On: exactMatches("慢速"), Off: exactMatches("超级快进", "快速", "正常")},
		},
	},
	{
		ID: "custom", Label: "粉丝定制功能", Mode: "multiple",
		Options: []tgOption{
			{ID: "choices", Label: "行动选项", On: exactMatches("行动选项")},
			{ID: "npc_inner", Label: "NPC 有内心独白", On: exactMatches("npc有内心独白")},
			{ID: "mimi", Label: "咪咪吐槽", On: []tgPromptMatch{containsMatch("咪咪吐槽")}},
			{ID: "time_place", Label: "显示时间地点", On: exactMatches("显示时间地点")},
			{ID: "plot_engine", Label: "剧情推动引擎", On: exactMatches("剧情推动")},
			{ID: "sex_detail", Label: "性爱场景特写", On: exactMatches("瑟瑟细节展示")},
			{ID: "dialogue", Label: "对白增多", On: []tgPromptMatch{containsMatch("对话提升")}},
			{ID: "parallel", Label: "平行事件", On: []tgPromptMatch{containsMatch("平行事件")}},
		},
	},
	{
		ID: "mode", Label: "切换模式", Mode: "multiple",
		Options: []tgOption{
			{ID: "summary", Label: "大总结", On: exactMatches("大总结之术"), Off: []tgPromptMatch{containsMatch("模型--底部")}},
			{ID: "torture", Label: "拷打 AI", On: []tgPromptMatch{containsMatch("拷打AI")}, Off: []tgPromptMatch{containsMatch("模型--底部")}},
		},
	},
}

func buildTGPanel(document domain.PresetDocument, settings domain.PresetSettings) domain.PanelDefinition {
	groups := make([]domain.PanelGroup, 0, len(tgGroups))
	optionCount := 0
	for _, group := range tgGroups {
		selected := settings.Selections[group.ID]
		panelGroup := domain.PanelGroup{ID: group.ID, Label: group.Label, Mode: group.Mode}
		for _, option := range group.Options {
			panelGroup.Options = append(panelGroup.Options, domain.PanelOption{
				ID:          option.ID,
				Label:       option.Label,
				Description: option.Description,
				Selected:    slices.Contains(selected, option.ID),
			})
			optionCount++
		}
		groups = append(groups, panelGroup)
	}
	return domain.PanelDefinition{
		Title: "TGbreak 设置",
		Stats: []domain.PanelStat{
			{Label: "组", Value: "10"},
			{Label: "选项", Value: stringInt(optionCount)},
			{Label: "正则版本", Value: tgRegexVersion(document)},
		},
		Groups: groups,
	}
}

func applyTGSettings(document *domain.PresetDocument, settings domain.PresetSettings) {
	for _, group := range tgGroups {
		selected := settings.Selections[group.ID]
		for _, option := range group.Options {
			for _, match := range option.On {
				setTGMatch(document, match, false)
			}
		}
		for _, option := range group.Options {
			if !slices.Contains(selected, option.ID) {
				continue
			}
			for _, match := range option.Off {
				setTGMatch(document, match, false)
			}
			for _, match := range option.On {
				setTGMatch(document, match, true)
			}
		}
	}
}

func inferTGSettings(document domain.PresetDocument) domain.PresetSettings {
	settings := domain.PresetSettings{Selections: map[string][]string{}, Variables: map[string]string{}}
	for _, group := range tgGroups {
		for _, option := range group.Options {
			if tgOptionEnabled(document, option) {
				settings.Selections[group.ID] = append(settings.Selections[group.ID], option.ID)
				if group.Mode == "single" {
					break
				}
			}
		}
	}
	return settings
}

func tgOptionEnabled(document domain.PresetDocument, option tgOption) bool {
	if len(option.On) == 0 {
		return false
	}
	for _, match := range option.On {
		if !tgMatchEnabled(document, match) {
			return false
		}
	}
	for _, match := range option.Off {
		if tgMatchEnabled(document, match) {
			return false
		}
	}
	return true
}

func setTGMatch(document *domain.PresetDocument, match tgPromptMatch, enabled bool) {
	setPrompt(document, match.Query, match.Mode, enabled)
}

func tgMatchEnabled(document domain.PresetDocument, match tgPromptMatch) bool {
	if match.Mode == "contains_all" {
		parts := splitContainsAll(match.Query)
		enabledByID := enabledMap(document)
		found := false
		for _, prompt := range document.Prompts {
			matches := true
			for _, part := range parts {
				if !containsFold(prompt.Name, part) {
					matches = false
					break
				}
			}
			if matches {
				found = true
				if !enabledByID[prompt.Identifier] {
					return false
				}
			}
		}
		return found
	}
	return promptEnabled(document, match.Query, match.Mode)
}

func exactMatches(values ...string) []tgPromptMatch {
	result := make([]tgPromptMatch, 0, len(values))
	for _, value := range values {
		result = append(result, tgPromptMatch{Query: value, Mode: "exact"})
	}
	return result
}

func containsMatch(value string) tgPromptMatch {
	return tgPromptMatch{Query: value, Mode: "contains"}
}

func containsAllMatch(values ...string) tgPromptMatch {
	return tgPromptMatch{Query: joinContainsAll(values), Mode: "contains_all"}
}
