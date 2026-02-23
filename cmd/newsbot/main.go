// NewsBot is an AI-powered daily news aggregator that fetches, analyzes,
// and distributes AI news digests via email in multiple languages.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/internal/newsbot/analyzer"
	"github.com/RobinCoderZhao/devkit-suite/internal/newsbot/i18n"
	"github.com/RobinCoderZhao/devkit-suite/internal/newsbot/publisher"
	"github.com/RobinCoderZhao/devkit-suite/internal/newsbot/sources"
	"github.com/RobinCoderZhao/devkit-suite/internal/newsbot/store"
	"github.com/RobinCoderZhao/devkit-suite/pkg/llm"
	"github.com/RobinCoderZhao/devkit-suite/pkg/notify"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "run":
		err = runOnce()
	case "subscribe":
		err = cmdSubscribe()
	case "unsubscribe":
		err = cmdUnsubscribe()
	case "subscribers":
		err = cmdListSubscribers()
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		slog.Error("run failed", "error", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`NewsBot - AI News Daily Digest

Usage: newsbot <command> [options]

Commands:
  run                     Fetch, analyze, and send daily digest
  subscribe               Add email subscriber
    --email=<addr>        Email address (required)
    --lang=<codes>        Language codes, comma-separated (default: zh)
                          Supported: zh, en, ja, ko, de, es
  unsubscribe             Remove email subscriber
    --email=<addr>        Email address (required)
  subscribers             List all active subscribers
  help                    Show this help

Environment Variables:
  LLM_PROVIDER     LLM provider: openai, minimax, gemini, claude (default: openai)
  LLM_API_KEY      API key for the LLM provider
  LLM_MODEL        Model name (default: gpt-4o-mini)
  NEWSBOT_DB       SQLite database path (default: newsbot.db)
  SMTP_HOST        SMTP server host (default: smtp.gmail.com)
  SMTP_PORT        SMTP port: 465 or 587 (default: 587)
  SMTP_FROM        Sender email (default: robin254817@gmail.com)
  SMTP_PASSWORD    SMTP app password
  SMTP_TO          Legacy: default recipient (use 'subscribe' command instead)`)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// NewsBotConfig holds all configuration for NewsBot.
type NewsBotConfig struct {
	LLM    llm.Config
	Email  notify.EmailConfig
	DBPath string
}

func loadConfig() NewsBotConfig {
	return NewsBotConfig{
		LLM: llm.Config{
			Provider:    llm.Provider(getEnv("LLM_PROVIDER", "openai")),
			Model:       getEnv("LLM_MODEL", "gpt-4o-mini"),
			APIKey:      os.Getenv("LLM_API_KEY"),
			MaxRetries:  3,
			Timeout:     120 * time.Second,
			MaxTokens:   4096,
			Temperature: 0.3,
		},
		Email: notify.EmailConfig{
			SMTPHost: getEnv("SMTP_HOST", "smtp.gmail.com"),
			SMTPPort: getEnv("SMTP_PORT", "587"),
			From:     getEnv("SMTP_FROM", "robin254817@gmail.com"),
			Password: os.Getenv("SMTP_PASSWORD"),
			To:       os.Getenv("SMTP_TO"),
		},
		DBPath: getEnv("NEWSBOT_DB", "newsbot.db"),
	}
}

func runOnce() error {
	ctx := context.Background()
	cfg := loadConfig()

	slog.Info("starting NewsBot run")

	// 1. Initialize data sources (8 diverse AI news feeds)
	registry := sources.NewRegistry()
	// === Major Tech Media (daily cadence, high volume) ===
	registry.Register(sources.NewRSSSource("TechCrunch AI", "https://techcrunch.com/category/artificial-intelligence/feed/"))
	registry.Register(sources.NewRSSSource("The Verge AI", "https://www.theverge.com/rss/ai-artificial-intelligence/index.xml"))
	registry.Register(sources.NewRSSSource("VentureBeat AI", "https://venturebeat.com/category/ai/feed/"))
	registry.Register(sources.NewRSSSource("Ars Technica", "https://feeds.arstechnica.com/arstechnica/technology-lab"))
	registry.Register(sources.NewRSSSource("Wired AI", "https://www.wired.com/feed/tag/ai/latest/rss"))
	registry.Register(sources.NewRSSSource("CNBC Tech", "https://search.cnbc.com/rs/search/combinedcms/view.xml?partnerId=wrss01&id=19854910"))
	registry.Register(sources.NewRSSSource("Reuters Tech", "https://www.reutersagency.com/feed/?best-topics=tech&post_type=best"))
	registry.Register(sources.NewRSSSource("ZDNet AI", "https://www.zdnet.com/topic/artificial-intelligence/rss.xml"))

	// === AI-focused publications (daily, specialized) ===
	registry.Register(sources.NewRSSSource("MIT Tech Review", "https://www.technologyreview.com/topic/artificial-intelligence/feed"))
	registry.Register(sources.NewRSSSource("The Information AI", "https://www.theinformation.com/feed"))
	registry.Register(sources.NewRSSSource("AI News", "https://www.artificialintelligence-news.com/feed/"))
	registry.Register(sources.NewRSSSource("Marktechpost", "https://www.marktechpost.com/feed/"))
	registry.Register(sources.NewRSSSource("MarketsAndMarkets AI", "https://www.marketsandmarkets.com/rss/artificial-intelligence"))
	registry.Register(sources.NewRSSSource("InfoQ AI/ML", "https://feed.infoq.com/ai-ml-data-eng/"))
	registry.Register(sources.NewRSSSource("Analytics India", "https://analyticsindiamag.com/feed/"))

	// === Community & Aggregators (high volume, diverse) ===
	registry.Register(sources.NewHackerNewsSource(30))
	registry.Register(sources.NewRSSSource("Lobsters AI", "https://lobste.rs/t/ai.rss"))
	registry.Register(sources.NewRSSSource("Reddit ML", "https://www.reddit.com/r/MachineLearning/.rss"))
	registry.Register(sources.NewRSSSource("Reddit LocalLLaMA", "https://www.reddit.com/r/LocalLLaMA/.rss"))

	// === Company Blogs (lower frequency but authoritative) ===
	registry.Register(sources.NewRSSSource("OpenAI Blog", "https://openai.com/blog/rss.xml"))
	registry.Register(sources.NewRSSSource("Google AI Blog", "https://blog.google/technology/ai/rss/"))
	registry.Register(sources.NewRSSSource("Anthropic News", "https://www.anthropic.com/rss.xml"))
	registry.Register(sources.NewRSSSource("Meta AI Blog", "https://ai.meta.com/blog/rss/"))
	registry.Register(sources.NewRSSSource("DeepMind Blog", "https://deepmind.google/blog/rss.xml"))
	registry.Register(sources.NewRSSSource("Hugging Face Blog", "https://huggingface.co/blog/feed.xml"))

	// === Chinese AI Media (中文来源) ===
	registry.Register(sources.NewRSSSource("机器之心", "https://www.jiqizhixin.com/rss"))
	registry.Register(sources.NewRSSSource("量子位", "https://www.qbitai.com/feed"))
	registry.Register(sources.NewRSSSource("36Kr AI", "https://36kr.com/feed"))

	// 2. Fetch articles (every execution to keep DB fresh)
	slog.Info("fetching articles from all sources")
	articles, err := registry.FetchAll(ctx)
	if err != nil {
		return fmt.Errorf("fetch articles: %w", err)
	}

	// Filter out articles older than 48 hours to prevent old pinned news from being digested again.
	var validArticles []sources.Article
	for _, a := range articles {
		// If published time is zero (unknown), or if it's within the last 48 hours, keep it.
		if a.PublishedAt.IsZero() || time.Since(a.PublishedAt) < 48*time.Hour {
			validArticles = append(validArticles, a)
		}
	}
	slog.Info("filtered out old articles", "dropped", len(articles)-len(validArticles))
	articles = validArticles

	db, err := store.New(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	newArticles, err := db.SaveArticles(ctx, articles)
	if err != nil {
		slog.Warn("failed to save some articles", "error", err)
	}
	slog.Info("saved articles", "new", len(newArticles), "total", len(articles))

	// 3. Find due subscribers
	subscribers, _ := db.GetActiveSubscribers(ctx)

	// Add legacy SMTP_TO as a zh subscriber if no DB subscribers exist
	if len(subscribers) == 0 && cfg.Email.To != "" {
		subscribers = append(subscribers, store.Subscriber{
			ID:           -1, // Dummy ID
			TargetType:   "email",
			TargetID:     cfg.Email.To,
			Languages:    "zh",
			DeliveryTime: "08:00",
			Timezone:     "UTC",
			Active:       true,
		})
	}

	var dueSubs []store.Subscriber
	var dueIDs []int
	nowUTC := time.Now().UTC()

	for _, sub := range subscribers {
		loc, err := time.LoadLocation(sub.Timezone)
		if err != nil {
			loc = time.UTC
		}
		localTime := nowUTC.In(loc)

		expectedHour := 8
		if parts := strings.Split(sub.DeliveryTime, ":"); len(parts) > 0 {
			fmt.Sscanf(parts[0], "%d", &expectedHour)
		}

		if localTime.Hour() == expectedHour {
			if sub.LastDeliveredAt == nil || time.Since(*sub.LastDeliveredAt) > 12*time.Hour {
				dueSubs = append(dueSubs, sub)
				if sub.ID > 0 {
					dueIDs = append(dueIDs, sub.ID)
				}
			}
		}
	}

	if len(dueSubs) == 0 {
		slog.Info("no subscribers due for delivery this hour")
		return nil
	}
	slog.Info("subscribers due for delivery", "count", len(dueSubs))

	// 4. Retrieve last 24 hours of articles from DB
	recentArticles, err := db.GetRecentArticles(ctx, nowUTC.Add(-24*time.Hour))
	if err != nil || len(recentArticles) == 0 {
		slog.Info("no recent articles to build digest")
		return nil
	}

	// 5. Analyze articles with LLM for due subscribers
	if cfg.LLM.APIKey == "" {
		slog.Warn("LLM API key not set, skipping analysis")
		return nil
	}

	llmClient, err := llm.NewClient(cfg.LLM)
	if err != nil {
		return fmt.Errorf("create LLM client: %w", err)
	}
	var finalClient = llmClient

	if fallbackKey := getEnv("FALLBACK_LLM_API_KEY", ""); fallbackKey != "" {
		fallbackCfg := llm.Config{
			Provider:    llm.Provider(getEnv("FALLBACK_LLM_PROVIDER", "minimax")),
			APIKey:      fallbackKey,
			BaseURL:     getEnv("FALLBACK_LLM_BASE_URL", ""),
			Model:       getEnv("FALLBACK_LLM_MODEL", "MiniMax-M2.5"),
			MaxRetries:  3,
			Timeout:     120 * time.Second,
			Temperature: 0.3,
		}
		if fallbackCfg.Provider == "minimax" {
			fallbackCfg.BaseURL = "https://api.minimax.io/v1"
		}
		fallbackClient, fallbackErr := llm.NewClient(fallbackCfg)
		if fallbackErr == nil {
			finalClient = llm.NewFallbackClient(llmClient, fallbackClient)
			slog.Info("Successfully attached Fallback LLM Client to Newsbot")
		} else {
			slog.Warn("Failed to init fallback LLM Client", "error", fallbackErr)
		}
	}
	defer finalClient.Close()

	a := analyzer.NewAnalyzer(finalClient)
	// We pass recent 24h articles to the analyzer
	digest, err := a.Analyze(ctx, recentArticles)
	if err != nil {
		return fmt.Errorf("analyze articles: %w", err)
	}
	slog.Info("analysis complete", "headlines", len(digest.Headlines), "tokens", digest.TokensUsed, "cost", digest.Cost)

	// Collect unique languages needed for due subscribers
	langSet := map[i18n.Language]bool{i18n.LangEN: true}
	for _, sub := range dueSubs {
		for _, l := range sub.LanguageList() {
			langSet[i18n.Language(l)] = true
		}
	}
	var neededLangs []i18n.Language
	for l := range langSet {
		neededLangs = append(neededLangs, l)
	}

	// 6. Translate to all needed languages
	translator := i18n.NewTranslator(finalClient)
	digests := translator.TranslateAll(ctx, digest, neededLangs)
	slog.Info("translation complete", "languages", len(digests))

	for lang, d := range digests {
		if err := db.SaveDigest(ctx, d, string(lang)); err != nil {
			slog.Warn("failed to save digest", "lang", lang, "error", err)
		}
	}

	// 7. Publish to due subscribers
	dispatcher := notify.NewDispatcher()
	if cfg.Email.Password != "" {
		dispatcher.SetEmailConfig(cfg.Email)
	}
	pub := publisher.NewPublisher(dispatcher)

	sent := 0
	for _, sub := range dueSubs {
		for _, langStr := range sub.LanguageList() {
			lang := i18n.Language(langStr)
			d, ok := digests[lang]
			if !ok {
				d = digest
			}

			notifier := publisher.GetNotifier(sub.TargetType, pub)
			if notifier != nil {
				if err := notifier.Send(ctx, sub.TargetID, d, lang); err != nil {
					slog.Error("send failed", "targetType", sub.TargetType, "targetID", sub.TargetID, "lang", lang, "error", err)
				} else {
					slog.Info("send success", "targetType", sub.TargetType, "targetID", sub.TargetID, "lang", lang)
					sent++
				}
			}
		}
	}
	slog.Info("digest published", "emails_sent", sent)

	// 8. Update delivery timestamps
	if len(dueIDs) > 0 {
		if err := db.UpdateLastDelivered(ctx, dueIDs); err != nil {
			slog.Error("failed to update last delivered timestamps", "error", err)
		}
	}

	return nil
}

// --- CLI Commands ---

func cmdSubscribe() error {
	email, lang := "", "zh"
	deliveryTime, timezone := "08:00", "UTC"
	for _, arg := range os.Args[2:] {
		if strings.HasPrefix(arg, "--email=") {
			email = strings.TrimPrefix(arg, "--email=")
		} else if strings.HasPrefix(arg, "--lang=") {
			lang = strings.TrimPrefix(arg, "--lang=")
		} else if strings.HasPrefix(arg, "--time=") {
			deliveryTime = strings.TrimPrefix(arg, "--time=")
		} else if strings.HasPrefix(arg, "--tz=") {
			timezone = strings.TrimPrefix(arg, "--tz=")
		}
	}
	if email == "" {
		return fmt.Errorf("--email is required. Usage: newsbot subscribe --email=user@example.com --lang=zh,en")
	}

	// Validate languages
	langs := i18n.ParseLanguages(lang)
	langStrs := make([]string, len(langs))
	for i, l := range langs {
		langStrs[i] = string(l)
	}
	langCSV := strings.Join(langStrs, ",")

	cfg := loadConfig()
	db, err := store.New(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := db.AddSubscriber(context.Background(), 0, "email", email, langCSV, deliveryTime, timezone); err != nil {
		return fmt.Errorf("add subscriber: %w", err)
	}

	fmt.Printf("✅ Subscribed: %s (languages: %s)\n", email, langCSV)
	for _, l := range langs {
		fmt.Printf("   • %s — %s\n", l, i18n.LanguageName(l))
	}
	return nil
}

func cmdUnsubscribe() error {
	email := ""
	for _, arg := range os.Args[2:] {
		if strings.HasPrefix(arg, "--email=") {
			email = strings.TrimPrefix(arg, "--email=")
		}
	}
	if email == "" {
		return fmt.Errorf("--email is required. Usage: newsbot unsubscribe --email=user@example.com")
	}

	cfg := loadConfig()
	db, err := store.New(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := db.RemoveSubscriberByTarget(context.Background(), "email", email); err != nil {
		return fmt.Errorf("remove subscriber: %w", err)
	}

	fmt.Printf("✅ Unsubscribed: %s\n", email)
	return nil
}

func cmdListSubscribers() error {
	cfg := loadConfig()
	db, err := store.New(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()

	subs, err := db.GetActiveSubscribers(context.Background())
	if err != nil {
		return err
	}

	if len(subs) == 0 {
		fmt.Println("No active subscribers.")
		return nil
	}

	fmt.Printf("Active subscribers (%d):\n", len(subs))
	for _, s := range subs {
		langs := s.LanguageList()
		var langNames []string
		for _, l := range langs {
			langNames = append(langNames, fmt.Sprintf("%s(%s)", l, i18n.LanguageName(i18n.Language(l))))
		}
		fmt.Printf("  🔹 [%s] %s — %s\n", s.TargetType, s.TargetID, strings.Join(langNames, ", "))
	}
	return nil
}
