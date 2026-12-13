// Package httpx writes the standard API response envelopes.
//
// Success: {"data": ..., "meta": {"request_id": "..."}}
// Error:   {"error": {"code": "...", "message": "...", "details": {...}, "request_id": "..."}}
package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/requestid"
)

// Meta is response metadata.
type Meta struct {
	RequestID string `json:"request_id,omitempty"`
}

// Envelope wraps a successful response.
type Envelope struct {
	Data any  `json:"data"`
	Meta Meta `json:"meta"`
}

// ErrorBody is the serialized form of an API error.
type ErrorBody struct {
	Code      apierror.Code  `json:"code"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
}

// ErrorEnvelope wraps an error response.
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// WriteData writes a success envelope with the given status.
func WriteData(w http.ResponseWriter, r *http.Request, status int, data any) {
	writeJSON(w, r, status, Envelope{
		Data: data,
		Meta: Meta{RequestID: requestid.FromContext(r.Context())},
	})
}

// WriteError writes an error envelope. Server errors (5xx) are logged with
// their underlying cause; the cause is never sent to the client.
func WriteError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	apiErr := apierror.From(err)
	reqID := requestid.FromContext(r.Context())

	if apiErr.Status >= http.StatusInternalServerError {
		logger.ErrorContext(r.Context(), "istek hatası",
			slog.String("request_id", reqID),
			slog.String("code", string(apiErr.Code)),
			slog.Any("error", err),
		)
	}

	writeJSON(w, r, apiErr.Status, ErrorEnvelope{Error: ErrorBody{
		Code:      apiErr.Code,
		Message:   apiErr.Message,
		Details:   apiErr.Details,
		RequestID: reqID,
	}})
}

func writeJSON(w http.ResponseWriter, _ *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// Encoding errors here mean the client went away; nothing useful to do.
	_ = json.NewEncoder(w).Encode(body)
}
