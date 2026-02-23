package watchbot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/pkg/notify"
)

// Notifier abstracts delivery for WatchBot digests to specific channels.
type Notifier interface {
	Send(ctx context.Context, targetID string, changes []Change, user UserWithCompetitors, dispatcher *notify.Dispatcher) error
}

func GetNotifier(targetType string) Notifier {
	switch targetType {
	case "email":
		return &EmailNotifier{}
	case "feishu":
		return &FeishuNotifier{client: &http.Client{Timeout: 10 * time.Second}}
	case "slack":
		return &SlackNotifier{client: &http.Client{Timeout: 10 * time.Second}}
	default:
		return nil
	}
}

// --- Email Notifier ---

type EmailNotifier struct{}

func (e *EmailNotifier) Send(ctx context.Context, targetID string, changes []Change, user UserWithCompetitors, dispatcher *notify.Dispatcher) error {
	formatter := notify.NewWatchEmailFormatter()
	msg := ComposeDigest(changes, user, formatter)

	if dispatcher != nil && dispatcher.EmailConfig().SMTPHost != "" {
		emailNotifier := notify.NewEmailNotifierForRecipient(dispatcher.EmailConfig(), targetID)
		return emailNotifier.Send(ctx, msg)
	}
	return fmt.Errorf("dispatcher not configured for SMTP")
}

// --- Feishu Notifier ---

type FeishuNotifier struct {
	client *http.Client
}

func (f *FeishuNotifier) Send(ctx context.Context, targetID string, changes []Change, user UserWithCompetitors, dispatcher *notify.Dispatcher) error {
	title := fmt.Sprintf("🛡%s | WatchBot Smart Alerts", time.Now().Format("2006-01-02"))

	var elements []map[string]interface{}

	// Add summary
	elements = append(elements, map[string]interface{}{
		"tag":     "markdown",
		"content": fmt.Sprintf("**Detected %d changes across your competitors.**", len(changes)),
	})
	elements = append(elements, map[string]interface{}{
		"tag": "hr",
	})

	for _, c := range changes {
		emoji := "🔵"
		if c.Severity == "critical" {
			emoji = "🔴"
		} else if c.Severity == "important" {
			emoji = "🟠"
		}

		content := fmt.Sprintf("%s **[%s] %s**\n%s\n[View Source](%s)",
			emoji, c.CompetitorName, c.PageType, c.Analysis, c.PageURL)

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
				"template": "red",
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

func (s *SlackNotifier) Send(ctx context.Context, targetID string, changes []Change, user UserWithCompetitors, dispatcher *notify.Dispatcher) error {
	var blocks []map[string]interface{}

	// Header
	blocks = append(blocks, map[string]interface{}{
		"type": "header",
		"text": map[string]interface{}{
			"type":  "plain_text",
			"text":  fmt.Sprintf("🛡 WatchBot Alerts | %s", time.Now().Format("2006-01-02")),
			"emoji": true,
		},
	})

	blocks = append(blocks, map[string]interface{}{
		"type": "section",
		"text": map[string]interface{}{
			"type": "mrkdwn",
			"text": fmt.Sprintf("*Detected %d changes across your competitors.*", len(changes)),
		},
	})
	blocks = append(blocks, map[string]interface{}{
		"type": "divider",
	})

	for _, c := range changes {
		emoji := "🔵"
		if c.Severity == "critical" {
			emoji = "🔴"
		} else if c.Severity == "important" {
			emoji = "🟠"
		}

		blocks = append(blocks, map[string]interface{}{
			"type": "section",
			"text": map[string]interface{}{
				"type": "mrkdwn",
				"text": fmt.Sprintf("%s *[%s] %s*\n%s\n<%s|View Source>", emoji, c.CompetitorName, c.PageType, c.Analysis, c.PageURL),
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
