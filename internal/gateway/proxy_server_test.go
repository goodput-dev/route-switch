package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/goodput-dev/route-switch/internal/analytics"
	"github.com/goodput-dev/route-switch/internal/models"
	"github.com/goodput-dev/route-switch/internal/storage/dataset"
)

type TestModelProvider struct {
	models map[string]models.Model
}

func (p *TestModelProvider) Name() string { return "TestProvider" }
func (p *TestModelProvider) ListModels() ([]models.Model, error) {
	var result []models.Model
	for _, m := range p.models {
		result = append(result, m)
	}
	return result, nil
}
func (p *TestModelProvider) GetModel(name string) (models.Model, error) {
	model, exists := p.models[name]
	if !exists {
		return models.Model{}, models.ErrNotFound
	}
	return model, nil
}
func (p *TestModelProvider) CallModel(modelName, prompt string) (string, error) {
	return "Response to: " + prompt, nil
}
func (p *TestModelProvider) EstimateCost(modelName string, inputTokens, outputTokens int) (float64, error) {
	return float64(inputTokens+outputTokens) * 0.00001, nil
}
func (p *TestModelProvider) GetTokenCount(text string) (int, error) {
	return len([]rune(text)), nil
}
func (p *TestModelProvider) Initialize(config map[string]interface{}) error { return nil }
func (p *TestModelProvider) Close() error                                   { return nil }

func TestProxyServer_BasicFunctionality(t *testing.T) {
	// Set up registry with a combination
	registry := NewPromptRegistry()

	combination := &PromptCombination{
		ID:          "test-combo",
		Name:        "test-combo",
		Prompt:      "Test prompt: ",
		Model:       "gpt-4",
		Provider:    "test",
		Weight:      10,
		CreatedAt:   time.Now(),
		Performance: &PerformanceMetrics{},
		Metadata:    map[string]interface{}{"test": true},
	}

	registry.AddCombination(combination)

	// Set up load balancer that always returns the test combination
	// For this test, we'll create a custom balancer
	loadBalancer := NewLoadBalancer(registry, RoundRobinStrategy)

	proxy := NewProxyServer(registry, loadBalancer, ":0", nil, nil) // Use port 0 for automatic assignment

	// Register a test provider
	testProvider := &TestModelProvider{
		models: map[string]models.Model{
			"gpt-4": {
				Name:         "gpt-4",
				Provider:     "OpenAI",
				CostPerToken: 0.00003,
				MaxTokens:    8192,
				Description:  "Most capable GPT-4 model",
			},
		},
	}
	proxy.RegisterProvider("test", testProvider)

	// Create a test HTTP request
	reqBody := `{
		"model": "gpt-4",
		"messages": [
			{
				"role": "user",
				"content": "Hello!"
			}
		]
	}`

	req, err := http.NewRequest("POST", "/v1/chat/completions", bytes.NewBufferString(reqBody))
	if err != nil {
		t.Fatal(err)
	}

	// Create a ResponseRecorder to record the response
	rr := httptest.NewRecorder()

	// Call the handler method directly
	proxy.handleChatCompletions(rr, req)

	// Check the status code
	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v",
			status, http.StatusOK)
	}

	// Check if the response body contains expected fields
	var response Response
	err = json.Unmarshal(rr.Body.Bytes(), &response)
	if err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Object != "chat.completion" {
		t.Errorf("Expected response object 'chat.completion', got '%s'", response.Object)
	}

	if len(response.Choices) == 0 {
		t.Error("Expected at least one choice in response")
	}

	if response.Choices[0].Message.Content == "" {
		t.Error("Expected non-empty message content in response")
	}
}

func TestProxyServer_HealthCheck(t *testing.T) {
	registry := NewPromptRegistry()
	loadBalancer := NewLoadBalancer(registry, RoundRobinStrategy)
	proxy := NewProxyServer(registry, loadBalancer, ":0", nil, nil)

	req, err := http.NewRequest("GET", "/health", nil)
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()

	// Call the health check handler
	proxy.handleHealth(rr, req)

	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v",
			status, http.StatusOK)
	}

	// Check if the response contains expected health status
	var healthResponse map[string]string
	err = json.Unmarshal(rr.Body.Bytes(), &healthResponse)
	if err != nil {
		t.Fatalf("Failed to unmarshal health response: %v", err)
	}

	if healthResponse["status"] != "healthy" {
		t.Errorf("Expected health status 'healthy', got '%s'", healthResponse["status"])
	}
}

func TestProxyServer_InvalidMethod(t *testing.T) {
	registry := NewPromptRegistry()
	loadBalancer := NewLoadBalancer(registry, RoundRobinStrategy)
	proxy := NewProxyServer(registry, loadBalancer, ":0", nil, nil)

	req, err := http.NewRequest("GET", "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()

	// Call the handler method directly
	proxy.handleChatCompletions(rr, req)

	// Check the status code
	if status := rr.Code; status != http.StatusMethodNotAllowed {
		t.Errorf("handler returned wrong status code: got %v want %v",
			status, http.StatusMethodNotAllowed)
	}
}

func TestProxyServer_InvalidJSON(t *testing.T) {
	registry := NewPromptRegistry()
	loadBalancer := NewLoadBalancer(registry, RoundRobinStrategy)
	proxy := NewProxyServer(registry, loadBalancer, ":0", nil, nil)

	// Create a test HTTP request with invalid JSON
	req, err := http.NewRequest("POST", "/v1/chat/completions", bytes.NewBufferString("{invalid json}"))
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()

	// Call the handler method directly
	proxy.handleChatCompletions(rr, req)

	// Check the status code
	if status := rr.Code; status != http.StatusBadRequest {
		t.Errorf("handler returned wrong status code: got %v want %v",
			status, http.StatusBadRequest)
	}
}

func TestRenderTemplate(t *testing.T) {
	template := "Hello {name}, ticket {id} is {status}."
	vars := map[string]interface{}{"name": "Alex", "id": 42, "status": "open"}
	got := renderTemplate(template, vars)
	want := "Hello Alex, ticket 42 is open."
	if got != want {
		t.Fatalf("renderTemplate mismatch: got %q want %q", got, want)
	}

	noVars := renderTemplate("No vars", nil)
	if noVars != "No vars" {
		t.Fatalf("renderTemplate should return original when no vars: got %q", noVars)
	}
}

func TestRenderTemplateDoesNotRescanValues(t *testing.T) {
	// Either iteration order would expand one of these values on a second pass.
	vars := map[string]interface{}{"a": "{b}", "b": "{a}"}
	got := renderTemplate("{a}{b} {missing} {a}", vars)
	if want := "{b}{a} {missing} {b}"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func FuzzRenderTemplate(f *testing.F) {
	f.Fuzz(func(t *testing.T, prompt, value string) {
		// Bound the output when a large value is repeated many times.
		if len(prompt) > 4096 || len(value) > 4096 {
			t.Skip()
		}
		vars := map[string]interface{}{"message": value, "status": "ready"}
		got := renderTemplate(prompt, vars)
		if again := renderTemplate(prompt, vars); got != again {
			t.Fatalf("rendering %q gave both %q and %q", prompt, got, again)
		}
		if !strings.Contains(prompt, "{message}") && !strings.Contains(prompt, "{status}") && got != prompt {
			t.Fatalf("changed a template without known placeholders from %q to %q", prompt, got)
		}

		got = renderTemplate("<{message}> {status} {unknown}", vars)
		if want := "<" + value + "> ready {unknown}"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestProxyServer_NoAvailableCombinations(t *testing.T) {
	// Registry with no combinations
	registry := NewPromptRegistry()
	loadBalancer := NewLoadBalancer(registry, RoundRobinStrategy)
	proxy := NewProxyServer(registry, loadBalancer, ":0", nil, nil)

	// Register a provider
	testProvider := &TestModelProvider{
		models: map[string]models.Model{
			"gpt-4": {
				Name:         "gpt-4",
				Provider:     "OpenAI",
				CostPerToken: 0.00003,
				MaxTokens:    8192,
				Description:  "Most capable GPT-4 model",
			},
		},
	}
	proxy.RegisterProvider("test", testProvider)

	// Create a test HTTP request
	reqBody := `{
		"model": "gpt-4",
		"messages": [
			{
				"role": "user",
				"content": "Hello!"
			}
		]
	}`

	req, err := http.NewRequest("POST", "/v1/chat/completions", bytes.NewBufferString(reqBody))
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()

	// Call the handler method directly
	proxy.handleChatCompletions(rr, req)

	// Should return 503 Service Unavailable when no combinations available
	if status := rr.Code; status != http.StatusServiceUnavailable {
		t.Errorf("handler returned wrong status code: got %v want %v",
			status, http.StatusServiceUnavailable)
	}
}

func TestTransformRequest(t *testing.T) {
	registry := NewPromptRegistry()
	loadBalancer := NewLoadBalancer(registry, RoundRobinStrategy)
	proxy := NewProxyServer(registry, loadBalancer, ":0", nil, nil)

	combination := &PromptCombination{
		ID:          "test-combo",
		Name:        "test-combo",
		Prompt:      "Be concise and helpful: ",
		Model:       "gpt-4",
		Provider:    "test",
		Weight:      10,
		CreatedAt:   time.Now(),
		Performance: &PerformanceMetrics{},
	}

	originalReq := Request{
		Model: "gpt-4",
		Messages: []Message{
			{Role: "user", Content: "How are you?"},
		},
	}

	transformedReq := proxy.transformRequest(originalReq, combination)

	// Check that the transformation added a system message
	if len(transformedReq.Messages) < 2 {
		t.Fatalf("Expected at least 2 messages (system + user), got %d", len(transformedReq.Messages))
	}

	// First message should be the system prompt
	systemMessage := transformedReq.Messages[0]
	if systemMessage.Role != "system" {
		t.Errorf("Expected first message to be system role, got %s", systemMessage.Role)
	}
	if systemMessage.Content != combination.Prompt {
		t.Errorf("Expected system message content to be combination prompt, got: %s", systemMessage.Content)
	}

	// Last message should be the original user message
	lastMessage := transformedReq.Messages[len(transformedReq.Messages)-1]
	if lastMessage.Role != "user" {
		t.Errorf("Expected last message to be user role, got %s", lastMessage.Role)
	}
	if lastMessage.Content != "How are you?" {
		t.Errorf("Expected original user content preserved, got: %s", lastMessage.Content)
	}

	if transformedReq.Model != "gpt-4" {
		t.Errorf("Expected model 'gpt-4', got %s", transformedReq.Model)
	}
}

func TestProxyServer_StatusEndpoint(t *testing.T) {
	registry := NewPromptRegistry()
	loadBalancer := NewLoadBalancer(registry, RoundRobinStrategy)
	fakeStore := &fakeAnalyticsStore{
		promptStats: &analytics.PromptStats{
			PromptID:      "template-1",
			TemplateID:    "template-1",
			TotalRequests: 2,
			SuccessRate:   0.5,
		},
		systemStats: &analytics.SystemStats{
			TotalPrompts:  1,
			TotalRequests: 2,
			SuccessRate:   0.5,
		},
	}
	combination := &PromptCombination{
		ID:          "combo-1",
		Name:        "combo",
		TemplateID:  "template-1",
		Prompt:      "Hi",
		Model:       "gpt-4",
		Provider:    "test",
		Weight:      1,
		CreatedAt:   time.Now(),
		Performance: &PerformanceMetrics{},
	}
	registry.AddCombination(combination)

	proxy := NewProxyServer(registry, loadBalancer, ":0", nil, fakeStore)

	req := httptest.NewRequest("GET", "/status", nil)
	rr := httptest.NewRecorder()
	proxy.handleStatus(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status handler returned %d", rr.Code)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal status response: %v", err)
	}
	if payload["count"].(float64) != 1 {
		t.Fatalf("expected 1 combination, got %v", payload["count"])
	}

	statsReq := httptest.NewRequest("GET", "/v1/system/analytics", nil)
	statsRec := httptest.NewRecorder()
	proxy.handleSystemAnalytics(statsRec, statsReq)
	if statsRec.Code != http.StatusOK {
		t.Fatalf("system analytics returned %d", statsRec.Code)
	}

	promptReq := httptest.NewRequest("GET", "/v1/prompts/template-1/stats", nil)
	promptRec := httptest.NewRecorder()
	proxy.handlePromptStats(promptRec, promptReq)
	if promptRec.Code != http.StatusOK {
		t.Fatalf("prompt stats returned %d", promptRec.Code)
	}
}

type fakeAnalyticsStore struct {
	promptStats *analytics.PromptStats
	systemStats *analytics.SystemStats
	err         error
}

type fakeDatasetStore struct {
	err error
}

func (f *fakeDatasetStore) AddRecord(ctx context.Context, promptID string, record *dataset.Record) error {
	return nil
}

func (f *fakeDatasetStore) ListRecent(ctx context.Context, promptID string, limit int) ([]*dataset.Record, error) {
	return nil, nil
}

func (f *fakeDatasetStore) TotalCount(ctx context.Context, promptID string) (int64, error) {
	return 0, f.err
}

func (f *fakeDatasetStore) Close() error { return nil }

func (f *fakeAnalyticsStore) RecordInvocation(ctx context.Context, record *analytics.InvocationRecord) error {
	return nil
}

func (f *fakeAnalyticsStore) QueryPromptStats(ctx context.Context, filter analytics.StatsFilter) (*analytics.PromptStats, error) {
	return f.promptStats, nil
}

func (f *fakeAnalyticsStore) QuerySystemStats(ctx context.Context) (*analytics.SystemStats, error) {
	return f.systemStats, f.err
}

func (f *fakeAnalyticsStore) Close() error { return nil }

func TestProxyServerWriteTimeoutExceedsUpstream(t *testing.T) {
	registry := NewPromptRegistry()
	proxy := NewProxyServer(registry, NewLoadBalancer(registry, RoundRobinStrategy), ":0", nil, nil)
	if proxy.server.WriteTimeout <= 120*time.Second {
		t.Fatalf("WriteTimeout %v must exceed the 120s upstream timeout", proxy.server.WriteTimeout)
	}
}

func TestProxyServer_StorageHealth(t *testing.T) {
	registry := NewPromptRegistry()
	loadBalancer := NewLoadBalancer(registry, RoundRobinStrategy)
	storeErr := errors.New("store unavailable")

	tests := []struct {
		name       string
		proxy      *ProxyServer
		method     string
		wantCode   int
		wantStatus string
		wantFields map[string]string
	}{
		{
			name:       "both stores healthy",
			proxy:      NewProxyServer(registry, loadBalancer, ":0", &fakeDatasetStore{}, &fakeAnalyticsStore{}),
			method:     http.MethodGet,
			wantCode:   http.StatusOK,
			wantStatus: "healthy",
			wantFields: map[string]string{"dataset": "ok", "analytics": "ok"},
		},
		{
			name:       "dataset store error",
			proxy:      NewProxyServer(registry, loadBalancer, ":0", &fakeDatasetStore{err: storeErr}, &fakeAnalyticsStore{}),
			method:     http.MethodGet,
			wantCode:   http.StatusServiceUnavailable,
			wantStatus: "unhealthy",
			wantFields: map[string]string{"dataset": "error", "analytics": "ok"},
		},
		{
			name:       "analytics store error",
			proxy:      NewProxyServer(registry, loadBalancer, ":0", &fakeDatasetStore{}, &fakeAnalyticsStore{err: storeErr}),
			method:     http.MethodGet,
			wantCode:   http.StatusServiceUnavailable,
			wantStatus: "unhealthy",
			wantFields: map[string]string{"dataset": "ok", "analytics": "error"},
		},
		{
			name:       "nil stores do not fail",
			proxy:      NewProxyServer(registry, loadBalancer, ":0", nil, nil),
			method:     http.MethodGet,
			wantCode:   http.StatusOK,
			wantStatus: "healthy",
			wantFields: map[string]string{"dataset": "unavailable", "analytics": "unavailable"},
		},
		{
			name:     "non-GET method",
			proxy:    NewProxyServer(registry, loadBalancer, ":0", nil, nil),
			method:   http.MethodPost,
			wantCode: http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/health/storage", nil)
			rr := httptest.NewRecorder()
			tc.proxy.handleStorageHealth(rr, req)

			if rr.Code != tc.wantCode {
				t.Fatalf("status code: got %v want %v (body %s)", rr.Code, tc.wantCode, rr.Body.String())
			}
			if tc.wantStatus == "" {
				return
			}
			var body map[string]string
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if body["status"] != tc.wantStatus {
				t.Errorf("status: got %q want %q", body["status"], tc.wantStatus)
			}
			for field, want := range tc.wantFields {
				if body[field] != want {
					t.Errorf("%s: got %q want %q", field, body[field], want)
				}
			}
		})
	}
}

// recordingProvider keeps the last prompt it was sent and can be told to fail.
type recordingProvider struct {
	TestModelProvider
	prompt string
	err    error
}

func (p *recordingProvider) CallModel(modelName, prompt string) (string, error) {
	p.prompt = prompt
	if p.err != nil {
		return "", p.err
	}
	return "ok", nil
}

func newChatProxy(provider models.ModelProvider) *ProxyServer {
	registry := NewPromptRegistry()
	registry.AddCombination(&PromptCombination{
		ID:          "combo",
		Name:        "combo",
		Prompt:      "Be brief.",
		Model:       "gpt-4",
		Provider:    "test",
		Weight:      1,
		CreatedAt:   time.Now(),
		Performance: &PerformanceMetrics{},
	})
	proxy := NewProxyServer(registry, NewLoadBalancer(registry, RoundRobinStrategy), ":0", nil, nil)
	if provider != nil {
		proxy.RegisterProvider("test", provider)
	}
	return proxy
}

// serve sends the request through the mux, so routing is covered too.
func serve(proxy *ProxyServer, method, path, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	proxy.mux.ServeHTTP(rr, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rr
}

func TestProxyServer_MessageContentForms(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"string", `"Hi"`, "USER: Hi\n"},
		{"one text part", `[{"type":"text","text":"Hi"}]`, "USER: Hi\n"},
		{"text parts are concatenated", `[{"type":"text","text":"Hi "},{"type":"text","text":"there"}]`, "USER: Hi there\n"},
		{"null", `null`, "USER: \n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			provider := &recordingProvider{}
			rr := serve(newChatProxy(provider), http.MethodPost, "/v1/chat/completions",
				`{"messages":[{"role":"user","content":`+tc.content+`}]}`)
			if rr.Code != http.StatusOK {
				t.Fatalf("status code: got %d want 200 (body %s)", rr.Code, rr.Body.String())
			}
			if want := "SYSTEM: Be brief.\n" + tc.want; provider.prompt != want {
				t.Errorf("prompt: got %q want %q", provider.prompt, want)
			}
		})
	}
}

func TestRequest_StopForms(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{"string", `{"stop":"\n"}`, []string{"\n"}},
		{"array", `{"stop":["a","b"]}`, []string{"a", "b"}},
		{"null", `{"stop":null}`, nil},
		{"absent", `{}`, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var req Request
			if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !slices.Equal(req.Stop, tc.want) {
				t.Errorf("stop: got %q want %q", req.Stop, tc.want)
			}
		})
	}
}

func TestProxyServer_V1ErrorsUseOpenAIShape(t *testing.T) {
	const chat = "/v1/chat/completions"
	const hello = `{"messages":[{"role":"user","content":"Hi"}]}`
	working := newChatProxy(&recordingProvider{})
	failing := newChatProxy(&recordingProvider{err: errors.New("upstream returned HTTP 429")})
	emptyRegistry := NewPromptRegistry()
	noCombination := NewProxyServer(emptyRegistry, NewLoadBalancer(emptyRegistry, RoundRobinStrategy), ":0", nil, nil)
	brokenStore := NewProxyServer(emptyRegistry, NewLoadBalancer(emptyRegistry, RoundRobinStrategy), ":0", nil,
		&fakeAnalyticsStore{err: errors.New("store unavailable")})

	tests := []struct {
		name        string
		proxy       *ProxyServer
		method      string
		path        string
		body        string
		wantCode    int
		wantType    string
		wantParam   string
		wantMessage string
	}{
		{"malformed JSON", working, http.MethodPost, chat, `{invalid json}`, 400, "invalid_request_error", "", "Invalid JSON"},
		{"image part", working, http.MethodPost, chat, `{"messages":[{"role":"user","content":[{"type":"text","text":"Hi"},{"type":"image_url","image_url":{"url":"x"}}]}]}`, 400, "invalid_request_error", "messages", `"image_url" is not supported`},
		{"text part without text", working, http.MethodPost, chat, `{"messages":[{"role":"user","content":[{"type":"text"}]}]}`, 400, "invalid_request_error", "messages", "has no text"},
		{"image part before a repeated content key", working, http.MethodPost, chat, `{"messages":[{"role":"user","content":[{"type":"image_url"}],"content":"Hi"}]}`, 400, "invalid_request_error", "messages", `"image_url" is not supported`},
		{"image part after a repeated content key", working, http.MethodPost, chat, `{"messages":[{"role":"user","content":"Hi","content":[{"type":"image_url"}]}]}`, 400, "invalid_request_error", "messages", `"image_url" is not supported`},
		{"content is a number", working, http.MethodPost, chat, `{"messages":[{"role":"user","content":7}]}`, 400, "invalid_request_error", "messages", "must be a string or an array"},
		{"stop is a number", working, http.MethodPost, chat, `{"stop":7,"messages":[]}`, 400, "invalid_request_error", "stop", "must be a string or an array"},
		{"unknown combination", working, http.MethodPost, chat, `{"metadata":{"combination_id":"nope"}}`, 400, "invalid_request_error", "", "nope not found"},
		{"wrong method", working, http.MethodGet, chat, "", 405, "invalid_request_error", "", "Method not allowed"},
		{"no combination", noCombination, http.MethodPost, chat, hello, 503, "server_error", "", "no prompt combinations"},
		{"no provider", newChatProxy(nil), http.MethodPost, chat, hello, 503, "server_error", "", "Provider test not available"},
		{"upstream failure", failing, http.MethodPost, chat, hello, 502, "server_error", "", "upstream returned HTTP 429"},
		{"unknown route", working, http.MethodGet, "/v1/unknown", "", 404, "invalid_request_error", "", "/v1/unknown"},
		{"unknown prompt route", working, http.MethodGet, "/v1/prompts/x", "", 404, "invalid_request_error", "", "/v1/prompts/x"},
		{"no analytics store", working, http.MethodGet, "/v1/system/analytics", "", 503, "server_error", "", "not configured"},
		{"analytics query fails", brokenStore, http.MethodGet, "/v1/system/analytics", "", 500, "server_error", "", "store unavailable"},
		{"no stats for prompt", brokenStore, http.MethodGet, "/v1/prompts/x/stats", "", 404, "invalid_request_error", "", "stats not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rr := serve(tc.proxy, tc.method, tc.path, tc.body)
			if rr.Code != tc.wantCode {
				t.Errorf("status code: got %d want %d", rr.Code, tc.wantCode)
			}
			if got := rr.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("content type: got %q want application/json", got)
			}
			var body struct {
				Error map[string]any `json:"error"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatalf("body is not JSON: %v (%s)", err, rr.Body.String())
			}
			if message, _ := body.Error["message"].(string); !strings.Contains(message, tc.wantMessage) {
				t.Errorf("message: got %q want it to contain %q", message, tc.wantMessage)
			}
			if body.Error["type"] != tc.wantType {
				t.Errorf("type: got %v want %q", body.Error["type"], tc.wantType)
			}
			if param, _ := body.Error["param"].(string); param != tc.wantParam {
				t.Errorf("param: got %q want %q", param, tc.wantParam)
			}
			for _, key := range []string{"param", "code"} {
				if _, ok := body.Error[key]; !ok {
					t.Errorf("%s is missing; clients expect it, null included", key)
				}
			}
		})
	}
}

func TestProxyServer_ResponseIDsAreUnique(t *testing.T) {
	proxy := newChatProxy(&recordingProvider{})
	seen := make(map[string]bool)
	for range 20 {
		rr := serve(proxy, http.MethodPost, "/v1/chat/completions", `{"messages":[{"role":"user","content":"Hi"}]}`)
		var response Response
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if !strings.HasPrefix(response.ID, "chatcmpl-") || seen[response.ID] {
			t.Fatalf("id %q has no chatcmpl- prefix or repeats", response.ID)
		}
		seen[response.ID] = true
	}
}

func TestProxyServer_ModelList(t *testing.T) {
	type model struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		OwnedBy string `json:"owned_by"`
	}
	registry := NewPromptRegistry()
	proxy := NewProxyServer(registry, nil, ":0", nil, nil)
	server := httptest.NewServer(proxy.mux)
	defer server.Close()
	getModels := func(want []model) {
		t.Helper()
		resp, err := server.Client().Get(server.URL + "/v1/models")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /v1/models: %s", resp.Status)
		}
		if got := resp.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q", got)
		}
		var list struct {
			Object string  `json:"object"`
			Data   []model `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
			t.Fatal(err)
		}
		if list.Object != "list" || list.Data == nil || !slices.Equal(list.Data, want) {
			t.Fatalf("got %+v, want a list of %+v", list, want)
		}
	}
	getModels([]model{})
	for _, combo := range []PromptCombination{
		{ID: "newer", Model: "z-model", Provider: "new", Weight: 3, CreatedAt: time.Unix(102, 0)},
		{ID: "older", Model: "z-model", Provider: "old", Weight: 2, CreatedAt: time.Unix(100, 0)},
		{ID: "other", Model: "a-model", Provider: "other", Weight: 1, CreatedAt: time.Unix(101, 0)},
		{ID: "disabled", Model: "unused", Provider: "off", Weight: 0, CreatedAt: time.Unix(99, 0)},
	} {
		if err := registry.AddCombination(&combo); err != nil {
			t.Fatal(err)
		}
	}
	getModels([]model{{"a-model", "model", 101, "other"}, {"z-model", "model", 100, "old"}})

	for _, method := range []string{http.MethodPost, http.MethodHead} {
		rr := httptest.NewRecorder()
		proxy.mux.ServeHTTP(rr, httptest.NewRequest(method, "/v1/models", nil))
		if rr.Code != http.StatusMethodNotAllowed || rr.Header().Get("Allow") != http.MethodGet {
			t.Errorf("%s /v1/models: status %d, Allow %q", method, rr.Code, rr.Header().Get("Allow"))
		}
	}
}
