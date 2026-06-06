package httpclient

import (
	"net/http"
	"net/url"
	"testing"
)

func TestShouldBypassProxy(t *testing.T) {
	t.Parallel()

	cases := []struct {
		host    string
		noProxy string
		want    bool
	}{
		{host: "api.binance.com", noProxy: "localhost,127.0.0.1", want: false},
		{host: "localhost", noProxy: "localhost,127.0.0.1", want: true},
		{host: "polymarket-executor", noProxy: "polymarket-executor,api", want: true},
		{host: "api", noProxy: ".local", want: false},
		{host: "service.local", noProxy: ".local", want: true},
		{host: "anything", noProxy: "*", want: true},
	}

	for _, tc := range cases {
		if got := shouldBypassProxy(tc.host, tc.noProxy); got != tc.want {
			t.Fatalf("shouldBypassProxy(%q, %q) = %v, want %v", tc.host, tc.noProxy, got, tc.want)
		}
	}
}

func TestProxyFuncUsesHTTPSProxyForHTTPSRequests(t *testing.T) {
	t.Parallel()

	resolve := proxyFunc(ProxyConfig{
		HTTPProxyURL:  "http://http-proxy:3128",
		HTTPSProxyURL: "http://https-proxy:3128",
	})

	req := &http.Request{URL: &url.URL{Scheme: "https", Host: "gamma-api.polymarket.com"}}
	got, err := resolve(req)
	if err != nil {
		t.Fatalf("resolve proxy: %v", err)
	}
	if got == nil || got.Host != "https-proxy:3128" {
		t.Fatalf("unexpected proxy URL: %#v", got)
	}
}

func TestProxyFuncBypassesNoProxyHosts(t *testing.T) {
	t.Parallel()

	resolve := proxyFunc(ProxyConfig{
		HTTPSProxyURL: "http://https-proxy:3128",
		NoProxy:       "polymarket-executor",
	})

	req := &http.Request{URL: &url.URL{Scheme: "http", Host: "polymarket-executor:8787"}}
	got, err := resolve(req)
	if err != nil {
		t.Fatalf("resolve proxy: %v", err)
	}
	if got != nil {
		t.Fatalf("expected direct connection, got %#v", got)
	}
}

func TestProxyFuncFallsBackToEnvironment(t *testing.T) {
	t.Parallel()

	resolve := proxyFunc(ProxyConfig{})
	if resolve == nil {
		t.Fatal("expected environment proxy resolver")
	}
}
