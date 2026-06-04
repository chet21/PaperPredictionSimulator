package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"strconv"
	"time"
)

type PriceTick struct {
	Timestamp time.Time `json:"timestamp"`
	Price     float64   `json:"price"`
	Source    string    `json:"source"`
}

type Provider interface {
	Start(ctx context.Context, out chan<- PriceTick)
}

// RoundWindowResolver allows a market-data provider to define
// external round boundaries (for example, Polymarket 5m markets).
type RoundWindowResolver interface {
	ResolveRoundWindow(at time.Time) (start time.Time, end time.Time, ok bool)
}

type SimulatedProvider struct {
	Interval time.Duration
	StartAt  float64
}

func (p SimulatedProvider) Start(ctx context.Context, out chan<- PriceTick) {
	price := p.StartAt
	if price <= 0 {
		price = 60000
	}

	ticker := time.NewTicker(p.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			shift := (rand.Float64() - 0.5) * 120
			price = math.Max(1000, price+shift)
			out <- PriceTick{Timestamp: t.UTC(), Price: price, Source: "simulated"}
		}
	}
}

type BinanceProvider struct {
	Interval      time.Duration
	Client        *http.Client
	SourceLabel   string
	RoundResolver RoundWindowResolver
}

type binanceTickerPrice struct {
	Symbol string `json:"symbol"`
	Price  string `json:"price"`
}

func (p BinanceProvider) Start(ctx context.Context, out chan<- PriceTick) {
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	interval := p.Interval
	if interval <= 0 {
		interval = 5 * time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	source := p.SourceLabel
	if source == "" {
		source = "binance"
	}

	fetch := func(ts time.Time) {
		price, err := fetchBinancePrice(ctx, client)
		if err != nil {
			return
		}
		out <- PriceTick{Timestamp: ts.UTC(), Price: price, Source: source}
	}

	fetch(time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			fetch(t)
		}
	}
}

func (p BinanceProvider) ResolveRoundWindow(at time.Time) (start time.Time, end time.Time, ok bool) {
	if p.RoundResolver == nil {
		return time.Time{}, time.Time{}, false
	}
	return p.RoundResolver.ResolveRoundWindow(at)
}

func fetchBinancePrice(ctx context.Context, client *http.Client) (float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.binance.com/api/v3/ticker/price?symbol=BTCUSDT", nil)
	if err != nil {
		return 0, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var payload binanceTickerPrice
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, err
	}

	price, err := strconv.ParseFloat(payload.Price, 64)
	if err != nil {
		return 0, err
	}
	return price, nil
}
