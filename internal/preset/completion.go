package preset

import (
	"encoding/json"
	"strings"
)

// CompletionContent 返回第一个 completion choice 的文本正文。
func CompletionContent(raw []byte) (string, bool) {
	var envelope struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &envelope) != nil || len(envelope.Choices) == 0 {
		return "", false
	}
	return envelope.Choices[0].Message.Content, true
}

// ReplaceCompletionContent 替换第一个 completion choice 的正文并保留其他响应字段。
func ReplaceCompletionContent(raw []byte, content string) ([]byte, error) {
	var envelope map[string]any
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	choices, _ := envelope["choices"].([]any)
	if len(choices) == 0 {
		return raw, nil
	}
	choice, _ := choices[0].(map[string]any)
	if choice == nil {
		return raw, nil
	}
	message, _ := choice["message"].(map[string]any)
	if message == nil {
		return raw, nil
	}
	message["content"] = content
	return json.Marshal(envelope)
}

// ExtractFormatAppend 提取 v4 格式补全脚本要求的标签正文。
func ExtractFormatAppend(content string) (string, bool) {
	const startTag = "<dream_append_format>"
	const endTag = "</dream_append_format>"
	start := strings.Index(content, startTag)
	if start < 0 {
		return "", false
	}
	start += len(startTag)
	end := strings.Index(content[start:], endTag)
	if end < 0 {
		return "", false
	}
	value := strings.TrimSpace(content[start : start+end])
	return value, value != ""
}

// InsertFormatAppend 按脚本前缀位置插入格式内容；没有匹配位置时追加到正文末尾。
func InsertFormatAppend(content string, appendix string, pattern string) string {
	separator := ""
	if content != "" && !strings.HasSuffix(content, "\n") {
		separator = "\n"
	}
	if expression, err := ParseScriptRegexp(pattern); err == nil {
		matches := expression.FindAllStringIndex(content, -1)
		if len(matches) > 0 {
			index := matches[len(matches)-1][0]
			prefix := content[:index]
			if prefix != "" && !strings.HasSuffix(prefix, "\n") {
				prefix += "\n"
			}
			return prefix + appendix + "\n" + content[index:]
		}
	}
	return content + separator + appendix
}
