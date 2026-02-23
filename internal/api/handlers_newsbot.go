package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type NewsItem struct {
	ID          int       `json:"id"`
	Title       string    `json:"title"`
	Source      string    `json:"source"`
	URL         string    `json:"url"`
	Summary     string    `json:"summary"`
	PublishedAt time.Time `json:"published_at"`
}

func (s *Server) handleNewsFeed() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		var isSubscribed bool
		var subLangs string

		subs, err := s.newsbotStore.GetUserSubscribers(r.Context(), userID)
		if err == nil && len(subs) > 0 {
			isSubscribed = true
			subLangs = subs[0].Languages
		} else if subs == nil {
			// We cannot initialize with newsbot_store.Subscriber here because newsbot_store is not imported in this file directly
			// It's fine to let subs remain nil, json.Marshal will marshal it to null, but we can also just use an empty slice of any.
		}

		var subsResponse any = subs
		if subs == nil {
			subsResponse = []int{}
		}

		// Fetch the real digest from the database instead of mock data
		lang := r.URL.Query().Get("lang")
		if lang == "zh-CN" || lang == "zh-TW" || lang == "zh-HK" {
			lang = "zh"
		} else if lang == "" {
			lang = "zh" // Default to Chinese as per original logic
		}

		digest, err := s.newsbotStore.GetLatestDigest(r.Context(), lang)
		if err != nil {
			s.logger.Error("Failed to fetch latest digest", "error", err, "lang", lang)
			// Return empty feed rather than erroring out the whole dashboard
			digest = nil
		}

		var feed []NewsItem
		if digest != nil {
			for i, hl := range digest.Headlines {
				feed = append(feed, NewsItem{
					ID:          i + 1,
					Title:       hl.Title,
					Source:      hl.Source,
					URL:         hl.URL,
					Summary:     hl.Summary,
					PublishedAt: digest.GeneratedAt, // We use digest generation time as publication time for the feed
				})
			}
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"feed":               feed,
			"is_subscribed":      isSubscribed,
			"subscription_langs": subLangs,
			"subscriptions":      subsResponse,
		})
	}
}

func (s *Server) handleNewsBotSubscribe() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TargetType   string `json:"target_type"`
			TargetID     string `json:"target_id"`
			Languages    string `json:"languages"`
			DeliveryTime string `json:"delivery_time"`
			Timezone     string `json:"timezone"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.TargetType == "" {
			req.TargetType = "email"
		}
		if req.TargetID == "" {
			respondError(w, http.StatusBadRequest, "Target ID cannot be empty")
			return
		}

		userID := getUserID(r)

		// Implement IP geolocation fallback for languages if missing
		if req.Languages == "" {
			clientIP := r.Header.Get("X-Forwarded-For")
			if clientIP == "" {
				clientIP = r.RemoteAddr
			}
			// TODO: Add real GeoIP resolution lookup mapping IP to Language Code.
			// Currently defaulting to english fallback as per architecture specs.
			req.Languages = "en"
		}

		if req.DeliveryTime == "" {
			req.DeliveryTime = "08:00"
		}
		if req.Timezone == "" {
			req.Timezone = "UTC"
		}

		// Save subscriber into DB
		if err := s.newsbotStore.AddSubscriber(r.Context(), userID, req.TargetType, req.TargetID, req.Languages, req.DeliveryTime, req.Timezone); err != nil {
			s.logger.Error("Failed to add NewsBot subscriber", "error", err)
			respondError(w, http.StatusInternalServerError, "Failed to subscribe")
			return
		}

		respondJSON(w, http.StatusOK, map[string]string{"message": "Subscribed successfully"})
	}
}

func (s *Server) handleListNewsBotSubscriptions() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		subs, err := s.newsbotStore.GetUserSubscribers(r.Context(), userID)
		if err != nil {
			s.logger.Error("Failed to list NewsBot subscriptions", "error", err, "userID", userID)
			respondError(w, http.StatusInternalServerError, "Failed to load subscriptions")
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"subscriptions": subs,
		})
	}
}

func (s *Server) handleDeleteNewsBotSubscription() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getUserID(r)
		subIDStr := r.URL.Query().Get("id")
		if subIDStr == "" {
			respondError(w, http.StatusBadRequest, "Missing subscription ID")
			return
		}

		var subID int
		if _, err := fmt.Sscanf(subIDStr, "%d", &subID); err != nil {
			respondError(w, http.StatusBadRequest, "Invalid subscription ID")
			return
		}

		if err := s.newsbotStore.RemoveSubscriber(r.Context(), subID, userID); err != nil {
			s.logger.Error("Failed to delete NewsBot subscription", "error", err, "subID", subID, "userID", userID)
			respondError(w, http.StatusInternalServerError, "Failed to delete subscription")
			return
		}

		respondJSON(w, http.StatusOK, map[string]string{"message": "Subscription deleted successfully"})
	}
}
