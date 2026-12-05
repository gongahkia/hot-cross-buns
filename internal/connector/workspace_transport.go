package connector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var trelloCredential = regexp.MustCompile(`^([A-Za-z0-9_-]+):([A-Za-z0-9_-]+)$`)

func ValidateWorkspaceToken(d Descriptor, token string) error {
	if d.Kind == "trello" && !trelloCredential.MatchString(token) {
		return errors.New("enter the Trello credential in API_KEY:API_TOKEN format")
	}
	return nil
}

func workspaceAuthorization(header http.Header, d Descriptor, token string) error {
	switch d.Kind {
	case "clickup":
		if d.Authentication == AuthBearer {
			header.Set("Authorization", token)
		}
	case "figma":
		if d.Authentication == AuthBearer {
			header.Del("Authorization")
			header.Set("X-Figma-Token", token)
		}
	case "trello":
		parts := trelloCredential.FindStringSubmatch(token)
		if len(parts) == 0 {
			return ValidateWorkspaceToken(d, token)
		}
		header.Set("Authorization", fmt.Sprintf(`OAuth oauth_consumer_key="%s", oauth_token="%s"`, parts[1], parts[2]))
	}
	return nil
}

func zoomTranscriptURL(d Descriptor, value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Fragment != "" || !strings.HasPrefix(u.Path, "/rec/meeting/transcript/download/") {
		return nil, errors.New("Zoom returned an invalid transcript download URL")
	}
	base, _ := url.Parse(d.Resource)
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "https" && u.Port() == "" && (host == "zoom.us" || strings.HasSuffix(host, ".zoom.us")) ||
		u.Scheme == "http" && base.Scheme == "http" && u.Host == base.Host && isLoopbackHost(host) {
		return u, nil
	}
	return nil, errors.New("Zoom returned a transcript download outside the trusted service")
}

func (r Runtime) zoomTranscript(ctx context.Context, d Descriptor, result Result) (Result, error) {
	var metadata struct {
		DownloadURL string `json:"download_url"`
		CanDownload *bool  `json:"can_download"`
	}
	if json.Unmarshal(result.Data, &metadata) != nil || metadata.CanDownload != nil && !*metadata.CanDownload || metadata.DownloadURL == "" {
		return Result{}, errors.New("Zoom has no downloadable transcript for this meeting")
	}
	target, err := zoomTranscriptURL(d, metadata.DownloadURL)
	if err != nil {
		return Result{}, err
	}
	token, err := r.bearerToken(ctx, d)
	if err != nil {
		return Result{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return Result{}, errors.New("Zoom returned an unusable transcript download URL")
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "text/vtt, text/plain")
	response, err := r.httpClient().Do(request)
	if err != nil {
		return Result{}, errors.New("Zoom transcript download failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Result{}, HTTPStatusError{ConnectorID: d.ID, StatusCode: response.StatusCode}
	}
	const transcriptLimit = 96 * 1024
	data, err := io.ReadAll(io.LimitReader(response.Body, transcriptLimit+1))
	if err != nil || len(data) == 0 {
		return Result{}, errors.New("Zoom returned no readable transcript")
	}
	truncated := len(data) > transcriptLimit
	if truncated {
		data = data[:transcriptLimit]
	}
	text := strings.ToValidUTF8(string(data), "\uFFFD")
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "<") {
		return Result{}, errors.New("Zoom returned markup instead of a transcript")
	}
	result.Data = nativeJSON(map[string]any{"transcript": text, "truncated": truncated})
	if len(result.Data) > maxHTTPJSONBytes {
		return Result{}, errors.New("Zoom transcript exceeds the connected source response limit")
	}
	digest := sha256.Sum256(result.Data)
	result.Provenance.Bytes = int64(len(result.Data))
	result.Provenance.SHA256 = hex.EncodeToString(digest[:])
	return result, nil
}
