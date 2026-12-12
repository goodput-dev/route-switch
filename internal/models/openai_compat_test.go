package models

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newCompatServer(t *testing.T, status int, reply string) (*httptest.Server, *compatRequest, *http.Header) {
	t.Helper()
	var got compatRequest
	var headers http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		headers = r.Header.Clone()
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, &got, &headers
}

func TestGollmProviderUsesBaseURL(t *testing.T) {
	srv, got, headers := newCompatServer(t, http.StatusOK,
		`{"choices":[{"message":{"role":"assistant","content":"hello from compat"}}]}`)

	p := NewGollmProvider()
	err := p.Initialize(map[string]interface{}{
		"providers": map[string]map[string]interface{}{
			"sim": {"base_url": srv.URL + "/v1/", "api_key": "k-123", "models": []string{"sim-model"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := p.CallModel("sim-model", "SYSTEM: be brief\nUSER: hi\n")
	if err != nil {
		t.Fatalf("CallModel: %v", err)
	}
	if out != "hello from compat" {
		t.Fatalf("unexpected output %q", out)
	}
	if got.Model != "sim-model" || len(got.Messages) != 1 || got.Messages[0].Role != "user" {
		t.Fatalf("unexpected request %+v", got)
	}
	if auth := headers.Get("Authorization"); auth != "Bearer k-123" {
		t.Fatalf("unexpected Authorization header %q", auth)
	}

	if _, err := p.GetModel("sim-model"); err != nil {
		t.Fatalf("GetModel: %v", err)
	}
	if len(p.llms) != 0 {
		t.Fatalf("base_url models should not create gollm instances")
	}
}

func TestGollmProviderSingleProviderOwnsUnlistedModels(t *testing.T) {
	srv, got, _ := newCompatServer(t, http.StatusOK,
		`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)

	p := NewGollmProvider()
	_ = p.Initialize(map[string]interface{}{
		"providers": map[string]map[string]interface{}{
			"local": {"base_url": srv.URL + "/v1"},
		},
	})
	if _, err := p.CallModel("gpt-4o-mini", "hi"); err != nil {
		t.Fatalf("CallModel: %v", err)
	}
	if got.Model != "gpt-4o-mini" {
		t.Fatalf("unexpected model %q", got.Model)
	}
}

func TestCallOpenAICompatibleHTTPError(t *testing.T) {
	srv, _, _ := newCompatServer(t, http.StatusTooManyRequests, `{"error":{"message":"slow down"}}`)

	p := NewGollmProvider()
	_ = p.Initialize(map[string]interface{}{
		"providers": map[string]map[string]interface{}{
			"sim": {"base_url": srv.URL + "/v1", "models": []string{"m"}},
		},
	})
	_, err := p.CallModel("m", "hi")
	if err == nil || !strings.Contains(err.Error(), "HTTP 429") {
		t.Fatalf("expected HTTP 429 error, got %v", err)
	}
}
