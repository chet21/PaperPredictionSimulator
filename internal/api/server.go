package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"btc-paper-simulator/internal/analytics"
	"btc-paper-simulator/internal/marketdata"
	"btc-paper-simulator/internal/storage"
	"btc-paper-simulator/internal/strategy"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type Server struct {
	Store         *storage.Store
	Hub           *Hub
	StartBalance  float64
	MarketRef     MarketReferenceConfig
	ExecutionMode ExecutionModePolicy
}

type MarketReferenceConfig struct {
	Enabled          bool
	PolymarketURL    string
	PolymarketSeries string
	PolymarketSlug   string
	Client           *http.Client
}

type ExecutionModePolicy struct {
	WebhookAllowed    bool
	WebhookConfigured bool
}

type MarketCurrentView struct {
	Tick      *marketdata.PriceTick               `json:"tick,omitempty"`
	Reference *marketdata.PolymarketRoundSnapshot `json:"reference,omitempty"`
	Delta     *float64                            `json:"delta,omitempty"`
	DeltaPct  *float64                            `json:"delta_pct,omitempty"`
}

func NewServer(store *storage.Store, hub *Hub, startBalance float64, marketRef MarketReferenceConfig, executionMode ExecutionModePolicy) *Server {
	return &Server{Store: store, Hub: hub, StartBalance: startBalance, MarketRef: marketRef, ExecutionMode: executionMode}
}

func (s *Server) Router() *gin.Engine {
	r := gin.Default()
	r.Use(cors.Default())

	r.GET("/api/health", s.handleHealth)
	r.GET("/api/market/current", s.handleMarketCurrent)
	r.GET("/api/rounds/current", s.handleCurrentRound)
	r.GET("/api/rounds", s.handleListRounds)
	r.GET("/api/predictions", s.handleListPredictions)
	r.GET("/api/trade-executions", s.handleListTradeExecutions)
	r.GET("/api/analytics/summary", s.handleAnalyticsSummary)
	r.GET("/api/analytics/diagnostics", s.handleAnalyticsDiagnostics)
	r.GET("/api/analytics/experiments", s.handleListStrategyExperiments)
	r.GET("/api/autolearn/events", s.handleListAutoLearnEvents)
	r.GET("/api/reviews", s.handleListReviews)
	r.GET("/api/strategy/config", s.handleGetStrategyConfig)
	r.PUT("/api/strategy/config", s.handleUpdateStrategyConfig)
	r.GET("/api/execution/settings", s.handleGetExecutionSettings)
	r.PUT("/api/execution/settings", s.handleUpdateExecutionSettings)
	r.POST("/api/simulator/reset", s.handleResetSimulator)
	r.GET("/ws", s.handleWS)

	return r
}

func (s *Server) handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) handleMarketCurrent(c *gin.Context) {
	tick, err := s.Store.GetLatestTick(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	view := MarketCurrentView{Tick: tick}

	if s.MarketRef.Enabled {
		client := s.MarketRef.Client
		if client == nil {
			client = &http.Client{Timeout: 4 * time.Second}
		}
		ref, refErr := marketdata.FetchPolymarketRoundSnapshot(
			c.Request.Context(),
			client,
			s.MarketRef.PolymarketURL,
			s.MarketRef.PolymarketSeries,
			s.MarketRef.PolymarketSlug,
			time.Now().UTC(),
		)
		if refErr == nil {
			view.Reference = ref
			if tick != nil && ref.ReferencePrice != nil && *ref.ReferencePrice > 0 {
				delta := tick.Price - *ref.ReferencePrice
				view.Delta = &delta
				deltaPct := (delta / *ref.ReferencePrice) * 100
				view.DeltaPct = &deltaPct
			}
		}
	}
	if view.Tick == nil && view.Reference == nil {
		c.JSON(http.StatusOK, gin.H{"data": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": view})
}

func (s *Server) handleCurrentRound(c *gin.Context) {
	round, err := s.Store.GetCurrentRound(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": round})
}

func (s *Server) handleListRounds(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 100)
	items, err := s.Store.ListRounds(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) handleListPredictions(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 100)
	items, err := s.Store.ListPredictions(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) handleListTradeExecutions(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 100)
	items, err := s.Store.ListTradeExecutions(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) handleAnalyticsSummary(c *gin.Context) {
	resolved, err := s.Store.ListResolvedPredictions(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	summary := analytics.BuildSummary(resolved, s.StartBalance)
	c.JSON(http.StatusOK, gin.H{"data": summary})
}

func (s *Server) handleAnalyticsDiagnostics(c *gin.Context) {
	predictions, err := s.Store.ListAllPredictions(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	reviews, err := s.Store.ListAllMistakeReviews(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	diagnostics := analytics.BuildDiagnostics(predictions, reviews)
	c.JSON(http.StatusOK, gin.H{"data": diagnostics})
}

func (s *Server) handleListStrategyExperiments(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 200)
	offset := parseOffset(c.Query("offset"))
	signalsOnly := parseBoolQuery(c.Query("signals_only"))
	items, err := s.Store.ListStrategyExperiments(c.Request.Context(), limit, offset, signalsOnly)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) handleListAutoLearnEvents(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 100)
	items, err := s.Store.ListAutoLearnEvents(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	for i := range items {
		evalWindow := items[i].EvalWindow
		if evalWindow <= 0 {
			evalWindow = 20
		}
		post, err := s.Store.ListResolvedPredictionsAfter(c.Request.Context(), items[i].CreatedAt, evalWindow)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		wins := 0
		for _, p := range post {
			if p.WasCorrect != nil && *p.WasCorrect {
				wins++
			}
		}

		items[i].PostTrades = len(post)
		if len(post) > 0 {
			items[i].PostWinRate = float64(wins) / float64(len(post))
		}
		items[i].OutcomeWinRateDelta = items[i].PostWinRate - items[i].BaselineWinRate
		items[i].Outcome = classifyAutoLearnOutcome(items[i], evalWindow)
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) handleListReviews(c *gin.Context) {
	limit := parseLimit(c.Query("limit"), 100)
	items, err := s.Store.ListMistakeReviews(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) handleGetStrategyConfig(c *gin.Context) {
	cfg, err := s.Store.GetStrategyConfig(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cfg})
}

func (s *Server) handleUpdateStrategyConfig(c *gin.Context) {
	type updateStrategyConfigRequest struct {
		MinConfidence                 *float64 `json:"min_confidence"`
		VirtualAmount                 *float64 `json:"virtual_amount"`
		PaperEntryAmount              *float64 `json:"paper_entry_amount"`
		PaperWaitForTargetCoefficient *bool    `json:"paper_wait_for_target_coefficient"`
		PaperTargetCoefficient        *float64 `json:"paper_target_coefficient"`
		PaperTrailAfterTarget         *bool    `json:"paper_trail_after_target"`
		PaperTrailingReversalPct      *float64 `json:"paper_trailing_reversal_pct"`
		ActiveUPThreshold             *int     `json:"active_up_threshold"`
		ActiveDownThreshold           *int     `json:"active_down_threshold"`
		ShadowWeightBaseline          *float64 `json:"shadow_weight_baseline"`
		ShadowWeightAsymmetric        *float64 `json:"shadow_weight_asymmetric"`
		ShadowWeightHardVolGuard      *float64 `json:"shadow_weight_hard_vol_guard"`
		ShadowWeightStateTransition   *float64 `json:"shadow_weight_state_transition"`
		ShadowEntryBaseline           *bool    `json:"shadow_entry_baseline"`
		ShadowEntryAsymmetric         *bool    `json:"shadow_entry_asymmetric"`
		ShadowEntryHardVolGuard       *bool    `json:"shadow_entry_hard_vol_guard"`
		ShadowEntryStateTransition    *bool    `json:"shadow_entry_state_transition"`
		ShadowEntrySessionRouter      *bool    `json:"shadow_entry_session_router"`
		ShadowEntryPrecisionEnsemble  *bool    `json:"shadow_entry_precision_ensemble"`
		ShadowTradeBaseline           *bool    `json:"shadow_trade_baseline"`
		ShadowTradeAsymmetric         *bool    `json:"shadow_trade_asymmetric"`
		ShadowTradeHardVolGuard       *bool    `json:"shadow_trade_hard_vol_guard"`
		ShadowTradeStateTransition    *bool    `json:"shadow_trade_state_transition"`
		ShadowTradeSessionRouter      *bool    `json:"shadow_trade_session_router"`
		ShadowTradePrecisionEnsemble  *bool    `json:"shadow_trade_precision_ensemble"`
	}

	var req updateStrategyConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	current, err := s.Store.GetStrategyConfig(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	next := current
	if req.MinConfidence != nil {
		next.MinConfidence = *req.MinConfidence
	}
	if req.VirtualAmount != nil {
		next.VirtualAmount = *req.VirtualAmount
	}
	if req.PaperEntryAmount != nil {
		next.PaperEntryAmount = *req.PaperEntryAmount
	}
	if req.PaperWaitForTargetCoefficient != nil {
		next.PaperWaitForTargetCoefficient = *req.PaperWaitForTargetCoefficient
	}
	if req.PaperTargetCoefficient != nil {
		next.PaperTargetCoefficient = *req.PaperTargetCoefficient
	}
	if req.PaperTrailAfterTarget != nil {
		next.PaperTrailAfterTarget = *req.PaperTrailAfterTarget
	}
	if req.PaperTrailingReversalPct != nil {
		next.PaperTrailingReversalPct = *req.PaperTrailingReversalPct
	}
	if req.ActiveUPThreshold != nil {
		next.ActiveUPThreshold = *req.ActiveUPThreshold
	}
	if req.ActiveDownThreshold != nil {
		next.ActiveDownThreshold = *req.ActiveDownThreshold
	}
	if req.ShadowWeightBaseline != nil {
		next.ShadowWeightBaseline = *req.ShadowWeightBaseline
	}
	if req.ShadowWeightAsymmetric != nil {
		next.ShadowWeightAsymmetric = *req.ShadowWeightAsymmetric
	}
	if req.ShadowWeightHardVolGuard != nil {
		next.ShadowWeightHardVolGuard = *req.ShadowWeightHardVolGuard
	}
	if req.ShadowWeightStateTransition != nil {
		next.ShadowWeightStateTransition = *req.ShadowWeightStateTransition
	}
	if req.ShadowEntryBaseline != nil {
		next.ShadowEntryBaseline = *req.ShadowEntryBaseline
	}
	if req.ShadowEntryAsymmetric != nil {
		next.ShadowEntryAsymmetric = *req.ShadowEntryAsymmetric
	}
	if req.ShadowEntryHardVolGuard != nil {
		next.ShadowEntryHardVolGuard = *req.ShadowEntryHardVolGuard
	}
	if req.ShadowEntryStateTransition != nil {
		next.ShadowEntryStateTransition = *req.ShadowEntryStateTransition
	}
	if req.ShadowEntrySessionRouter != nil {
		next.ShadowEntrySessionRouter = *req.ShadowEntrySessionRouter
	}
	if req.ShadowEntryPrecisionEnsemble != nil {
		next.ShadowEntryPrecisionEnsemble = *req.ShadowEntryPrecisionEnsemble
	}
	if req.ShadowTradeBaseline != nil {
		next.ShadowTradeBaseline = *req.ShadowTradeBaseline
	}
	if req.ShadowTradeAsymmetric != nil {
		next.ShadowTradeAsymmetric = *req.ShadowTradeAsymmetric
	}
	if req.ShadowTradeHardVolGuard != nil {
		next.ShadowTradeHardVolGuard = *req.ShadowTradeHardVolGuard
	}
	if req.ShadowTradeStateTransition != nil {
		next.ShadowTradeStateTransition = *req.ShadowTradeStateTransition
	}
	if req.ShadowTradeSessionRouter != nil {
		next.ShadowTradeSessionRouter = *req.ShadowTradeSessionRouter
	}
	if req.ShadowTradePrecisionEnsemble != nil {
		next.ShadowTradePrecisionEnsemble = *req.ShadowTradePrecisionEnsemble
	}

	if next.MinConfidence < 0 || next.MinConfidence > 1 || next.VirtualAmount <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid strategy config: min_confidence/virtual_amount"})
		return
	}
	if next.PaperEntryAmount < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid strategy config: paper_entry_amount must be at least 1"})
		return
	}
	if next.PaperTargetCoefficient <= 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid strategy config: paper_target_coefficient must be greater than 1"})
		return
	}
	if next.PaperTrailingReversalPct <= 0 || next.PaperTrailingReversalPct > 50 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid strategy config: paper_trailing_reversal_pct must be within (0..50]"})
		return
	}
	if next.ActiveUPThreshold < 1 || next.ActiveUPThreshold > 3 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid strategy config: active_up_threshold (1..3)"})
		return
	}
	if next.ActiveDownThreshold < -3 || next.ActiveDownThreshold > -1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid strategy config: active_down_threshold (-3..-1)"})
		return
	}
	for _, w := range []float64{
		next.ShadowWeightBaseline,
		next.ShadowWeightAsymmetric,
		next.ShadowWeightHardVolGuard,
		next.ShadowWeightStateTransition,
	} {
		if w <= 0 || w > 5 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid strategy config: shadow weights must be within (0..5]"})
			return
		}
	}

	next = strategy.NormalizeConfig(next)
	if err := s.Store.UpdateStrategyConfig(c.Request.Context(), next); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": next})
}

func (s *Server) handleGetExecutionSettings(c *gin.Context) {
	settings, err := s.Store.GetExecutionSettings(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": s.executionSettingsView(settings)})
}

func (s *Server) handleUpdateExecutionSettings(c *gin.Context) {
	type updateExecutionSettingsRequest struct {
		Mode string `json:"mode"`
	}

	var req updateExecutionSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Mode != "disabled" && req.Mode != "dry_run" && req.Mode != "webhook" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "execution mode must be disabled, dry_run, or webhook"})
		return
	}
	if req.Mode == "webhook" && !s.productionWebhookAvailable() {
		c.JSON(http.StatusBadRequest, gin.H{"error": s.productionWebhookReason()})
		return
	}

	settings, err := s.Store.UpdateExecutionSettings(c.Request.Context(), storage.ExecutionSettings{Mode: req.Mode})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": s.executionSettingsView(settings)})
}

func (s *Server) executionSettingsView(settings storage.ExecutionSettings) gin.H {
	return gin.H{
		"mode":                         settings.Mode,
		"updated_at":                   settings.UpdatedAt,
		"production_webhook_available": s.productionWebhookAvailable(),
		"production_webhook_reason":    s.productionWebhookReason(),
	}
}

func (s *Server) productionWebhookAvailable() bool {
	return s.ExecutionMode.WebhookAllowed && s.ExecutionMode.WebhookConfigured
}

func (s *Server) productionWebhookReason() string {
	if !s.ExecutionMode.WebhookAllowed {
		return "production webhook mode is disabled; set LIVE_TRADING_DASHBOARD_WEBHOOK_ENABLED=true"
	}
	if !s.ExecutionMode.WebhookConfigured {
		return "production webhook mode requires LIVE_TRADING_EXECUTOR_URL"
	}
	return ""
}

func (s *Server) handleResetSimulator(c *gin.Context) {
	if err := s.Store.ResetSimulationData(c.Request.Context()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	s.Hub.Broadcast("analytics_updated", analytics.BuildSummary(nil, s.StartBalance))
	c.JSON(http.StatusOK, gin.H{"status": "reset"})
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

func (s *Server) handleWS(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	s.Hub.Add(conn)

	go func() {
		defer s.Hub.Remove(conn)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
}

func parseLimit(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	if value > 1000 {
		return 1000
	}
	return value
}

func parseOffset(raw string) int {
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func parseBoolQuery(raw string) bool {
	switch raw {
	case "1", "true", "TRUE", "True", "yes", "YES", "on", "ON":
		return true
	default:
		return false
	}
}

func classifyAutoLearnOutcome(e storage.AutoLearnEvent, requiredTrades int) string {
	if e.PostTrades < requiredTrades {
		return "pending"
	}
	switch {
	case e.OutcomeWinRateDelta >= 0.03:
		return "better"
	case e.OutcomeWinRateDelta <= -0.03:
		return "worse"
	default:
		return "neutral"
	}
}

func (s *Server) Context() context.Context {
	return context.Background()
}
