package httpclient

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

type ProxyConfig struct {
	HTTPProxyURL  string
	HTTPSProxyURL string
	NoProxy       string
}

func NewDirect(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(*http.Request) (*url.URL, error) { return nil, nil }
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

func NewHTTPSProxy(timeout time.Duration, httpsProxyURL, httpProxyURL, noProxy string) *http.Client {
	return New(timeout, ProxyConfig{
		HTTPSProxyURL: strings.TrimSpace(httpsProxyURL),
		HTTPProxyURL:  strings.TrimSpace(httpProxyURL),
		NoProxy:       strings.TrimSpace(noProxy),
	})
}

func New(timeout time.Duration, cfg ProxyConfig) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = proxyFunc(cfg)
	if usesSOCKSProxy(cfg) {
		transport.DialContext = DialContext(cfg)
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

func usesSOCKSProxy(cfg ProxyConfig) bool {
	for _, raw := range []string{cfg.HTTPSProxyURL, cfg.HTTPProxyURL} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		parsed, err := url.Parse(raw)
		if err != nil {
			continue
		}
		switch strings.ToLower(parsed.Scheme) {
		case "socks5", "socks5h":
			return true
		}
	}
	return false
}

func ProxyConfigFromApp(httpProxyURL, httpsProxyURL, noProxy string) ProxyConfig {
	return ProxyConfig{
		HTTPProxyURL:  strings.TrimSpace(httpProxyURL),
		HTTPSProxyURL: strings.TrimSpace(httpsProxyURL),
		NoProxy:       strings.TrimSpace(noProxy),
	}
}

func proxyFunc(cfg ProxyConfig) func(*http.Request) (*url.URL, error) {
	httpProxy := strings.TrimSpace(cfg.HTTPProxyURL)
	httpsProxy := strings.TrimSpace(cfg.HTTPSProxyURL)
	noProxy := strings.TrimSpace(cfg.NoProxy)

	if httpProxy == "" && httpsProxy == "" {
		return http.ProxyFromEnvironment
	}

	return func(req *http.Request) (*url.URL, error) {
		if shouldBypassProxy(req.URL.Hostname(), noProxy) {
			return nil, nil
		}

		raw := httpsProxy
		if req.URL.Scheme == "http" {
			raw = firstNonEmpty(httpProxy, httpsProxy)
		} else {
			raw = firstNonEmpty(httpsProxy, httpProxy)
		}
		if raw == "" {
			return nil, nil
		}

		parsed, err := url.Parse(raw)
		if err != nil {
			return nil, err
		}
		return parsed, nil
	}
}

func DialContext(cfg ProxyConfig) func(ctx context.Context, network, addr string) (net.Conn, error) {
	httpProxy := strings.TrimSpace(cfg.HTTPProxyURL)
	httpsProxy := strings.TrimSpace(cfg.HTTPSProxyURL)
	proxyURL := firstNonEmpty(httpsProxy, httpProxy)
	if proxyURL == "" {
		return (&net.Dialer{Timeout: 30 * time.Second}).DialContext
	}

	parsed, err := url.Parse(proxyURL)
	if err != nil {
		return (&net.Dialer{Timeout: 30 * time.Second}).DialContext
	}

	switch strings.ToLower(parsed.Scheme) {
	case "socks5", "socks5h":
		dialer, err := proxy.FromURL(parsed, proxy.Direct)
		if err != nil {
			return (&net.Dialer{Timeout: 30 * time.Second}).DialContext
		}
		if contextDialer, ok := dialer.(proxy.ContextDialer); ok {
			return contextDialer.DialContext
		}
		return func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.Dial(network, addr)
		}
	default:
		return (&net.Dialer{Timeout: 30 * time.Second}).DialContext
	}
}

func shouldBypassProxy(host string, noProxy string) bool {
	if noProxy == "" {
		return false
	}

	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}

	for _, entry := range strings.Split(noProxy, ",") {
		entry = strings.TrimSpace(strings.ToLower(entry))
		if entry == "" {
			continue
		}
		if entry == "*" {
			return true
		}
		if strings.HasPrefix(entry, ".") {
			suffix := entry
			if strings.HasSuffix(host, suffix) {
				return true
			}
			if host == strings.TrimPrefix(suffix, ".") {
				return true
			}
			continue
		}
		if host == entry {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
