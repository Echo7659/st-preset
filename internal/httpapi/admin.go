package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"stpreset/internal/domain"
	"stpreset/internal/ids"
	"stpreset/internal/preset"
)

type presetDetail struct {
	domain.PresetRecord
	Document     domain.PresetDocument  `json:"document"`
	Settings     domain.PresetSettings  `json:"settings"`
	Panel        domain.PanelDefinition `json:"panel"`
	Runtime      preset.RuntimeOptions  `json:"runtime"`
	RegexScripts []domain.RegexScript   `json:"regex_scripts"`
}

func (server *Server) health(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
}

func (server *Server) listPresets(writer http.ResponseWriter, request *http.Request) {
	items, err := server.store.ListPresets(request.Context())
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"data": items})
}

func (server *Server) importPreset(writer http.ResponseWriter, request *http.Request) {
	fileName, raw, err := readPresetUpload(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_upload", err.Error())
		return
	}
	record, err := server.importer.Import(fileName, raw)
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "unsupported_preset", err.Error())
		return
	}
	if err := server.store.InsertPreset(request.Context(), record); err != nil {
		writeStoreError(writer, err)
		return
	}
	detail, err := server.loadPresetDetail(request, record.ID)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, detail)
}

func readPresetUpload(request *http.Request) (string, []byte, error) {
	if strings.HasPrefix(request.Header.Get("Content-Type"), "multipart/form-data") {
		if err := request.ParseMultipartForm(20 << 20); err != nil {
			return "", nil, fmt.Errorf("解析上传数据失败: %w", err)
		}
		file, header, err := request.FormFile("file")
		if err != nil {
			return "", nil, fmt.Errorf("缺少 file 字段: %w", err)
		}
		defer file.Close()
		raw, err := io.ReadAll(io.LimitReader(file, 20<<20))
		return header.Filename, raw, err
	}
	name := request.URL.Query().Get("name")
	if name == "" {
		name = "preset.json"
	}
	raw, err := io.ReadAll(io.LimitReader(request.Body, 20<<20))
	return name, raw, err
}

func (server *Server) getPreset(writer http.ResponseWriter, request *http.Request) {
	detail, err := server.loadPresetDetail(request, request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

func (server *Server) loadPresetDetail(request *http.Request, id string) (presetDetail, error) {
	record, err := server.store.GetPreset(request.Context(), id)
	if err != nil {
		return presetDetail{}, err
	}
	document, settings, err := preset.DecodeDocument(record)
	if err != nil {
		return presetDetail{}, err
	}
	panel, err := preset.BuildPanel(record.Kind, document, settings)
	if err != nil {
		return presetDetail{}, err
	}
	return presetDetail{
		PresetRecord: record,
		Document:     document,
		Settings:     settings,
		Panel:        panel,
		Runtime:      preset.GetRuntimeOptions(record.Kind, document, settings),
		RegexScripts: preset.RegexScripts(document),
	}, nil
}

func (server *Server) activatePreset(writer http.ResponseWriter, request *http.Request) {
	if err := server.store.ActivatePreset(request.Context(), request.PathValue("id")); err != nil {
		writeStoreError(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) deletePreset(writer http.ResponseWriter, request *http.Request) {
	if err := server.store.DeletePreset(request.Context(), request.PathValue("id")); err != nil {
		writeStoreError(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) updatePresetSettings(writer http.ResponseWriter, request *http.Request) {
	record, err := server.store.GetPreset(request.Context(), request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	document, settings, err := preset.DecodeDocument(record)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "invalid_preset", err.Error())
		return
	}
	var input domain.PanelSettingsInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := preset.ApplyPanelSettings(record.Kind, &document, &settings, input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_settings", err.Error())
		return
	}
	if _, err := server.store.UpdatePreset(request.Context(), record.ID, document, settings); err != nil {
		writeStoreError(writer, err)
		return
	}
	detail, err := server.loadPresetDetail(request, record.ID)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

type documentInput struct {
	Document domain.PresetDocument `json:"document"`
}

func (server *Server) updatePresetDocument(writer http.ResponseWriter, request *http.Request) {
	record, err := server.store.GetPreset(request.Context(), request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	_, settings, err := preset.DecodeDocument(record)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "invalid_preset", err.Error())
		return
	}
	var input documentInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if len(input.Document.Prompts) == 0 || len(input.Document.PromptOrder) == 0 {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_document", "预设必须包含 prompts 和 prompt_order")
		return
	}
	if err := preset.ValidateDocument(input.Document); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_document", err.Error())
		return
	}
	if _, err := preset.BuildPanel(record.Kind, input.Document, settings); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_document", err.Error())
		return
	}
	inferred := preset.InferSettings(record.Kind, input.Document)
	inferred.Variables = settings.Variables
	settings = inferred
	if _, err := server.store.UpdatePreset(request.Context(), record.ID, input.Document, settings); err != nil {
		writeStoreError(writer, err)
		return
	}
	detail, err := server.loadPresetDetail(request, record.ID)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

type regexScriptsInput struct {
	RegexScripts []domain.RegexScript `json:"regex_scripts"`
}

func (server *Server) updatePresetRegexScripts(writer http.ResponseWriter, request *http.Request) {
	record, err := server.store.GetPreset(request.Context(), request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	document, settings, err := preset.DecodeDocument(record)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "invalid_preset", err.Error())
		return
	}
	var input regexScriptsInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	for index := range input.RegexScripts {
		if strings.TrimSpace(input.RegexScripts[index].ID) == "" {
			input.RegexScripts[index].ID = ids.New("regex")
		}
	}
	if err := preset.ValidateRegexScripts(input.RegexScripts); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_regex", err.Error())
		return
	}
	if err := preset.SetRegexScripts(&document, input.RegexScripts); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_regex", err.Error())
		return
	}
	if _, err := server.store.UpdatePreset(request.Context(), record.ID, document, settings); err != nil {
		writeStoreError(writer, err)
		return
	}
	detail, err := server.loadPresetDetail(request, record.ID)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

type regexPreviewInput struct {
	RegexScripts []domain.RegexScript `json:"regex_scripts"`
	Input        string               `json:"input"`
	Placement    int                  `json:"placement"`
	IsPrompt     bool                 `json:"is_prompt"`
	IsMarkdown   bool                 `json:"is_markdown"`
	IsEdit       bool                 `json:"is_edit"`
	Depth        int                  `json:"depth"`
	User         string               `json:"user"`
	Character    string               `json:"character"`
}

func (server *Server) previewPresetRegex(writer http.ResponseWriter, request *http.Request) {
	if _, err := server.store.GetPreset(request.Context(), request.PathValue("id")); err != nil {
		writeStoreError(writer, err)
		return
	}
	var input regexPreviewInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := preset.ValidateRegexScripts(input.RegexScripts); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_regex", err.Error())
		return
	}
	macros := &preset.MacroContext{
		User: valueOrString(input.User, "User"), Character: valueOrString(input.Character, "Assistant"),
		LocalVariables: map[string]string{}, GlobalVariables: map[string]string{}, Custom: map[string]string{},
	}
	output, err := preset.ApplyRegexScripts(input.Input, input.RegexScripts, preset.RegexContext{
		Placement: input.Placement, IsPrompt: input.IsPrompt, IsMarkdown: input.IsMarkdown,
		IsEdit: input.IsEdit, Depth: input.Depth,
	}, macros)
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "regex_execution_failed", err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"output": output})
}

func valueOrString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (server *Server) exportPreset(writer http.ResponseWriter, request *http.Request) {
	record, err := server.store.GetPreset(request.Context(), request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	raw := record.NormalizedJSON
	if request.URL.Query().Get("original") == "true" {
		raw = record.RawJSON
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", record.Name+".json"))
	_, _ = writer.Write(raw)
}

func (server *Server) listUpstreams(writer http.ResponseWriter, request *http.Request) {
	items, err := server.store.ListUpstreams(request.Context())
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"data": items})
}

type discoverModelsInput struct {
	ID             string            `json:"id"`
	BaseURL        string            `json:"base_url"`
	APIKey         string            `json:"api_key"`
	Protocol       string            `json:"protocol"`
	TimeoutSeconds int               `json:"timeout_seconds"`
	Headers        map[string]string `json:"headers"`
}

func (server *Server) discoverUpstreamModels(writer http.ResponseWriter, request *http.Request) {
	var input discoverModelsInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	configuration := domain.Upstream{
		BaseURL: input.BaseURL, APIKey: input.APIKey, Protocol: input.Protocol,
		TimeoutSeconds: input.TimeoutSeconds, Headers: input.Headers,
	}
	if input.ID != "" && input.APIKey == "" {
		existing, err := server.store.GetUpstream(request.Context(), input.ID)
		if err != nil {
			writeStoreError(writer, err)
			return
		}
		configuration.APIKey = existing.APIKey
	}
	if strings.TrimSpace(configuration.BaseURL) == "" {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_upstream", "请先填写 Base URL")
		return
	}
	models, err := server.upstream.ListModels(request.Context(), configuration)
	if err != nil {
		writeError(writer, http.StatusBadGateway, "models_discovery_failed", err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"object": "list", "data": models})
}

func (server *Server) getGatewayConfig(writer http.ResponseWriter, request *http.Request) {
	configuration, err := server.store.GetGatewayConfig(request.Context())
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, configuration)
}

func (server *Server) updateGatewayConfig(writer http.ResponseWriter, request *http.Request) {
	var input domain.GatewayConfigInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	configuration, err := server.store.SaveGatewayConfig(request.Context(), input)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, configuration)
}

func (server *Server) createUpstream(writer http.ResponseWriter, request *http.Request) {
	server.saveUpstream(writer, request, ids.New("upstream"), http.StatusCreated)
}

func (server *Server) updateUpstream(writer http.ResponseWriter, request *http.Request) {
	server.saveUpstream(writer, request, request.PathValue("id"), http.StatusOK)
}

func (server *Server) saveUpstream(writer http.ResponseWriter, request *http.Request, id string, status int) {
	var input domain.UpstreamInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.ModelAlias = strings.TrimSpace(input.ModelAlias)
	input.BaseURL = strings.TrimSpace(input.BaseURL)
	input.UpstreamModel = strings.TrimSpace(input.UpstreamModel)
	if input.Name == "" || input.BaseURL == "" {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_upstream", "名称和 Base URL 不能为空")
		return
	}
	if !input.ExposeAllModels && (input.ModelAlias == "" || input.UpstreamModel == "") {
		writeError(writer, http.StatusUnprocessableEntity, "invalid_upstream", "单模型模式下，模型别名和上游模型不能为空")
		return
	}
	if input.ExposeAllModels {
		configuration := domain.Upstream{
			BaseURL: input.BaseURL, APIKey: input.APIKey, Protocol: input.Protocol,
			TimeoutSeconds: input.TimeoutSeconds, Headers: input.Headers,
		}
		if input.APIKey == "" {
			existing, err := server.store.GetUpstream(request.Context(), id)
			if err == nil {
				configuration.APIKey = existing.APIKey
			} else if status != http.StatusCreated {
				writeStoreError(writer, err)
				return
			}
		}
		models, err := server.upstream.ListModels(request.Context(), configuration)
		if err != nil {
			writeError(writer, http.StatusBadGateway, "models_discovery_failed", err.Error())
			return
		}
		input.Models = models
	}
	item, err := server.store.SaveUpstream(request.Context(), id, input)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, status, item)
}

func (server *Server) deleteUpstream(writer http.ResponseWriter, request *http.Request) {
	if err := server.store.DeleteUpstream(request.Context(), request.PathValue("id")); err != nil {
		writeStoreError(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) listDebug(writer http.ResponseWriter, request *http.Request) {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	items, err := server.store.ListDebugRecords(request.Context(), limit)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"data": items})
}

func (server *Server) getDebug(writer http.ResponseWriter, request *http.Request) {
	item, err := server.store.GetDebugRecord(request.Context(), request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}
