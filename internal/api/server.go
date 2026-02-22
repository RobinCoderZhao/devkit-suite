// Package api provides the REST API server for DevKit Suite.
package api

import (
	"encoding/json"
	"log/slog"
	"net/http"

	newsbot_store "github.com/RobinCoderZhao/devkit-suite/internal/newsbot/store"
	"github.com/RobinCoderZhao/devkit-suite/internal/user"
	"github.com/RobinCoderZhao/devkit-suite/internal/watchbot"
	"github.com/RobinCoderZhao/devkit-suite/pkg/llm"
	"github.com/RobinCoderZhao/devkit-suite/pkg/notify"
)

// Server holds the dependencies for the API.
type Server struct {
	userStore     *user.Store
	watchbotStore *watchbot.Store
	newsbotStore  *newsbot_store.Store
	jwtSecret     []byte
	emailConfig   notify.EmailConfig
	logger        *slog.Logger
	llmClient     llm.Client
}

// NewServer creates a new API Server instance.
func NewServer(uStore *user.Store, wStore *watchbot.Store, nStore *newsbot_store.Store, jwtSecret string, emailCfg notify.EmailConfig, llmClient llm.Client) *Server {
	return &Server{
		userStore:     uStore,
		watchbotStore: wStore,
		newsbotStore:  nStore,
		jwtSecret:     []byte(jwtSecret),
		emailConfig:   emailCfg,
		logger:        slog.Default(),
		llmClient:     llmClient,
	}
}

// Routes returns the configured http.Handler (ServeMux) for the API.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// Auth routes (Public)
	mux.HandleFunc("POST /api/auth/register", s.handleRegister())
	mux.HandleFunc("POST /api/auth/login", s.handleLogin())
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout())
	mux.HandleFunc("POST /api/auth/send-code", s.handleSendCode())
	mux.HandleFunc("POST /api/auth/reset-password", s.handleResetPassword())

	// Protected routes (Require JWT)
	protected := s.requireAuth(mux)

	// User
	mux.Handle("GET /api/users/me", s.requireAuthHandler(http.HandlerFunc(s.handleGetMe())))
	mux.Handle("PUT /api/users/profile", s.requireAuthHandler(http.HandlerFunc(s.handleUpdateProfile())))
	mux.Handle("POST /api/onboarding", s.requireAuthHandler(http.HandlerFunc(s.handleOnboarding())))

	// WatchBot
	mux.Handle("GET /api/watchbot/dashboard", s.requireAuthHandler(http.HandlerFunc(s.handleDashboard())))
	mux.Handle("GET /api/watchbot/competitors", s.requireAuthHandler(http.HandlerFunc(s.handleListCompetitors())))
	mux.Handle("GET /api/watchbot/competitor/{id}", s.requireAuthHandler(http.HandlerFunc(s.handleCompetitorTimeline())))
	mux.Handle("POST /api/watchbot/competitors", s.requireAuthHandler(http.HandlerFunc(s.handleAddCompetitor())))
	mux.Handle("GET /api/watchbot/rules", s.requireAuthHandler(http.HandlerFunc(s.handleGetAlertRules())))
	mux.Handle("POST /api/watchbot/rules", s.requireAuthHandler(http.HandlerFunc(s.handleAddAlertRule())))
	mux.Handle("DELETE /api/watchbot/competitor/{id}", s.requireAuthHandler(http.HandlerFunc(s.handleDeleteCompetitor())))
	mux.Handle("DELETE /api/watchbot/competitor/{compId}/pages/{pageId}", s.requireAuthHandler(http.HandlerFunc(s.handleDeletePage())))
	mux.Handle("POST /api/watchbot/competitor/{id}/urls/analyze", s.requireAuthHandler(http.HandlerFunc(s.handleAnalyzeURL())))
	mux.Handle("POST /api/watchbot/competitor/{id}/urls", s.requireAuthHandler(http.HandlerFunc(s.handleAddPage())))
	mux.Handle("POST /api/watchbot/agent/resolve", s.requireAuthHandler(http.HandlerFunc(s.handleAgentResolve())))
	mux.Handle("POST /api/watchbot/agent/discover", s.requireAuthHandler(http.HandlerFunc(s.handleAgentDiscover())))

	// NewsBot
	mux.Handle("GET /api/newsbot/feed", s.requireAuthHandler(http.HandlerFunc(s.handleNewsFeed())))
	mux.Handle("POST /api/newsbot/subscribe", s.requireAuthHandler(http.HandlerFunc(s.handleNewsBotSubscribe())))
	mux.Handle("GET /api/newsbot/subscriptions", s.requireAuthHandler(http.HandlerFunc(s.handleListNewsBotSubscriptions())))
	mux.Handle("DELETE /api/newsbot/subscriptions", s.requireAuthHandler(http.HandlerFunc(s.handleDeleteNewsBotSubscription())))

	// Billing (Protected)
	mux.Handle("POST /api/billing/create-checkout-session", s.requireAuthHandler(http.HandlerFunc(s.handleCreateCheckoutSession())))
	mux.Handle("POST /api/billing/checkout/alipay", s.requireAuthHandler(http.HandlerFunc(s.handleAlipayCheckout())))

	// Webhooks (Public)
	mux.HandleFunc("POST /api/webhooks/stripe", s.handleStripeWebhook())
	mux.HandleFunc("POST /api/webhooks/alipay", s.handleAlipayWebhook())

	return protected
}

// --- Helpers ---

func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		_ = json.NewEncoder(w).Encode(data)
	}
}

func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, map[string]string{"error": message})
}
