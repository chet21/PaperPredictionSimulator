package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	defaultPolymarketBaseURL     = "https://gamma-api.polymarket.com"
	defaultPolymarketCLOBBaseURL = "https://clob.polymarket.com"
	defaultPolymarketSeriesSlug  = "btc-up-or-down-5m"
	defaultPolymarketSlugPattern = "btc-updown-5m-%d"
)

type PolymarketRoundResolver struct {
	BaseURL       string
	SeriesSlug    string
	SlugPattern   string
	Client        *http.Client
	CacheDuration time.Duration

	mu      sync.RWMutex
	cached  polymarketRoundWindow
	cachedE int64
}

type polymarketRoundWindow struct {
	Start    time.Time
	End      time.Time
	Fetched  time.Time
	FromSlug string
}

type PolymarketRoundSnapshot struct {
	RoundSlug             string    `json:"round_slug"`
	RoundStart            time.Time `json:"round_start"`
	RoundEnd              time.Time `json:"round_end"`
	ResolutionSource      string    `json:"resolution_source"`
	PriceToBeat           *float64  `json:"price_to_beat,omitempty"`
	FinalPrice            *float64  `json:"final_price,omitempty"`
	ReferencePrice        *float64  `json:"reference_price,omitempty"`
	ReferencePriceType    string    `json:"reference_price_type"`
	UpPrice               *float64  `json:"up_price,omitempty"`
	DownPrice             *float64  `json:"down_price,omitempty"`
	UpTokenID             string    `json:"up_token_id,omitempty"`
	DownTokenID           string    `json:"down_token_id,omitempty"`
	MarketLastTradePrice  *float64  `json:"market_last_trade_price,omitempty"`
	MarketResolutionBasis string    `json:"market_resolution_basis"`
	Source                string    `json:"source"`
}

func (r *PolymarketRoundResolver) ResolveRoundWindow(at time.Time) (time.Time, time.Time, bool) {
	epochStart := at.UTC().Truncate(5 * time.Minute).Unix()

	if start, end, ok := r.cachedWindow(epochStart, at.UTC()); ok {
		return start, end, true
	}

	window, err := r.fetchWindow(at, epochStart)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	if window.End.IsZero() || !window.End.After(window.Start) {
		return time.Time{}, time.Time{}, false
	}

	r.mu.Lock()
	r.cachedE = epochStart
	r.cached = window
	r.mu.Unlock()
	return window.Start, window.End, true
}

func (r *PolymarketRoundResolver) cachedWindow(epochStart int64, now time.Time) (time.Time, time.Time, bool) {
	cacheTTL := r.CacheDuration
	if cacheTTL <= 0 {
		cacheTTL = 20 * time.Second
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.cachedE != epochStart {
		return time.Time{}, time.Time{}, false
	}
	if now.Sub(r.cached.Fetched) > cacheTTL {
		return time.Time{}, time.Time{}, false
	}
	if r.cached.End.IsZero() || !r.cached.End.After(r.cached.Start) {
		return time.Time{}, time.Time{}, false
	}
	return r.cached.Start, r.cached.End, true
}

func (r *PolymarketRoundResolver) fetchWindow(at time.Time, epochStart int64) (polymarketRoundWindow, error) {
	baseURL := strings.TrimSpace(r.BaseURL)
	if baseURL == "" {
		baseURL = defaultPolymarketBaseURL
	}
	pattern := strings.TrimSpace(r.SlugPattern)
	if pattern == "" {
		pattern = defaultPolymarketSlugPattern
	}
	seriesSlug := strings.TrimSpace(r.SeriesSlug)
	if seriesSlug == "" {
		seriesSlug = defaultPolymarketSeriesSlug
	}

	slug := fmt.Sprintf(pattern, epochStart)
	url := fmt.Sprintf("%s/events/slug/%s", strings.TrimRight(baseURL, "/"), slug)

	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}

	reqCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return polymarketRoundWindow{}, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return polymarketRoundWindow{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return polymarketRoundWindow{}, fmt.Errorf("polymarket status %d", resp.StatusCode)
	}

	var payload polymarketEventPayload
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return polymarketRoundWindow{}, err
	}

	// Guard against unexpected event responses from another series.
	if payload.SeriesSlug != "" && !strings.EqualFold(payload.SeriesSlug, seriesSlug) {
		return polymarketRoundWindow{}, fmt.Errorf("unexpected series slug %q", payload.SeriesSlug)
	}

	start, end, ok := payload.roundWindow(at.UTC(), epochStart)
	if !ok {
		return polymarketRoundWindow{}, fmt.Errorf("unable to parse round window for %s", slug)
	}

	return polymarketRoundWindow{
		Start:    start,
		End:      end,
		Fetched:  at.UTC(),
		FromSlug: slug,
	}, nil
}

type polymarketEventPayload struct {
	Slug             string `json:"slug"`
	StartTime        string `json:"startTime"`
	EndDate          string `json:"endDate"`
	SeriesSlug       string `json:"seriesSlug"`
	ResolutionSource string `json:"resolutionSource"`
	EventMetadata    struct {
		FinalPrice  *float64 `json:"finalPrice"`
		PriceToBeat *float64 `json:"priceToBeat"`
	} `json:"eventMetadata"`
	Markets []struct {
		Slug           string  `json:"slug"`
		StartDate      string  `json:"startDate"`
		EndDate        string  `json:"endDate"`
		EventStartTime string  `json:"eventStartTime"`
		Outcomes       string  `json:"outcomes"`
		OutcomePrices  string  `json:"outcomePrices"`
		CLOBTokenIDs   string  `json:"clobTokenIds"`
		LastTradePrice float64 `json:"lastTradePrice"`
	} `json:"markets"`
}

type polymarketCLOBBookPayload struct {
	Asks []struct {
		Price string `json:"price"`
		Size  string `json:"size"`
	} `json:"asks"`
}

func (p polymarketEventPayload) roundWindow(at time.Time, epochStart int64) (time.Time, time.Time, bool) {
	startCandidates := []string{p.StartTime}
	endCandidates := []string{p.EndDate}

	for _, market := range p.Markets {
		startCandidates = append(startCandidates, market.EventStartTime, market.StartDate)
		endCandidates = append(endCandidates, market.EndDate)
	}

	var start time.Time
	for _, candidate := range startCandidates {
		if parsed, ok := parseISOTime(candidate); ok {
			start = parsed
			break
		}
	}
	if start.IsZero() {
		start = time.Unix(epochStart, 0).UTC()
	}

	var end time.Time
	for _, candidate := range endCandidates {
		if parsed, ok := parseISOTime(candidate); ok {
			end = parsed
			break
		}
	}
	if end.IsZero() {
		end = start.Add(5 * time.Minute)
	}
	if !end.After(start) {
		return time.Time{}, time.Time{}, false
	}

	return start.UTC(), end.UTC(), true
}

func parseISOTime(raw string) (time.Time, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}, false
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC(), true
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC(), true
	}
	return time.Time{}, false
}

func FetchPolymarketRoundSnapshot(
	ctx context.Context,
	client *http.Client,
	baseURL string,
	seriesSlug string,
	slugPattern string,
	at time.Time,
) (*PolymarketRoundSnapshot, error) {
	epochStart := at.UTC().Truncate(5 * time.Minute).Unix()

	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultPolymarketBaseURL
	}
	seriesSlug = strings.TrimSpace(seriesSlug)
	if seriesSlug == "" {
		seriesSlug = defaultPolymarketSeriesSlug
	}
	slugPattern = strings.TrimSpace(slugPattern)
	if slugPattern == "" {
		slugPattern = defaultPolymarketSlugPattern
	}

	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	slug := fmt.Sprintf(slugPattern, epochStart)
	payload, err := fetchPolymarketEventPayload(ctx, client, baseURL, slug)
	if err != nil {
		return nil, err
	}
	if payload.SeriesSlug != "" && !strings.EqualFold(payload.SeriesSlug, seriesSlug) {
		return nil, fmt.Errorf("unexpected series slug %q", payload.SeriesSlug)
	}

	start, end, ok := payload.roundWindow(at.UTC(), epochStart)
	if !ok {
		return nil, fmt.Errorf("unable to parse round window for %s", slug)
	}

	outcomesUp, outcomesDown := parseOutcomePair(payload.Markets)
	upTokenID, downTokenID := parseOutcomeTokenPair(payload.Markets)
	source := "polymarket_gamma"
	if clobUp, clobDown := fetchCLOBBestAskPair(ctx, client, payload.Markets); clobUp != nil || clobDown != nil {
		if clobUp != nil {
			outcomesUp = clobUp
		}
		if clobDown != nil {
			outcomesDown = clobDown
		}
		source = "polymarket_clob_best_ask"
	}
	var lastTrade *float64
	if len(payload.Markets) > 0 && !math.IsNaN(payload.Markets[0].LastTradePrice) && payload.Markets[0].LastTradePrice > 0 {
		value := payload.Markets[0].LastTradePrice
		lastTrade = &value
	}

	reference := payload.EventMetadata.FinalPrice
	referenceType := "none"
	if reference != nil && *reference > 0 {
		referenceType = "final_price"
	} else if payload.EventMetadata.PriceToBeat != nil && *payload.EventMetadata.PriceToBeat > 0 {
		reference = payload.EventMetadata.PriceToBeat
		referenceType = "price_to_beat"
	} else {
		for i := int64(1); i <= 12; i++ {
			previousSlug := fmt.Sprintf(slugPattern, epochStart-(300*i))
			previous, prevErr := fetchPolymarketEventPayload(ctx, client, baseURL, previousSlug)
			if prevErr != nil {
				continue
			}
			if previous.EventMetadata.FinalPrice != nil && *previous.EventMetadata.FinalPrice > 0 {
				reference = previous.EventMetadata.FinalPrice
				referenceType = "historical_final_price"
				break
			}
			if previous.EventMetadata.PriceToBeat != nil && *previous.EventMetadata.PriceToBeat > 0 {
				reference = previous.EventMetadata.PriceToBeat
				referenceType = "historical_price_to_beat"
				break
			}
		}
	}

	return &PolymarketRoundSnapshot{
		RoundSlug:             slug,
		RoundStart:            start.UTC(),
		RoundEnd:              end.UTC(),
		ResolutionSource:      payload.ResolutionSource,
		PriceToBeat:           payload.EventMetadata.PriceToBeat,
		FinalPrice:            payload.EventMetadata.FinalPrice,
		ReferencePrice:        reference,
		ReferencePriceType:    referenceType,
		UpPrice:               outcomesUp,
		DownPrice:             outcomesDown,
		UpTokenID:             upTokenID,
		DownTokenID:           downTokenID,
		MarketLastTradePrice:  lastTrade,
		MarketResolutionBasis: "polymarket_chainlink_stream",
		Source:                source,
	}, nil
}

func fetchPolymarketEventPayload(
	ctx context.Context,
	client *http.Client,
	baseURL string,
	slug string,
) (polymarketEventPayload, error) {
	url := fmt.Sprintf("%s/events/slug/%s", strings.TrimRight(baseURL, "/"), slug)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return polymarketEventPayload{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return polymarketEventPayload{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return polymarketEventPayload{}, fmt.Errorf("polymarket status %d", resp.StatusCode)
	}

	var payload polymarketEventPayload
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return polymarketEventPayload{}, err
	}
	return payload, nil
}

func parseOutcomePair(markets []struct {
	Slug           string  `json:"slug"`
	StartDate      string  `json:"startDate"`
	EndDate        string  `json:"endDate"`
	EventStartTime string  `json:"eventStartTime"`
	Outcomes       string  `json:"outcomes"`
	OutcomePrices  string  `json:"outcomePrices"`
	CLOBTokenIDs   string  `json:"clobTokenIds"`
	LastTradePrice float64 `json:"lastTradePrice"`
}) (up *float64, down *float64) {
	if len(markets) == 0 {
		return nil, nil
	}
	outcomes, prices, ok := parseOutcomeStrings(markets[0].Outcomes, markets[0].OutcomePrices)
	if !ok {
		return nil, nil
	}

	for i, outcome := range outcomes {
		price, err := parseStringFloat(prices[i])
		if err != nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(outcome), "up") {
			up = &price
		}
		if strings.EqualFold(strings.TrimSpace(outcome), "down") {
			down = &price
		}
	}

	if up == nil && down == nil && len(prices) >= 2 {
		first, err1 := parseStringFloat(prices[0])
		second, err2 := parseStringFloat(prices[1])
		if err1 == nil {
			up = &first
		}
		if err2 == nil {
			down = &second
		}
	}
	return up, down
}

func fetchCLOBBestAskPair(ctx context.Context, client *http.Client, markets []struct {
	Slug           string  `json:"slug"`
	StartDate      string  `json:"startDate"`
	EndDate        string  `json:"endDate"`
	EventStartTime string  `json:"eventStartTime"`
	Outcomes       string  `json:"outcomes"`
	OutcomePrices  string  `json:"outcomePrices"`
	CLOBTokenIDs   string  `json:"clobTokenIds"`
	LastTradePrice float64 `json:"lastTradePrice"`
}) (up *float64, down *float64) {
	if len(markets) == 0 {
		return nil, nil
	}
	outcomes, tokenIDs, ok := parseOutcomeStrings(markets[0].Outcomes, markets[0].CLOBTokenIDs)
	if !ok {
		return nil, nil
	}

	for i, outcome := range outcomes {
		price, err := fetchCLOBBestAsk(ctx, client, tokenIDs[i])
		if err != nil || price == nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(outcome), "up") {
			up = price
		}
		if strings.EqualFold(strings.TrimSpace(outcome), "down") {
			down = price
		}
	}
	return up, down
}

func parseOutcomeTokenPair(markets []struct {
	Slug           string  `json:"slug"`
	StartDate      string  `json:"startDate"`
	EndDate        string  `json:"endDate"`
	EventStartTime string  `json:"eventStartTime"`
	Outcomes       string  `json:"outcomes"`
	OutcomePrices  string  `json:"outcomePrices"`
	CLOBTokenIDs   string  `json:"clobTokenIds"`
	LastTradePrice float64 `json:"lastTradePrice"`
}) (up string, down string) {
	if len(markets) == 0 {
		return "", ""
	}
	outcomes, tokenIDs, ok := parseOutcomeStrings(markets[0].Outcomes, markets[0].CLOBTokenIDs)
	if !ok {
		return "", ""
	}
	for i, outcome := range outcomes {
		tokenID := strings.TrimSpace(tokenIDs[i])
		if strings.EqualFold(strings.TrimSpace(outcome), "up") {
			up = tokenID
		}
		if strings.EqualFold(strings.TrimSpace(outcome), "down") {
			down = tokenID
		}
	}
	if up == "" && down == "" && len(tokenIDs) >= 2 {
		up = strings.TrimSpace(tokenIDs[0])
		down = strings.TrimSpace(tokenIDs[1])
	}
	return up, down
}

func fetchCLOBBestAsk(ctx context.Context, client *http.Client, tokenID string) (*float64, error) {
	tokenID = strings.TrimSpace(tokenID)
	if tokenID == "" {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/book?token_id=%s", defaultPolymarketCLOBBaseURL, tokenID), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("polymarket clob status %d", resp.StatusCode)
	}

	var book polymarketCLOBBookPayload
	if err := json.NewDecoder(resp.Body).Decode(&book); err != nil {
		return nil, err
	}

	var best *float64
	for _, ask := range book.Asks {
		price, err := parseStringFloat(ask.Price)
		if err != nil || price <= 0 || price >= 1 {
			continue
		}
		if best == nil || price < *best {
			value := price
			best = &value
		}
	}
	return best, nil
}

func parseOutcomeStrings(outcomesJSON string, valuesJSON string) ([]string, []string, bool) {
	var outcomes []string
	var values []string
	if err := json.Unmarshal([]byte(outcomesJSON), &outcomes); err != nil || len(outcomes) == 0 {
		return nil, nil, false
	}
	if err := json.Unmarshal([]byte(valuesJSON), &values); err != nil || len(values) == 0 {
		return nil, nil, false
	}
	if len(outcomes) != len(values) {
		return nil, nil, false
	}
	return outcomes, values, true
}

func parseStringFloat(raw string) (float64, error) {
	var value float64
	if _, err := fmt.Sscanf(strings.TrimSpace(raw), "%f", &value); err != nil {
		return 0, err
	}
	return value, nil
}
