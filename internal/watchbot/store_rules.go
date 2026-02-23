package watchbot

import (
	"context"
	"database/sql"
	"time"
)

// AlertRule represents a user-defined Smart Alert configuration.
type AlertRule struct {
	ID           int
	UserID       int
	CompetitorID *int
	RuleType     string
	RuleValue    string
	TargetType   string
	TargetID     string
	IsActive     bool
	CreatedAt    time.Time
}

// AddAlertRule inserts a new Smart Alert rule for a user.
func (s *Store) AddAlertRule(ctx context.Context, userID int, compID *int, ruleType, ruleValue, targetType, targetID string) (int, error) {
	var compIDVal interface{}
	if compID != nil {
		compIDVal = *compID
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO alert_rules (user_id, competitor_id, rule_type, rule_value, target_type, target_id, is_active)
		 VALUES (?, ?, ?, ?, ?, ?, 1)`,
		userID, compIDVal, ruleType, ruleValue, targetType, targetID)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return int(id), nil
}

// GetUserAlertRules retrieves all active alert rules configured by a user.
func (s *Store) GetUserAlertRules(ctx context.Context, userID int) ([]AlertRule, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, competitor_id, rule_type, rule_value, target_type, target_id, is_active, created_at 
		 FROM alert_rules 
		 WHERE user_id = ? AND is_active = 1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []AlertRule
	for rows.Next() {
		var r AlertRule
		var compID sql.NullInt64
		if err := rows.Scan(&r.ID, &r.UserID, &compID, &r.RuleType, &r.RuleValue, &r.TargetType, &r.TargetID, &r.IsActive, &r.CreatedAt); err != nil {
			return nil, err
		}
		if compID.Valid {
			cid := int(compID.Int64)
			r.CompetitorID = &cid
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// DeleteAlertRule removes or deactivates an alert rule.
func (s *Store) DeleteAlertRule(ctx context.Context, ruleID, userID int) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM alert_rules WHERE id = ? AND user_id = ?`, ruleID, userID)
	return err
}
