package preset

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
)

var commentMacro = regexp.MustCompile(`(?s)\{\{//.*?\}\}`)

// MacroContext 保存一次编译内可读写的预设上下文。
type MacroContext struct {
	User            string
	Character       string
	LastUserMessage string
	LocalVariables  map[string]string
	GlobalVariables map[string]string
	Custom          map[string]string
}

// Resolve 按从内到外、从左到右的顺序展开宏并执行变量副作用。
func (context *MacroContext) Resolve(input string) string {
	if context.LocalVariables == nil {
		context.LocalVariables = map[string]string{}
	}
	if context.GlobalVariables == nil {
		context.GlobalVariables = map[string]string{}
	}

	result := commentMacro.ReplaceAllString(input, "")
	unknown := make([]string, 0)
	for iteration := 0; iteration < 10000; iteration++ {
		closeIndex := strings.Index(result, "}}")
		if closeIndex < 0 {
			break
		}
		openIndex := strings.LastIndex(result[:closeIndex], "{{")
		if openIndex < 0 {
			break
		}
		original := result[openIndex : closeIndex+2]
		body := result[openIndex+2 : closeIndex]
		replacement, known := context.evaluateMacro(body)
		if !known {
			token := fmt.Sprintf("\x00STPRESET_UNKNOWN_%d\x00", len(unknown))
			unknown = append(unknown, original)
			replacement = token
		}
		result = result[:openIndex] + replacement + result[closeIndex+2:]
	}
	for index, original := range unknown {
		result = strings.ReplaceAll(result, fmt.Sprintf("\x00STPRESET_UNKNOWN_%d\x00", index), original)
	}
	return result
}

func (context *MacroContext) evaluateMacro(body string) (string, bool) {
	trimmed := strings.TrimSpace(body)
	lower := strings.ToLower(trimmed)
	switch lower {
	case "user":
		return context.User, true
	case "char", "charifnotgroup":
		return context.Character, true
	case "lastusermessage":
		return context.LastUserMessage, true
	case "模拟内容":
		return strconv.FormatUint(rand.Uint64(), 10), true
	}
	if value, exists := context.Custom[trimmed]; exists {
		return value, true
	}

	prefix, remainder, exists := strings.Cut(trimmed, "::")
	if !exists {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(prefix)) {
	case "random":
		choices := strings.Split(remainder, "::")
		if len(choices) == 1 && strings.Contains(remainder, ",") {
			choices = strings.Split(remainder, ",")
		}
		if len(choices) == 0 {
			return "", true
		}
		return choices[rand.IntN(len(choices))], true
	case "getvar":
		return context.LocalVariables[strings.TrimSpace(remainder)], true
	case "getglobalvar":
		return context.GlobalVariables[strings.TrimSpace(remainder)], true
	case "setvar":
		name, value, hasValue := strings.Cut(remainder, "::")
		if !hasValue {
			return "", false
		}
		context.LocalVariables[strings.TrimSpace(name)] = value
		return "", true
	case "addvar":
		name, value, hasValue := strings.Cut(remainder, "::")
		if !hasValue {
			return "", false
		}
		name = strings.TrimSpace(name)
		context.LocalVariables[name] = addVariable(context.LocalVariables[name], value)
		return "", true
	}
	return "", false
}

func addVariable(current string, addition string) string {
	currentNumber, currentErr := strconv.ParseFloat(strings.TrimSpace(current), 64)
	additionNumber, additionErr := strconv.ParseFloat(strings.TrimSpace(addition), 64)
	if currentErr == nil && additionErr == nil {
		result := currentNumber + additionNumber
		if result == float64(int64(result)) {
			return fmt.Sprintf("%d", int64(result))
		}
		return strconv.FormatFloat(result, 'f', -1, 64)
	}
	return current + addition
}
