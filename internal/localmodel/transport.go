package localmodel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
)

// LocalURL canonicalizes localhost without DNS and accepts only literal loopback HTTP.
func LocalURL(raw string) (*url.URL, error) {
	return inferenceURL(raw, false)
}

// SelfHostedURL accepts literal private IPs for a server the user explicitly
// identifies as their own. Managed runtime control remains loopback-only.
func SelfHostedURL(raw string) (*url.URL, error) {
	return inferenceURL(raw, true)
}

func inferenceURL(raw string, private bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || u.Opaque != "" {
		return nil, errors.New("local endpoint must be loopback HTTP without credentials, query or fragment")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "localhost." {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() && !(private && ip.IsPrivate()) {
		return nil, errors.New("local endpoint must use a literal loopback address or localhost")
	}
	port := u.Port()
	if port != "" {
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n == 0 {
			return nil, errors.New("invalid local endpoint port")
		}
	}
	if port == "" {
		if strings.Contains(host, ":") {
			u.Host = "[" + host + "]"
		} else {
			u.Host = host
		}
	} else {
		u.Host = net.JoinHostPort(host, port)
	}
	if u.Scheme == "https" && !private {
		if _, _, err := RuntimeTLS(u.String()); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// HTTPClient pins runtime control requests to this origin, refuses redirects and bypasses proxies.
func HTTPClient(raw string) (*http.Client, error) {
	return httpClient(raw, nil, false, false, 5*time.Second)
}

func SelfHostedHTTPClient(raw string) (*http.Client, error) {
	return httpClient(raw, nil, true, false, 5*time.Second)
}

// ChatHTTPClient allows time for nonstreaming inference on an explicitly configured endpoint.
// The caller's request context can still impose a shorter deadline.
func ChatHTTPClient(raw string, selfHosted bool) (*http.Client, error) {
	return httpClient(raw, nil, selfHosted, true, 5*time.Minute)
}

// VerifiedHTTPClient checks a connected peer before any HTTP data is written.
// The owned controller uses this for its separate child listener.
func VerifiedHTTPClient(raw string, verify func() error) (*http.Client, error) {
	return httpClient(raw, verify, false, false, 5*time.Second)
}
func httpClient(raw string, verify func() error, private, inference bool, headerTimeout time.Duration) (*http.Client, error) {
	u, err := inferenceURL(raw, private)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{Proxy: nil, MaxResponseHeaderBytes: 64 * 1024, MaxConnsPerHost: 2, MaxIdleConns: 2, MaxIdleConnsPerHost: 2, IdleConnTimeout: 10 * time.Second, ResponseHeaderTimeout: headerTimeout, DisableCompression: true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, _, e := net.SplitHostPort(address)
			if ip := net.ParseIP(host); e != nil || ip == nil || !ip.Equal(net.ParseIP(u.Hostname())) {
				return nil, errors.New("local transport refused destination")
			}
			connection, err := dialer.DialContext(ctx, network, address)
			if err == nil && verify != nil {
				if err = verify(); err != nil {
					connection.Close()
					return nil, err
				}
			}
			return connection, err
		},
	}
	token := ""
	if u.Scheme == "https" && !private {
		transport.TLSClientConfig, token, err = RuntimeTLS(u.String())
		if err != nil {
			return nil, err
		}
	}
	return &http.Client{Transport: localTransport{origin: u.Host, scheme: u.Scheme, token: token, transport: transport, inference: inference}, Timeout: 10 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("local transport refuses redirects") }}, nil
}

type localTransport struct {
	origin    string
	scheme    string
	token     string
	transport *http.Transport
	inference bool
}

func (t localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != t.scheme || r.URL.Host != t.origin || r.URL.User != nil || r.URL.RawQuery != "" || r.URL.Fragment != "" {
		return nil, errors.New("local transport refused destination")
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get("Proxy-Authorization") != "" || r.Header.Get("Cookie") != "" {
		return nil, errors.New("managed local inference does not accept credentials")
	}
	if r.Header.Get(RuntimeTokenHeader) != "" {
		return nil, errors.New("runtime authentication is host-owned")
	}
	if t.token != "" {
		r = r.Clone(r.Context())
		r.Header.Set(RuntimeTokenHeader, t.token)
	}
	response, err := t.transport.RoundTrip(r)
	if err != nil {
		if r.Context().Err() != nil {
			return nil, r.Context().Err()
		}
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return nil, os.ErrDeadlineExceeded
		}
		if t.inference && r.Method == http.MethodPost {
			// Return only stable causes. The network error may contain paths,
			// addresses or incidental transport details.
			for _, cause := range []error{syscall.ECONNREFUSED, syscall.ECONNRESET, syscall.EPIPE, io.EOF, io.ErrUnexpectedEOF} {
				if errors.Is(err, cause) {
					return nil, agent.TransientError{Err: cause}
				}
			}
		}
		return nil, errors.New("local transport failed")
	}
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		response.Body.Close()
		return nil, errors.New("local transport refuses redirects")
	}
	if response.StatusCode < 200 || response.StatusCode >= 400 {
		// Preserve structured inference failure diagnostics without retaining untrusted error bodies.
		response.Body.Close()
		response.Body = io.NopCloser(strings.NewReader(""))
		response.ContentLength = 0
		return response, nil
	}
	limit := int64(maxResponseBytes)
	if r.URL.Path == "/api/pull" {
		limit = 64 * 1024 * 1024
	}
	response.Body = &boundedBody{ReadCloser: response.Body, remaining: limit}
	return response, nil
}
func (t localTransport) CloseIdleConnections() { t.transport.CloseIdleConnections() }

type boundedBody struct {
	io.ReadCloser
	remaining int64
}

func (b *boundedBody) Read(p []byte) (int, error) {
	if b.remaining == 0 {
		var probe [1]byte
		n, err := b.ReadCloser.Read(probe[:])
		if n > 0 {
			return 0, errors.New("local response exceeds limit")
		}
		return 0, err
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.ReadCloser.Read(p)
	b.remaining -= int64(n)
	return n, err
}
