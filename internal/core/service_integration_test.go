package core

import (
	"testing"

	"github.com/goodput-dev/route-switch/internal/config"
	"github.com/goodput-dev/route-switch/internal/models"
	"github.com/goodput-dev/route-switch/internal/optimizer"
	"github.com/goodput-dev/route-switch/internal/storage/dataset"
)

func TestServiceWithDependencies(t *testing.T) {
	// Create mock dependencies
	provider := models.NewMockModelProvider()
	evaluator := models.NewSimilarityEvaluationStrategy()

	// Create a mock optimizer for testing
	mockOptimizer := &mockOptimizer{}

	serviceConfig := &ServiceConfig{
		ModelProvider: provider,
		Evaluator:     evaluator,
		Optimizer:     mockOptimizer,
		Config:        &config.Config{},
	}

	service := NewService(serviceConfig)

	// Test that dependencies are properly initialized
	if service.modelProvider == nil {
		t.Error("Expected modelProvider to be initialized")
	}

	if service.optimizer == nil {
		t.Error("Expected optimizer to be initialized")
	}
}

func TestServiceOptimizePromptWithRealDependencies(t *testing.T) {
	// Create mock dependencies
	provider := models.NewMockModelProvider()
	evaluator := models.NewSimilarityEvaluationStrategy()

	// Create a mock optimizer for testing
	mockOptimizer := &mockOptimizer{}

	serviceConfig := &ServiceConfig{
		ModelProvider: provider,
		Evaluator:     evaluator,
		Optimizer:     mockOptimizer,
		Config:        &config.Config{},
	}

	service := NewService(serviceConfig)

	result, err := service.OptimizePrompt("Write a poem about technology", "gpt-4")

	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if result.OriginalPrompt != "Write a poem about technology" {
		t.Errorf("Expected original prompt to match input, got %s", result.OriginalPrompt)
	}

	if result.OptimizedPrompt == "" {
		t.Error("Expected optimized prompt to not be empty")
	}

	if result.Model != "gpt-4" {
		t.Errorf("Expected model to be gpt-4, got %s", result.Model)
	}

	// Check that the improvement score is within valid range
	if result.ImprovementScore < 0 || result.ImprovementScore > 1 {
		t.Errorf("Expected improvement score between 0 and 1, got %f", result.ImprovementScore)
	}
}

func TestServiceFindBestModelWithRealDependencies(t *testing.T) {
	// Create mock dependencies
	provider := models.NewMockModelProvider()
	evaluator := models.NewSimilarityEvaluationStrategy()

	// Create a mock optimizer for testing
	mockOptimizer := &mockOptimizer{}

	serviceConfig := &ServiceConfig{
		ModelProvider: provider,
		Evaluator:     evaluator,
		Optimizer:     mockOptimizer,
		Config:        &config.Config{},
	}

	service := NewService(serviceConfig)

	result, err := service.FindBestModel("Write a poem about technology", "gpt-4")

	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if result.OriginalPrompt != "Write a poem about technology" {
		t.Errorf("Expected original prompt to match input, got %s", result.OriginalPrompt)
	}

	if result.OptimizedPrompt == "" {
		t.Error("Expected optimized prompt to not be empty")
	}

	if result.Model == "" {
		t.Error("Expected model to not be empty")
	}

	// Check that the improvement score is within valid range
	if result.ImprovementScore < 0 || result.ImprovementScore > 1 {
		t.Errorf("Expected improvement score between 0 and 1, got %f", result.ImprovementScore)
	}
}

// mockOptimizer is a test double for the optimizer interface
type mockOptimizer struct{}

func (m *mockOptimizer) OptimizePrompt(basePrompt string, model models.Model, examples []models.Example) (*optimizer.PromptOptimizationResult, error) {
	return &optimizer.PromptOptimizationResult{
		Prompt:   "Optimized: " + basePrompt,
		Score:    0.8,
		Metadata: map[string]interface{}{"test": true},
	}, nil
}

func (m *mockOptimizer) EvaluatePrompt(prompt string, model models.Model, examples []models.Example) (float64, error) {
	return 0.8, nil
}

func (m *mockOptimizer) GetBestCandidate() *optimizer.PromptOptimizationResult {
	return nil
}

type recordingProvider struct {
	models.ModelProvider
	prompt string
}

func (p *recordingProvider) CallModel(modelName, prompt string) (string, error) {
	p.prompt = prompt
	return p.ModelProvider.CallModel(modelName, prompt)
}

func TestEvaluationRendersDatasetVariablesOnce(t *testing.T) {
	store, err := dataset.NewSQLiteStore(t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	record := &dataset.Record{
		Model:     "gpt-4",
		Input:     "literal {status}",
		Output:    "done",
		Variables: map[string]interface{}{"message": "{status}", "status": "open"},
	}
	if err := store.AddRecord(t.Context(), "ticket", record); err != nil {
		t.Fatal(err)
	}

	service := NewService(&ServiceConfig{DatasetStore: store})
	provider := &recordingProvider{ModelProvider: models.NewMockModelProvider()}
	opt := optimizer.NewMIPROv2(provider, models.NewSimilarityEvaluationStrategy(), nil, config.MiproV2Config{})
	_, err = opt.EvaluatePrompt("{message} {status} {missing}", models.Model{Name: record.Model}, service.getExamples("ticket"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "Task: {status} open {missing}\n\nUser Request: literal {status}"; provider.prompt != want {
		t.Fatalf("got %q, want %q", provider.prompt, want)
	}
}
