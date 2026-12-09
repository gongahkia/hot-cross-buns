package extension

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// egressProxy is a per-call HTTP proxy on 127.0.0.1. The sandbox lets a tool
// connect only to this port, and the proxy forwards only to declared hosts
// whose addresses are public. HTTPS uses CONNECT, so the proxy sees the host
// name but never the traffic.
type egressProxy struct {
	declared []string
	listener net.Listener
	server   *http.Server
	// lookup and allowAddress are seams for tests that serve on loopback.
	lookup       func(context.Context, string) ([]net.IPAddr, error)
	allowAddress func(net.IP) bool

	mu      sync.Mutex
	blocked []string
}

func startEgressProxy(declared []string) (*egressProxy, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start extension network proxy: %w", err)
	}
	proxy := &egressProxy{declared: declared, listener: listener, lookup: egressLookup, allowAddress: egressAllowAddress}
	proxy.server = &http.Server{Handler: proxy, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = proxy.server.Serve(listener) }()
	return proxy, nil
}

func (p *egressProxy) URL() string { return "http://" + p.listener.Addr().String() }

func (p *egressProxy) Port() int { return p.listener.Addr().(*net.TCPAddr).Port }

func (p *egressProxy) Close() { _ = p.server.Close() }

// Blocked lists refused destinations, in order, without duplicates.
func (p *egressProxy) Blocked() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.blocked...)
}

func (p *egressProxy) refuse(destination, reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry := destination + " (" + reason + ")"
	for _, existing := range p.blocked {
		if existing == entry {
			return
		}
	}
	if len(p.blocked) < 16 {
		p.blocked = append(p.blocked, entry)
	}
}

// Seams for tests that serve on loopback under a made-up name.
var (
	egressLookup       = net.DefaultResolver.LookupIPAddr
	egressAllowAddress = publicAddress
)

var errRefused = errors.New("refused by extension network permissions")

// dial resolves host and connects to its first allowed address. Dialing the
// checked address, not the name, keeps a later DNS answer from redirecting
// the connection to this computer or the local network.
func (p *egressProxy) dial(ctx context.Context, host string, port int) (net.Conn, error) {
	destination := net.JoinHostPort(host, strconv.Itoa(port))
	if !NetworkHostAllowed(p.declared, host, port) {
		p.refuse(destination, "not declared")
		return nil, errRefused
	}
	addresses, err := p.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, address := range addresses {
		if !p.allowAddress(address.IP) {
			p.refuse(destination, "resolves to a private address")
			return nil, errRefused
		}
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("no address for %s", host)
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, "tcp", net.JoinHostPort(addresses[0].IP.String(), strconv.Itoa(port)))
}

func publicAddress(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	// Carrier-grade NAT and the IPv4-mapped forms of the ranges above.
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64 {
		return false
	}
	return true
}

func splitDestination(hostport string, defaultPort int) (string, int, error) {
	host, value, err := net.SplitHostPort(hostport)
	if err != nil {
		return hostport, defaultPort, nil
	}
	port, err := strconv.Atoi(value)
	if err != nil {
		return "", 0, err
	}
	return host, port, nil
}

func (p *egressProxy) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodConnect {
		p.tunnel(writer, request)
		return
	}
	if request.URL.Scheme != "http" || request.URL.Host == "" {
		http.Error(writer, "the extension proxy forwards http:// requests and https:// through CONNECT", http.StatusBadRequest)
		return
	}
	host, port, err := splitDestination(request.URL.Host, 80)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return p.dial(ctx, host, port)
		},
	}
	defer transport.CloseIdleConnections()
	outbound := request.Clone(request.Context())
	outbound.RequestURI = ""
	for _, header := range []string{"Proxy-Connection", "Proxy-Authorization", "Connection", "Keep-Alive", "Te", "Trailer", "Upgrade"} {
		outbound.Header.Del(header)
	}
	response, err := transport.RoundTrip(outbound)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, errRefused) {
			status = http.StatusForbidden
		}
		http.Error(writer, err.Error(), status)
		return
	}
	defer response.Body.Close()
	for name, values := range response.Header {
		for _, value := range values {
			writer.Header().Add(name, value)
		}
	}
	writer.WriteHeader(response.StatusCode)
	_, _ = io.Copy(writer, response.Body)
}

func (p *egressProxy) tunnel(writer http.ResponseWriter, request *http.Request) {
	host, port, err := splitDestination(request.Host, 443)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	upstream, err := p.dial(request.Context(), host, port)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, errRefused) {
			status = http.StatusForbidden
		}
		http.Error(writer, err.Error(), status)
		return
	}
	hijacker, ok := writer.(http.Hijacker)
	if !ok {
		upstream.Close()
		http.Error(writer, "tunnelling unsupported", http.StatusInternalServerError)
		return
	}
	client, buffered, err := hijacker.Hijack()
	if err != nil {
		upstream.Close()
		return
	}
	_, _ = client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
	done := make(chan struct{}, 2)
	go func() {
		if buffered.Reader.Buffered() > 0 {
			pending := make([]byte, buffered.Reader.Buffered())
			_, _ = io.ReadFull(buffered.Reader, pending)
			_, _ = upstream.Write(pending)
		}
		_, _ = io.Copy(upstream, client)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, upstream)
		done <- struct{}{}
	}()
	<-done
	client.Close()
	upstream.Close()
	<-done
}
