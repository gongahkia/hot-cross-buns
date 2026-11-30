package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/localmodel"
	"github.com/gongahkia/hot-cross-buns/internal/retrieval"
)

var errLocalInference = errors.New("Local Only is enabled. Choose a local model in Models or explicitly allow cloud inference.")

func localInferenceEndpoint(provider config.CustomProvider, endpoint string) bool {
	if provider.APIKeyEnv != "" {
		return false
	}
	if provider.SelfHosted && endpoint == provider.BaseURL {
		_, err := localmodel.SelfHostedURL(endpoint)
		return err == nil
	}
	_, err := localmodel.LocalURL(endpoint)
	return err == nil
}

// Check captured cloud adapters again at request time after a mode change.
func checkCloudInference() error {
	settings, err := loadSettings()
	if err != nil {
		return err
	}
	if settings.LocalOnly() {
		return errLocalInference
	}
	return nil
}

type inferenceTransport struct{}

func (inferenceTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := checkCloudInference(); err != nil {
		return nil, err
	}
	return http.DefaultTransport.RoundTrip(request)
}

type cloudRecallPolicy struct{ retrieval.Embedder }

func (e cloudRecallPolicy) Embed(ctx context.Context, input []string) ([][]float32, error) {
	if err := checkCloudInference(); err != nil {
		return nil, err
	}
	return e.Embedder.Embed(ctx, input)
}
