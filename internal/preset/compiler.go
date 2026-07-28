package preset

import (
	"encoding/json"
	"fmt"
	"strings"

	"stpreset/internal/domain"
)

// CompileContext 保存一次请求的预设选择、角色和变量上下文。
type CompileContext struct {
	Kind            domain.PresetKind
	User            string
	Character       string
	ConversationID  string
	Dynamic         map[string]any
	LocalVariables  map[string]string
	GlobalVariables map[string]string
}

// CompileResult 是调用上游前的完整编译结果。
type CompileResult struct {
	Messages        []domain.ChatMessage `json:"messages"`
	LocalVariables  map[string]string    `json:"local_variables"`
	GlobalVariables map[string]string    `json:"global_variables"`
	EnabledPrompts  []string             `json:"enabled_prompts"`
	Stages          []domain.DebugStage  `json:"stages"`
}

// Compile 根据预设顺序、宏、正则和专用适配器生成上游消息。
func Compile(document domain.PresetDocument, request domain.ChatCompletionRequest, context CompileContext) (CompileResult, error) {
	requestMessagesJSON, _ := json.Marshal(request.Messages)
	macros := &MacroContext{
		User:            valueOr(context.User, "User"),
		Character:       valueOr(context.Character, "Assistant"),
		LastUserMessage: lastUserMessage(request.Messages),
		LocalVariables:  cloneMap(context.LocalVariables),
		GlobalVariables: cloneMap(context.GlobalVariables),
		Custom:          customMacros(context.Dynamic),
	}

	byID := make(map[string]domain.Prompt, len(document.Prompts))
	for _, prompt := range document.Prompts {
		byID[prompt.Identifier] = prompt
	}
	result := make([]domain.ChatMessage, 0, len(document.Prompts)+len(request.Messages))
	enabledPrompts := make([]string, 0)
	var history []domain.ChatMessage
	historyProcessed := false
	processRequestHistory := func() error {
		if historyProcessed {
			return nil
		}
		var err error
		history, err = processHistory(document, request.Messages, context.Kind, macros)
		historyProcessed = true
		return err
	}
	for _, group := range document.PromptOrder {
		for _, item := range group.Order {
			if !item.Enabled {
				continue
			}
			prompt, exists := byID[item.Identifier]
			if !exists {
				continue
			}
			enabledPrompts = append(enabledPrompts, prompt.Identifier)
			if prompt.Identifier == "chatHistory" {
				if err := processRequestHistory(); err != nil {
					return CompileResult{}, err
				}
				result = append(result, history...)
				continue
			}
			content := prompt.Content
			if prompt.Marker {
				content = markerContent(prompt.Identifier, context.Dynamic)
			}
			content = strings.TrimSpace(macros.Resolve(content))
			if content == "" {
				continue
			}
			role := prompt.Role
			if role == "" {
				role = "system"
			}
			result = append(result, domain.NewTextMessage(role, content))
		}
	}
	if !containsChatHistory(document) {
		if err := processRequestHistory(); err != nil {
			return CompileResult{}, err
		}
		result = append(result, history...)
	}
	if document.SquashSystemMessage {
		result = squashAdjacentSystemMessages(result)
	}

	processedHistoryJSON, _ := json.Marshal(history)
	compiledJSON, _ := json.Marshal(result)
	return CompileResult{
		Messages:        result,
		LocalVariables:  macros.LocalVariables,
		GlobalVariables: macros.GlobalVariables,
		EnabledPrompts:  enabledPrompts,
		Stages: []domain.DebugStage{
			{Name: "chat_history_regex", Before: requestMessagesJSON, After: processedHistoryJSON},
			{Name: "prompt_compile", Before: processedHistoryJSON, After: compiledJSON},
		},
	}, nil
}

func squashAdjacentSystemMessages(messages []domain.ChatMessage) []domain.ChatMessage {
	result := make([]domain.ChatMessage, 0, len(messages))
	for _, message := range messages {
		if message.Role != "system" || message.TextContent() == "" || len(result) == 0 || result[len(result)-1].Role != "system" || result[len(result)-1].TextContent() == "" {
			result = append(result, message)
			continue
		}
		joined := result[len(result)-1].TextContent() + "\n\n" + message.TextContent()
		result[len(result)-1] = domain.NewTextMessage("system", joined)
	}
	return result
}

func customMacros(dynamic map[string]any) map[string]string {
	aliases := map[string][]string{
		"压缩相邻消息::lora_constant": {"lora_constant", "world_info_constant"},
		"压缩相邻消息::lora_key":      {"lora_key", "world_info_keyed"},
		"压缩相邻消息::above_dx":      {"above_dx", "world_info_above"},
		"压缩相邻消息::below_dx":      {"below_dx", "world_info_below"},
	}
	result := map[string]string{}
	for macro, keys := range aliases {
		result[macro] = ""
		for _, key := range keys {
			value, exists := lookupDynamic(dynamic, key)
			if !exists {
				continue
			}
			switch typed := value.(type) {
			case string:
				result[macro] = typed
			default:
				encoded, _ := json.Marshal(typed)
				result[macro] = string(encoded)
			}
			break
		}
	}
	return result
}

func lookupDynamic(dynamic map[string]any, key string) (any, bool) {
	if value, exists := dynamic[key]; exists {
		return value, true
	}
	for _, containerKey := range []string{"dynamic", "markers", "world_info"} {
		container, exists := dynamic[containerKey].(map[string]any)
		if !exists {
			continue
		}
		if value, found := container[key]; found {
			return value, true
		}
	}
	return nil, false
}

func processHistory(document domain.PresetDocument, messages []domain.ChatMessage, kind domain.PresetKind, macros *MacroContext) ([]domain.ChatMessage, error) {
	scripts := RegexScripts(document)
	processed := make([]domain.ChatMessage, 0, len(messages))
	for index, message := range messages {
		text := message.TextContent()
		if text == "" {
			processed = append(processed, message)
			continue
		}
		placement := 2
		if message.Role == "user" {
			placement = 1
		}
		depth := len(messages) - 1 - index
		updated, err := ApplyRegexScripts(text, scripts, RegexContext{
			Placement: placement,
			Depth:     depth,
		}, macros)
		if err != nil {
			return nil, err
		}
		updated, err = ApplyRegexScripts(updated, scripts, RegexContext{
			Placement: placement,
			IsPrompt:  true,
			Depth:     depth,
		}, macros)
		if err != nil {
			return nil, err
		}
		copyMessage := message
		copyMessage.Content, _ = json.Marshal(updated)
		processed = append(processed, copyMessage)
	}
	if kind == domain.PresetKindV4 {
		processed = squashV4History(document, processed)
	}
	return processed, nil
}

func squashV4History(document domain.PresetDocument, messages []domain.ChatMessage) []domain.ChatMessage {
	settings := v4MessageSettings(document)
	if settings.Type == "" {
		return messages
	}
	nearby := make([]domain.ChatMessage, 0, len(messages))
	for _, message := range messages {
		if len(nearby) == 0 || nearby[len(nearby)-1].Role != message.Role || message.TextContent() == "" {
			nearby = append(nearby, message)
			continue
		}
		joined := nearby[len(nearby)-1].TextContent() + settings.Delimiter + message.TextContent()
		nearby[len(nearby)-1].Content, _ = json.Marshal(joined)
	}
	if settings.Type != "squash_into_one" {
		return nearby
	}

	parts := make([]string, 0, len(nearby))
	for _, message := range nearby {
		text := message.TextContent()
		switch message.Role {
		case "assistant":
			text = settings.AssistantPrefix + text + settings.AssistantSuffix
		case "system":
			text = settings.SystemPrefix + text + settings.SystemSuffix
		default:
			text = settings.UserPrefix + text + settings.UserSuffix
		}
		parts = append(parts, text)
	}
	return []domain.ChatMessage{domain.NewTextMessage(valueOr(settings.Role, "user"), strings.Join(parts, settings.Delimiter))}
}

type messageSettings struct {
	Type            string
	Role            string
	Delimiter       string
	UserPrefix      string
	UserSuffix      string
	AssistantPrefix string
	AssistantSuffix string
	SystemPrefix    string
	SystemSuffix    string
}

func v4MessageSettings(document domain.PresetDocument) messageSettings {
	extensions := decodeExtensions(document)
	for _, script := range extensions.TavernHelper.Scripts {
		if !strings.Contains(script.Name, "梦鲸思客消息处理") {
			continue
		}
		var data struct {
			Delimiter struct {
				Value string `json:"value"`
			} `json:"delimiter"`
			ChatHistory struct {
				Type            string `json:"type"`
				SquashRole      string `json:"squash_role"`
				UserPrefix      string `json:"user_prefix"`
				UserSuffix      string `json:"user_suffix"`
				AssistantPrefix string `json:"assistant_prefix"`
				AssistantSuffix string `json:"assistant_suffix"`
				SystemPrefix    string `json:"system_prefix"`
				SystemSuffix    string `json:"system_suffix"`
			} `json:"chat_history"`
		}
		if json.Unmarshal(script.Data, &data) != nil {
			return messageSettings{}
		}
		return messageSettings{
			Type:            data.ChatHistory.Type,
			Role:            data.ChatHistory.SquashRole,
			Delimiter:       valueOr(data.Delimiter.Value, "\n\n"),
			UserPrefix:      data.ChatHistory.UserPrefix,
			UserSuffix:      data.ChatHistory.UserSuffix,
			AssistantPrefix: data.ChatHistory.AssistantPrefix,
			AssistantSuffix: data.ChatHistory.AssistantSuffix,
			SystemPrefix:    data.ChatHistory.SystemPrefix,
			SystemSuffix:    data.ChatHistory.SystemSuffix,
		}
	}
	return messageSettings{}
}

func markerContent(identifier string, dynamic map[string]any) string {
	if dynamic == nil {
		return ""
	}
	aliases := map[string][]string{
		"worldInfoBefore":    {"worldInfoBefore", "world_info_before"},
		"worldInfoAfter":     {"worldInfoAfter", "world_info_after"},
		"personaDescription": {"personaDescription", "persona"},
		"charDescription":    {"charDescription", "character_description"},
		"charPersonality":    {"charPersonality", "character_personality"},
		"scenario":           {"scenario"},
		"dialogueExamples":   {"dialogueExamples", "dialogue_examples"},
	}
	for _, key := range aliases[identifier] {
		if value, exists := lookupDynamic(dynamic, key); exists {
			switch typed := value.(type) {
			case string:
				return typed
			default:
				encoded, _ := json.Marshal(typed)
				return string(encoded)
			}
		}
	}
	return ""
}

func containsChatHistory(document domain.PresetDocument) bool {
	for _, group := range document.PromptOrder {
		for _, item := range group.Order {
			if item.Identifier == "chatHistory" && item.Enabled {
				return true
			}
		}
	}
	return false
}

func lastUserMessage(messages []domain.ChatMessage) string {
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == "user" {
			return messages[index].TextContent()
		}
	}
	return ""
}

func cloneMap(input map[string]string) map[string]string {
	result := make(map[string]string, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

// ValidateCompileResult 拒绝没有任何可发送消息的编译结果。
func ValidateCompileResult(result CompileResult) error {
	if len(result.Messages) == 0 {
		return fmt.Errorf("preset compiled to an empty message list")
	}
	return nil
}
