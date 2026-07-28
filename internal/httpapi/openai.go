package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"stpreset/internal/domain"
	"stpreset/internal/ids"
	"stpreset/internal/preset"
	"stpreset/internal/store"
)

func (server *Server) listModels(writer http.ResponseWriter, request *http.Request) {
	items, err := server.store.ListUpstreams(request.Context())
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	models := make([]map[string]any, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		if !item.Enabled {
			continue
		}
		if item.ExposeAllModels {
			for _, discovered := range item.Models {
				if discovered.ID == "" || seen[discovered.ID] {
					continue
				}
				seen[discovered.ID] = true
				owner := discovered.OwnedBy
				if owner == "" {
					owner = item.Name
				}
				models = append(models, map[string]any{
					"id": discovered.ID, "object": "model", "created": item.UpdatedAt.Unix(), "owned_by": owner,
					"preset_id": item.PresetID, "upstream_id": item.ID,
				})
			}
			continue
		}
		if item.ModelAlias != "" && !seen[item.ModelAlias] {
			seen[item.ModelAlias] = true
			models = append(models, map[string]any{
				"id": item.ModelAlias, "object": "model", "created": item.CreatedAt.Unix(), "owned_by": "st-preset",
				"preset_id": item.PresetID, "upstream_id": item.ID,
			})
		}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"object": "list", "data": models})
}

func (server *Server) chatCompletions(writer http.ResponseWriter, request *http.Request) {
	startedAt := time.Now()
	rawRequest, err := io.ReadAll(io.LimitReader(request.Body, 32<<20))
	if err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	var input domain.ChatCompletionRequest
	var payload map[string]json.RawMessage
	if json.Unmarshal(rawRequest, &input) != nil || json.Unmarshal(rawRequest, &payload) != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", "请求正文不是有效 JSON")
		return
	}
	if input.Model == "" || len(input.Messages) == 0 {
		writeError(writer, http.StatusBadRequest, "invalid_request", "model 和 messages 不能为空")
		return
	}

	configuration, err := server.store.GetUpstreamByAlias(request.Context(), input.Model)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(writer, http.StatusNotFound, "model_not_found", "没有找到已启用的上游模型别名")
			return
		}
		writeStoreError(writer, err)
		return
	}
	record, err := server.resolvePreset(request, input, configuration.PresetID)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	document, settings, err := preset.DecodeDocument(record)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "invalid_preset", err.Error())
		return
	}

	conversationID := strings.TrimSpace(request.Header.Get("X-Conversation-ID"))
	localVariables := map[string]string{}
	globalVariables := map[string]string{}
	if conversationID != "" {
		stored, loadErr := server.store.GetVariables(request.Context(), "conversation", conversationID)
		if loadErr != nil {
			writeStoreError(writer, loadErr)
			return
		}
		mergeStrings(localVariables, stored)
	}
	storedGlobals, err := server.store.GetVariables(request.Context(), "preset", record.ID)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	mergeStrings(globalVariables, storedGlobals)
	mergeStrings(localVariables, settings.Variables)
	mergeStrings(globalVariables, settings.Variables)

	compileContext := preset.CompileContext{
		Kind: record.Kind, User: "User", Character: "Assistant", ConversationID: conversationID,
		Dynamic: input.PresetContext, LocalVariables: localVariables, GlobalVariables: globalVariables,
	}
	if value, ok := input.PresetContext["user"].(string); ok {
		compileContext.User = value
	}
	if value, ok := input.PresetContext["character"].(string); ok {
		compileContext.Character = value
	}
	compiled, err := preset.Compile(document, input, compileContext)
	if err == nil {
		err = preset.ValidateCompileResult(compiled)
	}
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "compile_failed", err.Error())
		server.saveDebug(request, debugInput{record, input.Model, conversationID, rawRequest, compiled.Stages, 0, err.Error(), startedAt})
		return
	}

	options := preset.GetRuntimeOptions(record.Kind, document, settings)
	scripts := preset.RegexScripts(document)
	responseMacros := &preset.MacroContext{
		User: compileContext.User, Character: compileContext.Character, LastUserMessage: lastUserMessageForRegex(input.Messages),
		LocalVariables: cloneStrings(compiled.LocalVariables), GlobalVariables: cloneStrings(compiled.GlobalVariables), Custom: map[string]string{},
	}
	if options.KimiPartialMode {
		applyKimiPartial(compiled.Messages, payload)
	}
	formatCompletion := contextBool(input.PresetContext, "format_completion") && options.FormatCompletion.Enabled
	if formatCompletion && input.Stream {
		writeError(writer, http.StatusBadRequest, "stream_not_supported", "请求格式补全时不能同时设置 stream=true")
		return
	}
	if formatCompletion {
		setJSON(payload, "stream", false)
	}
	effectiveStream := input.Stream
	compiledPayload, err := buildUpstreamPayload(payload, input, document, configuration, compiled.Messages)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "compile_failed", err.Error())
		return
	}
	compiled.Stages = append(compiled.Stages, domain.DebugStage{Name: "upstream_request", After: compiledPayload})
	if conversationID != "" {
		if err := server.store.SaveVariables(request.Context(), "conversation", conversationID, compiled.LocalVariables); err != nil {
			writeStoreError(writer, err)
			return
		}
	}
	if err := server.store.SaveVariables(request.Context(), "preset", record.ID, compiled.GlobalVariables); err != nil {
		writeStoreError(writer, err)
		return
	}

	response, err := server.upstream.Send(request.Context(), configuration, compiledPayload)
	if err != nil {
		writeError(writer, http.StatusBadGateway, "upstream_error", err.Error())
		server.saveDebug(request, debugInput{record, input.Model, conversationID, rawRequest, compiled.Stages, 0, err.Error(), startedAt})
		return
	}
	defer response.Body.Close()

	if effectiveStream && response.StatusCode >= 200 && response.StatusCode < 300 {
		streamStrategy := preset.SelectStreamRegexStrategy(scripts)
		compiled.Stages = append(compiled.Stages, domain.DebugStage{Name: "stream_strategy", Note: string(streamStrategy)})
		server.proxyStream(writer, response.Body, options.StopStrings, record.Kind == domain.PresetKindV4, scripts, responseMacros, streamStrategy)
		server.saveDebug(request, debugInput{record, input.Model, conversationID, rawRequest, compiled.Stages, response.StatusCode, "", startedAt})
		return
	}
	body, readErr := io.ReadAll(response.Body)
	if readErr != nil {
		writeError(writer, http.StatusBadGateway, "upstream_error", readErr.Error())
		return
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		processed, processErr := preset.ProcessCompletionResponse(record.Kind, body, options)
		if processErr == nil {
			body = processed
		}
		if formatCompletion {
			body, compiled.Stages = server.completeV4Format(request, configuration, payload, compiled.Messages, body, options, compiled.Stages)
		}
		beforeRegex := append([]byte(nil), body...)
		body, processErr = preset.ApplyCompletionRegex(body, scripts, responseMacros)
		if processErr != nil {
			writeError(writer, http.StatusInternalServerError, "regex_execution_failed", processErr.Error())
			server.saveDebug(request, debugInput{record, input.Model, conversationID, rawRequest, compiled.Stages, response.StatusCode, processErr.Error(), startedAt})
			return
		}
		compiled.Stages = append(compiled.Stages, domain.DebugStage{Name: "completion_regex", Before: beforeRegex, After: body})
	}
	copyResponseHeaders(writer.Header(), response.Header)
	writer.WriteHeader(response.StatusCode)
	_, _ = writer.Write(body)
	server.saveDebug(request, debugInput{record, input.Model, conversationID, rawRequest, compiled.Stages, response.StatusCode, "", startedAt})
}

func contextBool(values map[string]any, key string) bool {
	value, _ := values[key].(bool)
	return value
}

func (server *Server) completeV4Format(request *http.Request, configuration domain.Upstream, basePayload map[string]json.RawMessage, messages []domain.ChatMessage, firstResponse []byte, options preset.RuntimeOptions, stages []domain.DebugStage) ([]byte, []domain.DebugStage) {
	firstContent, exists := preset.CompletionContent(firstResponse)
	if !exists || strings.TrimSpace(firstContent) == "" {
		return firstResponse, append(stages, domain.DebugStage{Name: "format_completion", Note: "第一次响应没有可补全正文"})
	}
	secondMessages := append([]domain.ChatMessage(nil), messages...)
	if len(secondMessages) > 0 && secondMessages[len(secondMessages)-1].Role == "assistant" {
		prefill := secondMessages[len(secondMessages)-1].TextContent()
		secondMessages[len(secondMessages)-1] = domain.NewTextMessage("assistant", prefill+firstContent)
	} else {
		secondMessages = append(secondMessages, domain.NewTextMessage("assistant", firstContent))
	}
	secondMessages = append(secondMessages, domain.NewTextMessage("user", options.FormatCompletion.Prompt))
	secondPayload := make(map[string]json.RawMessage, len(basePayload))
	for key, value := range basePayload {
		secondPayload[key] = append(json.RawMessage(nil), value...)
	}
	setJSON(secondPayload, "messages", secondMessages)
	setJSON(secondPayload, "stream", false)
	rawPayload, _ := json.Marshal(secondPayload)
	stage := domain.DebugStage{Name: "format_completion", Before: rawPayload}

	response, err := server.upstream.Send(request.Context(), configuration, rawPayload)
	if err != nil {
		stage.Note = err.Error()
		return firstResponse, append(stages, stage)
	}
	defer response.Body.Close()
	secondBody, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode < 200 || response.StatusCode >= 300 {
		stage.After = secondBody
		stage.Note = fmt.Sprintf("格式补全上游返回 HTTP %d", response.StatusCode)
		return firstResponse, append(stages, stage)
	}
	processed, processErr := preset.ProcessCompletionResponse(domain.PresetKindV4, secondBody, options)
	if processErr == nil {
		secondBody = processed
	}
	stage.After = secondBody
	secondContent, exists := preset.CompletionContent(secondBody)
	if !exists {
		stage.Note = "格式补全响应没有正文"
		return firstResponse, append(stages, stage)
	}
	appendix, exists := preset.ExtractFormatAppend(secondContent)
	if !exists {
		stage.Note = "没有找到 dream_append_format 标签"
		return firstResponse, append(stages, stage)
	}
	merged := preset.InsertFormatAppend(firstContent, appendix, options.FormatCompletion.InsertPattern)
	result, err := preset.ReplaceCompletionContent(firstResponse, merged)
	if err != nil {
		stage.Note = err.Error()
		return firstResponse, append(stages, stage)
	}
	return result, append(stages, stage)
}

func (server *Server) resolvePreset(request *http.Request, input domain.ChatCompletionRequest, boundPresetID string) (domain.PresetRecord, error) {
	id := strings.TrimSpace(request.Header.Get("X-Preset-ID"))
	if value, ok := input.PresetContext["preset_id"].(string); ok && id == "" {
		id = value
	}
	if id != "" {
		return server.store.GetPreset(request.Context(), id)
	}
	if boundPresetID != "" {
		return server.store.GetPreset(request.Context(), boundPresetID)
	}
	return server.store.GetActivePreset(request.Context())
}

func buildUpstreamPayload(payload map[string]json.RawMessage, input domain.ChatCompletionRequest, document domain.PresetDocument, configuration domain.Upstream, messages []domain.ChatMessage) ([]byte, error) {
	delete(payload, "preset_context")
	setJSON(payload, "model", configuration.UpstreamModel)
	setJSON(payload, "messages", messages)
	applyDefault(payload, "temperature", document.Temperature)
	applyDefault(payload, "top_p", document.TopP)
	applyDefault(payload, "frequency_penalty", document.FrequencyPenalty)
	applyDefault(payload, "presence_penalty", document.PresencePenalty)
	applyDefault(payload, "seed", nonNegativeInt64(document.Seed))
	applyDefault(payload, "n", document.N)
	applyDefault(payload, "max_tokens", document.OpenAIMaxTokens)
	applyDefault(payload, "reasoning_effort", nonEmptyPointer(document.ReasoningEffort))
	applyDefault(payload, "verbosity", nonEmptyPointer(document.Verbosity))
	applyDefault(payload, "top_k", positiveFloat(document.TopK))
	applyDefault(payload, "top_a", positiveFloat(document.TopA))
	applyDefault(payload, "min_p", positiveFloat(document.MinP))
	applyDefault(payload, "repetition_penalty", nonDefaultPenalty(document.RepetitionPenalty))
	return json.Marshal(payload)
}

func applyDefault[T any](payload map[string]json.RawMessage, key string, value *T) {
	if _, exists := payload[key]; !exists && value != nil {
		setJSON(payload, key, *value)
	}
}

func setJSON(payload map[string]json.RawMessage, key string, value any) {
	encoded, _ := json.Marshal(value)
	payload[key] = encoded
}

func nonEmptyPointer(value string) *string {
	if value == "" || value == "auto" {
		return nil
	}
	return &value
}

func nonNegativeInt64(value *int64) *int64 {
	if value == nil || *value < 0 {
		return nil
	}
	return value
}

func positiveFloat(value *float64) *float64 {
	if value == nil || *value <= 0 {
		return nil
	}
	return value
}

func nonDefaultPenalty(value *float64) *float64 {
	if value == nil || *value <= 0 || *value == 1 {
		return nil
	}
	return value
}

func applyKimiPartial(messages []domain.ChatMessage, payload map[string]json.RawMessage) {
	if len(messages) == 0 || hasNonEmptyJSON(payload["tools"]) || hasStructuredResponseFormat(payload["response_format"]) {
		return
	}
	for _, message := range messages {
		if message.Role == "tool" || hasNonEmptyJSON(message.ToolCalls) {
			return
		}
	}
	last := &messages[len(messages)-1]
	if last.Role == "assistant" && last.TextContent() != "" {
		last.Partial = true
	}
}

func hasStructuredResponseFormat(raw json.RawMessage) bool {
	var format struct {
		Type       string         `json:"type"`
		JSONSchema map[string]any `json:"json_schema"`
	}
	if json.Unmarshal(raw, &format) != nil {
		return false
	}
	return format.Type == "json_object" || format.Type == "json_schema" || len(format.JSONSchema) > 0
}

func hasNonEmptyJSON(raw json.RawMessage) bool {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return false
	}
	var array []any
	if json.Unmarshal(raw, &array) == nil {
		return len(array) > 0
	}
	var object map[string]any
	if json.Unmarshal(raw, &object) == nil {
		return len(object) > 0
	}
	return true
}

func copyResponseHeaders(destination http.Header, source http.Header) {
	for _, key := range []string{"Content-Type", "Cache-Control", "X-Request-ID"} {
		if value := source.Get(key); value != "" {
			destination.Set(key, value)
		}
	}
	if destination.Get("Content-Type") == "" {
		destination.Set("Content-Type", "application/json")
	}
}

func (server *Server) proxyStream(writer http.ResponseWriter, body io.Reader, stops []string, extractReasoning bool, scripts []domain.RegexScript, macros *preset.MacroContext, strategy preset.StreamRegexStrategy) {
	switch strategy {
	case preset.StreamRegexV4Semantic:
		server.proxyV4SemanticStream(writer, body, stops, extractReasoning, scripts, macros)
		return
	case preset.StreamRegexBuffered:
		server.proxyBufferedRegexStream(writer, body, stops, extractReasoning, scripts, macros)
		return
	}
	server.proxyDirectStream(writer, body, stops, extractReasoning)
}

func (server *Server) proxyDirectStream(writer http.ResponseWriter, body io.Reader, stops []string, extractReasoning bool) {
	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Connection", "keep-alive")
	writer.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := writer.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64<<10), 2<<20)
	pending := ""
	reasoning := ""
	contentSeen := false
	keepTail := longestStop(stops) - 1
	if keepTail < 0 {
		keepTail = 0
	}
	var lastContentEvent map[string]any
	var lastEvent map[string]any
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			writeSSELine(writer, flusher, line)
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			if pending != "" && lastContentEvent != nil {
				setStreamDeltaContent(lastContentEvent, pending)
				clearStreamReasoning(lastContentEvent)
				writeSSEEvent(writer, flusher, lastContentEvent)
				pending = ""
			}
			if extractReasoning && !contentSeen && lastEvent != nil {
				if extracted := preset.ExtractDreamPlot(reasoning); extracted != "" {
					setStreamDeltaContent(lastEvent, extracted)
					clearStreamReasoning(lastEvent)
					writeSSEEvent(writer, flusher, lastEvent)
				}
			}
			writeSSELine(writer, flusher, "data: [DONE]")
			return
		}
		var event map[string]any
		if json.Unmarshal([]byte(data), &event) == nil {
			lastEvent = cloneEvent(event)
			clearStreamReasoning(lastEvent)
			chunk := streamDeltaContent(event)
			if chunk != "" {
				contentSeen = true
				lastContentEvent = cloneEvent(event)
				clearStreamReasoning(lastContentEvent)
				pending += chunk
				trimmed := preset.TrimStopStrings(pending, stops)
				if len(trimmed) < len(pending) {
					setStreamDeltaContent(event, trimmed)
					clearStreamReasoning(event)
					writeSSEEvent(writer, flusher, event)
					writeSSELine(writer, flusher, "data: [DONE]")
					return
				}
				safeLength := safeStreamPrefixLength(pending, keepTail)
				setStreamDeltaContent(event, pending[:safeLength])
				clearStreamReasoning(event)
				pending = pending[safeLength:]
				writeSSEEvent(writer, flusher, event)
				continue
			}
			if extractReasoning && !contentSeen {
				reasoning += streamDeltaReasoning(event)
			}
			if streamFinished(event) && pending != "" {
				setStreamDeltaContent(event, pending)
				pending = ""
			} else if streamFinished(event) && extractReasoning && !contentSeen {
				if extracted := preset.ExtractDreamPlot(reasoning); extracted != "" {
					setStreamDeltaContent(event, extracted)
					contentSeen = true
				}
			}
			clearStreamReasoning(event)
			writeSSEEvent(writer, flusher, event)
			continue
		}
		writeSSELine(writer, flusher, line)
	}
	if pending != "" && lastContentEvent != nil {
		setStreamDeltaContent(lastContentEvent, pending)
		clearStreamReasoning(lastContentEvent)
		writeSSEEvent(writer, flusher, lastContentEvent)
	}
}

func (server *Server) proxyV4SemanticStream(writer http.ResponseWriter, body io.Reader, stops []string, extractReasoning bool, scripts []domain.RegexScript, macros *preset.MacroContext) {
	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Connection", "keep-alive")
	writer.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := writer.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	waitingForBody := true
	waitingContent := ""
	pending := ""
	reasoning := ""
	keepTail := longestStop(stops) - 1
	if keepTail < 0 {
		keepTail = 0
	}
	var lastContentEvent map[string]any
	var lastEvent map[string]any

	emitBodyChunk := func(template map[string]any, chunk string) bool {
		if template == nil || chunk == "" {
			return false
		}
		pending += chunk
		trimmed := preset.TrimStopStrings(pending, stops)
		if len(trimmed) < len(pending) {
			event := cloneEvent(template)
			setOrDeleteStreamDeltaContent(event, trimmed)
			clearStreamReasoning(event)
			clearStreamFinish(event)
			if streamEventHasDelta(event) {
				writeSSEEvent(writer, flusher, event)
			}
			pending = ""
			writeSSELine(writer, flusher, "data: [DONE]")
			return true
		}
		safeLength := safeStreamPrefixLength(pending, keepTail)
		event := cloneEvent(template)
		setOrDeleteStreamDeltaContent(event, pending[:safeLength])
		clearStreamReasoning(event)
		clearStreamFinish(event)
		pending = pending[safeLength:]
		if streamEventHasDelta(event) {
			writeSSEEvent(writer, flusher, event)
		}
		return false
	}

	finalizeContent := func(template map[string]any) error {
		if template == nil {
			waitingForBody = false
			waitingContent = ""
			pending = ""
			return nil
		}
		if waitingForBody {
			content := waitingContent
			if extractReasoning && strings.TrimSpace(content) == "" {
				content = preset.ExtractDreamPlot(reasoning)
			}
			var err error
			content, err = preset.ApplyRegexScripts(content, scripts, preset.RegexContext{Placement: 2, Depth: 0}, macros)
			if err != nil {
				return err
			}
			content = preset.TrimStopStrings(content, stops)
			if content != "" {
				event := cloneEvent(template)
				setStreamDeltaText(event, content, "", "")
				clearStreamFinish(event)
				writeSSEEvent(writer, flusher, event)
			}
			waitingForBody = false
			waitingContent = ""
			pending = ""
			return nil
		}
		if pending != "" {
			content := preset.TrimStopStrings(pending, stops)
			if content != "" {
				event := cloneEvent(template)
				setStreamDeltaText(event, content, "", "")
				clearStreamFinish(event)
				writeSSEEvent(writer, flusher, event)
			}
			pending = ""
		}
		return nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			writeSSELine(writer, flusher, line)
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			template := lastContentEvent
			if template == nil {
				template = lastEvent
			}
			if err := finalizeContent(template); err != nil {
				writeSSEError(writer, flusher, err)
				return
			}
			writeSSELine(writer, flusher, "data: [DONE]")
			return
		}

		var event map[string]any
		if json.Unmarshal([]byte(data), &event) != nil {
			continue
		}
		reasoning += streamDeltaReasoning(event)
		chunk := streamDeltaContent(event)
		clearStreamReasoning(event)
		lastEvent = cloneEvent(event)

		if chunk != "" {
			lastContentEvent = cloneEvent(event)
			if waitingForBody {
				waitingContent += chunk
				if start, found := v4StreamBodyBoundary(waitingContent); found {
					bodyContent := waitingContent[start:]
					waitingContent = ""
					waitingForBody = false
					if emitBodyChunk(event, bodyContent) {
						return
					}
				} else {
					deleteStreamDeltaContent(event)
					if !streamFinished(event) && streamEventHasDelta(event) {
						writeSSEEvent(writer, flusher, event)
					}
				}
			} else if emitBodyChunk(event, chunk) {
				return
			}
		}

		if streamFinished(event) {
			template := lastContentEvent
			if template == nil {
				template = event
			}
			if err := finalizeContent(template); err != nil {
				writeSSEError(writer, flusher, err)
				return
			}
			deleteStreamDeltaContent(event)
			clearStreamReasoning(event)
			writeSSEEvent(writer, flusher, event)
			continue
		}
		if chunk == "" && streamEventHasDelta(event) {
			writeSSEEvent(writer, flusher, event)
		}
	}

	template := lastContentEvent
	if template == nil {
		template = lastEvent
	}
	if err := finalizeContent(template); err != nil {
		writeSSEError(writer, flusher, err)
	}
}

func (server *Server) proxyBufferedRegexStream(writer http.ResponseWriter, body io.Reader, stops []string, extractReasoning bool, scripts []domain.RegexScript, macros *preset.MacroContext) {
	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Connection", "keep-alive")
	writer.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := writer.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	events := make([]map[string]any, 0)
	content := ""
	reasoning := ""
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var event map[string]any
		if json.Unmarshal([]byte(data), &event) != nil {
			continue
		}
		events = append(events, event)
		content += streamDeltaContent(event)
		if value := streamDeltaReasoning(event); value != "" {
			reasoning += value
		}
	}
	content = preset.TrimStopStrings(content, stops)
	if extractReasoning && strings.TrimSpace(content) == "" {
		content = preset.ExtractDreamPlot(reasoning)
	}
	var err error
	content, err = preset.ApplyRegexScripts(content, scripts, preset.RegexContext{Placement: 2, Depth: 0}, macros)
	if err != nil {
		writeSSEError(writer, flusher, err)
		return
	}
	var contentTemplate map[string]any
	finishEvents := make([]map[string]any, 0, 1)
	for _, original := range events {
		event := cloneEvent(original)
		if contentTemplate == nil && (streamDeltaContent(event) != "" || streamDeltaReasoning(event) != "") {
			contentTemplate = cloneEvent(event)
			clearStreamReasoning(contentTemplate)
		}
		stripStreamText(event)
		if streamFinished(event) {
			finishEvents = append(finishEvents, event)
			continue
		}
		if streamEventHasDelta(event) {
			writeSSEEvent(writer, flusher, event)
		}
	}
	if contentTemplate == nil && len(events) > 0 {
		contentTemplate = cloneEvent(events[0])
	}
	if contentTemplate != nil && content != "" {
		setStreamDeltaText(contentTemplate, content, "", "")
		clearStreamFinish(contentTemplate)
		writeSSEEvent(writer, flusher, contentTemplate)
	}
	for _, event := range finishEvents {
		writeSSEEvent(writer, flusher, event)
	}
	writeSSELine(writer, flusher, "data: [DONE]")
}

func writeSSEError(writer io.Writer, flusher http.Flusher, err error) {
	raw, _ := json.Marshal(errorEnvelope{Error: apiError{Message: err.Error(), Type: "invalid_request_error", Code: "regex_execution_failed"}})
	_, _ = fmt.Fprintf(writer, "data: %s\n\ndata: [DONE]\n\n", raw)
	if flusher != nil {
		flusher.Flush()
	}
}

func safeStreamPrefixLength(value string, keepTail int) int {
	length := len(value) - keepTail
	if length <= 0 {
		return 0
	}
	for length > 0 && length < len(value) && value[length]&0xc0 == 0x80 {
		length--
	}
	return length
}

func longestStop(stops []string) int {
	longest := 0
	for _, stop := range stops {
		if len(stop) > longest {
			longest = len(stop)
		}
	}
	return longest
}

func cloneEvent(event map[string]any) map[string]any {
	raw, _ := json.Marshal(event)
	var clone map[string]any
	_ = json.Unmarshal(raw, &clone)
	return clone
}

func streamFinished(event map[string]any) bool {
	choices, _ := event["choices"].([]any)
	for _, value := range choices {
		choice, _ := value.(map[string]any)
		if choice["finish_reason"] != nil {
			return true
		}
	}
	return false
}

func writeSSEEvent(writer io.Writer, flusher http.Flusher, event map[string]any) {
	raw, _ := json.Marshal(event)
	_, _ = fmt.Fprintf(writer, "data: %s\n\n", raw)
	if flusher != nil {
		flusher.Flush()
	}
}

func writeSSELine(writer io.Writer, flusher http.Flusher, line string) {
	_, _ = fmt.Fprintf(writer, "%s\n\n", line)
	if flusher != nil {
		flusher.Flush()
	}
}

func streamDeltaContent(event map[string]any) string {
	choices, _ := event["choices"].([]any)
	if len(choices) == 0 {
		return ""
	}
	choice, _ := choices[0].(map[string]any)
	delta, _ := choice["delta"].(map[string]any)
	value, _ := delta["content"].(string)
	return value
}

func streamDeltaReasoning(event map[string]any) string {
	value, _ := streamDeltaReasoningWithKey(event)
	return value
}

func streamDeltaReasoningWithKey(event map[string]any) (string, string) {
	choices, _ := event["choices"].([]any)
	if len(choices) == 0 {
		return "", ""
	}
	choice, _ := choices[0].(map[string]any)
	delta, _ := choice["delta"].(map[string]any)
	for _, key := range []string{"reasoning", "reasoning_content", "reasoningContent", "thinking", "thoughts"} {
		if value, ok := delta[key].(string); ok {
			return value, key
		}
	}
	return "", ""
}

func setStreamDeltaContent(event map[string]any, content string) {
	choices, _ := event["choices"].([]any)
	if len(choices) == 0 {
		return
	}
	choice, _ := choices[0].(map[string]any)
	if choice == nil {
		return
	}
	delta, _ := choice["delta"].(map[string]any)
	if delta == nil {
		delta = map[string]any{}
		choice["delta"] = delta
	}
	delta["content"] = content
}

func setOrDeleteStreamDeltaContent(event map[string]any, content string) {
	if content == "" {
		deleteStreamDeltaContent(event)
		return
	}
	setStreamDeltaContent(event, content)
}

func deleteStreamDeltaContent(event map[string]any) {
	choices, _ := event["choices"].([]any)
	for _, value := range choices {
		choice, _ := value.(map[string]any)
		delta, _ := choice["delta"].(map[string]any)
		if delta != nil {
			delete(delta, "content")
		}
	}
}

func clearStreamReasoning(event map[string]any) {
	choices, _ := event["choices"].([]any)
	for _, value := range choices {
		choice, _ := value.(map[string]any)
		delta, _ := choice["delta"].(map[string]any)
		if delta == nil {
			continue
		}
		for _, key := range []string{"reasoning", "reasoning_content", "reasoningContent", "thinking", "thoughts"} {
			delete(delta, key)
		}
	}
}

func stripStreamText(event map[string]any) {
	choices, _ := event["choices"].([]any)
	for _, value := range choices {
		choice, _ := value.(map[string]any)
		delta, _ := choice["delta"].(map[string]any)
		if delta == nil {
			continue
		}
		delete(delta, "content")
		for _, key := range []string{"reasoning", "reasoning_content", "reasoningContent", "thinking", "thoughts"} {
			delete(delta, key)
		}
	}
}

func v4StreamBodyBoundary(value string) (int, bool) {
	start := len(value) - len(strings.TrimLeft(value, "\ufeff \t\r\n"))
	trimmed := value[start:]
	if strings.HasPrefix(trimmed, "<?xml") || strings.HasPrefix(trimmed, "<dream_plot>") || strings.HasPrefix(trimmed, "<dream_body>") {
		return start, true
	}

	boundary := -1
	if index := strings.Index(value, "</think>"); index >= 0 {
		boundary = index + len("</think>")
	}
	for _, marker := range []string{"<dream_plot>", "<dream_body>"} {
		if index := xmlLineMarkerIndex(value, marker); index >= 0 && (boundary < 0 || index < boundary) {
			boundary = index
		}
	}
	return boundary, boundary >= 0
}

func xmlLineMarkerIndex(value string, marker string) int {
	searchFrom := 0
	for searchFrom < len(value) {
		relative := strings.Index(value[searchFrom:], marker)
		if relative < 0 {
			return -1
		}
		index := searchFrom + relative
		if index == 0 || value[index-1] == '\n' || value[index-1] == '\r' {
			return index
		}
		searchFrom = index + len(marker)
	}
	return -1
}

func streamEventHasDelta(event map[string]any) bool {
	choices, _ := event["choices"].([]any)
	if len(choices) == 0 {
		return len(event) > 0
	}
	for _, value := range choices {
		choice, _ := value.(map[string]any)
		delta, _ := choice["delta"].(map[string]any)
		if len(delta) > 0 {
			return true
		}
	}
	return false
}

func setStreamDeltaText(event map[string]any, content string, reasoningKey string, reasoning string) {
	choices, _ := event["choices"].([]any)
	if len(choices) == 0 {
		return
	}
	choice, _ := choices[0].(map[string]any)
	delta, _ := choice["delta"].(map[string]any)
	if delta == nil {
		delta = map[string]any{}
		choice["delta"] = delta
	}
	for key := range delta {
		delete(delta, key)
	}
	delta["role"] = "assistant"
	if content != "" {
		delta["content"] = content
	}
	if reasoning != "" && reasoningKey != "" {
		delta[reasoningKey] = reasoning
	}
}

func clearStreamFinish(event map[string]any) {
	choices, _ := event["choices"].([]any)
	for _, value := range choices {
		choice, _ := value.(map[string]any)
		choice["finish_reason"] = nil
	}
}

type debugInput struct {
	record         domain.PresetRecord
	model          string
	conversationID string
	request        []byte
	stages         []domain.DebugStage
	status         int
	errorMessage   string
	startedAt      time.Time
}

func (server *Server) saveDebug(request *http.Request, input debugInput) {
	record := domain.DebugRecord{
		ID: ids.New("request"), PresetID: input.record.ID, PresetRevision: input.record.Revision,
		Model: input.model, ConversationID: input.conversationID, RequestJSON: append(json.RawMessage(nil), input.request...),
		Stages: input.stages, UpstreamStatus: input.status, Error: input.errorMessage,
		DurationMS: time.Since(input.startedAt).Milliseconds(), CreatedAt: time.Now(),
	}
	if err := server.store.SaveDebugRecord(context.WithoutCancel(request.Context()), record); err != nil {
		server.logger.Error("保存调试记录失败", "error", err)
	}
}

func cloneStrings(input map[string]string) map[string]string {
	result := make(map[string]string, len(input))
	mergeStrings(result, input)
	return result
}

func mergeStrings(destination map[string]string, source map[string]string) {
	for key, value := range source {
		destination[key] = value
	}
}

func lastUserMessageForRegex(messages []domain.ChatMessage) string {
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == "user" {
			return messages[index].TextContent()
		}
	}
	return ""
}
