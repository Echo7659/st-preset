package preset

import (
	"encoding/json"
	"regexp"
	"strings"

	"stpreset/internal/domain"
)

// RuntimeOptions 是从受支持预设脚本静态迁移出的请求和响应行为。
type RuntimeOptions struct {
	StopStrings      []string                `json:"stop_strings,omitempty"`
	KimiPartialMode  bool                    `json:"kimi_partial_mode"`
	FormatCompletion FormatCompletionOptions `json:"format_completion"`
	Summary          json.RawMessage         `json:"summary,omitempty"`
}

// FormatCompletionOptions 保存 v4 格式补全脚本的当前配置。
type FormatCompletionOptions struct {
	Enabled          bool   `json:"enabled"`
	Prompt           string `json:"prompt"`
	InterceptTail    bool   `json:"intercept_tail"`
	InterceptPattern string `json:"intercept_pattern"`
	InsertPattern    string `json:"insert_pattern"`
}

// GetRuntimeOptions 返回 TG 或 v4 在请求时需要执行的专用行为。
func GetRuntimeOptions(kind domain.PresetKind, document domain.PresetDocument, settings domain.PresetSettings) RuntimeOptions {
	if kind != domain.PresetKindV4 {
		return RuntimeOptions{}
	}
	options := RuntimeOptions{}
	extensions := decodeExtensions(document)
	for _, script := range extensions.TavernHelper.Scripts {
		switch {
		case strings.Contains(script.Name, "梦鲸思客消息处理"):
			var data struct {
				StopString string `json:"stop_string"`
			}
			if json.Unmarshal(script.Data, &data) == nil {
				options.StopStrings = parseStopAlternatives(data.StopString)
			}
		case strings.Contains(script.Name, "格式补全"):
			var data struct {
				Prompt           string `json:"sleep_var_format_append"`
				InterceptEnabled bool   `json:"sleep_var_format_append_intercept_enabled"`
				InterceptTail    string `json:"sleep_var_format_append_intercept_tail"`
				InsertPrefix     string `json:"sleep_var_format_append_insert_prefix"`
			}
			if json.Unmarshal(script.Data, &data) == nil {
				options.FormatCompletion = FormatCompletionOptions{
					Enabled:          script.Enabled && data.Prompt != "",
					Prompt:           data.Prompt,
					InterceptTail:    data.InterceptEnabled,
					InterceptPattern: data.InterceptTail,
					InsertPattern:    data.InsertPrefix,
				}
			}
		}
	}
	options.KimiPartialMode = slicesContains(settings.Selections["模型适配"], "KimiK3")
	if data, err := getV4PanelData(document); err == nil {
		options.Summary = append(json.RawMessage(nil), data.Summary...)
	}
	return options
}

func parseStopAlternatives(expression string) []string {
	source, _ := splitRegex(expression)
	source = strings.TrimPrefix(source, "(?:")
	source = strings.TrimSuffix(source, ")")
	parts := splitUnescapedAlternatives(source)
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.ReplaceAll(part, `\|`, "|")
		part = strings.ReplaceAll(part, `\/`, "/")
		part = strings.ReplaceAll(part, `\\`, `\`)
		if part != "" && !strings.ContainsAny(part, "[](){}+*?^") {
			result = append(result, part)
		}
	}
	return result
}

func splitUnescapedAlternatives(source string) []string {
	parts := make([]string, 0, 2)
	start := 0
	for index := 0; index < len(source); index++ {
		if source[index] != '|' || isEscaped(source, index) {
			continue
		}
		parts = append(parts, source[start:index])
		start = index + 1
	}
	return append(parts, source[start:])
}

func slicesContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// TrimStopStrings 删除第一个预设停止标记及其后的内容。
func TrimStopStrings(content string, stops []string) string {
	cut := len(content)
	for _, stop := range stops {
		if index := strings.Index(content, stop); index >= 0 && index < cut {
			cut = index
		}
	}
	return content[:cut]
}

// ParseScriptRegexp 解析脚本中以 /pattern/flags 表示的正则。
func ParseScriptRegexp(value string) (*regexp.Regexp, error) {
	source, flags := splitRegex(value)
	prefix := ""
	for _, flag := range flags {
		if strings.ContainsRune("ims", flag) {
			prefix += string(flag)
		}
	}
	if prefix != "" {
		source = "(?" + prefix + ")" + source
	}
	return regexp.Compile(source)
}
