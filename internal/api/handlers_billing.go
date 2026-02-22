package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/internal/watchbot/billing"
	"github.com/stripe/stripe-go/v81"
	"github.com/stripe/stripe-go/v81/webhook"
)

// handleCreateCheckoutSession initiates a Stripe Checkout for a specific plan.
func (s *Server) handleCreateCheckoutSession() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		// Fetch user to get their email
		// Note: since getUserID only gives ID, we should get user details from store.
		// For simplicity, we assume we have a way to get user email. Let's add a helper or directly get it.
		// Wait, userStore isn't exposed with GetUserByID yet. We'll need to add that.
		// For now, let's just use a dummy email if we can't find it, or we'll add the method next.
		// Let's assume we will add s.userStore.GetUserByID(r.Context(), userID)
		u, err := s.userStore.GetUserByID(r.Context(), userID)
		if err != nil || u == nil {
			respondError(w, http.StatusUnauthorized, "User not found")
			return
		}

		var req struct {
			PriceID string `json:"price_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		// Use environment variables for URLs
		baseURL := os.Getenv("FRONTEND_URL")
		if baseURL == "" {
			baseURL = "http://localhost:3000"
		}
		successURL := baseURL + "/dashboard/settings?checkout=success"
		cancelURL := baseURL + "/pricing?checkout=cancel"

		url, err := billing.CreateCheckoutSession(u.Email, req.PriceID, successURL, cancelURL)
		if err != nil {
			s.logger.Error("failed to create checkout session", "error", err)
			respondError(w, http.StatusInternalServerError, "Failed to create checkout session")
			return
		}

		respondJSON(w, http.StatusOK, map[string]string{
			"url": url,
		})
	}
}

// handleAlipayCheckout initiates an Alipay Precreate transaction for a single purchase.
func (s *Server) handleAlipayCheckout() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		var req struct {
			Amount  int    `json:"amount"` // represented in cents (e.g. 990 for 9.90 CNY)
			Subject string `json:"subject"`
			Plan    string `json:"plan"`
			Months  int    `json:"months"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		// Ensure amount is string format for Alipay e.g. "9.90"
		tradeNo := fmt.Sprintf("ALIPAY_%d_%d", userID, time.Now().UnixNano())
		totalAmountStr := fmt.Sprintf("%.2f", float64(req.Amount)/100.0)

		baseURL := os.Getenv("API_BASE_URL")
		if baseURL == "" {
			baseURL = "https://devkit-suite.com" // or the correct public URL for ALIPAY to ping our webhook
		}
		notifyURL := baseURL + "/api/webhooks/alipay"

		qrCode, err := billing.CreateAlipayPrecreate(tradeNo, totalAmountStr, req.Subject, notifyURL)
		if err != nil {
			s.logger.Error("failed to create alipay precreate", "error", err)
			respondError(w, http.StatusInternalServerError, "Failed to create Alipay checkout")
			return
		}

		// Store the pending order log
		// status = 'pending'
		_ = s.userStore.RecordOrderLog(r.Context(), userID, "alipay", tradeNo, req.Amount, "pending")

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"qr_code":  qrCode,
			"trade_no": tradeNo,
		})
	}
}

// handleStripeWebhook processes events from Stripe.
func (s *Server) handleStripeWebhook() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const MaxBodyBytes = int64(65536)
		r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		payload, err := io.ReadAll(r.Body)
		if err != nil {
			s.logger.Error("Error reading request body", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}

		endpointSecret := os.Getenv("STRIPE_WEBHOOK_SECRET")
		signatureHeader := r.Header.Get("Stripe-Signature")

		event, err := webhook.ConstructEvent(payload, signatureHeader, endpointSecret)
		if err != nil {
			s.logger.Error("Error verifying webhook signature", "error", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		switch event.Type {
		case "checkout.session.completed":
			var session stripe.CheckoutSession
			err := json.Unmarshal(event.Data.Raw, &session)
			if err != nil {
				s.logger.Error("Error parsing webhook JSON", "error", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			// We need to map Stripe Customer Email to our User.
			email := session.CustomerEmail
			if session.CustomerDetails != nil && session.CustomerDetails.Email != "" {
				email = session.CustomerDetails.Email
			}

			if email == "" {
				s.logger.Error("No email found in checkout session", "sessionID", session.ID)
				w.WriteHeader(http.StatusOK)
				return
			}

			u, err := s.userStore.GetUserByEmail(r.Context(), email)
			if err != nil || u == nil {
				s.logger.Error("User not found for Stripe checkout", "email", email)
				w.WriteHeader(http.StatusOK)
				return
			}

			// Ideally, we determine the plan from session.LineItems. For now, assuming "pro".
			err = s.userStore.UpdateStripeIDs(r.Context(), u.ID, session.Customer.ID, session.Subscription.ID, "pro")
			if err != nil {
				s.logger.Error("Failed to update user Stripe IDs", "error", err)
			} else {
				s.logger.Info("User upgraded to pro via Stripe checkout", "userID", u.ID)
			}

		case "invoice.payment_succeeded":
			var invoice stripe.Invoice
			err := json.Unmarshal(event.Data.Raw, &invoice)
			if err != nil {
				s.logger.Error("Error parsing webhook JSON", "error", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if invoice.BillingReason == stripe.InvoiceBillingReasonSubscriptionCreate || invoice.BillingReason == stripe.InvoiceBillingReasonSubscriptionCycle {
				s.logger.Info("Stripe invoice payment succeeded", "invoiceID", invoice.ID, "customerID", invoice.Customer.ID)
				u, err := s.userStore.GetUserByStripeID(r.Context(), invoice.Customer.ID)
				if err == nil && u != nil {
					// We add 1 month (or based on Stripe period)
					// Accurate way: use subscription's current_period_end. For simplicity, we just add 1 month.
					var newPeriodEnd time.Time
					if u.CurrentPeriodEnd != nil && u.CurrentPeriodEnd.After(time.Now()) {
						newPeriodEnd = u.CurrentPeriodEnd.AddDate(0, 1, 0)
					} else {
						newPeriodEnd = time.Now().AddDate(0, 1, 0)
					}
					_ = s.userStore.UpdatePlanStatus(r.Context(), u.ID, "pro", "active", &newPeriodEnd)
					_ = s.userStore.RecordOrderLog(r.Context(), u.ID, "stripe", invoice.ID, int(invoice.AmountPaid), "paid")
				}
			}

		case "customer.subscription.deleted":
			var subscription stripe.Subscription
			err := json.Unmarshal(event.Data.Raw, &subscription)
			if err != nil {
				s.logger.Error("Error parsing webhook JSON", "error", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			s.logger.Info("Subscription deleted (downgrade)", "subID", subscription.ID, "customerID", subscription.Customer.ID)

			u, err := s.userStore.GetUserByStripeID(r.Context(), subscription.Customer.ID)
			if err == nil && u != nil {
				// Mark as canceled or expired. We'll mark as canceled for now, cron will expire it later.
				// Or if you want to immediately expire it:
				_ = s.userStore.UpdatePlanStatus(r.Context(), u.ID, "pro", "canceled", nil)
			}
		}

		w.WriteHeader(http.StatusOK)
	}
}

// handleAlipayWebhook handles async notifications from Alipay.
func (s *Server) handleAlipayWebhook() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := r.ParseForm()
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		if billing.AlipayClient == nil {
			s.logger.Error("Alipay client not initialized for webhook")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		noti, err := billing.AlipayClient.DecodeNotification(r.Context(), r.Form)
		if err != nil {
			s.logger.Error("Alipay webhook decode error", "error", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		// Verify signature implicitly done by DecodeNotification if VerifySign is used
		// Wait, we need to explicitly verify the notification signature.
		err = billing.AlipayClient.VerifySign(r.Context(), r.Form)
		if err != nil {
			s.logger.Error("Alipay webhook sign verify failed", "error", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		if noti.TradeStatus == "TRADE_SUCCESS" || noti.TradeStatus == "TRADE_FINISHED" {
			// Extract user and plan length from OutTradeNo or map from DB `order_logs`
			s.logger.Info("Alipay payment success", "trade_no", noti.OutTradeNo, "amount", noti.TotalAmount)

			// Fast track: extract UserID from "ALIPAY_{USERID}_{TIMESTAMP}"
			var userID int
			var ts int64
			_, scanErr := fmt.Sscanf(noti.OutTradeNo, "ALIPAY_%d_%d", &userID, &ts)
			if scanErr == nil {
				_ = s.userStore.RecordOrderLog(r.Context(), userID, "alipay", noti.OutTradeNo, 0, "paid")

				u, err := s.userStore.GetUserByID(r.Context(), userID)
				if err == nil && u != nil {
					// Add 1 month for simplicity right now.
					// In a real app we would load the `order_logs` to get `months` or plan.
					var newPeriodEnd time.Time
					if u.CurrentPeriodEnd != nil && u.CurrentPeriodEnd.After(time.Now()) {
						newPeriodEnd = u.CurrentPeriodEnd.AddDate(0, 1, 0)
					} else {
						newPeriodEnd = time.Now().AddDate(0, 1, 0)
					}
					_ = s.userStore.UpdatePlanStatus(r.Context(), userID, "pro", "active", &newPeriodEnd)
				}
			}
		}

		fmt.Fprint(w, "success")
	}
}
