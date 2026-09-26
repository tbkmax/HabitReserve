package requestinfo

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUntrustedPeerCannotSpoofForwardedMetadata(t *testing.T) {
	resolver, err := New("172.30.0.2/32")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "http://internal/", nil)
	request.RemoteAddr = "198.51.100.20:4567"
	request.Header.Set("X-Forwarded-For", "203.0.113.10")
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("X-Forwarded-Host", "time.example")

	details := resolver.Resolve(request)
	if details.ClientIP != "198.51.100.20" || details.HTTPS || details.Host != "internal" || details.TrustedProxy {
		t.Fatalf("unexpected untrusted details: %#v", details)
	}
}

func TestTrustedPeerSuppliesForwardedMetadata(t *testing.T) {
	resolver, err := New("172.30.0.2/32, 10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "http://app:8080/", nil)
	request.RemoteAddr = "172.30.0.2:4567"
	request.Header.Set("X-Forwarded-For", "203.0.113.10")
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("X-Forwarded-Host", "time.example:443")

	details := resolver.Resolve(request)
	if details.ClientIP != "203.0.113.10" || !details.HTTPS || details.Host != "time.example:443" || !details.TrustedProxy {
		t.Fatalf("unexpected trusted details: %#v", details)
	}
}

func TestForwardedChainStopsAtFirstUntrustedAddress(t *testing.T) {
	resolver, err := New("172.30.0.2/32, 10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "172.30.0.2:4567"
	request.Header.Set("X-Forwarded-For", "192.0.2.99, 203.0.113.8, 10.1.2.3")

	if got := resolver.Resolve(request).ClientIP; got != "203.0.113.8" {
		t.Fatalf("ClientIP = %q, want first untrusted hop", got)
	}
}

func TestMalformedForwardedValuesFallBackSafely(t *testing.T) {
	resolver, err := New("172.30.0.2/32")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "http://app:8080/", nil)
	request.RemoteAddr = "172.30.0.2:4567"
	request.Header.Set("X-Forwarded-For", "203.0.113.10, not-an-ip")
	request.Header.Set("X-Forwarded-Proto", "https,http")
	request.Header.Set("X-Forwarded-Host", "good.example/evil")

	details := resolver.Resolve(request)
	if details.ClientIP != "172.30.0.2" || details.HTTPS || details.Host != "app:8080" {
		t.Fatalf("malformed headers were not ignored: %#v", details)
	}
}

func TestExcessiveForwardingChainFallsBack(t *testing.T) {
	resolver, err := New("172.30.0.2/32")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "172.30.0.2:4567"
	request.Header.Set("X-Forwarded-For", strings.Repeat("192.0.2.1,", maxForwardedHops)+"192.0.2.2")
	if got := resolver.Resolve(request).ClientIP; got != "172.30.0.2" {
		t.Fatalf("ClientIP = %q, want direct proxy after excessive chain", got)
	}
}

func TestMiddlewareRemovesUntrustedForwardingHeaders(t *testing.T) {
	resolver, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Forwarded", "for=203.0.113.9")
	request.Header.Set("X-Forwarded-For", "203.0.113.9")
	request.Header.Set("X-Forwarded-Proto", "https")
	recorder := httptest.NewRecorder()
	resolver.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Forwarded-Proto") != "" {
			t.Fatal("untrusted forwarding headers reached the handler")
		}
		if IsHTTPS(r) || ClientIP(r) == "203.0.113.9" {
			t.Fatal("untrusted forwarding metadata reached request context")
		}
	})).ServeHTTP(recorder, request)
}

func TestDirectTLSIsRecognizedWithoutProxy(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "https://example.test/", nil)
	request.TLS = &tls.ConnectionState{}
	if !IsHTTPS(request) {
		t.Fatal("direct TLS request should be HTTPS")
	}
}

func TestInvalidTrustedProxyConfigurationFails(t *testing.T) {
	if _, err := New("not-a-cidr"); err == nil {
		t.Fatal("invalid trusted proxy CIDR should fail")
	}
}
