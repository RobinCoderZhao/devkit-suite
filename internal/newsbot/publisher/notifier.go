package publisher

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/internal/newsbot/analyzer"
	"github.com/RobinCoderZhao/devkit-suite/internal/newsbot/i18n"
)

// Notifier abstracts delivery for NewsBot digests to specific channels.
type Notifier interface {
	Send(ctx context.Context, targetID string, digest *analyzer.DailyDigest, lang i18n.Language) error
}

// GetNotifier returns the corresponding Notifier based on target_type.
func GetNotifier(targetType string, pub *Publisher) Notifier {
	switch targetType {
	case "email":
		return &EmailNotifier{pub: pub}
	case "feishu":
		return &FeishuNotifier{client: &http.Client{Timeout: 10 * time.Second}}
	case "slack":
		return &SlackNotifier{client: &http.Client{Timeout: 10 * time.Second}}
	default:
		return nil
	}
}

// --- Email Notifier ---

type EmailNotifier struct {
	pub *Publisher
}

func (e *EmailNotifier) Send(ctx context.Context, targetID string, digest *analyzer.DailyDigest, lang i18n.Language) error {
	return e.pub.PublishToEmail(ctx, digest, lang, targetID)
}

// --- Feishu Notifier ---

type FeishuNotifier struct {
	client *http.Client
}

func (f *FeishuNotifier) Send(ctx context.Context, targetID string, digest *analyzer.DailyDigest, lang i18n.Language) error {
	labels := i18n.GetLabels(lang)

	title := fmt.Sprintf("🤖 %s | %s", labels.DailyTitle, digest.Date)

	var elements []map[string]interface{}

	// Add summary
	elements = append(elements, map[string]interface{}{
		"tag":     "markdown",
		"content": "**" + labels.Overview + "**\n" + digest.Summary,
	})

	elements = append(elements, map[string]interface{}{
		"tag": "hr",
	})

	// Add headlines
	for _, h := range digest.Headlines {
		emoji := importanceEmoji(h.Importance)
		content := fmt.Sprintf("%s **[%s] %s**\n%s\n[%s](%s)",
			emoji, h.Source, h.Title, h.Summary, labels.ReadMore, h.URL)

		elements = append(elements, map[string]interface{}{
			"tag":     "markdown",
			"content": content,
		})
	}

	payload := map[string]interface{}{
		"msg_type": "interactive",
		"card": map[string]interface{}{
			"header": map[string]interface{}{
				"title": map[string]interface{}{
					"tag":     "plain_text",
					"content": title,
				},
				"template": "blue",
			},
			"elements": elements,
		},
	}

	return postWebhook(ctx, f.client, targetID, payload)
}

// --- Slack Notifier ---

type SlackNotifier struct {
	client *http.Client
}

func (s *SlackNotifier) Send(ctx context.Context, targetID string, digest *analyzer.DailyDigest, lang i18n.Language) error {
	labels := i18n.GetLabels(lang)

	var blocks []map[string]interface{}

	// Header
	blocks = append(blocks, map[string]interface{}{
		"type": "header",
		"text": map[string]interface{}{
			"type":  "plain_text",
			"text":  fmt.Sprintf("🤖 %s | %s", labels.DailyTitle, digest.Date),
			"emoji": true,
		},
	})

	// Summary
	blocks = append(blocks, map[string]interface{}{
		"type": "section",
		"text": map[string]interface{}{
			"type": "mrkdwn",
			"text": fmt.Sprintf("*%s*\n%s", labels.Overview, digest.Summary),
		},
	})
	blocks = append(blocks, map[string]interface{}{
		"type": "divider",
	})

	// Headlines
	for _, h := range digest.Headlines {
		emoji := importanceEmoji(h.Importance)
		blocks = append(blocks, map[string]interface{}{
			"type": "section",
			"text": map[string]interface{}{
				"type": "mrkdwn",
				"text": fmt.Sprintf("%s *%s*\n%s\n<%s|%s>", emoji, h.Title, h.Summary, h.URL, labels.ReadMore),
			},
		})
	}

	payload := map[string]interface{}{
		"blocks": blocks,
	}

	return postWebhook(ctx, s.client, targetID, payload)
}

// --- Utils ---

func postWebhook(ctx context.Context, client *http.Client, url string, payload interface{}) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}

	return nil
}
