package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/internal/api"
	newsbot_store "github.com/RobinCoderZhao/devkit-suite/internal/newsbot/store"
	"github.com/RobinCoderZhao/devkit-suite/internal/user"
	"github.com/RobinCoderZhao/devkit-suite/internal/watchbot"
	"github.com/RobinCoderZhao/devkit-suite/internal/watchbot/billing"
	"github.com/RobinCoderZhao/devkit-suite/pkg/llm"
	"github.com/RobinCoderZhao/devkit-suite/pkg/notify"
	"github.com/RobinCoderZhao/devkit-suite/pkg/storage"
	_ "modernc.org/sqlite"
)

func main() {
	port := getEnv("API_PORT", "8080")
	dbPath := getEnv("WATCHBOT_DB", "data/watchbot.db")
	jwtSecret := getEnv("JWT_SECRET", "super-secret-devkit-jwt-key")

	db, err := storage.Open(storage.Config{Driver: storage.SQLite, DSN: dbPath})
	if err != nil {
		slog.Error("Failed to open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	// Initial Migration
	schemaContent, err := os.ReadFile("pkg/storage/schema.sql")
	if err == nil {
		ctx := context.Background()
		if err := db.Migrate(ctx, string(schemaContent)); err != nil {
			slog.Error("schema migration failed", "error", err)
			os.Exit(1)
		}
	}

	uStore := user.NewStore(db)
	wStore := watchbot.NewStore(db)
	newsBotDB := getEnv("NEWSBOT_DB", "data/newsbot.db")
	nStore, err := newsbot_store.New(newsBotDB)
	if err != nil {
		slog.Error("Failed to open newsbot database", "error", err)
		os.Exit(1)
	}

	emailCfg := notify.EmailConfig{
		SMTPHost: getEnv("SMTP_HOST", ""),
		SMTPPort: getEnv("SMTP_PORT", ""),
		From:     getEnv("SMTP_FROM", getEnv("SMTP_USER", "")),
		Password: getEnv("SMTP_PASS", ""),
	}

	llmCfg := llm.Config{
		Provider: llm.Provider(getEnv("LLM_PROVIDER", "openai")),
		APIKey:   getEnv("LLM_API_KEY", ""),
		BaseURL:  getEnv("LLM_BASE_URL", ""),
		Model:    getEnv("LLM_MODEL", "gpt-4o-mini"),
	}
	llmClient, err := llm.NewClient(llmCfg)
	if err != nil {
		slog.Warn("Failed to init primary LLM client (adding AI features offline)", "error", err)
	} else if fallbackKey := getEnv("FALLBACK_LLM_API_KEY", ""); fallbackKey != "" {
		fallbackCfg := llm.Config{
			Provider: llm.Provider(getEnv("FALLBACK_LLM_PROVIDER", "minimax")),
			APIKey:   fallbackKey,
			BaseURL:  getEnv("FALLBACK_LLM_BASE_URL", ""),
			Model:    getEnv("FALLBACK_LLM_MODEL", "MiniMax-M2.5"),
		}
		fallbackClient, fallbackErr := llm.NewClient(fallbackCfg)
		if fallbackErr == nil {
			llmClient = llm.NewFallbackClient(llmClient, fallbackClient)
			slog.Info("Successfully attached Fallback LLM Client")
		} else {
			slog.Warn("Failed to init fallback LLM Client", "error", fallbackErr)
		}
	}

	billing.InitStripe()
	if err := billing.InitAlipay(); err != nil {
		slog.Warn("Failed to init Alipay client", "error", err)
	}

	server := api.NewServer(uStore, wStore, nStore, jwtSecret, emailCfg, llmClient)
	mux := server.Routes()

	// Add CORS middleware
	handler := corsMiddleware(mux)

	// Background Cron Job for Expired Subscriptions
	go func() {
		// Run once on startup, then every hour
		ctx := context.Background()
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for {
			expiredUsers, err := uStore.GetExpiredSubscriptions(ctx)
			if err != nil {
				slog.Error("Failed to fetch expired subscriptions", "error", err)
			} else {
				for _, u := range expiredUsers {
					slog.Info("Downgrading user due to expired subscription", "userID", u.ID, "email", u.Email)
					_ = uStore.UpdatePlanStatus(ctx, u.ID, "free", "expired", nil)
					_ = wStore.FreezeExcessTargets(ctx, u.ID, 3) // 3 targets for free tier
				}
			}
			<-ticker.C
		}
	}()

	// Background Cron Job for NewsBot Daily Digest
	go func() {
		// Start a daily NewsBot daemon if not managed by systemd
		time.Sleep(5 * time.Minute) // Delay initial run to not block server startup
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		for {
			slog.Info("Triggering automated internal NewsBot run")
			cmd := exec.Command("go", "run", "./cmd/newsbot", "run")
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				slog.Error("Embedded NewsBot execution failed", "error", err)
			}
			<-ticker.C
		}
	}()

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: handler,
	}

	go func() {
		slog.Info("Starting REST API Server", "port", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Server failed", "error", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("Server forced to shutdown", "error", err)
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

// corsMiddleware simple middleware to allow Dev Next.js local development
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000") // Next.js default port
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
