package preset

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dop251/goja"

	"stpreset/internal/domain"
)

// StreamRegexStrategy 定义普通 AI 输出正则的流式执行方式。
type StreamRegexStrategy string

const (
	StreamRegexDirect     StreamRegexStrategy = "direct"
	StreamRegexV4Semantic StreamRegexStrategy = "v4_semantic"
	StreamRegexBuffered   StreamRegexStrategy = "buffered_regex"
)

const (
	v4ThinkingRegexID      = "a3c9890f-685f-4a27-9118-a6c86e4b436b"
	v4ThinkingFindRegex    = `^(?!<think>)([\s\S]*\S[\s\S]*)(?:</think>|(<dream_plot>)(?=\r?\n))`
	v4ThinkingReplaceRegex = "<think>\n$1\n</think>\n$2"
)

// RegexContext 定义正则脚本当前处理位置和用途。
type RegexContext struct {
	Placement  int
	IsPrompt   bool
	IsMarkdown bool
	IsEdit     bool
	Depth      int
}

// ApplyRegexScripts 按预设顺序执行 JavaScript 兼容的正则替换。
func ApplyRegexScripts(input string, scripts []domain.RegexScript, context RegexContext, macros *MacroContext) (string, error) {
	result := input
	for _, script := range scripts {
		if !regexApplies(script, context) || result == "" {
			continue
		}
		source, flags := splitRegex(script.FindRegex)
		if source == "" {
			continue
		}
		if macros != nil {
			switch script.SubstituteRegex {
			case 1:
				source = macros.Resolve(source)
			case 2:
				source = escapeRegexMacro(macros.Resolve(source))
			}
		}

		runtime := goja.New()
		_ = runtime.Set("sourceText", result)
		_ = runtime.Set("regexSource", source)
		_ = runtime.Set("regexFlags", flags)
		_ = runtime.Set("replacementText", script.ReplaceString)
		trimValues := append([]string(nil), script.TrimStrings...)
		if macros != nil {
			for index := range trimValues {
				trimValues[index] = macros.Resolve(trimValues[index])
			}
		}
		_ = runtime.Set("trimValues", trimValues)
		_ = runtime.Set("resolveMacros", func(value string) string {
			if macros == nil {
				return value
			}
			return macros.Resolve(value)
		})
		value, err := runtime.RunString(`
(() => {
  const expression = new RegExp(regexSource, regexFlags);
  return sourceText.replace(expression, (...args) => {
    const groups = typeof args.at(-1) === 'object' && args.at(-1) !== null ? args.at(-1) : {};
    let replacement = replacementText.replace(/\{\{match\}\}/gi, '$0');
    replacement = replacement.replace(/\$(\d+)|\$<([^>]+)>/g, (_, number, groupName) => {
      let value = number ? args[Number(number)] : groups[groupName];
      if (!value) return '';
      value = String(value);
      for (const trimValue of trimValues) value = value.split(String(trimValue)).join('');
      return value;
    });
    return resolveMacros(replacement);
  });
})()
`)
		if err != nil {
			return result, fmt.Errorf("regex %q: %w", script.ScriptName, err)
		}
		result = value.String()
	}
	return result, nil
}

// ValidateRegexScripts 校验脚本标识和 ECMAScript 正则表达式。
func ValidateRegexScripts(scripts []domain.RegexScript) error {
	seen := map[string]struct{}{}
	for index, script := range scripts {
		if strings.TrimSpace(script.ID) == "" {
			return fmt.Errorf("regex %d has no id", index+1)
		}
		if _, exists := seen[script.ID]; exists {
			return fmt.Errorf("duplicate regex id %q", script.ID)
		}
		seen[script.ID] = struct{}{}
		if strings.TrimSpace(script.ScriptName) == "" {
			return fmt.Errorf("regex %d has no name", index+1)
		}
		if strings.TrimSpace(script.FindRegex) == "" {
			return fmt.Errorf("regex %q has no find expression", script.ScriptName)
		}
		source, flags := splitRegex(script.FindRegex)
		runtime := goja.New()
		_ = runtime.Set("regexSource", source)
		_ = runtime.Set("regexFlags", flags)
		if _, err := runtime.RunString(`new RegExp(regexSource, regexFlags)`); err != nil {
			return fmt.Errorf("regex %q: %w", script.ScriptName, err)
		}
	}
	return nil
}

// HasRegexForContext 返回当前上下文是否存在会执行的脚本。
func HasRegexForContext(scripts []domain.RegexScript, context RegexContext) bool {
	for _, script := range scripts {
		if regexApplies(script, context) {
			return true
		}
	}
	return false
}

// SelectStreamRegexStrategy 为当前脚本集合选择不会破坏正则语义的流式策略。
func SelectStreamRegexStrategy(scripts []domain.RegexScript) StreamRegexStrategy {
	relevant := make([]domain.RegexScript, 0)
	for _, script := range scripts {
		if regexApplies(script, RegexContext{Placement: 2, Depth: 0}) {
			relevant = append(relevant, script)
		}
	}
	if len(relevant) == 0 {
		return StreamRegexDirect
	}
	if len(relevant) == 1 && isSupportedV4ThinkingRegex(relevant[0]) {
		return StreamRegexV4Semantic
	}
	return StreamRegexBuffered
}

func isSupportedV4ThinkingRegex(script domain.RegexScript) bool {
	return script.ID == v4ThinkingRegexID &&
		script.FindRegex == v4ThinkingFindRegex &&
		script.ReplaceString == v4ThinkingReplaceRegex &&
		script.SubstituteRegex == 0 &&
		len(script.TrimStrings) == 0 &&
		slices.Contains(script.Placement, 2)
}

func regexApplies(script domain.RegexScript, context RegexContext) bool {
	if script.Disabled || script.FindRegex == "" {
		return false
	}
	if context.IsEdit && !script.RunOnEdit {
		return false
	}
	modeMatches := (script.MarkdownOnly && context.IsMarkdown) ||
		(script.PromptOnly && context.IsPrompt) ||
		(!script.MarkdownOnly && !script.PromptOnly && !context.IsMarkdown && !context.IsPrompt)
	if !modeMatches {
		return false
	}
	if script.MinDepth != nil && *script.MinDepth >= -1 && context.Depth < *script.MinDepth {
		return false
	}
	if script.MaxDepth != nil && *script.MaxDepth >= 0 && context.Depth > *script.MaxDepth {
		return false
	}
	for _, placement := range script.Placement {
		if placement == context.Placement {
			return true
		}
	}
	return false
}

func escapeRegexMacro(value string) string {
	var builder strings.Builder
	for _, character := range value {
		switch character {
		case '\n':
			builder.WriteString(`\n`)
		case '\r':
			builder.WriteString(`\r`)
		case '\t':
			builder.WriteString(`\t`)
		case '\v':
			builder.WriteString(`\v`)
		case '\f':
			builder.WriteString(`\f`)
		case 0:
			builder.WriteString(`\0`)
		default:
			if strings.ContainsRune(`.^$*+?{}[]\\/|()`, character) {
				builder.WriteByte('\\')
			}
			builder.WriteRune(character)
		}
	}
	return builder.String()
}

func splitRegex(input string) (string, string) {
	if strings.HasPrefix(input, "/") {
		for index := len(input) - 1; index > 0; index-- {
			if input[index] != '/' || isEscaped(input, index) {
				continue
			}
			return input[1:index], strings.TrimSpace(input[index+1:])
		}
	}
	return input, ""
}

func isEscaped(value string, index int) bool {
	backslashes := 0
	for cursor := index - 1; cursor >= 0 && value[cursor] == '\\'; cursor-- {
		backslashes++
	}
	return backslashes%2 == 1
}
