package main

import (
	"errors"
	"net/http"
	"testing"

	"github.com/gongahkia/hot-cross-buns/internal/config"
)

func TestFreshInferencePolicyBlocksCloudAndHonorsExplicitMode(t *testing.T) {
	t.Setenv("HOT_CROSS_BUNS_CONFIG_DIR", t.TempDir())
	t.Setenv("OPENAI_API_KEY", "fixture-only")
	store, err := config.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := store.Load()
	if err != nil || !settings.LocalOnly() {
		t.Fatalf("fresh policy = %+v, error = %v", settings.InferenceMode, err)
	}
	if _, err := nativeWorkModel("openai", "gpt-5", ""); !errors.Is(err, errLocalInference) {
		t.Fatalf("cloud model admission = %v", err)
	}
	settings.InferenceMode = "allow_cloud"
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := nativeWorkModel("openai", "gpt-5", ""); err != nil {
		t.Fatalf("explicit cloud opt-in = %v", err)
	}
	settings.InferenceMode = "local_only"
	if err := store.Save(settings); err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest("POST", "https://192.0.2.1/v1/chat/completions", nil)
	if _, err := (inferenceTransport{}).RoundTrip(request); !errors.Is(err, errLocalInference) {
		t.Fatalf("captured cloud transport did not recheck policy: %v", err)
	}
}

func TestLocalInferenceAcceptsOnlyReviewedPrivateDestinations(t *testing.T) {
	for _, test := range []struct {
		configured, requested string
		selfHosted, allowed   bool
	}{
		{"http://localhost:8080/v1/chat/completions", "", false, true},
		{"http://192.168.1.20:8080/v1/chat/completions", "", false, false},
		{"http://192.168.1.20:8080/v1/chat/completions", "", true, true},
		{"http://192.168.1.20:8080/v1/chat/completions", "http://192.168.1.21:8080/v1/chat/completions", true, false},
		{"http://remote.example:8080/v1/chat/completions", "", true, false},
	} {
		endpoint := test.requested
		if endpoint == "" {
			endpoint = test.configured
		}
		provider := config.CustomProvider{BaseURL: test.configured, SelfHosted: test.selfHosted}
		if got := localInferenceEndpoint(provider, endpoint); got != test.allowed {
			t.Errorf("%s: eligible = %t, want %t", endpoint, got, test.allowed)
		}
	}
}
