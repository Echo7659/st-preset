package httpapi

import (
	"crypto/subtle"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	pathpkg "path"
	"strings"

	"stpreset/internal/preset"
	"stpreset/internal/store"
	"stpreset/internal/upstream"
)

// Server 组合管理接口、OpenAI 接口和嵌入式 React 前端。
type Server struct {
	store           *store.Store
	importer        preset.Importer
	upstream        upstream.Client
	logger          *slog.Logger
	staticRoot      fs.FS
	consoleSessions consoleSessionManager
}

// New 创建完整 HTTP handler。
func New(database *store.Store, staticRoot fs.FS, logger *slog.Logger) http.Handler {
	server := &Server{
		store:           database,
		staticRoot:      staticRoot,
		logger:          logger,
		consoleSessions: newConsoleSessionManager(),
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", server.health)
	mux.HandleFunc("POST /api/auth/login", server.loginConsole)
	mux.HandleFunc("GET /api/auth/session", server.getConsoleSession)
	mux.HandleFunc("POST /api/auth/logout", server.logoutConsole)

	admin := func(pattern string, handler http.HandlerFunc) {
		mux.Handle(pattern, server.requireConsoleSession(handler))
	}
	admin("GET /api/admin/presets", server.listPresets)
	admin("POST /api/admin/presets/import", server.importPreset)
	admin("GET /api/admin/presets/{id}", server.getPreset)
	admin("DELETE /api/admin/presets/{id}", server.deletePreset)
	admin("POST /api/admin/presets/{id}/activate", server.activatePreset)
	admin("PUT /api/admin/presets/{id}/settings", server.updatePresetSettings)
	admin("PUT /api/admin/presets/{id}/document", server.updatePresetDocument)
	admin("PUT /api/admin/presets/{id}/regex-scripts", server.updatePresetRegexScripts)
	admin("POST /api/admin/presets/{id}/regex-preview", server.previewPresetRegex)
	admin("GET /api/admin/presets/{id}/export", server.exportPreset)

	admin("GET /api/admin/upstreams", server.listUpstreams)
	admin("POST /api/admin/upstreams", server.createUpstream)
	admin("POST /api/admin/upstreams/models", server.discoverUpstreamModels)
	admin("PUT /api/admin/upstreams/{id}", server.updateUpstream)
	admin("DELETE /api/admin/upstreams/{id}", server.deleteUpstream)
	admin("GET /api/admin/gateway", server.getGatewayConfig)
	admin("PUT /api/admin/gateway", server.updateGatewayConfig)

	admin("GET /api/admin/debug", server.listDebug)
	admin("GET /api/admin/debug/{id}", server.getDebug)

	mux.Handle("GET /v1/models", server.requireAPIKey(http.HandlerFunc(server.listModels)))
	mux.Handle("GET /models", server.requireAPIKey(http.HandlerFunc(server.listModels)))
	mux.Handle("POST /v1/chat/completions", server.requireAPIKey(http.HandlerFunc(server.chatCompletions)))
	mux.HandleFunc("OPTIONS /", server.options)
	mux.HandleFunc("GET /", server.serveFrontend)

	return server.withRecovery(server.withCORS(mux))
}

func (server *Server) requireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		configuration, err := server.store.GetGatewayConfig(request.Context())
		if err != nil {
			writeStoreError(writer, err)
			return
		}
		provided := strings.TrimSpace(request.Header.Get("X-API-Key"))
		if authorization := strings.TrimSpace(request.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authorization), "bearer ") {
			provided = strings.TrimSpace(authorization[len("Bearer "):])
		}
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(configuration.APIKey)) != 1 {
			writer.Header().Set("WWW-Authenticate", "Bearer")
			writeError(writer, http.StatusUnauthorized, "invalid_api_key", "API Key 无效")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, "/v1/") || request.URL.Path == "/models" {
			writer.Header().Set("Access-Control-Allow-Origin", "*")
			writer.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-API-Key, X-Conversation-ID, X-Preset-ID")
			writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		}
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				server.logger.Error("http handler panic", "path", request.URL.Path, "error", recovered)
				writeError(writer, http.StatusInternalServerError, "internal_error", "服务器处理请求时发生异常")
			}
		}()
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) options(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) serveFrontend(writer http.ResponseWriter, request *http.Request) {
	if server.staticRoot == nil || strings.HasPrefix(request.URL.Path, "/api/") || strings.HasPrefix(request.URL.Path, "/v1/") {
		http.NotFound(writer, request)
		return
	}
	path := strings.TrimPrefix(request.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	if _, err := fs.Stat(server.staticRoot, path); err != nil {
		path = "index.html"
	}
	content, err := fs.ReadFile(server.staticRoot, path)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	if contentType := mime.TypeByExtension(pathpkg.Ext(path)); contentType != "" {
		writer.Header().Set("Content-Type", contentType)
	}
	if path != "index.html" {
		writer.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(content)
}
