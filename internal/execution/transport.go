package execution

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/puchkovs/gateway-core/internal/catalog"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/domain"
)

type endpoint struct {
	url     url.URL
	address string
	local   bool
}

type endpointKey struct{}

type dialBinding struct {
	endpoint endpoint
	request  context.Context
}

func endpointFor(d catalog.EndpointDescriptor, path string) (endpoint, error) {
	u, err := url.Parse(d.BaseURL())
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" ||
		u.ForceQuery || u.Fragment != "" || u.RawPath != "" || u.Opaque != "" ||
		u.Path != "" && u.Path != "/" || strings.Contains(u.Hostname(), "%") || strings.HasSuffix(u.Host, ":") {
		return endpoint{}, endpointError()
	}
	host, port := u.Hostname(), u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || port != strconv.Itoa(n) {
		return endpoint{}, endpointError()
	}
	address := net.JoinHostPort(host, port)
	ip, ipErr := netip.ParseAddr(host)
	local := ipErr == nil && !ip.Is4In6() && ip.IsLoopback() &&
		(d.Adapter() == "mock" || d.Adapter() == "ollama") &&
		slices.Contains(d.AllowExact(), address)
	switch {
	case u.Scheme == "http" && local:
	case u.Scheme == "https":
		if ipErr == nil && !local && !publicIP(ip) || ipErr != nil && ambiguousHost(host) {
			return endpoint{}, endpointError()
		}
	default:
		return endpoint{}, endpointError()
	}
	u.Path = path
	return endpoint{url: *u, address: address, local: local}, nil
}

var errEndpointPolicy = errors.New("execution: invalid endpoint")

func endpointError() error { return errEndpointPolicy }

// Reject ambiguous numeric hosts. Names otherwise use ordinary DNS labels.
func ambiguousHost(host string) bool {
	if len(host) > 253 || strings.HasSuffix(host, ".") {
		return true
	}
	onlyNumeric := true
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return true
		}
		if strings.HasPrefix(strings.ToLower(label), "0x") {
			return true
		}
		for _, c := range label {
			if c >= '0' && c <= '9' {
				continue
			}
			onlyNumeric = false
			if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '-') {
				return true
			}
		}
	}
	return onlyNumeric
}

var publicV6 = netip.MustParsePrefix("2000::/3")
var deniedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

func publicIP(ip netip.Addr) bool {
	if ip.Zone() != "" || ip.Is4In6() {
		return false
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !publicV6.Contains(ip) {
		return false
	}
	for _, prefix := range deniedPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

type lookupIP func(context.Context, string, string) ([]netip.Addr, error)

func validateAddresses(ctx context.Context, address string, local bool, lookup lookupIP) ([]netip.Addr, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, endpointError()
	}
	var ips []netip.Addr
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
		ips = []netip.Addr{ip}
	} else {
		if local || ambiguousHost(host) {
			return nil, endpointError()
		}
		ips, err = lookup(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 || len(ips) > 64 {
			return nil, endpointError()
		}
	}
	for _, ip := range ips {
		if !publicIP(ip) && !(local && ip.IsLoopback() && !ip.Is4In6() && ip.Zone() == "") {
			return nil, endpointError()
		}
	}
	return ips, nil
}

func newTransport(c config.Config) *http.Transport {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	transport := &http.Transport{
		Protocols: protocols, DisableCompression: true,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		ResponseHeaderTimeout:  milliseconds(c.Transport.HeaderTimeoutMs),
		MaxResponseHeaderBytes: 16 * 1024,
		MaxIdleConns:           c.Admission.ActiveGlobal, MaxIdleConnsPerHost: c.Admission.PerDeployment,
		MaxConnsPerHost: c.Admission.PerDeployment, IdleConnTimeout: 30 * time.Second,
	}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		ctx, closeContext, e, err := boundDialContext(ctx, address)
		if err != nil {
			return nil, err
		}
		defer closeContext()
		return dialEndpoint(ctx, network, address, e.local, milliseconds(c.Transport.DialTimeoutMs))
	}
	transport.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		ctx, closeContext, e, err := boundDialContext(ctx, address)
		if err != nil {
			return nil, err
		}
		defer closeContext()
		conn, err := dialEndpoint(ctx, network, address, e.local, milliseconds(c.Transport.DialTimeoutMs))
		if err != nil {
			return nil, err
		}
		if trace := httptrace.ContextClientTrace(ctx); trace != nil && trace.TLSHandshakeStart != nil {
			trace.TLSHandshakeStart()
		}
		cfg := transport.TLSClientConfig.Clone()
		cfg.ServerName = e.url.Hostname()
		cfg.NextProtos = []string{"http/1.1"}
		secure := tls.Client(conn, cfg)
		handshake, cancel := context.WithTimeout(ctx, milliseconds(c.Transport.TlsTimeoutMs))
		defer cancel()
		if err := secure.HandshakeContext(handshake); err != nil {
			_ = conn.Close()
			return nil, err
		}
		return secure, nil
	}
	return transport
}

// net/http detaches in-progress dials from the initiating request for pooling.
// Keep DNS, TCP and TLS cancellable until that connection is ready to pool.
func boundDialContext(ctx context.Context, address string) (context.Context, func(), endpoint, error) {
	b, ok := ctx.Value(endpointKey{}).(dialBinding)
	if !ok || !strings.EqualFold(b.endpoint.address, address) {
		return nil, nil, endpoint{}, endpointError()
	}
	dial, cancel := context.WithCancel(b.request)
	stop := context.AfterFunc(ctx, cancel)
	return dial, func() { stop(); cancel() }, b.endpoint, nil
}

func dialEndpoint(ctx context.Context, network, address string, local bool, limit time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	ips, err := validateAddresses(ctx, address, local, net.DefaultResolver.LookupNetIP)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	_, port, _ := net.SplitHostPort(address)
	dialer := net.Dialer{KeepAlive: 30 * time.Second}
	return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
}

func milliseconds(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }

func transportCode(err error) domain.Code {
	var network net.Error
	if errors.Is(err, context.Canceled) {
		return domain.Cancelled
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) && network.Timeout() {
		return domain.UpstreamTimeout
	}
	return domain.OutcomeUnknown
}
