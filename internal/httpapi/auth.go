package httpapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	consoleUsername        = "wscz"
	consolePassword        = "wscz123."
	consoleSessionCookie   = "st_preset_session"
	consoleSessionDuration = 7 * 24 * time.Hour
)

// consoleSessionManager 签发和验证当前进程内有效的控制台会话。
type consoleSessionManager struct {
	secret [32]byte
}

type consoleLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type consoleSessionResponse struct {
	Authenticated bool      `json:"authenticated"`
	Username      string    `json:"username"`
	ExpiresAt     time.Time `json:"expires_at"`
}

func newConsoleSessionManager() consoleSessionManager {
	manager := consoleSessionManager{}
	if _, err := rand.Read(manager.secret[:]); err != nil {
		panic(fmt.Errorf("generate console session secret: %w", err))
	}
	return manager
}

func (manager consoleSessionManager) create(now time.Time) (string, time.Time) {
	expiresAt := now.Add(consoleSessionDuration).UTC()
	payload := "v1." + strconv.FormatInt(expiresAt.Unix(), 10)
	signature := hmac.New(sha256.New, manager.secret[:])
	_, _ = signature.Write([]byte(payload))
	token := payload + "." + base64.RawURLEncoding.EncodeToString(signature.Sum(nil))
	return token, expiresAt
}

func (manager consoleSessionManager) verify(token string, now time.Time) (time.Time, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return time.Time{}, false
	}
	payload := parts[0] + "." + parts[1]
	providedSignature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return time.Time{}, false
	}
	expectedSignature := hmac.New(sha256.New, manager.secret[:])
	_, _ = expectedSignature.Write([]byte(payload))
	if !hmac.Equal(providedSignature, expectedSignature.Sum(nil)) {
		return time.Time{}, false
	}
	expiresUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	expiresAt := time.Unix(expiresUnix, 0).UTC()
	if !expiresAt.After(now) {
		return time.Time{}, false
	}
	return expiresAt, true
}

func (server *Server) loginConsole(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	request.Body = http.MaxBytesReader(writer, request.Body, 4<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input consoleLoginRequest
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "invalid_login_request", "登录请求不是有效 JSON")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(writer, http.StatusBadRequest, "invalid_login_request", "登录请求只能包含一个 JSON 对象")
		return
	}
	usernameMatches := subtle.ConstantTimeCompare([]byte(input.Username), []byte(consoleUsername))
	passwordMatches := subtle.ConstantTimeCompare([]byte(input.Password), []byte(consolePassword))
	if usernameMatches&passwordMatches != 1 {
		writeError(writer, http.StatusUnauthorized, "invalid_console_credentials", "账号或密码错误")
		return
	}

	token, expiresAt := server.consoleSessions.create(time.Now())
	http.SetCookie(writer, &http.Cookie{
		Name:     consoleSessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(consoleSessionDuration.Seconds()),
		HttpOnly: true,
		Secure:   requestUsesHTTPS(request),
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(writer, http.StatusOK, consoleSessionResponse{Authenticated: true, Username: consoleUsername, ExpiresAt: expiresAt})
}

func (server *Server) getConsoleSession(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	expiresAt, ok := server.validConsoleSession(request)
	if !ok {
		writeError(writer, http.StatusUnauthorized, "console_auth_required", "请先登录 Web 控制台")
		return
	}
	writeJSON(writer, http.StatusOK, consoleSessionResponse{Authenticated: true, Username: consoleUsername, ExpiresAt: expiresAt})
}

func (server *Server) logoutConsole(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	http.SetCookie(writer, &http.Cookie{
		Name:     consoleSessionCookie,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(1, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   requestUsesHTTPS(request),
		SameSite: http.SameSiteLaxMode,
	})
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) requireConsoleSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")
		if _, ok := server.validConsoleSession(request); !ok {
			writeError(writer, http.StatusUnauthorized, "console_auth_required", "请先登录 Web 控制台")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) validConsoleSession(request *http.Request) (time.Time, bool) {
	cookie, err := request.Cookie(consoleSessionCookie)
	if err != nil {
		return time.Time{}, false
	}
	return server.consoleSessions.verify(cookie.Value, time.Now())
}

func requestUsesHTTPS(request *http.Request) bool {
	if request.TLS != nil {
		return true
	}
	forwardedProtocol := strings.TrimSpace(strings.Split(request.Header.Get("X-Forwarded-Proto"), ",")[0])
	return strings.EqualFold(forwardedProtocol, "https")
}
