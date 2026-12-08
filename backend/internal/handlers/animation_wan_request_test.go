package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"strings"
	"testing"

	"manju-flow/internal/config"
	"manju-flow/internal/models"
)

func TestBuildWanRequestPreservesAsyncHeaderCase(t *testing.T) {
	originalConfig := config.Cfg
	config.Cfg = &config.Config{Wan: config.WanConfig{APIKey: "test-key"}}
	defer func() { config.Cfg = originalConfig }()

	handler := AnimationHandler{}

	req, err := handler.buildWanRequest(context.Background(), http.MethodPost, "https://example.com", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("buildWanRequest returned error: %v", err)
	}
	if got := req.Header[HeaderDashScopeAsync]; len(got) != 1 || got[0] != "enable" {
		t.Fatalf("%s = %q, want enable", HeaderDashScopeAsync, got)
	}

	dump, err := httputil.DumpRequestOut(req, false)
	if err != nil {
		t.Fatalf("DumpRequestOut returned error: %v", err)
	}
	if !strings.Contains(string(dump), "X-DashScope-Async: enable") {
		t.Fatalf("request dump does not contain X-DashScope-Async: enable:\n%s", dump)
	}
}

// HappyWan 与万相 3.0 同属百炼 Wan provider：请求体不应携带 prompt_extend，并显式声明 reference_task_type
func TestCreateWanGenerationTaskHappyWanRequestBody(t *testing.T) {
	originalConfig := config.Cfg
	config.Cfg = &config.Config{Wan: config.WanConfig{APIKey: "test-key"}}
	defer func() { config.Cfg = originalConfig }()

	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get(HeaderDashScopeAsync); got != "enable" {
			t.Errorf("%s = %q, want enable", HeaderDashScopeAsync, got)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &received); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output":{"task_id":"task-happy","task_status":"PENDING"}}`))
	}))
	defer server.Close()
	config.Cfg.Wan.APIBaseURL = server.URL

	handler := AnimationHandler{}
	task := &models.SceneAnimationGenerationTask{
		Model:    "happywan",
		Ratio:    "16:9",
		Duration: 45,
	}
	taskID, err := handler.createWanGenerationTask(
		context.Background(),
		server.Client(),
		task,
		"prompt",
		[]resolvedAnimationReferenceAsset{{SignedURL: "https://example.com/a.png"}},
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("createWanGenerationTask returned error: %v", err)
	}
	if taskID != "task-happy" {
		t.Fatalf("taskID = %q, want task-happy", taskID)
	}

	parameters, _ := received["parameters"].(map[string]any)
	if _, exists := parameters["prompt_extend"]; exists {
		t.Errorf("happywan request must not carry prompt_extend: %v", parameters)
	}
	if got := parameters["reference_task_type"]; got != "reference" {
		t.Errorf("reference_task_type = %v, want reference", got)
	}
	if got := parameters["resolution"]; got != "720P" {
		t.Errorf("resolution = %v, want 720P", got)
	}
	if got := parameters["duration"]; got != float64(45) {
		t.Errorf("duration = %v, want 45", got)
	}
}

// 万相 3.0 请求保持原有行为：携带 prompt_extend=true，不传 reference_task_type
func TestCreateWanGenerationTaskWan3RequestBody(t *testing.T) {
	originalConfig := config.Cfg
	config.Cfg = &config.Config{Wan: config.WanConfig{APIKey: "test-key"}}
	defer func() { config.Cfg = originalConfig }()

	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &received); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		_, _ = w.Write([]byte(`{"output":{"task_id":"task-wan","task_status":"PENDING"}}`))
	}))
	defer server.Close()
	config.Cfg.Wan.APIBaseURL = server.URL

	handler := AnimationHandler{}
	task := &models.SceneAnimationGenerationTask{Model: "wan3.0-video", Ratio: "16:9", Duration: -1}
	if _, err := handler.createWanGenerationTask(context.Background(), server.Client(), task, "prompt", nil, nil, nil); err != nil {
		t.Fatalf("createWanGenerationTask returned error: %v", err)
	}

	parameters, _ := received["parameters"].(map[string]any)
	if got := parameters["prompt_extend"]; got != true {
		t.Errorf("prompt_extend = %v, want true", got)
	}
	if _, exists := parameters["reference_task_type"]; exists {
		t.Errorf("wan3.0 request must not carry reference_task_type: %v", parameters)
	}
}
