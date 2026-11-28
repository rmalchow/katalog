// Package httpx holds the API conventions: JSON bodies and one error envelope.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

const maxBody = 1 << 20 // 1 MiB

type envelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json", "err", err)
	}
}

// Error writes the error envelope {"error":{"code","message"}}.
func Error(w http.ResponseWriter, status int, code, message string) {
	var e envelope
	e.Error.Code, e.Error.Message = code, message
	WriteJSON(w, status, e)
}

// NotFound writes the 404 envelope.
func NotFound(w http.ResponseWriter, _ *http.Request) {
	Error(w, http.StatusNotFound, "not_found", "not found")
}

// Internal logs err and writes a 500 that reveals nothing about it.
func Internal(w http.ResponseWriter, err error) {
	slog.Error("internal error", "err", err)
	Error(w, http.StatusInternalServerError, "internal", "internal error")
}

// ReadJSON decodes exactly one JSON value (max 1 MiB, no unknown fields) into v.
// The returned error is safe to send to the client as a bad_request message.
func ReadJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		// ponytail: a second Decode that is not io.EOF means trailing data (or a read error).
		if err = dec.Decode(&struct{}{}); err == io.EOF {
			return nil
		} else if err == nil {
			return errors.New("request body must contain a single JSON value")
		}
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		return errors.New("request body too large")
	case errors.Is(err, io.EOF):
		return errors.New("request body is empty")
	}
	var syn *json.SyntaxError
	if errors.As(err, &syn) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.New("request body is not valid JSON")
	}
	return err // decoder type/unknown-field messages carry no internals
}

// ErrorFields writes the error envelope with error.fields, the JSON paths of the offending fields:
// {"error":{"code","message","fields":["baseUrl"]}}.
func ErrorFields(w http.ResponseWriter, status int, code, message string, fields []string) {
	if fields == nil {
		fields = []string{}
	}
	var e struct {
		Error struct {
			Code    string   `json:"code"`
			Message string   `json:"message"`
			Fields  []string `json:"fields"`
		} `json:"error"`
	}
	e.Error.Code, e.Error.Message, e.Error.Fields = code, message, fields
	WriteJSON(w, status, e)
}
