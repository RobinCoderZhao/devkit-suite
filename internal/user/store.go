// Package user implements tenant and authentication logic.
package user

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/pkg/storage"
)

// Store provides persistence for Users and Organizations.
type Store struct {
	db *storage.DB
}

// NewStore creates a new user store.
func NewStore(db *storage.DB) *Store {
	return &Store{db: db}
}

// User represents a tenant in the system.
type User struct {
	ID                   int
	Email                string
	PasswordHash         string
	Name                 string
	Phone                string
	Company              string
	Plan                 string
	PlanStatus           string
	CurrentPeriodEnd     *time.Time
	StripeCustomerID     string
	StripeSubscriptionID string
}

// CreateUser inserts a new user.
func (s *Store) CreateUser(ctx context.Context, email, passwordHash, plan string) (int, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if plan == "" {
		plan = "free"
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (email, password_hash, plan, stripe_customer_id, stripe_subscription_id) VALUES (?, ?, ?, '', '')`,
		email, passwordHash, plan)
	if err != nil {
		return 0, fmt.Errorf("create user: %w", err)
	}
	id, _ := res.LastInsertId()
	return int(id), nil
}

// SaveVerificationCode stores an OTP code with an expiration time.
func (s *Store) SaveVerificationCode(ctx context.Context, email, code, purpose string, duration time.Duration) error {
	email = strings.TrimSpace(strings.ToLower(email))
	expiresAt := time.Now().Add(duration)

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO verification_codes (email, code, purpose, expires_at) 
		 VALUES (?, ?, ?, ?) 
		 ON CONFLICT(email, purpose) DO UPDATE SET code=excluded.code, expires_at=excluded.expires_at, created_at=CURRENT_TIMESTAMP`,
		email, code, purpose, expiresAt)
	return err
}

// GetValidVerificationCode retrieves a code if it exists and hasn't expired.
func (s *Store) GetValidVerificationCode(ctx context.Context, email, purpose string) (string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	var code string
	var expiresAt time.Time

	err := s.db.QueryRowContext(ctx,
		`SELECT code, expires_at FROM verification_codes WHERE email = ? AND purpose = ?`,
		email, purpose).Scan(&code, &expiresAt)

	if err == sql.ErrNoRows {
		return "", nil // no code found
	}
	if err != nil {
		return "", err
	}

	if time.Now().After(expiresAt) {
		return "", nil // expired
	}

	return code, nil
}

// DeleteVerificationCode removes a code after successful use.
func (s *Store) DeleteVerificationCode(ctx context.Context, email, purpose string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	_, err := s.db.ExecContext(ctx, `DELETE FROM verification_codes WHERE email = ? AND purpose = ?`, email, purpose)
	return err
}

// UpdatePassword overwrites a user's password hash.
func (s *Store) UpdatePassword(ctx context.Context, email, newHash string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	_, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE email = ?`, newHash, email)
	return err
}

// GetUserByEmail finds a user by their email address.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	row := s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, COALESCE(name, ''), COALESCE(phone, ''), COALESCE(company, ''), plan, plan_status, current_period_end, COALESCE(stripe_customer_id, ''), COALESCE(stripe_subscription_id, '') FROM users WHERE email = ?`, email)
	u := &User{}
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Phone, &u.Company, &u.Plan, &u.PlanStatus, &u.CurrentPeriodEnd, &u.StripeCustomerID, &u.StripeSubscriptionID); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil // Not found
		}
		return nil, err
	}
	return u, nil
}

// GetUserByID finds a user by their integer ID.
func (s *Store) GetUserByID(ctx context.Context, id int) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, COALESCE(name, ''), COALESCE(phone, ''), COALESCE(company, ''), plan, plan_status, current_period_end, COALESCE(stripe_customer_id, ''), COALESCE(stripe_subscription_id, '') FROM users WHERE id = ?`, id)
	u := &User{}
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Phone, &u.Company, &u.Plan, &u.PlanStatus, &u.CurrentPeriodEnd, &u.StripeCustomerID, &u.StripeSubscriptionID); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil // Not found
		}
		return nil, err
	}
	return u, nil
}

// GetUserByStripeID finds a user by their Stripe Customer ID.
func (s *Store) GetUserByStripeID(ctx context.Context, stripeCustomerID string) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, COALESCE(name, ''), COALESCE(phone, ''), COALESCE(company, ''), plan, plan_status, current_period_end, COALESCE(stripe_customer_id, ''), COALESCE(stripe_subscription_id, '') FROM users WHERE stripe_customer_id = ?`, stripeCustomerID)
	u := &User{}
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Phone, &u.Company, &u.Plan, &u.PlanStatus, &u.CurrentPeriodEnd, &u.StripeCustomerID, &u.StripeSubscriptionID); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil // Not found
		}
		return nil, err
	}
	return u, nil
}

// UpdateStripeIDs updates the Stripe customer and subscription IDs, and the Plan.
func (s *Store) UpdateStripeIDs(ctx context.Context, id int, customerID, subID, plan string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET stripe_customer_id = ?, stripe_subscription_id = ?, plan = ? WHERE id = ?`,
		customerID, subID, plan, id)
	return err
}

// UpdatePlanStatus updates the plan, plan_status and optionally current_period_end for a user.
func (s *Store) UpdatePlanStatus(ctx context.Context, id int, plan, planStatus string, periodEnd *time.Time) error {
	var err error
	if periodEnd != nil {
		_, err = s.db.ExecContext(ctx,
			`UPDATE users SET plan = ?, plan_status = ?, current_period_end = ? WHERE id = ?`,
			plan, planStatus, *periodEnd, id)
	} else {
		_, err = s.db.ExecContext(ctx,
			`UPDATE users SET plan = ?, plan_status = ? WHERE id = ?`,
			plan, planStatus, id)
	}
	return err
}

// RecordOrderLog inserts a new transaction record.
func (s *Store) RecordOrderLog(ctx context.Context, userID int, gateway, tradeNo string, amount int, status string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO order_logs (user_id, gateway, trade_no, amount, status, paid_at) VALUES (?, ?, ?, ?, ?, CASE WHEN ? = 'paid' THEN CURRENT_TIMESTAMP ELSE NULL END)
		 ON CONFLICT(trade_no) DO UPDATE SET status=excluded.status, paid_at=CASE WHEN excluded.status = 'paid' AND paid_at IS NULL THEN CURRENT_TIMESTAMP ELSE paid_at END`,
		userID, gateway, tradeNo, amount, status, status)
	return err
}

// GetExpiredSubscriptions returns users whose current_period_end is in the past, but plan_status is not 'expired'.
func (s *Store) GetExpiredSubscriptions(ctx context.Context) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, email, password_hash, COALESCE(name, ''), COALESCE(phone, ''), COALESCE(company, ''), plan, plan_status, current_period_end, COALESCE(stripe_customer_id, ''), COALESCE(stripe_subscription_id, '') 
		 FROM users 
		 WHERE current_period_end < CURRENT_TIMESTAMP AND plan_status != 'expired'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		u := &User{}
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Phone, &u.Company, &u.Plan, &u.PlanStatus, &u.CurrentPeriodEnd, &u.StripeCustomerID, &u.StripeSubscriptionID); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, nil
}

// UpdateUserProfile updates auxiliary user information.
func (s *Store) UpdateUserProfile(ctx context.Context, id int, name, phone, company string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET name = ?, phone = ?, company = ? WHERE id = ?`,
		name, phone, company, id)
	return err
}
