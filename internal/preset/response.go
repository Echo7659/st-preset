package preset

import (
	"encoding/json"
	"strings"

	"stpreset/internal/domain"
)

// ProcessCompletionResponse 执行 v4 停止标记和空正文思维内容提取。
func ProcessCompletionResponse(kind domain.PresetKind, raw []byte, options RuntimeOptions) ([]byte, error) {
	if kind != domain.PresetKindV4 {
		return raw, nil
	}
	var envelope map[string]any
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return raw, err
	}
	choices, _ := envelope["choices"].([]any)
	for _, choiceValue := range choices {
		choice, _ := choiceValue.(map[string]any)
		if choice == nil {
			continue
		}
		message, _ := choice["message"].(map[string]any)
		if message == nil {
			continue
		}
		content, _ := message["content"].(string)
		if strings.TrimSpace(content) == "" {
			content = ExtractDreamPlot(reasoningText(message))
		}
		message["content"] = TrimStopStrings(content, options.StopStrings)
	}
	return json.Marshal(envelope)
}

// ApplyCompletionRegex 对 OpenAI 非流式响应中的正文和推理字段执行普通输出正则。
func ApplyCompletionRegex(raw []byte, scripts []domain.RegexScript, macros *MacroContext) ([]byte, error) {
	var envelope map[string]any
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return raw, err
	}
	choices, _ := envelope["choices"].([]any)
	for _, choiceValue := range choices {
		choice, _ := choiceValue.(map[string]any)
		message, _ := choice["message"].(map[string]any)
		if message == nil {
			continue
		}
		if content, ok := message["content"].(string); ok {
			updated, err := ApplyRegexScripts(content, scripts, RegexContext{Placement: 2, Depth: 0}, macros)
			if err != nil {
				return raw, err
			}
			message["content"] = updated
		}
		for _, key := range []string{"reasoning", "reasoning_content", "reasoningContent", "thinking", "thoughts"} {
			value, ok := message[key].(string)
			if !ok {
				continue
			}
			updated, err := ApplyRegexScripts(value, scripts, RegexContext{Placement: 6, Depth: 0}, macros)
			if err != nil {
				return raw, err
			}
			message[key] = updated
		}
	}
	return json.Marshal(envelope)
}

func reasoningText(message map[string]any) string {
	for _, key := range []string{"reasoning", "reasoning_content", "reasoningContent", "thinking", "thoughts"} {
		if value, ok := message[key].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// ExtractDreamPlot 从思维字段中提取 v4 空正文脚本要求的 dream_plot 片段。
func ExtractDreamPlot(value string) string {
	start := strings.Index(value, "<dream_plot>")
	if start < 0 {
		return ""
	}
	value = value[start:]
	if end := strings.Index(value, "</dream_plot>"); end >= 0 {
		value = value[:end+len("</dream_plot>")]
	}
	return strings.TrimSpace(value)
}
