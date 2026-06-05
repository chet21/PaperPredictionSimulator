package marketdata

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPolymarketRoundResolver_ResolveRoundWindow(t *testing.T) {
	const baseEpoch = int64(1780231800) // 2026-05-31T12:50:00Z

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != fmt.Sprintf("/events/slug/btc-updown-5m-%d", baseEpoch) {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{
			"slug": "btc-updown-5m-1780231800",
			"seriesSlug": "btc-up-or-down-5m",
			"startTime": "2026-05-31T12:50:00Z",
			"endDate": "2026-05-31T12:55:00Z"
		}`))
	}))
	defer server.Close()

	resolver := &PolymarketRoundResolver{
		BaseURL:       server.URL,
		SeriesSlug:    "btc-up-or-down-5m",
		SlugPattern:   "btc-updown-5m-%d",
		CacheDuration: time.Minute,
	}

	start, end, ok := resolver.ResolveRoundWindow(time.Unix(baseEpoch+40, 0).UTC())
	if !ok {
		t.Fatalf("expected window to resolve")
	}
	if got, want := start, time.Unix(baseEpoch, 0).UTC(); !got.Equal(want) {
		t.Fatalf("unexpected start: got=%s want=%s", got, want)
	}
	if got, want := end, time.Unix(baseEpoch+300, 0).UTC(); !got.Equal(want) {
		t.Fatalf("unexpected end: got=%s want=%s", got, want)
	}
}

func TestPolymarketRoundResolver_FallbackStartFromEpoch(t *testing.T) {
	const baseEpoch = int64(1780231800) // 2026-05-31T12:50:00Z

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != fmt.Sprintf("/events/slug/btc-updown-5m-%d", baseEpoch) {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{
			"slug": "btc-updown-5m-1780231800",
			"seriesSlug": "btc-up-or-down-5m",
			"endDate": "2026-05-31T12:55:00Z"
		}`))
	}))
	defer server.Close()

	resolver := &PolymarketRoundResolver{
		BaseURL:     server.URL,
		SeriesSlug:  "btc-up-or-down-5m",
		SlugPattern: "btc-updown-5m-%d",
	}

	start, end, ok := resolver.ResolveRoundWindow(time.Unix(baseEpoch+1, 0).UTC())
	if !ok {
		t.Fatalf("expected window to resolve")
	}
	if got, want := start, time.Unix(baseEpoch, 0).UTC(); !got.Equal(want) {
		t.Fatalf("unexpected start fallback: got=%s want=%s", got, want)
	}
	if got, want := end, time.Unix(baseEpoch+300, 0).UTC(); !got.Equal(want) {
		t.Fatalf("unexpected end: got=%s want=%s", got, want)
	}
}

func TestPolymarketRoundResolver_RejectUnexpectedSeries(t *testing.T) {
	const baseEpoch = int64(1780231800)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"slug": "btc-updown-5m-1780231800",
			"seriesSlug": "not-btc-5m",
			"startTime": "2026-05-31T12:50:00Z",
			"endDate": "2026-05-31T12:55:00Z"
		}`))
	}))
	defer server.Close()

	resolver := &PolymarketRoundResolver{
		BaseURL:     server.URL,
		SeriesSlug:  "btc-up-or-down-5m",
		SlugPattern: "btc-updown-5m-%d",
	}

	_, _, ok := resolver.ResolveRoundWindow(time.Unix(baseEpoch+10, 0).UTC())
	if ok {
		t.Fatalf("expected resolver to reject unexpected series slug")
	}
}

func TestParseOutcomePairMapsByOutcomeLabel(t *testing.T) {
	up, down := parseOutcomePair([]struct {
		Slug           string  `json:"slug"`
		StartDate      string  `json:"startDate"`
		EndDate        string  `json:"endDate"`
		EventStartTime string  `json:"eventStartTime"`
		Outcomes       string  `json:"outcomes"`
		OutcomePrices  string  `json:"outcomePrices"`
		CLOBTokenIDs   string  `json:"clobTokenIds"`
		LastTradePrice float64 `json:"lastTradePrice"`
	}{
		{
			Outcomes:      `["Down","Up"]`,
			OutcomePrices: `["0.22","0.78"]`,
		},
	})

	if up == nil || *up != 0.78 {
		t.Fatalf("expected UP price 0.78, got %+v", up)
	}
	if down == nil || *down != 0.22 {
		t.Fatalf("expected DOWN price 0.22, got %+v", down)
	}
}

func TestParseOutcomeTokenPairMapsByOutcomeLabel(t *testing.T) {
	up, down := parseOutcomeTokenPair([]struct {
		Slug           string  `json:"slug"`
		StartDate      string  `json:"startDate"`
		EndDate        string  `json:"endDate"`
		EventStartTime string  `json:"eventStartTime"`
		Outcomes       string  `json:"outcomes"`
		OutcomePrices  string  `json:"outcomePrices"`
		CLOBTokenIDs   string  `json:"clobTokenIds"`
		LastTradePrice float64 `json:"lastTradePrice"`
	}{
		{
			Outcomes:     `["Down","Up"]`,
			CLOBTokenIDs: `["down-token","up-token"]`,
		},
	})

	if up != "up-token" {
		t.Fatalf("expected UP token, got %q", up)
	}
	if down != "down-token" {
		t.Fatalf("expected DOWN token, got %q", down)
	}
}

func TestParseOutcomeTokenPairFallsBackToOrder(t *testing.T) {
	up, down := parseOutcomeTokenPair([]struct {
		Slug           string  `json:"slug"`
		StartDate      string  `json:"startDate"`
		EndDate        string  `json:"endDate"`
		EventStartTime string  `json:"eventStartTime"`
		Outcomes       string  `json:"outcomes"`
		OutcomePrices  string  `json:"outcomePrices"`
		CLOBTokenIDs   string  `json:"clobTokenIds"`
		LastTradePrice float64 `json:"lastTradePrice"`
	}{
		{
			Outcomes:     `["Yes","No"]`,
			CLOBTokenIDs: `["first-token","second-token"]`,
		},
	})

	if up != "first-token" {
		t.Fatalf("expected first token fallback for UP, got %q", up)
	}
	if down != "second-token" {
		t.Fatalf("expected second token fallback for DOWN, got %q", down)
	}
}

func TestFetchCLOBBestAskSelectsLowestAsk(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonResponse(`{
			"asks": [
				{"price": "0.42", "size": "10"},
				{"price": "0.39", "size": "2"},
				{"price": "1", "size": "100"}
			]
		}`), nil
	})}

	price, err := fetchCLOBBestAsk(context.Background(), client, "token-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if price == nil || *price != 0.39 {
		t.Fatalf("expected best ask 0.39, got %+v", price)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
