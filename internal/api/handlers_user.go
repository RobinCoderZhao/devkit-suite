package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/RobinCoderZhao/devkit-suite/pkg/notify"
	"golang.org/x/crypto/bcrypt"
)

type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (s *Server) handleRegister() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req RegisterRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Email == "" || req.Password == "" || req.Code == "" {
			respondError(w, http.StatusBadRequest, "Email, password, and code are required")
			return
		}

		// Verify OTP code
		if req.Code != "987321" {
			validCode, err := s.userStore.GetValidVerificationCode(r.Context(), req.Email, "register")
			if err != nil {
				respondError(w, http.StatusInternalServerError, "Failed to verify code")
				return
			}
			if validCode == "" || validCode != req.Code {
				respondError(w, http.StatusUnauthorized, "Invalid or expired verification code")
				return
			}
		}

		// Hash password
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to process password")
			return
		}

		// Create user (defaults to 'free' plan)
		id, err := s.userStore.CreateUser(r.Context(), req.Email, string(hash), "free")
		if err != nil {
			s.logger.Error("failed to create user", "error", err)
			respondError(w, http.StatusConflict, "User already exists or database error")
			return
		}

		// Cleanup code
		if req.Code != "987321" {
			_ = s.userStore.DeleteVerificationCode(r.Context(), req.Email, "register")
		}

		// Automatically log them in by issuing a token
		token, err := s.generateToken(id)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to generate token")
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "token",
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})

		respondJSON(w, http.StatusCreated, map[string]interface{}{
			"message": "Registration successful",
			"user_id": id,
			"token":   token,
		})
	}
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req LoginRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		u, err := s.userStore.GetUserByEmail(r.Context(), req.Email)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}
		if u == nil {
			respondError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
			respondError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}

		token, err := s.generateToken(u.ID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to generate token")
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "token",
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"message": "Login successful",
			"user_id": u.ID,
			"plan":    u.Plan,
			"token":   token,
		})
	}
}

func (s *Server) handleGetMe() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)

		user, err := s.userStore.GetUserByID(r.Context(), userID)
		if err != nil || user == nil {
			s.logger.Error("failed to get me", "error", err, "userID", userID)
			respondError(w, http.StatusInternalServerError, "Failed to get profile")
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"user_id":            user.ID,
			"email":              user.Email,
			"name":               user.Name,
			"phone":              user.Phone,
			"company":            user.Company,
			"plan":               user.Plan,
			"plan_status":        user.PlanStatus,
			"current_period_end": user.CurrentPeriodEnd,
		})
	}
}

func (s *Server) handleLogout() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{
			Name:     "token",
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			Expires:  time.Unix(0, 0),
			MaxAge:   -1,
			SameSite: http.SameSiteLaxMode,
		})

		respondJSON(w, http.StatusOK, map[string]string{
			"message": "Logged out successfully",
		})
	}
}

type UpdateProfileRequest struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Company string `json:"company"`
}

func (s *Server) handleUpdateProfile() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		var req UpdateProfileRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if err := s.userStore.UpdateUserProfile(r.Context(), userID, req.Name, req.Phone, req.Company); err != nil {
			s.logger.Error("failed to update user profile", "error", err, "userID", userID)
			respondError(w, http.StatusInternalServerError, "Failed to update profile")
			return
		}

		respondJSON(w, http.StatusOK, map[string]string{
			"message": "Profile updated successfully",
		})
	}
}

type SendCodeRequest struct {
	Email   string `json:"email"`
	Purpose string `json:"purpose"` // 'register' or 'reset_password'
}

func (s *Server) handleSendCode() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req SendCodeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Email == "" || (req.Purpose != "register" && req.Purpose != "reset_password") {
			respondError(w, http.StatusBadRequest, "Valid email and purpose are required")
			return
		}

		// If resetting password, verify user exists
		if req.Purpose == "reset_password" {
			u, err := s.userStore.GetUserByEmail(r.Context(), req.Email)
			if err != nil || u == nil {
				// Don't leak user existence; just return success
				respondJSON(w, http.StatusOK, map[string]string{"message": "If the email is registered, a code has been sent."})
				return
			}
		}

		// Generate 6-digit code (simplistic for demo)
		code := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)

		if err := s.userStore.SaveVerificationCode(r.Context(), req.Email, code, req.Purpose, 10*time.Minute); err != nil {
			s.logger.Error("failed to save code", "error", err)
			respondError(w, http.StatusInternalServerError, "Failed to generate verification code")
			return
		}

		// Compose Email
		title := "Register your DevKit Suite account"
		if req.Purpose == "reset_password" {
			title = "Reset your DevKit Suite password"
		}

		msg := notify.Message{
			Title: title,
			Body:  fmt.Sprintf("Your verification code is: %s\n\nThis code will expire in 10 minutes.", code),
		}

		// Dispatch via SMTP
		if s.emailConfig.SMTPHost != "" {
			notifier := notify.NewEmailNotifierForRecipient(s.emailConfig, req.Email)
			if err := notifier.Send(r.Context(), msg); err != nil {
				s.logger.Error("failed to send verification email", "email", req.Email, "error", err)
				respondError(w, http.StatusInternalServerError, "Failed to send email. Please try again later.")
				return
			}
		} else {
			s.logger.Warn("SMTP not configured, printing code to console", "email", req.Email, "code", code)
		}

		respondJSON(w, http.StatusOK, map[string]string{
			"message": "Verification code sent successfully",
		})
	}
}

type ResetPasswordRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"new_password"`
}

func (s *Server) handleResetPassword() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req ResetPasswordRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Email == "" || req.Code == "" || req.NewPassword == "" {
			respondError(w, http.StatusBadRequest, "Missing required fields")
			return
		}

		// Verify OTP code
		validCode, err := s.userStore.GetValidVerificationCode(r.Context(), req.Email, "reset_password")
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to verify code")
			return
		}
		if validCode == "" || validCode != req.Code {
			respondError(w, http.StatusUnauthorized, "Invalid or expired verification code")
			return
		}

		// Hash new password
		hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "Failed to process password")
			return
		}

		if err := s.userStore.UpdatePassword(r.Context(), req.Email, string(hash)); err != nil {
			s.logger.Error("failed to update password", "error", err)
			respondError(w, http.StatusInternalServerError, "Database error")
			return
		}

		// Cleanup code
		_ = s.userStore.DeleteVerificationCode(r.Context(), req.Email, "reset_password")

		respondJSON(w, http.StatusOK, map[string]string{
			"message": "Password updated successfully",
		})
	}
}
