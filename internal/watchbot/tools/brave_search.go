package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/pkg/llm"
)

// BraveSearchTool wraps the Brave Search API as an LLM-callable Tool.
type BraveSearchTool struct {
	APIKey string
}

// NewBraveSearchTool constructs a new instance of the BraveSearchTool.
func NewBraveSearchTool(apiKey string) *BraveSearchTool {
	return &BraveSearchTool{
		APIKey: apiKey,
	}
}

// GetLLMTool returns the pkg/llm definition for this tool to inject into prompts.
func (t *BraveSearchTool) GetLLMTool() llm.Tool {
	return llm.Tool{
		Type: "function",
		Function: struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			Parameters  map[string]any `json:"parameters"`
		}{
			Name:        "web_search",
			Description: "Searches the web using Brave Search API. Use this to find official documentation, pricing, or product landing pages.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "The search query, e.g., 'Vercel pricing page' or 'OpenAI API changelog'",
					},
					"count": map[string]any{
						"type":        "integer",
						"description": "Number of results to return (max 10, default 3)",
					},
				},
				"required": []string{"query"},
			},
		},
	}
}

// SearchResult represents a returned item from Brave.
type SearchResult struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

// Execute executes the actual HTTP request against the Brave Search endpoint.
func (t *BraveSearchTool) Execute(ctx context.Context, arguments string) (string, error) {
	if t.APIKey == "" {
		return "", fmt.Errorf("BRAVE_API_KEY is not configured")
	}

	var args struct {
		Query string `json:"query"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return "", fmt.Errorf("invalid arguments: %w", err)
	}

	count := args.Count
	if count <= 0 {
		count = 3
	}
	if count > 10 {
		count = 10
	}

	apiURL := fmt.Sprintf("https://api.search.brave.com/res/v1/web/search?q=%s&count=%d", url.QueryEscape(args.Query), count)
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-Subscription-Token", t.APIKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("brave api error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("brave search failed (status %d): %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	var results []SearchResult
	for _, raw := range parsed.Web.Results {
		results = append(results, SearchResult{
			Title:       raw.Title,
			URL:         raw.URL,
			Description: raw.Description,
		})
	}

	out, _ := json.Marshal(results)
	return string(out), nil
}
