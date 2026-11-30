package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/localmodel"
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
)

func TestManagedLocalInferenceUsesContainedTransport(t *testing.T) {
	useGenerousLocalModelHost(t)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", t.TempDir())
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected local credential")
		}
		if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" {
			t.Error("inference protocol changed")
		}
		w.Header().Set("Location", "https://off-host.invalid/never-contact")
		w.WriteHeader(307)
	}))
	defer server.Close()
	provider := config.CustomProvider{ID: "hot-cross-buns-local", BaseURL: server.URL + "/v1/chat/completions", Models: []string{"qwen3:4b"}, DefaultModel: "qwen3:4b"}
	executor, err := newCustomExecutorConfiguration(config.Default(), provider, "qwen3:4b", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Model.Complete(context.Background(), agent.TurnRequest{}); err == nil {
		t.Fatal("redirect accepted")
	}
	if calls.Load() != 1 {
		t.Fatal("unexpected request count")
	}
	provider.APIKeyEnv = "FIXTURE_API_KEY"
	t.Setenv("FIXTURE_API_KEY", "INERT_NEVER_TRANSMIT")
	if _, err := newCustomExecutorConfiguration(config.Default(), provider, "qwen3:4b", ""); err == nil {
		t.Fatal("managed local credential accepted")
	}
	if calls.Load() != 1 {
		t.Fatal("credential check made a request")
	}
}

func TestManagedLaptopModelRequestsNativeToolCallsWithoutThinking(t *testing.T) {
	useGenerousLocalModelHost(t)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Reasoning   string   `json:"reasoning_effort"`
			Temperature *float64 `json:"temperature"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Reasoning != "none" || body.Temperature == nil || *body.Temperature != 0 {
			t.Errorf("unexpected laptop generation settings: %+v (%v)", body, err)
		}
		fmt.Fprint(w, `{"choices":[{"message":{"tool_calls":[{"id":"read-1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"source/stock.csv\"}"}}]}}]}`)
	}))
	defer server.Close()
	provider := config.CustomProvider{ID: "hot-cross-buns-local", BaseURL: server.URL + "/v1/chat/completions", Models: []string{"qwen3:1.7b"}, DefaultModel: "qwen3:1.7b"}
	executor, err := newCustomExecutorConfiguration(config.Default(), provider, "", "")
	if err != nil {
		t.Fatal(err)
	}
	turn, err := executor.Model.Complete(context.Background(), agent.TurnRequest{
		Tools: []agent.ToolDefinition{{Name: "read_file", Parameters: json.RawMessage(`{"type":"object"}`)}},
	})
	if err != nil || len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != "read_file" {
		t.Fatalf("expected a native read_file call, got %#v (%v)", turn.ToolCalls, err)
	}
}

func TestManagedLocalModelPassesThroughTheGuidedOutputSchema(t *testing.T) {
	useGenerousLocalModelHost(t)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tools     []json.RawMessage `json:"tools"`
			Reasoning string            `json:"reasoning_effort"`
			Format    struct {
				Type   string `json:"type"`
				Schema struct {
					Name   string `json:"name"`
					Strict bool   `json:"strict"`
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if body.Format.Type == "" {
			if body.Reasoning != "" {
				t.Errorf("ordinary 4B turn reasoning effort = %q", body.Reasoning)
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"Ana"}}]}`)
			return
		}
		if len(body.Tools) != 0 || body.Reasoning != "none" || body.Format.Type != "json_schema" ||
			body.Format.Schema.Name != "fixture_extraction" || !body.Format.Schema.Strict {
			t.Errorf("invalid structured request: %+v", body)
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"owner\":\"Ana\"}"}}]}`)
	}))
	defer server.Close()
	for _, model := range []string{"qwen3:1.7b", "qwen3:4b"} {
		t.Run(model, func(t *testing.T) {
			provider := config.CustomProvider{ID: localmodel.ProviderID, BaseURL: server.URL + "/v1/chat/completions", Models: []string{model}, DefaultModel: model}
			executor, err := newCustomExecutorConfiguration(config.Default(), provider, "", "")
			if err != nil {
				t.Fatal(err)
			}
			result, err := agent.CompleteStructured[map[string]string](context.Background(), executor.Model, agent.TurnRequest{}, agent.OutputContract{
				Name: "fixture_extraction", Schema: json.RawMessage(`{"type":"object","properties":{"owner":{"type":"string"}},"required":["owner"],"additionalProperties":false}`),
			}, nil)
			if err != nil || result["owner"] != "Ana" {
				t.Fatalf("result=%v error=%v", result, err)
			}
			if model == "qwen3:4b" {
				turn, err := executor.Model.Complete(context.Background(), agent.TurnRequest{})
				if err != nil || turn.Text != "Ana" {
					t.Fatalf("ordinary turn=%v error=%v", turn, err)
				}
			}
		})
	}
}

func TestResidentCreditRequiresExactModelDigestAndContext(t *testing.T) {
	model, _ := localmodel.Resolve("qwen3-1.7b")
	digest := strings.Repeat("a", 64)
	host := localmodel.Host{TotalMemoryBytes: 8_000_000_000, AvailableMemoryBytes: 2_000_000_000}
	loaded := localmodel.InstalledModel{
		Name: model.OllamaModel, Digest: "sha256:" + digest,
		ContextLength: localmodel.ManagedContextWindow, ResidentRAM: 4_000_000_000,
	}
	got := creditResidentModelMemory(host, model, []localmodel.InstalledModel{loaded}, localmodel.ManagedContextWindow, digest)
	if got.AvailableMemoryBytes != host.AvailableMemoryBytes+model.DownloadBytes {
		t.Errorf("RAM after credit = %d", got.AvailableMemoryBytes)
	}
	for _, change := range []func(*localmodel.InstalledModel){
		func(entry *localmodel.InstalledModel) { entry.Name = "qwen3:4b" },
		func(entry *localmodel.InstalledModel) { entry.Digest = strings.Repeat("b", 64) },
		func(entry *localmodel.InstalledModel) { entry.ContextLength /= 2 },
		func(entry *localmodel.InstalledModel) { entry.ResidentRAM = 0 },
	} {
		entry := loaded
		change(&entry)
		got := creditResidentModelMemory(host, model, []localmodel.InstalledModel{entry}, localmodel.ManagedContextWindow, digest)
		if got.AvailableMemoryBytes != host.AvailableMemoryBytes {
			t.Errorf("credited an incompatible resident model: %+v", entry)
		}
	}
}
func BenchmarkNativeLocalReadOnlyStatus(b *testing.B) {
	store, _ := config.New(b.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			b.Fatal("mutation")
		}
		if r.URL.Path == "/api/version" {
			fmt.Fprint(w, `{"version":"fixture"}`)
		} else {
			fmt.Fprint(w, `{"models":[]}`)
		}
	}))
	defer server.Close()
	if err := store.Update(func(s *config.Settings) error {
		s.CustomProviders = []config.CustomProvider{{ID: "hot-cross-buns-local", BaseURL: server.URL + "/v1/chat/completions", Models: []string{"qwen3:4b"}, DefaultModel: "qwen3:4b"}}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	backend := &nativeProviderBackend{settings: store, stateDir: b.TempDir()}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := backend.Apply(modelcatalog.NativeProviderAction{RequestID: fmt.Sprintf("observe-%d", i), Action: "local_status"})
		if r.Local == nil || r.Error != "" {
			b.Fatal("status failed")
		}
	}
}

func TestManagedLocalInferenceRejectsOversizedCompletedJSON(t *testing.T) {
	useGenerousLocalModelHost(t)
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	t.Setenv("HOT_CROSS_BUNS_STATE_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"inert"}}]}`)
		fmt.Fprint(w, strings.Repeat(" ", 2*1024*1024))
	}))
	defer server.Close()
	p := config.CustomProvider{ID: "hot-cross-buns-local", BaseURL: server.URL + "/v1/chat/completions", Models: []string{"qwen3:4b"}, DefaultModel: "qwen3:4b"}
	executor, err := newCustomExecutorConfiguration(config.Default(), p, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Model.Complete(context.Background(), agent.TurnRequest{}); err == nil {
		t.Fatal("oversized inference response accepted")
	}
}
