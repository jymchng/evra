package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/store"
)

// maxBodyBytes bounds request bodies.
const maxBodyBytes = 4 << 20 // 4 MiB

// decodeJSON strictly decodes a JSON request body into v.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" && !isJSON(ct) {
		return errBadRequest("content type must be application/json")
	}
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return errBadRequest("request body is required")
		}
		return errBadRequest("invalid JSON: " + err.Error())
	}
	return nil
}

func isJSON(ct string) bool {
	// application/json, optionally with ; charset=utf-8
	const prefix = "application/json"
	return len(ct) >= len(prefix) && ct[:len(prefix)] == prefix
}

// apiError carries an HTTP status and a machine code.
type apiError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return e.Message }

func errBadRequest(msg string) *apiError {
	return &apiError{Status: http.StatusBadRequest, Code: "invalid_request", Message: msg}
}

func errNotFound(what string) *apiError {
	return &apiError{Status: http.StatusNotFound, Code: "not_found", Message: what + " not found"}
}

func errConflict(msg string) *apiError {
	return &apiError{Status: http.StatusConflict, Code: "conflict", Message: msg}
}

func errUnprocessable(msg string) *apiError {
	return &apiError{Status: http.StatusUnprocessableEntity, Code: "unprocessable", Message: msg}
}

// respondError maps an error to the wire format.
func respondError(w http.ResponseWriter, r *http.Request, err error) {
	reqID := middleware.GetReqID(r.Context())
	var ae *apiError
	switch {
	case errors.As(err, &ae):
		writeJSON(w, ae.Status, errorBody(ae.Code, ae.Message, reqID))
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorBody("not_found", err.Error(), reqID))
	case errors.Is(err, store.ErrConflict):
		writeJSON(w, http.StatusConflict, errorBody("conflict", err.Error(), reqID))
	case errors.Is(err, core.ErrInvalidTransition):
		writeJSON(w, http.StatusConflict, errorBody("invalid_transition", err.Error(), reqID))
	case errors.Is(err, store.ErrDuplicateIDemKey):
		writeJSON(w, http.StatusConflict, errorBody("duplicate", err.Error(), reqID))
	default:
		writeJSON(w, http.StatusInternalServerError, errorBody("internal", err.Error(), reqID))
	}
}

// pathID returns a URL path parameter.
func pathID(r *http.Request, name string) string { return chi.URLParam(r, name) }

// intQuery parses an integer query parameter with a default.
func intQuery(r *http.Request, name string, def int) int {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	return n
}

// int64Query parses an int64 query parameter with a default.
func int64Query(r *http.Request, name string, def int64) int64 {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return def
	}
	return n
}

// boolQuery parses a boolean query parameter with a default.
func boolQuery(r *http.Request, name string, def bool) bool {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

// reqID returns the request id or empty.
func reqID(r *http.Request) string { return middleware.GetReqID(r.Context()) }

// idempotencyKey returns the Idempotency-Key header.
func idempotencyKey(r *http.Request) string { return r.Header.Get("Idempotency-Key") }

// list responds with a single-key object such as {"agents": [...]}.
func list(w http.ResponseWriter, key string, items any) {
	writeJSON(w, http.StatusOK, map[string]any{key: items})
}
