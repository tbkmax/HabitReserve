// Package requestinfo derives security-sensitive request metadata without
// trusting headers supplied by arbitrary clients.
package requestinfo

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

const maxForwardedHops = 20

// Resolver knows which direct socket peers may supply forwarding metadata.
// An empty trusted-proxy list is valid and causes all forwarding headers to be
// ignored.
type Resolver struct {
	trusted []netip.Prefix
}

// Details contains the normalized request metadata used by handlers and
// abuse protection.
type Details struct {
	ClientIP     string
	HTTPS        bool
	Host         string
	TrustedProxy bool
}

type contextKey struct{}

// New parses a comma-separated list of trusted proxy CIDRs. Configuration
// errors are returned so production cannot silently start with a wider or
// different trust boundary than the operator intended.
func New(rawCIDRs string) (*Resolver, error) {
	resolver := &Resolver{}
	for _, raw := range strings.Split(rawCIDRs, ",") {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", value, err)
		}
		resolver.trusted = append(resolver.trusted, prefix.Masked())
	}
	return resolver, nil
}

// Middleware resolves request metadata before any handler makes a security
// decision. It also removes the standardized Forwarded header because this
// application deliberately supports only the narrower X-Forwarded-* contract
// documented for its reverse proxy.
func (resolver *Resolver) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		details := resolver.Resolve(r)
		r.Header.Del("Forwarded")
		if !details.TrustedProxy {
			r.Header.Del("X-Forwarded-For")
			r.Header.Del("X-Forwarded-Proto")
			r.Header.Del("X-Forwarded-Host")
		} else {
			// Replace even trusted raw values with the normalized result so later
			// code cannot accidentally consume a malformed chain directly.
			r.Header.Set("X-Forwarded-For", details.ClientIP)
			if details.HTTPS {
				r.Header.Set("X-Forwarded-Proto", "https")
			} else {
				r.Header.Set("X-Forwarded-Proto", "http")
			}
			r.Header.Set("X-Forwarded-Host", details.Host)
		}
		ctx := context.WithValue(r.Context(), contextKey{}, details)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Resolve returns normalized details for a request. Malformed forwarded
// values are ignored independently and fall back to direct connection data.
func (resolver *Resolver) Resolve(r *http.Request) Details {
	directText, direct, directOK := directPeer(r.RemoteAddr)
	details := Details{ClientIP: directText, HTTPS: r.TLS != nil, Host: r.Host}
	if !directOK || !resolver.isTrusted(direct) {
		return details
	}

	details.TrustedProxy = true
	if forwarded, ok := forwardedClientIP(r.Header.Values("X-Forwarded-For"), direct, resolver.isTrusted); ok {
		details.ClientIP = forwarded.String()
	}
	if proto, ok := singleForwardedValue(r.Header.Values("X-Forwarded-Proto")); ok {
		switch strings.ToLower(proto) {
		case "https":
			details.HTTPS = true
		case "http":
			details.HTTPS = false
		}
	}
	if host, ok := singleForwardedValue(r.Header.Values("X-Forwarded-Host")); ok && validHost(host) {
		details.Host = host
	}
	return details
}

func (resolver *Resolver) isTrusted(address netip.Addr) bool {
	address = address.Unmap()
	for _, prefix := range resolver.trusted {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func directPeer(remoteAddr string) (string, netip.Addr, bool) {
	value := strings.TrimSpace(remoteAddr)
	host, _, err := net.SplitHostPort(value)
	if err == nil {
		value = host
	}
	address, err := netip.ParseAddr(value)
	if err != nil {
		return strings.ToLower(value), netip.Addr{}, false
	}
	address = address.Unmap()
	return address.String(), address, true
}

func forwardedClientIP(values []string, direct netip.Addr, trusted func(netip.Addr) bool) (netip.Addr, bool) {
	if len(values) == 0 {
		return netip.Addr{}, false
	}
	parts := strings.Split(strings.Join(values, ","), ",")
	if len(parts) == 0 || len(parts) > maxForwardedHops {
		return netip.Addr{}, false
	}
	chain := make([]netip.Addr, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			return netip.Addr{}, false
		}
		address, err := netip.ParseAddr(value)
		if err != nil {
			return netip.Addr{}, false
		}
		chain = append(chain, address.Unmap())
	}

	current := direct.Unmap()
	for index := len(chain) - 1; index >= 0 && trusted(current); index-- {
		current = chain[index]
	}
	return current, true
}

func singleForwardedValue(values []string) (string, bool) {
	if len(values) != 1 {
		return "", false
	}
	value := strings.TrimSpace(values[0])
	if value == "" || strings.Contains(value, ",") {
		return "", false
	}
	return value, true
}

func validHost(value string) bool {
	if len(value) > 255 || strings.ContainsAny(value, " \\/@?#\t\r\n") {
		return false
	}
	if strings.HasPrefix(value, "[") {
		host, port, err := net.SplitHostPort(value)
		if err == nil {
			return net.ParseIP(host) != nil && validPort(port)
		}
		return strings.HasSuffix(value, "]") && net.ParseIP(strings.TrimSuffix(strings.TrimPrefix(value, "["), "]")) != nil
	}
	if strings.Count(value, ":") > 1 {
		return false
	}
	host := value
	if strings.Contains(value, ":") {
		var port string
		var err error
		host, port, err = net.SplitHostPort(value)
		if err != nil || !validPort(port) {
			return false
		}
	}
	if net.ParseIP(host) != nil {
		return true
	}
	if host == "" || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, character := range label {
			if (character < 'a' || character > 'z') && (character < 'A' || character > 'Z') && (character < '0' || character > '9') && character != '-' {
				return false
			}
		}
	}
	return true
}

func validPort(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

// FromRequest returns details installed by Middleware. Direct requests that do
// not use the middleware remain safe: TLS comes only from the connection and
// forwarding headers are ignored.
func FromRequest(r *http.Request) Details {
	if details, ok := r.Context().Value(contextKey{}).(Details); ok {
		return details
	}
	direct, _, _ := directPeer(r.RemoteAddr)
	return Details{ClientIP: direct, HTTPS: r.TLS != nil, Host: r.Host}
}

func ClientIP(r *http.Request) string { return FromRequest(r).ClientIP }

func IsHTTPS(r *http.Request) bool { return FromRequest(r).HTTPS }

func Host(r *http.Request) string { return FromRequest(r).Host }
