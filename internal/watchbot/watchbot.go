// Package watchbot implements the Competitor Monitoring Bot.
//
// WatchBot monitors competitor websites, API documentation, and changelog pages,
// detecting changes and generating AI-powered analysis alerts.
package watchbot

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/pkg/differ"
	"github.com/RobinCoderZhao/devkit-suite/pkg/llm"
	"github.com/RobinCoderZhao/devkit-suite/pkg/notify"
	"github.com/RobinCoderZhao/devkit-suite/pkg/scraper"
)

// Target represents a monitoring target (legacy, kept for backward compatibility).
type Target struct {
	ID       string `json:"id" yaml:"id"`
	Name     string `json:"name" yaml:"name"`
	URL      string `json:"url" yaml:"url"`
	Category string `json:"category" yaml:"category"`
	Interval string `json:"interval" yaml:"interval"`
	Selector string `json:"selector,omitempty" yaml:"selector,omitempty"`
}

// GlobalPipeline orchestrates the two-phase check flow:
//
//	Phase 1: Global fetch + diff (per URL, not per user)
//	Phase 2: Per-user aggregated notifications
type GlobalPipeline struct {
	store      *Store
	fetcher    scraper.Fetcher
	llmClient  llm.Client
	dispatcher *notify.Dispatcher
	channels   []notify.Channel
	logger     *slog.Logger
}

// NewGlobalPipeline creates a new global monitoring pipeline.
func NewGlobalPipeline(
	store *Store,
	fetcher scraper.Fetcher,
	llmClient llm.Client,
	dispatcher *notify.Dispatcher,
	channels []notify.Channel,
) *GlobalPipeline {
	return &GlobalPipeline{
		store:      store,
		fetcher:    fetcher,
		llmClient:  llmClient,
		dispatcher: dispatcher,
		channels:   channels,
		logger:     slog.Default(),
	}
}

// RunCheck executes a full monitoring round: fetch all pages, diff, analyze, notify.
func (gp *GlobalPipeline) RunCheck(ctx context.Context) error {
	// Ensure metadata table exists
	_ = gp.store.InitMetadata(ctx)

	// Phase 1: Global fetch (per URL, deduplicated)
	pages, err := gp.store.GetAllActivePages(ctx)
	if err != nil {
		return fmt.Errorf("get pages: %w", err)
	}

	gp.logger.Info("starting check", "pages", len(pages))

	var changesThisRound []Change
	for _, page := range pages {
		change, err := gp.checkPage(ctx, page)
		if err != nil {
			gp.logger.Error("check page failed", "page", page.URL, "error", err)
			continue
		}
		if change != nil {
			changesThisRound = append(changesThisRound, *change)
		}
	}

	gp.logger.Info("phase 1 complete", "pages_checked", len(pages), "changes_detected", len(changesThisRound))

	if len(changesThisRound) == 0 {
		gp.logger.Info("no changes detected")
		// Check if we should send a weekly heartbeat
		gp.maybeHeartbeat(ctx)
		return nil
	}

	// Record that we detected changes (for heartbeat tracking)
	_ = gp.store.SetMeta(ctx, "last_change_at", time.Now().Format(time.RFC3339))

	// Phase 2: Per-user aggregated notifications
	users, err := gp.store.GetUsersWithCompetitors(ctx)
	if err != nil {
		return fmt.Errorf("get users: %w", err)
	}

	for _, u := range users {
		// 1. Filter changes for this user's competitors
		userChanges := filterByUser(changesThisRound, u)
		if len(userChanges) == 0 {
			continue
		}

		// 2. Fetch User Rules and Group by Target
		rules, err := gp.store.GetUserAlertRules(ctx, u.ID)
		if err != nil {
			gp.logger.Error("failed to get alert rules", "user", u.Email, "error", err)
			continue
		}

		targetGroups := groupChangesByTarget(userChanges, rules, u.Email)
		if len(targetGroups) == 0 {
			gp.logger.Info("changes filtered out by smart alerts", "email", u.Email)
			continue
		}

		for target, changes := range targetGroups {
			notifier := GetNotifier(target.TargetType)
			if notifier != nil {
				if err := notifier.Send(ctx, target.TargetID, changes, u, gp.dispatcher); err != nil {
					gp.logger.Error("notify failed", "targetType", target.TargetType, "targetID", target.TargetID, "error", err)
				} else {
					gp.logger.Info("digest sent", "targetType", target.TargetType, "targetID", target.TargetID, "changes", len(changes))
				}
			} else {
				gp.logger.Warn("unknown notifier type", "targetType", target.TargetType)
			}
		}
	}

	gp.logger.Info("phase 2 complete", "users_notified", len(users))
	return nil
}

// maybeHeartbeat sends a weekly "service is running, no changes detected" email
// if no changes have been detected for 7 days.
func (gp *GlobalPipeline) maybeHeartbeat(ctx context.Context) {
	const heartbeatInterval = 7 * 24 * time.Hour

	// Check when the last heartbeat was sent
	lastHeartbeatStr, _ := gp.store.GetMeta(ctx, "last_heartbeat_at")
	if lastHeartbeatStr != "" {
		lastHeartbeat, err := time.Parse(time.RFC3339, lastHeartbeatStr)
		if err == nil && time.Since(lastHeartbeat) < heartbeatInterval {
			// Already sent a heartbeat this week
			return
		}
	}

	// Check if it's been 7 days since last change (or since first run)
	lastChangeStr, _ := gp.store.GetMeta(ctx, "last_change_at")
	if lastChangeStr == "" {
		// Also check the changes table directly
		lastChangeTime, _ := gp.store.GetLastChangeTime(ctx)
		if !lastChangeTime.IsZero() {
			lastChangeStr = lastChangeTime.Format(time.RFC3339)
		}
	}

	if lastChangeStr != "" {
		lastChange, err := time.Parse(time.RFC3339, lastChangeStr)
		if err == nil && time.Since(lastChange) < heartbeatInterval {
			// Changed within the last 7 days, no heartbeat needed
			return
		}
	}

	// Send heartbeat to all users
	users, err := gp.store.GetUsersWithCompetitors(ctx)
	if err != nil || len(users) == 0 {
		return
	}

	now := time.Now()
	for _, u := range users {
		if len(u.CompetitorNames) == 0 {
			continue
		}
		msg := notify.Message{
			Title: fmt.Sprintf("🔍 WatchBot 周报 — %s", now.Format("2006-01-02")),
			Body: fmt.Sprintf(
				"📋 竞品监控服务运行正常\n\n"+
					"最近一周（%s ~ %s），您所监控的竞品网站没有检测到变化：\n\n"+
					"监控对象：%s\n\n"+
					"✅ 服务运行正常，WatchBot 每天 3 次（00:00 / 08:00 / 16:00）自动检查以上竞品页面。\n"+
					"一旦检测到任何变化（定价调整、功能更新、API 变更等），将立即发送详细变更报告到您的邮箱。\n\n"+
					"— DevKit Suite WatchBot",
				now.AddDate(0, 0, -7).Format("01月02日"),
				now.Format("01月02日"),
				strings.Join(u.CompetitorNames, "、"),
			),
		}

		if gp.dispatcher != nil && gp.dispatcher.EmailConfig().SMTPHost != "" {
			emailNotifier := notify.NewEmailNotifierForRecipient(gp.dispatcher.EmailConfig(), u.Email)
			if err := emailNotifier.Send(ctx, msg); err != nil {
				gp.logger.Error("heartbeat send failed", "email", u.Email, "error", err)
			} else {
				gp.logger.Info("weekly heartbeat sent", "email", u.Email)
			}
		}
	}

	// Record that we sent the heartbeat
	_ = gp.store.SetMeta(ctx, "last_heartbeat_at", now.Format(time.RFC3339))
	gp.logger.Info("weekly heartbeat complete", "users", len(users))
}

// checkPage fetches a page, diffs against latest snapshot, and returns a Change if detected.
func (gp *GlobalPipeline) checkPage(ctx context.Context, page PageWithMeta) (*Change, error) {
	// Fetch
	result, err := gp.fetcher.Fetch(ctx, page.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", page.URL, err)
	}

	currentContent := result.CleanText

	// Filter out invalid/CAPTCHA contents directly to prevent them from corrupting the diff history.
	if result.StatusCode == 403 || result.StatusCode == 429 || result.StatusCode >= 500 {
		gp.logger.Warn("fetch returned error status, skipping change check", "url", page.URL, "status", result.StatusCode)
		return nil, nil // Error during fetch, do not save snapshot or check for changes
	}
	if strings.Contains(currentContent, "Target URL returned error 403: Forbidden") ||
		strings.Contains(currentContent, "Just a moment...") ||
		strings.Contains(currentContent, "Cloudflare") ||
		len(currentContent) < 100 {
		gp.logger.Warn("fetch returned CAPTCHA/Challenge page, skipping change check", "url", page.URL)
		return nil, nil // Do not save this noise
	}

	checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(currentContent)))

	// Update last checked
	_ = gp.store.UpdateLastChecked(ctx, page.ID)

	// Get latest snapshot
	_, _, prevChecksum, err := gp.store.GetLatestSnapshot(ctx, page.ID)
	if err != nil {
		return nil, err
	}

	// First snapshot
	if prevChecksum == "" {
		gp.logger.Info("first snapshot", "page", page.CompetitorName, "url", page.URL, "size", len(currentContent))
		_, _ = gp.store.SaveSnapshot(ctx, page.ID, currentContent, checksum)
		return nil, nil
	}

	// No changes
	if checksum == prevChecksum {
		gp.logger.Info("no changes", "page", page.CompetitorName)
		return nil, nil
	}

	// Save new snapshot
	newSnapID, _ := gp.store.SaveSnapshot(ctx, page.ID, currentContent, checksum)

	// Get previous content for diff
	prevSnapID, prevContent, _, _ := gp.store.GetLatestSnapshot(ctx, page.ID)
	// Note: after saving new, "latest" is the new one. We need the one before.
	// Actually we should get prev before saving. Let me fix the logic:
	// We already checked prevChecksum != "" and checksum != prevChecksum.
	// The prev snapshot was fetched before saving. Let's use a different approach.

	// Re-fetch the second latest (the previous one)
	_ = prevSnapID // we need prev content which we didn't save. Let me refactor.
	_ = prevContent

	// Simpler: get prev snapshot content before saving new one was the right approach.
	// But we already saved. For now, compute diff from the fetch result.
	// This is fine because we checked prevChecksum != checksum.

	// Actually let's fix: we should diff the old content with current content.
	// Let me query the second-to-last snapshot.
	row := gp.store.db.QueryRowContext(ctx,
		`SELECT id, content FROM snapshots WHERE page_id = ? ORDER BY captured_at DESC LIMIT 1 OFFSET 1`,
		page.ID)
	var oldSnapID int
	var oldContent string
	if err := row.Scan(&oldSnapID, &oldContent); err != nil {
		// Can't find old snapshot, skip
		return nil, nil
	}

	// Diff
	diff := differ.TextDiff(oldContent, currentContent)
	if !diff.HasChanges {
		return nil, nil
	}

	gp.logger.Info("changes detected",
		"page", page.CompetitorName,
		"url", page.URL,
		"additions", diff.Stats.Additions,
		"deletions", diff.Stats.Deletions)

	// LLM analysis
	analysis, severity := gp.analyzeDiff(ctx, page, diff)

	// Deduplication: if the exact same analysis was generated last time, do not notify the user again.
	// This handles cases where dynamic page elements cause diffs, but the commercial meaning is identical.
	lastChange, err := gp.store.GetLatestChange(ctx, page.ID)
	if err == nil && lastChange != nil {
		if lastChange.Analysis == analysis && lastChange.Severity == severity {
			gp.logger.Info("identical LLM analysis generated, suppressing duplicate change", "page", page.URL)
			// Still update the last_checked_at and snapshot but DO NOT return a Change to the notifier
			return nil, nil
		}
	}

	// Save change
	changeID, _ := gp.store.SaveChange(ctx, page.ID, oldSnapID, newSnapID,
		severity, analysis, diff.Unified, diff.Stats.Additions, diff.Stats.Deletions)

	return &Change{
		ID:             changeID,
		PageID:         page.ID,
		OldSnapshotID:  sql.NullInt64{Int64: int64(oldSnapID), Valid: oldSnapID > 0},
		NewSnapshotID:  newSnapID,
		Severity:       severity,
		Analysis:       analysis,
		DiffUnified:    diff.Unified,
		Additions:      diff.Stats.Additions,
		Deletions:      diff.Stats.Deletions,
		CreatedAt:      time.Now(),
		CompetitorID:   page.CompetitorID,
		CompetitorName: page.CompetitorName,
		PageURL:        page.URL,
		PageType:       page.PageType,
		UserID:         page.UserID,
	}, nil
}

// analyzeDiff uses LLM to analyze a change.
func (gp *GlobalPipeline) analyzeDiff(ctx context.Context, page PageWithMeta, diff differ.DiffResult) (string, string) {
	if gp.llmClient == nil {
		return diff.Summary(), "important"
	}

	prompt := fmt.Sprintf(`分析 "%s"（%s 页面）的变更，提取高价值商业情报。

变更统计：+%d / -%d 行
Diff：
%s

【严格输出格式】
你必须且只能输出合法的 JSON 格式，不要包含任何 Markdown 标记 (如: json)，不要有任何前言后语。

JSON 结构如下：
{
  "change_type": "pricing_change" | "feature_release" | "messaging_pivot" | "minor_update",
  "severity": "critical" | "important" | "minor",
  "structured_data": {
     // 如果是 pricing_change，包含 {"tier": "...", "old_price": "...", "new_price": "..."}
     // 如果是 feature_release，包含 {"feature_name": "...", "status": "beta/GA"}
     // 如果是 messaging_pivot，包含 {"old_slogan": "...", "new_slogan": "..."}
     // 如果是 minor_update，空对象 {} 即可
  },
  "analysis": "一段 200 字以内的精炼中文商业分析，直接说明上述变化对市场的具体影响或应对建议。"
}

判定标准：
1. "pricing_change" (Critical): 任何价格数字、额度限制、套餐增删。
2. "feature_release" (Important): 新产品线、核心功能点上线或下架。
3. "messaging_pivot" (Important): 官网首屏核心 Slogan 重大修改，暗示战略转移。
4. "minor_update" (Minor): Navbar微调、文案润色、UI更改、Footer改动等全是噪音。`,
		page.CompetitorName, page.PageType,
		diff.Stats.Additions, diff.Stats.Deletions,
		truncate(diff.Unified, 4000),
	)

	resp, err := gp.llmClient.Generate(ctx, &llm.Request{
		Messages:    []llm.Message{{Role: "user", Content: prompt}},
		MaxTokens:   4096,
		Temperature: 0.1, // Lower temperature for more analytical precision
	})
	if err != nil {
		gp.logger.Warn("LLM analysis failed", "error", err)
		return diff.Summary(), "important"
	}

	// Make sure the content is just the JSON string
	content := strings.TrimSpace(resp.Content)
	if strings.HasPrefix(content, "```json") {
		content = strings.TrimPrefix(content, "```json")
		content = strings.TrimSuffix(content, "```")
		content = strings.TrimSpace(content)
	}

	// Extract severity manually to fall back if JSON parsing fails later, but we assume the content is now valid JSON
	severity := "important"
	if strings.Contains(strings.ToLower(content), `"severity": "critical"`) {
		severity = "critical"
	} else if strings.Contains(strings.ToLower(content), `"severity": "minor"`) {
		severity = "minor"
	}

	return content, severity
}

// filterByUser filters changes to only those for a user's competitors.
func filterByUser(changes []Change, user UserWithCompetitors) []Change {
	compNames := make(map[string]bool)
	for _, name := range user.CompetitorNames {
		compNames[name] = true
	}
	var result []Change
	for _, c := range changes {
		if compNames[c.CompetitorName] && c.UserID == user.ID {
			result = append(result, c)
		}
	}
	return result
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "\n... (truncated)"
}

// deliveryTarget uniquely identifies a notification destination.
type deliveryTarget struct {
	TargetType string
	TargetID   string
}

// groupChangesByTarget evaluates whether changes should trigger a notification based on user-defined Smart Alerts.
// If the user has no active rules, we apply the default behavior: alert on everything via email to the primary account.
// If rules are defined, a change is included only if it matches at least one active rule, and is routed to that rule's specific webhook/email target.
func groupChangesByTarget(changes []Change, rules []AlertRule, defaultEmail string) map[deliveryTarget][]Change {
	if len(rules) == 0 {
		var filtered []Change
		for _, c := range changes {
			if strings.ToLower(c.Severity) != "minor" {
				filtered = append(filtered, c)
			}
		}
		if len(filtered) == 0 {
			return nil
		}
		return map[deliveryTarget][]Change{
			{TargetType: "email", TargetID: defaultEmail}: filtered,
		}
	}

	grouped := make(map[deliveryTarget]map[int]Change) // map to deduplicate changes per target

	for _, c := range changes {
		for _, r := range rules {
			// Step 1: Check if rule applies to this competitor (if specified)
			if r.CompetitorID != nil && *r.CompetitorID != c.CompetitorID {
				continue // Skip: rule is for another competitor
			}

			// Step 2: Check rule logic
			matched := false
			switch strings.ToLower(r.RuleType) {
			case "severity":
				// E.g. RuleValue == "critical|important" or exact match
				targetSev := strings.ToLower(r.RuleValue)
				changeSev := strings.ToLower(c.Severity)
				if strings.Contains(targetSev, changeSev) || targetSev == changeSev {
					matched = true
				}
			case "keyword":
				keyword := strings.ToLower(r.RuleValue)
				if strings.Contains(strings.ToLower(c.Analysis), keyword) ||
					strings.Contains(strings.ToLower(c.DiffUnified), keyword) {
					matched = true
				}
			}

			if matched {
				target := deliveryTarget{TargetType: r.TargetType, TargetID: r.TargetID}
				if grouped[target] == nil {
					grouped[target] = make(map[int]Change)
				}
				grouped[target][c.ID] = c
			}
		}
	}

	result := make(map[deliveryTarget][]Change)
	for t, m := range grouped {
		for _, c := range m {
			result[t] = append(result[t], c)
		}
	}
	return result
}
