package watchbot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/internal/watchbot/tools"
	"github.com/RobinCoderZhao/devkit-suite/pkg/llm"
)

// Resolver resolves natural language input to monitoring URLs.
// Three-layer fallback: LLM recall → Google Custom Search → Bing Web Search.
type Resolver struct {
	llmClient    llm.Client
	googleAPIKey string
	googleCX     string // Custom Search Engine ID
	bingAPIKey   string
	braveAPIKey  string
	logger       *slog.Logger
}

// ResolverConfig holds search API credentials.
type ResolverConfig struct {
	GoogleAPIKey string
	GoogleCX     string
	BingAPIKey   string
	BraveAPIKey  string
}

// NewResolver creates a new URL resolver.
func NewResolver(llmClient llm.Client, cfg ResolverConfig) *Resolver {
	return &Resolver{
		llmClient:    llmClient,
		googleAPIKey: cfg.GoogleAPIKey,
		googleCX:     cfg.GoogleCX,
		bingAPIKey:   cfg.BingAPIKey,
		braveAPIKey:  cfg.BraveAPIKey,
		logger:       slog.Default(),
	}
}

// ResolveResult holds the resolved URL info.
type ResolveResult struct {
	Name       string   `json:"name"`
	URLs       []string `json:"urls"`
	PageType   string   `json:"page_type"`
	Confidence string   `json:"confidence"` // "high" or "low"
	Source     string   // "llm", "google", "bing"
	Error      string   `json:"error,omitempty"`
}

// TargetSuggestion represents an LLM-filtered result from the Discovery Agent.
type TargetSuggestion struct {
	URL        string `json:"url"`
	Title      string `json:"title"`
	Category   string `json:"category"`
	Confidence int    `json:"confidence"`
	Reasoning  string `json:"reasoning"`
}

// SearchResult holds Bing Web Search raw results.
type SearchResult struct {
	URL     string `json:"url"`
	Name    string `json:"name"`
	Snippet string `json:"snippet"`
}

// Resolve converts natural language input to monitoring target URLs.
func (r *Resolver) Resolve(ctx context.Context, input string) (*ResolveResult, error) {
	// Layer 1: LLM recall
	r.logger.Info("resolving via LLM", "input", input)
	result, err := r.resolveLLM(ctx, input)
	if err == nil && len(result.URLs) > 0 && result.Confidence == "high" {
		// Verify URL accessibility
		for _, u := range result.URLs {
			vr := ValidateURL(ctx, u)
			if vr.Valid {
				result.Source = "llm"
				return result, nil
			}
			r.logger.Warn("LLM URL failed validation", "url", u, "error", vr.Error)
		}
	}

	// Extract product name for search (from LLM result or input)
	productName := input
	if result != nil && result.Name != "" {
		productName = result.Name
	}

	// Check if LLM returned error (not a monitoring request)
	if result != nil && result.Error != "" {
		return result, nil
	}

	// Layer 2: Brave Web Search
	if r.braveAPIKey != "" {
		r.logger.Info("resolving via Brave", "product", productName)
		searchURL, err := r.searchBrave(ctx, productName)
		if err == nil && searchURL != "" {
			return &ResolveResult{
				Name:       productName,
				URLs:       []string{searchURL},
				PageType:   GuessPageType(searchURL),
				Confidence: "high",
				Source:     "brave",
			}, nil
		}
		if err != nil {
			r.logger.Warn("Brave search failed", "error", err)
		}
	}

	// Layer 3: Google Custom Search
	if r.googleAPIKey != "" && r.googleCX != "" {
		r.logger.Info("resolving via Google", "product", productName)
		searchURL, err := r.searchGoogle(ctx, productName)
		if err == nil && searchURL != "" {
			return &ResolveResult{
				Name:       productName,
				URLs:       []string{searchURL},
				PageType:   GuessPageType(searchURL),
				Confidence: "high",
				Source:     "google",
			}, nil
		}
		if err != nil {
			r.logger.Warn("Google search failed", "error", err)
		}
	}

	// Layer 3: Bing Web Search
	if r.bingAPIKey != "" {
		r.logger.Info("resolving via Bing", "product", productName)
		searchURL, err := r.searchBing(ctx, productName)
		if err == nil && searchURL != "" {
			return &ResolveResult{
				Name:       productName,
				URLs:       []string{searchURL},
				PageType:   GuessPageType(searchURL),
				Confidence: "high",
				Source:     "bing",
			}, nil
		}
		if err != nil {
			r.logger.Warn("Bing search failed", "error", err)
		}
	}

	// All layers failed
	if result != nil && result.Name != "" {
		result.Confidence = "low"
		result.Source = "llm"
		return result, nil
	}

	return &ResolveResult{
		Error: "无法识别监控目标",
	}, nil
}

// resolveLLM uses LLM to recall the URL from training data.
func (r *Resolver) resolveLLM(ctx context.Context, input string) (*ResolveResult, error) {
	if r.llmClient == nil {
		return nil, fmt.Errorf("no LLM client configured")
	}

	prompt := fmt.Sprintf(`你是竞品监控助手。用户想添加一个监控目标。

用户输入："%s"

你的任务：
1. 理解用户想监控哪个产品/公司的什么类型页面
2. 根据你的知识，给出该产品最可能的官方页面 URL
3. 如果你不确定 URL，在 urls 中留空，只返回 name

注意：
- 只返回你有绝对高置信度的 URL，不要编造。
- 绝对禁止返回其他类似竞品的URL（例如用户搜 A，你千万不能返回 B 的 URL）。
- 宁可 urls 留空，也不要猜错。
- 如果用户输入与监控需求无关（如闲聊），返回 error

返回 JSON（不要包含其他文字）：
成功：{"name": "产品名", "urls": ["URL"], "page_type": "api_docs/pricing/changelog/blog/features", "confidence": "high/low"}
失败：{"error": "无法识别监控目标"}`, input)

	resp, err := r.llmClient.Generate(ctx, &llm.Request{
		System:      "You are a competitor monitoring assistant. Output valid JSON only.",
		Messages:    []llm.Message{{Role: "user", Content: prompt}},
		MaxTokens:   512,
		Temperature: 0.1,
	})
	if err != nil {
		return nil, err
	}

	// Parse JSON from response
	content := strings.TrimSpace(resp.Content)
	// Strip markdown code fences if present
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var result ResolveResult
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil, fmt.Errorf("parse LLM response: %w", err)
	}
	return &result, nil
}

// searchGoogle uses Google Custom Search API to find a URL.
func (r *Resolver) searchGoogle(ctx context.Context, productName string) (string, error) {
	query := fmt.Sprintf("%s official documentation site", productName)
	apiURL := fmt.Sprintf("https://www.googleapis.com/customsearch/v1?q=%s&key=%s&cx=%s&num=3",
		url.QueryEscape(query), r.googleAPIKey, r.googleCX)

	return r.fetchSearchResult(ctx, apiURL, "google")
}

// searchBrave uses Brave Search API via our new Tool implementation.
func (r *Resolver) searchBrave(ctx context.Context, productName string) (string, error) {
	searchTool := tools.NewBraveSearchTool(r.braveAPIKey)
	query := fmt.Sprintf(`{"query": "%s official documentation site", "count": 3}`, productName)
	resStr, err := searchTool.Execute(ctx, query)
	if err != nil {
		return "", err
	}
	var results []tools.SearchResult
	if err := json.Unmarshal([]byte(resStr), &results); err != nil {
		return "", err
	}
	if len(results) > 0 {
		return results[0].URL, nil
	}
	return "", nil
}

// searchBing uses Bing Web Search API to find a URL.
func (r *Resolver) searchBing(ctx context.Context, productName string) (string, error) {
	query := fmt.Sprintf("%s official documentation site", productName)
	apiURL := fmt.Sprintf("https://api.bing.microsoft.com/v7.0/search?q=%s&count=3",
		url.QueryEscape(query))

	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Ocp-Apim-Subscription-Key", r.bingAPIKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("bing API returned %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	var bingResp struct {
		WebPages struct {
			Value []struct {
				URL string `json:"url"`
			} `json:"value"`
		} `json:"webPages"`
	}
	if err := json.Unmarshal(body, &bingResp); err != nil {
		return "", err
	}
	if len(bingResp.WebPages.Value) > 0 {
		return bingResp.WebPages.Value[0].URL, nil
	}
	return "", nil
}

// fetchSearchResult performs a GET request and extracts the first URL from Google API response.
func (r *Resolver) fetchSearchResult(ctx context.Context, apiURL, source string) (string, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s API returned %d", source, resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	var googleResp struct {
		Items []struct {
			Link string `json:"link"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &googleResp); err != nil {
		return "", err
	}
	if len(googleResp.Items) > 0 {
		return googleResp.Items[0].Link, nil
	}
	return "", nil
}

// searchBingAdvanced is a robust helper for the discovery agent generating structured results.
func (r *Resolver) searchBingAdvanced(ctx context.Context, query string, count int) ([]SearchResult, error) {
	apiURL := fmt.Sprintf("https://api.bing.microsoft.com/v7.0/search?q=%s&count=%d",
		url.QueryEscape(query), count)

	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Ocp-Apim-Subscription-Key", r.bingAPIKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("bing API returned %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	var bingResp struct {
		WebPages struct {
			Value []struct {
				URL     string `json:"url"`
				Name    string `json:"name"`
				Snippet string `json:"snippet"`
			} `json:"value"`
		} `json:"webPages"`
	}
	if err := json.Unmarshal(body, &bingResp); err != nil {
		return nil, err
	}

	var results []SearchResult
	for _, v := range bingResp.WebPages.Value {
		results = append(results, SearchResult{
			URL:     v.URL,
			Name:    v.Name,
			Snippet: v.Snippet,
		})
	}
	return results, nil
}

// DiscoverDomainTargets accepts a raw domain name, concurrently spins out multiple precise Bing queries,
// aggregates results, and evaluates commercial value tightly against an LLM.
func (r *Resolver) DiscoverDomainTargets(ctx context.Context, domain, hintName string) ([]TargetSuggestion, string, error) {
	// Sanitize domain
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimSuffix(domain, "/")
	if idx := strings.Index(domain, "/"); idx != -1 {
		domain = domain[:idx]
	}

	if r.braveAPIKey != "" {
		return r.discoverAgentLoop(ctx, domain, hintName)
	}

	if r.bingAPIKey == "" {
		r.logger.Warn("Bing API key not found, falling back to pure LLM URL guessing for discovery", "domain", domain)
		return r.fallbackLLMDiscovery(ctx, domain, hintName)
	}

	queries := []string{
		fmt.Sprintf("site:%s 价格 OR 定价 OR pricing OR prices", domain),
		fmt.Sprintf("site:%s 产品动态 OR 发版说明 OR release notes OR changelog", domain),
		fmt.Sprintf("site:%s API参考 OR 开发者文档 OR API reference", domain),
	}

	type searchRes struct {
		Results []SearchResult
		Err     error
	}

	resChan := make(chan searchRes, len(queries))
	for _, q := range queries {
		go func(query string) {
			r.logger.Info("discovery agent searching bing", "query", query)
			res, err := r.searchBingAdvanced(ctx, query, 4)
			resChan <- searchRes{Results: res, Err: err}
		}(q)
	}

	var allResults []SearchResult
	seenURLs := make(map[string]bool)

	for i := 0; i < len(queries); i++ {
		sr := <-resChan
		if sr.Err != nil {
			r.logger.Warn("bing search error in discovery", "error", sr.Err)
			continue
		}
		for _, res := range sr.Results {
			cleanURL := strings.Split(res.URL, "?")[0]
			cleanURL = strings.Split(cleanURL, "#")[0]

			if !seenURLs[cleanURL] {
				seenURLs[cleanURL] = true
				allResults = append(allResults, res)
			}
		}
	}

	if len(allResults) == 0 {
		return nil, domain, fmt.Errorf("no results found for domain %s", domain)
	}

	// Limit to top 15 candidates to save LLM tokens and keep context manageable
	if len(allResults) > 15 {
		allResults = allResults[:15]
	}

	var itemsBuilder strings.Builder
	for i, res := range allResults {
		itemsBuilder.WriteString(fmt.Sprintf("[%d] URL: %s\nTitle: %s\nSnippet: %s\n\n", i+1, res.URL, res.Name, res.Snippet))
	}

	prompt := fmt.Sprintf(`你是一名严苛的 B2B 商业情报数据分析师。你的任务是审查由爬虫从同一家互联网公司抓取回来的网页列表，精准挑选出真正具备订阅监控价值的商业页面。

要求模型遇到以下特征的页面时，即使看起来相关也一律排除：
- 排除所有的博客文章 (Blog posts)、媒体通稿 (PR News)。
- 排除官网大首页 (homepage)、关于我们、联系我们。
- 排除第三方评测网站、黄牛代理商页面（非官方域名）。
- 排除具体的某一篇单独的 API 文档（我们要的是 API Release Notes 的汇总页或概览目录）。
- 确保所有返回的 URL 都属于域名 %s，不要编造外部链接。

候选网页列表：
%s

请分析上述网页，仅提取出高监控价值的页面。不仅要提供数组，更要单独总结这批网页所属的公司主体的官方商业名称（如 Aliyun, Stripe, 飞书 等）。
强制按照以下严格的 JSON 格式返回（不要包含任何 Markdown 代码块标签，如 %s，直接输出 JSON 对象）：
{
  "company_name": "获取到的公司商业名称",
  "suggestions": [
    {
      "url": "网址",
      "title": "网页标题",
      "category": "pricer" (注: 只能是 pricer/changelog/docs),
      "confidence": 95,
      "reasoning": "入选理由"
    }
  ]
}`, domain, itemsBuilder.String(), "```json")

	resp, err := r.llmClient.Generate(ctx, &llm.Request{
		System:      "Output raw JSON array only, without markdown formatting.",
		Messages:    []llm.Message{{Role: "user", Content: prompt}},
		MaxTokens:   2000,
		Temperature: 0.1,
		JSONMode:    true,
	})
	if err != nil {
		return nil, domain, err
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	type DiscoveredResult struct {
		CompanyName string             `json:"company_name"`
		Suggestions []TargetSuggestion `json:"suggestions"`
	}

	var dResult DiscoveredResult
	if err := json.Unmarshal([]byte(content), &dResult); err != nil {
		r.logger.Error("failed to parse discovery agent json response", "error", err, "content", content)
		// Try to fallback
		return nil, domain, fmt.Errorf("JSON parse failed: %v", err)
	}

	var finalSuggestions []TargetSuggestion
	for _, sug := range dResult.Suggestions {
		if sug.Confidence >= 80 && strings.Contains(sug.URL, domain) {
			finalSuggestions = append(finalSuggestions, sug)
		}
	}

	finalName := dResult.CompanyName
	if finalName == "" {
		finalName = hintName
	}
	if finalName == "" {
		finalName = domain
	}

	return finalSuggestions, finalName, nil
}

func (r *Resolver) discoverAgentLoop(ctx context.Context, domain, hintName string) ([]TargetSuggestion, string, error) {
	r.logger.Info("starting LLM discovery agent loop with brave search", "domain", domain)
	searchTool := tools.NewBraveSearchTool(r.braveAPIKey)

	sysPrompt := fmt.Sprintf(`你是严苛的 B2B 商业情报数据分析师。你的任务是发现 %s 域名下最具监控价值的商业页面。
你可以调用 web_search 函数来获取网页清单。重点寻找产品的 Pricing/价格, Release Notes/Changelog/版本更新, 或是 API Reference/开发者文档。
必须寻找上述三类 URL。如果一次搜索未找到好的结果，你可以执行下一次 web_search。
在收集到所有满意的 URL 后，直接输出最终审核清单。

要求屏蔽：
- 博客文章 (Blog posts)、媒体通稿 (PR News)。
- 官网大首页、关于我们、联系我们。
- 且确保返回的最终结果都是针对该目标的（含有 %s）。

只输出高监控价值的页面。并从收集的信息中提炼该公司的正确商业化名称。
强制按照以下 JSON 对象格式返回最后结论（不要返回 Markdown block）：
{
  "company_name": "获取到的公司名, 比如 Aliyun",
  "suggestions": [
    {
      "url": "网址",
      "title": "网页标题",
      "category": "pricer" (注: 只能是 pricer/changelog/docs),
      "confidence": 95,
      "reasoning": "入选理由"
    }
  ]
}`, domain, domain)

	messages := []llm.Message{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: fmt.Sprintf("请帮我调查 %s，调用工具搜寻 pricing、changelog、和 api docs。搜集完毕后输出结果JSON。", domain)},
	}

	maxTurns := 5
	for i := 0; i < maxTurns; i++ {
		resp, err := r.llmClient.Generate(ctx, &llm.Request{
			Messages:    messages,
			Tools:       []llm.Tool{searchTool.GetLLMTool()},
			MaxTokens:   2000,
			Temperature: 0.1,
		})
		if err != nil {
			return nil, domain, err
		}

		messages = append(messages, llm.Message{
			Role:      "assistant",
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})

		if len(resp.ToolCalls) > 0 {
			// Execute tools
			for _, tc := range resp.ToolCalls {
				if tc.Function.Name == "web_search" {
					r.logger.Info("agent invoking search tool", "args", tc.Function.Arguments)
					toolOut, err := searchTool.Execute(ctx, tc.Function.Arguments)
					if err != nil {
						toolOut = fmt.Sprintf("{\"error\": \"%v\"}", err)
						r.logger.Warn("tool execution failed", "error", err)
					}
					messages = append(messages, llm.Message{
						Role:       "tool",
						Content:    toolOut,
						ToolCallID: tc.ID,
					})
				}
			}
			continue
		}

		content := strings.TrimSpace(resp.Content)
		content = strings.TrimPrefix(content, "```json")
		content = strings.TrimPrefix(content, "```")
		content = strings.TrimSuffix(content, "```")
		content = strings.TrimSpace(content)

		type AgentLoopResult struct {
			CompanyName string             `json:"company_name"`
			Suggestions []TargetSuggestion `json:"suggestions"`
		}

		var loopResult AgentLoopResult
		if err := json.Unmarshal([]byte(content), &loopResult); err != nil {
			r.logger.Error("failed to parse discovery agent json response", "error", err, "content", content)
			return nil, domain, fmt.Errorf("JSON parse failed: %v", err)
		}

		var finalSuggestions []TargetSuggestion
		for _, sug := range loopResult.Suggestions {
			if sug.Confidence >= 80 && strings.Contains(sug.URL, domain) {
				finalSuggestions = append(finalSuggestions, sug)
			}
		}

		finalName := loopResult.CompanyName
		if finalName == "" {
			finalName = hintName
		}
		if finalName == "" {
			finalName = domain
		}

		return finalSuggestions, finalName, nil
	}

	return nil, domain, fmt.Errorf("agent loop exceeded max turns without producing final JSON output")
}

// fallbackLLMDiscovery generates domain monitoring targets purely using LLM when no Search APIs are available.
func (r *Resolver) fallbackLLMDiscovery(ctx context.Context, domain, hintName string) ([]TargetSuggestion, string, error) {
	prompt := fmt.Sprintf(`你是一名资深的 B2B 商业情报数据分析师。由于搜索引擎不可用，你需要凭借你的知识，推测并补全目标域名下的监控价值页面。

目标域名：%s

请推测出该域名最可能的 3 个关键监控页面（发版日志 Changelog、定价页面 Pricing、开发者API文档 API Docs）。
请严格按照以下 JSON 数组格式返回（不要包含任何 Markdown 代码块标签，直接输出数组）：
[
  {
    "url": "网址(必须以 https://%s 开头)",
    "title": "网页标题",
    "category": "pricer" // 只能是 pricer/changelog/docs
    "confidence": 80, // 置信度 0-100
    "reasoning": "推测理由"
  }
]`, domain, domain)

	resp, err := r.llmClient.Generate(ctx, &llm.Request{
		System:      "Output raw JSON array only, without markdown formatting.",
		Messages:    []llm.Message{{Role: "user", Content: prompt}},
		MaxTokens:   2000,
		Temperature: 0.1,
		JSONMode:    true,
	})
	if err != nil {
		return nil, domain, err
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var suggestions []TargetSuggestion
	if err := json.Unmarshal([]byte(content), &suggestions); err != nil {
		r.logger.Error("failed to parse fallback LLM discovery response", "error", err, "content", content)
		return nil, domain, fmt.Errorf("JSON parse failed: %v", err)
	}

	return suggestions, domain, nil
}
