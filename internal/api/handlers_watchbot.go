package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/internal/watchbot"
	"github.com/RobinCoderZhao/devkit-suite/pkg/llm"
)

type DashboardResponse struct {
	Competitors    []DashboardCompetitor `json:"competitors"`
	Plan           string                `json:"plan"`
	MaxCompetitors int                   `json:"max_competitors"`
}

type TrackedURL struct {
	ID  int    `json:"id"`
	URL string `json:"url"`
}

type DashboardCompetitor struct {
	ID                 int          `json:"id"`
	Name               string       `json:"name"`
	Domain             string       `json:"domain"`
	PagesTracked       int          `json:"pages_tracked"`
	TrackedURLs        []TrackedURL `json:"tracked_urls"`
	LatestChangeTime   *time.Time   `json:"latest_change_time"`
	LatestSeverity     string       `json:"latest_severity"`
	RecentAlertSnippet string       `json:"recent_alert_snippet"`
}

func (s *Server) handleDashboard() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		user, err := s.userStore.GetUserByID(r.Context(), userID)
		if err != nil {
			s.logger.Error("failed to get user", "error", err)
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		plan := "free"
		if user != nil {
			plan = user.Plan
		}

		maxCompetitors := 2
		if plan == "pro" {
			maxCompetitors = 50
		} else if plan == "starter" {
			maxCompetitors = 5
		}

		// 1. Get user's competitors
		competitors, err := s.watchbotStore.ListCompetitorsByUser(r.Context(), userID)
		if err != nil {
			s.logger.Error("list competitors for dashboard", "error", err)
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		dashData := DashboardResponse{
			Plan:           plan,
			MaxCompetitors: maxCompetitors,
			Competitors:    make([]DashboardCompetitor, 0),
		}

		// 2. Hydrate each competitor with stats
		// Note: In a real production environment with many users, this should be done
		// via a single complex SQL JOIN instead of an N+1 query loop.
		for _, comp := range competitors {
			dashComp := DashboardCompetitor{
				ID:     comp.ID,
				Name:   comp.Name,
				Domain: comp.Domain,
			}

			pages, err := s.watchbotStore.GetPagesByCompetitor(r.Context(), comp.ID)
			dashComp.TrackedURLs = make([]TrackedURL, 0)
			if err == nil {
				dashComp.PagesTracked = len(pages)
				seenURLs := make(map[string]bool)
				for _, p := range pages {
					if !seenURLs[p.URL] {
						seenURLs[p.URL] = true
						dashComp.TrackedURLs = append(dashComp.TrackedURLs, TrackedURL{
							ID:  p.ID,
							URL: p.URL,
						})
					}
				}

				// Fetch the latest analysis across all their pages
				if len(pages) > 0 {
					latestChange, _ := s.watchbotStore.GetLatestChange(r.Context(), pages[0].ID)
					if latestChange != nil {
						dashComp.LatestChangeTime = &latestChange.CreatedAt
						dashComp.LatestSeverity = latestChange.Severity

						// The Analysis field might now be a JSON string from Phase 1 Structural LLM Extraction
						analysisText := latestChange.Analysis
						var parsed map[string]interface{}
						if err := json.Unmarshal([]byte(analysisText), &parsed); err == nil {
							if val, ok := parsed["analysis"].(string); ok && val != "" {
								analysisText = val
							}
						}

						if len(analysisText) > 60 {
							dashComp.RecentAlertSnippet = analysisText[:60] + "..."
						} else {
							dashComp.RecentAlertSnippet = analysisText
						}
					}
				}
			}

			dashData.Competitors = append(dashData.Competitors, dashComp)
		}

		respondJSON(w, http.StatusOK, dashData)
	}
}

func (s *Server) handleListCompetitors() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		competitors, err := s.watchbotStore.ListCompetitorsByUser(r.Context(), userID)
		if err != nil {
			s.logger.Error("failed to list competitors", "error", err)
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"competitors": competitors,
		})
	}
}

func (s *Server) handleCompetitorTimeline() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		idStr := r.PathValue("id")
		var compID int
		fmt.Sscanf(idStr, "%d", &compID)

		// Verify the user owns this competitor
		competitors, err := s.watchbotStore.ListCompetitorsByUser(r.Context(), userID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		var foundComp *watchbot.Competitor
		for _, c := range competitors {
			if c.ID == compID {
				foundComp = &c
				break
			}
		}

		if foundComp == nil {
			respondError(w, http.StatusForbidden, "Access denied or competitor not found")
			return
		}

		changes, err := s.watchbotStore.GetTimelineByCompetitor(r.Context(), compID)
		if err != nil {
			s.logger.Error("failed to get timeline", "error", err)
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"competitor": foundComp,
			"timeline":   changes,
		})
	}
}

type AddCompetitorRequest struct {
	Name     string `json:"name"`
	Domain   string `json:"domain"`
	URL      string `json:"url"`
	PageType string `json:"page_type"`
}

func (s *Server) handleAddCompetitor() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		var req AddCompetitorRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Name == "" || req.URL == "" {
			respondError(w, http.StatusBadRequest, "Name and URL are required")
			return
		}

		ctx := r.Context()
		u, err := s.userStore.GetUserByID(ctx, userID)
		if err != nil || u == nil {
			respondError(w, http.StatusUnauthorized, "User not found")
			return
		}

		// Retrieve current competitors count
		competitors, err := s.watchbotStore.ListCompetitorsByUser(ctx, userID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		// Gatekeeper logic
		maxCompetitors := 2
		if u.Plan == "pro" {
			maxCompetitors = 50
		}

		if len(competitors) >= maxCompetitors {
			respondError(w, http.StatusPaymentRequired, "Subscription limit reached. Please upgrade to Pro to add more competitors.")
			return
		}

		// Add competitor and page
		compID, err := s.watchbotStore.AddCompetitor(ctx, userID, req.Name, req.Domain)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to add competitor")
			return
		}

		pageType := req.PageType
		if pageType == "" {
			pageType = "pricing"
		}

		_, err = s.watchbotStore.AddPage(ctx, compID, req.URL, pageType)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to add tracked page")
			return
		}

		respondJSON(w, http.StatusCreated, map[string]interface{}{
			"message": "Competitor added successfully",
			"comp_id": compID,
		})
	}
}

func (s *Server) handleGetAlertRules() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		rules, err := s.watchbotStore.GetUserAlertRules(r.Context(), userID)
		if err != nil {
			s.logger.Error("failed to get alert rules", "error", err)
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"rules": rules,
		})
	}
}

type AddAlertRuleRequest struct {
	CompetitorID *int   `json:"competitor_id"`
	RuleType     string `json:"rule_type"`
	RuleValue    string `json:"rule_value"`
	TargetType   string `json:"target_type"`
	TargetID     string `json:"target_id"`
}

func (s *Server) handleAddAlertRule() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		var req AddAlertRuleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.RuleType == "" || req.RuleValue == "" || req.TargetType == "" || req.TargetID == "" {
			respondError(w, http.StatusBadRequest, "Missing required fields")
			return
		}

		id, err := s.watchbotStore.AddAlertRule(r.Context(), userID, req.CompetitorID, req.RuleType, req.RuleValue, req.TargetType, req.TargetID)
		if err != nil {
			s.logger.Error("failed to add alert rule", "error", err)
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		respondJSON(w, http.StatusCreated, map[string]interface{}{
			"message": "Rule added",
			"rule_id": id,
		})
	}
}

func (s *Server) handleDeleteCompetitor() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		compIDStr := r.PathValue("id")
		compID, err := strconv.Atoi(compIDStr)
		if err != nil || compID <= 0 {
			respondError(w, http.StatusBadRequest, "Invalid competitor ID")
			return
		}

		err = s.watchbotStore.DeleteCompetitor(r.Context(), userID, compID)
		if err != nil {
			s.logger.Error("failed to delete competitor", "error", err)
			respondError(w, http.StatusInternalServerError, "Failed to delete competitor")
			return
		}

		respondJSON(w, http.StatusOK, map[string]string{
			"message": "Competitor deleted successfully",
		})
	}
}

func (s *Server) handleDeletePage() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		compIDStr := r.PathValue("compId")
		pageIDStr := r.PathValue("pageId")

		compID, err1 := strconv.Atoi(compIDStr)
		pageID, err2 := strconv.Atoi(pageIDStr)

		if err1 != nil || err2 != nil || compID <= 0 || pageID <= 0 {
			respondError(w, http.StatusBadRequest, "Invalid ID parameters")
			return
		}

		ctx := r.Context()
		err := s.watchbotStore.DeletePage(ctx, userID, compID, pageID)
		if err != nil {
			s.logger.Error("failed to delete page", "error", err)
			respondError(w, http.StatusInternalServerError, "Failed to delete page")
			return
		}

		// Cascade: if that was the last page, delete the whole competitor
		pages, _ := s.watchbotStore.GetPagesByCompetitor(ctx, compID)
		if len(pages) == 0 {
			s.logger.Info("auto-deleting empty competitor", "compId", compID)
			_ = s.watchbotStore.DeleteCompetitor(ctx, userID, compID)
		}

		respondJSON(w, http.StatusOK, map[string]string{
			"message": "Page deleted successfully",
		})
	}
}

type AnalyzeURLRequest struct {
	URL string `json:"url"`
}

func (s *Server) handleAnalyzeURL() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		compIDStr := r.PathValue("id")
		compID, err := strconv.Atoi(compIDStr)
		if err != nil || compID <= 0 {
			respondError(w, http.StatusBadRequest, "Invalid competitor ID")
			return
		}

		var req AnalyzeURLRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		ctx := r.Context()

		// Verify ownership
		competitors, err := s.watchbotStore.ListCompetitorsByUser(ctx, userID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}
		found := false
		for _, c := range competitors {
			if c.ID == compID {
				found = true
				break
			}
		}
		if !found {
			respondError(w, http.StatusForbidden, "Access denied")
			return
		}

		// 1. Accessibility Check
		vr := watchbot.ValidateURL(ctx, req.URL)
		if !vr.Valid {
			respondJSON(w, http.StatusOK, map[string]interface{}{
				"valid":        false,
				"llm_valuable": false,
				"error":        vr.Error,
			})
			return
		}

		// 2. LLM Value Check
		isValuable := true
		llmReason := ""
		if s.llmClient != nil {
			prompt := fmt.Sprintf(`请分析以下 URL 的监控价值: %s

SaaS 竞品监控系统的核心价值是追踪“动态业务数据”，比如：定价变化、功能上新、API文档更新、招聘信息等。
如果这是一个纯粹的静态介绍页（比如"关于我们"、"联系方式"），监控价值极低。如果它包含业务数据或频繁变动的业务动态（如博客、更新日志、职位空缺），监控价值高。

返回 JSON 格式（并且不要输出任何其他文本）：
{"is_valuable": true/false, "reason": "一段简短中文原因"}`, req.URL)

			resp, err := s.llmClient.Generate(ctx, &llm.Request{
				System:      "你是一个智能评判助手。你必须严格返回纯 JSON。",
				Messages:    []llm.Message{{Role: "user", Content: prompt}},
				MaxTokens:   200,
				Temperature: 0.1,
			})
			if err == nil {
				content := strings.TrimSpace(resp.Content)
				content = strings.TrimPrefix(content, "```json")
				content = strings.TrimPrefix(content, "```")
				content = strings.TrimSuffix(content, "```")
				content = strings.TrimSpace(content)

				var result struct {
					IsValuable bool   `json:"is_valuable"`
					Reason     string `json:"reason"`
				}
				if err := json.Unmarshal([]byte(content), &result); err == nil {
					isValuable = result.IsValuable
					llmReason = result.Reason
				} else {
					s.logger.Warn("Failed to parse LLM response", "error", err, "content", content)
				}
			} else {
				s.logger.Warn("Failed to call LLM", "error", err)
			}
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"valid":        true,
			"llm_valuable": isValuable,
			"llm_reason":   llmReason,
		})
	}
}

type AddPageRequest struct {
	URL      string `json:"url"`
	PageType string `json:"page_type"`
}

func (s *Server) handleAddPage() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		compIDStr := r.PathValue("id")
		compID, err := strconv.Atoi(compIDStr)
		if err != nil || compID <= 0 {
			respondError(w, http.StatusBadRequest, "Invalid competitor ID")
			return
		}

		var req AddPageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.URL == "" {
			respondError(w, http.StatusBadRequest, "URL is required")
			return
		}
		if req.PageType == "" {
			req.PageType = watchbot.GuessPageType(req.URL)
		}

		ctx := r.Context()

		// Verify ownership
		competitors, err := s.watchbotStore.ListCompetitorsByUser(ctx, userID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}
		found := false
		for _, c := range competitors {
			if c.ID == compID {
				found = true
				break
			}
		}
		if !found {
			respondError(w, http.StatusForbidden, "Access denied")
			return
		}

		_, err = s.watchbotStore.AddPage(ctx, compID, req.URL, req.PageType)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to add tracked page")
			return
		}

		respondJSON(w, http.StatusCreated, map[string]string{
			"message": "URL added successfully",
		})
	}
}

type AgentResolveRequest struct {
	Prompt string `json:"prompt"`
}

func (s *Server) handleAgentResolve() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AgentResolveRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Prompt == "" {
			respondError(w, http.StatusBadRequest, "Prompt is required")
			return
		}

		ctx := r.Context()

		cfg := watchbot.ResolverConfig{
			GoogleAPIKey: os.Getenv("GOOGLE_API_KEY"),
			GoogleCX:     os.Getenv("GOOGLE_CX"),
			BingAPIKey:   os.Getenv("BING_API_KEY"),
			BraveAPIKey:  os.Getenv("BRAVE_API_KEY"),
		}
		resolver := watchbot.NewResolver(s.llmClient, cfg)

		res, err := resolver.Resolve(ctx, req.Prompt)
		if err != nil {
			s.logger.Error("Agent resolve failed", "error", err)
			respondError(w, http.StatusInternalServerError, "Agent resolution failed")
			return
		}

		respondJSON(w, http.StatusOK, res)
	}
}

type AgentDiscoverRequest struct {
	Domain string `json:"domain"`
	Name   string `json:"name"`
}

func (s *Server) handleAgentDiscover() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AgentDiscoverRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Domain == "" {
			respondError(w, http.StatusBadRequest, "Domain is required")
			return
		}

		ctx := r.Context()

		cfg := watchbot.ResolverConfig{
			GoogleAPIKey: os.Getenv("GOOGLE_API_KEY"),
			GoogleCX:     os.Getenv("GOOGLE_CX"),
			BingAPIKey:   os.Getenv("BING_API_KEY"),
			BraveAPIKey:  os.Getenv("BRAVE_API_KEY"),
		}
		resolver := watchbot.NewResolver(s.llmClient, cfg)

		suggestions, companyName, err := resolver.DiscoverDomainTargets(ctx, req.Domain, req.Name)
		if err != nil {
			s.logger.Error("Agent discover failed", "error", err)
			respondError(w, http.StatusInternalServerError, "Agent discovery failed")
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"suggestions": suggestions,
			"name":        companyName,
		})
	}
}
