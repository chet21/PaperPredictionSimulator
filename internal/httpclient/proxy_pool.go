package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultProxyProbeURL = "https://gamma-api.polymarket.com/events?limit=1"

func ParseProxyList(primary string, extras string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, raw := range append(strings.Split(extras, ","), primary) {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func SelectWorkingHTTPSProxy(ctx context.Context, proxies []string, _, noProxy string) (string, error) {
	if len(proxies) == 0 {
		return "", nil
	}

	for _, proxyURL := range proxies {
		if err := probeProxy(ctx, proxyURL, noProxy); err == nil {
			return proxyURL, nil
		}
	}
	return "", fmt.Errorf("no working HTTPS proxy found in pool")
}

func probeProxy(ctx context.Context, proxyURL, noProxy string) error {
	client := New(10*time.Second, ProxyConfig{
		HTTPSProxyURL: proxyURL,
		NoProxy:       noProxy,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, defaultProxyProbeURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("probe status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var parsed []json.RawMessage
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed) == 0 {
		return fmt.Errorf("invalid probe response")
	}
	return nil
}
