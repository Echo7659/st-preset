package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"stpreset/internal/store"
)

type errorEnvelope struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
}

func decodeJSON(request *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(request.Body, 16<<20))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func writeError(writer http.ResponseWriter, status int, code string, message string) {
	writeJSON(writer, status, errorEnvelope{Error: apiError{Message: message, Type: "invalid_request_error", Code: code}})
}

func writeStoreError(writer http.ResponseWriter, err error) {
	var conflict *store.ModelConflictError
	if errors.As(err, &conflict) {
		writeError(writer, http.StatusConflict, "model_conflict", conflict.Error())
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "请求的记录不存在或当前操作不允许")
		return
	}
	writeError(writer, http.StatusInternalServerError, "storage_error", err.Error())
}
