package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// requestError is a problem with one field of an incoming request. Its message
// is written for the client, unlike the errors encoding/json returns.
type requestError struct {
	param   string
	message string
}

func (e *requestError) Error() string { return e.message }

// StopSequences accepts the two forms OpenAI allows for "stop": a single
// string or an array of strings.
type StopSequences []string

// UnmarshalJSON implements json.Unmarshaler.
func (s *StopSequences) UnmarshalJSON(data []byte) error {
	var single *string
	if err := json.Unmarshal(data, &single); err == nil {
		*s = nil
		if single != nil {
			*s = StopSequences{*single}
		}
		return nil
	}

	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return &requestError{param: "stop", message: "stop must be a string or an array of strings"}
	}
	*s = many
	return nil
}

// UnmarshalJSON implements json.Unmarshaler.
func (m *Message) UnmarshalJSON(data []byte) error {
	var raw struct {
		Role    string      `json:"role"`
		Content contentText `json:"content"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	m.Role = raw.Role
	m.Content = string(raw.Content)
	return nil
}

// contentText is message content sent as a string or as an array of content
// parts. Text parts are concatenated, because providers are sent one flattened
// prompt; any other part is refused rather than dropped.
type contentText string

// UnmarshalJSON implements json.Unmarshaler. It runs for each content key, so
// a repeated key cannot hide an unsupported part.
func (c *contentText) UnmarshalJSON(data []byte) error {
	// A null content is valid on assistant messages and leaves text empty.
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*c = contentText(text)
		return nil
	}

	var parts []struct {
		Type string  `json:"type"`
		Text *string `json:"text"`
	}
	if err := json.Unmarshal(data, &parts); err != nil {
		return &requestError{param: "messages", message: "message content must be a string or an array of content parts"}
	}

	var joined strings.Builder
	for _, part := range parts {
		if part.Type != "text" {
			return &requestError{
				param:   "messages",
				message: fmt.Sprintf("message content part type %q is not supported; only text parts are accepted", part.Type),
			}
		}
		if part.Text == nil {
			return &requestError{param: "messages", message: "message content part of type \"text\" has no text"}
		}
		joined.WriteString(*part.Text)
	}
	*c = contentText(joined.String())
	return nil
}

// apiError is the error object OpenAI clients read. Param and Code are always
// present, as null when there is nothing to say.
type apiError struct {
	Message string  `json:"message"`
	Type    string  `json:"type"`
	Param   *string `json:"param"`
	Code    *string `json:"code"`
}

// writeAPIError answers a /v1/ request with an error in the OpenAI shape.
func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeAPIErrorParam(w, status, message, nil)
}

func writeAPIErrorParam(w http.ResponseWriter, status int, message string, param *string) {
	errType := "invalid_request_error"
	if status >= http.StatusInternalServerError {
		errType = "server_error"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]apiError{
		"error": {Message: message, Type: errType, Param: param},
	})
}

// writeDecodeError reports a request body that could not be decoded, naming
// the field when message content or stop has the wrong form.
func writeDecodeError(w http.ResponseWriter, err error) {
	var reqErr *requestError
	if errors.As(err, &reqErr) {
		writeAPIErrorParam(w, http.StatusBadRequest, reqErr.message, &reqErr.param)
		return
	}
	writeAPIError(w, http.StatusBadRequest, "Invalid JSON")
}

// handleUnknownRoute answers /v1/ paths the gateway does not serve.
func handleUnknownRoute(w http.ResponseWriter, r *http.Request) {
	writeAPIError(w, http.StatusNotFound, fmt.Sprintf("Unknown request URL: %s %s", r.Method, r.URL.Path))
}
