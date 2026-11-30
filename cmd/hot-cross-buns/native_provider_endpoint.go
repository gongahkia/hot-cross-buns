package main

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/localmodel"
	"github.com/gongahkia/hot-cross-buns/internal/modelcatalog"
)

var endpointProviderID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

type localEndpointReview struct {
	id        string
	expires   time.Time
	settings  config.Settings
	candidate config.CustomProvider
}

func localChatEndpoint(raw string) (string, error) {
	return reviewedChatEndpoint(raw, false)
}

func reviewedChatEndpoint(raw string, private bool) (string, error) {
	resolve := localmodel.LocalURL
	if private {
		resolve = localmodel.SelfHostedURL
	}
	endpoint, err := resolve(raw)
	if err != nil || !private && endpoint.Scheme != "http" || endpoint.Port() == "" {
		if private {
			return "", errors.New("enter a literal private IP address with a port")
		}
		return "", errors.New("enter a loopback HTTP address with a port")
	}
	switch strings.TrimRight(endpoint.Path, "/") {
	case "", "/v1", "/v1/chat/completions":
		endpoint.Path = "/v1/chat/completions"
	case "/v3", "/v3/chat/completions":
		endpoint.Path = "/v3/chat/completions"
	default:
		return "", errors.New("enter the base address or its /v1 or /v3 Chat Completions endpoint")
	}
	return endpoint.String(), nil
}

func (b *nativeProviderBackend) endpointAction(a modelcatalog.NativeProviderAction) (r modelcatalog.NativeProviderResult) {
	r.RequestID, r.Action = a.RequestID, a.Action
	fail := func(message string) modelcatalog.NativeProviderResult { r.Error = message; return r }
	if a.Action == "endpoint_save" {
		review := b.endpointReview
		if review == nil || a.ReviewID != review.id || time.Now().After(review.expires) {
			return fail("Review the current local model catalog before importing.")
		}
		b.endpointReview = nil
		store := reviewedCloudSettings{store: b.settings, expected: review.settings}
		err := store.Update(func(current *config.Settings) error {
			current.CustomProviders = setCustomProvider(current.CustomProviders, review.candidate)
			return nil
		})
		if errors.Is(err, errProviderReviewChanged) {
			return fail("Settings changed during review. Discover the models again.")
		}
		if err != nil {
			return fail("The local configuration could not be saved.")
		}
		r.Provider, r.Confirmed, r.Changed = review.candidate.ID, true, true
		return r
	}
	b.endpointReview = nil
	if a.Input == nil || !endpointProviderID.MatchString(a.Provider) || len(a.Input.Endpoint) > 2048 {
		return fail("Enter a provider ID using lowercase letters, digits and hyphens, and a local endpoint.")
	}
	if err := reservedCustomProviderIDError(a.Provider); err != nil {
		return fail(err.Error())
	}
	selfHosted := a.Input.EndpointMode == "self_hosted"
	encoded, err := reviewedChatEndpoint(a.Input.Endpoint, selfHosted)
	if err != nil {
		return fail(err.Error())
	}
	settings, err := b.settings.Load()
	if err != nil {
		return fail("Configuration could not be read.")
	}
	candidate := config.CustomProvider{ID: a.Provider, BaseURL: encoded, SelfHosted: selfHosted}
	if existing, ok := findCustomProvider(settings.CustomProviders, a.Provider); ok {
		endpoint, err := reviewedChatEndpoint(existing.BaseURL, existing.SelfHosted)
		if err != nil || endpoint != encoded || existing.APIKeyEnv != "" || existing.SelfHosted != selfHosted {
			return fail("This provider ID is already configured for a different connection. Choose another ID.")
		}
		candidate = existing
		candidate.BaseURL = encoded
		candidate.Models = slices.Clone(existing.Models)
	}
	if value, present := a.Input.Options["native_structured"]; present {
		switch value {
		case "true":
			candidate.NativeStructured = true
		case "false":
			candidate.NativeStructured = false
		default:
			return fail("Choose whether the server supports native JSON schema.")
		}
	}
	newClient := localmodel.HTTPClient
	if selfHosted {
		newClient = localmodel.SelfHostedHTTPClient
	}
	client, err := newClient(encoded)
	if err != nil {
		return fail("The local connection could not be prepared.")
	}
	defer client.CloseIdleConnections()
	models, err := discoverCompatibleModels(candidate, client)
	if err != nil {
		return fail("The model list could not be read. Start the local server and check its models endpoint. This import uses a keyless connection.")
	}
	if len(models) == 0 || len(models) > 128 {
		return fail("Expose between 1 and 128 model IDs on the local server before importing.")
	}
	for _, name := range models {
		if !slices.Contains(candidate.Models, name) {
			candidate.Models = append(candidate.Models, name)
		}
	}
	if len(candidate.Models) > 128 {
		return fail("Use a separate provider ID for this catalog. The existing catalog would exceed 128 models.")
	}
	if candidate.DefaultModel == "" {
		candidate.DefaultModel = models[0]
	}
	reviewID := providerNonce()
	if reviewID == "" {
		return fail("A secure review identity could not be created.")
	}
	b.endpointReview = &localEndpointReview{id: reviewID, expires: time.Now().Add(5 * time.Minute), settings: settings, candidate: candidate}
	r.Provider = candidate.ID
	r.Review = &modelcatalog.NativeProviderReview{ID: reviewID, Provider: candidate.ID, Models: models, Destination: encoded, Operation: "import", CredentialAction: "none"}
	if candidate.NativeStructured {
		r.Review.Options = map[string]string{"native_structured": "true"}
	}
	return r
}
