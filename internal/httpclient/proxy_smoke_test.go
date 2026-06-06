package httpclient

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestConfiguredProxySmoke(t *testing.T) {
	proxyURL := strings.TrimSpace(os.Getenv("HTTPS_PROXY"))
	if proxyURL == "" {
		proxyURL = strings.TrimSpace(os.Getenv("HTTP_PROXY"))
	}
	if proxyURL == "" {
		t.Skip("HTTP_PROXY/HTTPS_PROXY not set")
	}

	cfg := ProxyConfigFromApp(
		os.Getenv("HTTP_PROXY"),
		os.Getenv("HTTPS_PROXY"),
		os.Getenv("NO_PROXY"),
	)
	client := New(12*time.Second, cfg)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.binance.com/api/v3/ticker/price?symbol=BTCUSDT", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("proxy request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), "BTCUSDT") {
		t.Fatalf("unexpected body: %s", string(body))
	}
}
