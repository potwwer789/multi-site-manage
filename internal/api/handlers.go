package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"multi-site-manager/internal/model"
	"multi-site-manager/internal/store"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"storage_driver": s.cfg.StorageDriver,
		"ably_enabled":   s.broker.Enabled(),
		"time":           time.Now().UTC(),
	})
}

func (s *Server) handleListSites(w http.ResponseWriter, r *http.Request) {
	sites, err := s.store.ListSites(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list sites")
		return
	}
	sanitized := make([]model.Site, len(sites))
	for i, site := range sites {
		sanitized[i] = site.SanitizedCopy()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sites": sanitized,
		"count": len(sanitized),
	})
}

func (s *Server) handleCreateSite(w http.ResponseWriter, r *http.Request) {
	var req model.CreateSiteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Domain = strings.ToLower(strings.TrimSpace(req.Domain))
	if req.Name == "" || req.Domain == "" {
		writeError(w, http.StatusBadRequest, "name and domain are required")
		return
	}

	id, err := randomHex(8)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate site id")
		return
	}
	apiKey, err := randomHex(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate api key")
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	settings := req.Settings
	if settings == nil {
		settings = map[string]any{}
	}

	now := time.Now().UTC()
	site := &model.Site{
		ID:          "site_" + id,
		Name:        req.Name,
		Domain:      req.Domain,
		Description: strings.TrimSpace(req.Description),
		APIKey:      "sk_site_" + apiKey,
		Status:      model.SiteStatusOffline,
		Enabled:     enabled,
		Settings:    settings,
		Tags:        req.Tags,
		Metadata:    req.Metadata,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.store.CreateSite(r.Context(), site); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "a site with this domain already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create site")
		return
	}

	s.publishBestEffort(r.Context(), func(ctx context.Context) error {
		return s.broker.PublishAdminEvent(ctx, "site.created", site.SanitizedCopy())
	})

	// Return unmasked API key on initial creation so the operator can configure the website agent.
	writeJSON(w, http.StatusCreated, site)
}

func (s *Server) handleGetSite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	site, err := s.store.GetSite(r.Context(), id)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, site.SanitizedCopy())
}

func (s *Server) handleUpdateSite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req model.UpdateSiteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	updated, err := s.store.UpdateSite(r.Context(), id, func(site *model.Site) error {
		if req.Name != nil {
			name := strings.TrimSpace(*req.Name)
			if name == "" {
				return errors.New("name cannot be empty")
			}
			site.Name = name
		}
		if req.Domain != nil {
			domain := strings.ToLower(strings.TrimSpace(*req.Domain))
			if domain == "" {
				return errors.New("domain cannot be empty")
			}
			site.Domain = domain
		}
		if req.Description != nil {
			site.Description = strings.TrimSpace(*req.Description)
		}
		if req.Status != nil {
			site.Status = *req.Status
		}
		if req.Enabled != nil {
			site.Enabled = *req.Enabled
		}
		if req.Settings != nil {
			site.Settings = req.Settings
		}
		if req.Tags != nil {
			site.Tags = req.Tags
		}
		if req.Metadata != nil {
			site.Metadata = req.Metadata
		}
		site.UpdatedAt = time.Now().UTC()
		return nil
	})
	if err != nil {
		handleStoreError(w, err)
		return
	}

	sanitized := updated.SanitizedCopy()
	s.publishBestEffort(r.Context(), func(ctx context.Context) error {
		return s.broker.PublishSiteCommand(ctx, id, "config.updated", map[string]any{
			"site_id":    updated.ID,
			"enabled":    updated.Enabled,
			"status":     updated.Status,
			"settings":   updated.Settings,
			"updated_at": updated.UpdatedAt,
		})
	})
	s.publishBestEffort(r.Context(), func(ctx context.Context) error {
		return s.broker.PublishAdminEvent(ctx, "site.updated", sanitized)
	})

	writeJSON(w, http.StatusOK, sanitized)
}

func (s *Server) handleRotateSiteKey(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	newKey, err := randomHex(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate api key")
		return
	}

	updated, err := s.store.UpdateSite(r.Context(), id, func(site *model.Site) error {
		site.APIKey = "sk_site_" + newKey
		site.UpdatedAt = time.Now().UTC()
		return nil
	})
	if err != nil {
		handleStoreError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":         updated.ID,
		"api_key":    updated.APIKey,
		"updated_at": updated.UpdatedAt,
	})
}

func (s *Server) handleDeleteSite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteSite(r.Context(), id); err != nil {
		handleStoreError(w, err)
		return
	}

	s.publishBestEffort(r.Context(), func(ctx context.Context) error {
		return s.broker.PublishSiteCommand(ctx, id, "site.deleted", map[string]any{"site_id": id})
	})
	s.publishBestEffort(r.Context(), func(ctx context.Context) error {
		return s.broker.PublishAdminEvent(ctx, "site.deleted", map[string]any{"site_id": id})
	})

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSendCommand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req model.CommandRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Action = strings.TrimSpace(req.Action)
	if req.Action == "" {
		writeError(w, http.StatusBadRequest, "action is required")
		return
	}

	cmdID, err := randomHex(8)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate command id")
		return
	}
	record := &model.CommandRecord{
		ID:        "cmd_" + cmdID,
		SiteID:    id,
		Action:    req.Action,
		Payload:   req.Payload,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.store.RecordCommand(r.Context(), record); err != nil {
		handleStoreError(w, err)
		return
	}

	if err := s.broker.PublishSiteCommand(r.Context(), id, req.Action, record); err != nil {
		writeError(w, http.StatusBadGateway, "command saved but failed to publish to ably")
		return
	}

	writeJSON(w, http.StatusAccepted, record)
}

func (s *Server) handleListCommands(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	cmds, err := s.store.ListCommands(r.Context(), id, limit)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"commands": cmds,
		"count":    len(cmds),
	})
}

func (s *Server) handleBroadcast(w http.ResponseWriter, r *http.Request) {
	var req model.CommandRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Action = strings.TrimSpace(req.Action)
	if req.Action == "" {
		writeError(w, http.StatusBadRequest, "action is required")
		return
	}

	eventPayload := map[string]any{
		"action":    req.Action,
		"payload":   req.Payload,
		"issued_at": time.Now().UTC(),
	}
	if err := s.broker.PublishBroadcast(r.Context(), req.Action, eventPayload); err != nil {
		writeError(w, http.StatusBadGateway, "failed to publish broadcast to ably")
		return
	}
	writeJSON(w, http.StatusAccepted, eventPayload)
}

func (s *Server) handleAdminAblyToken(w http.ResponseWriter, r *http.Request) {
	if !s.broker.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "ABLY_API_KEY is not configured")
		return
	}
	clientID := r.URL.Query().Get("clientId")
	tokenReq, err := s.broker.CreateAdminTokenRequest(r.Context(), clientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create ably token request")
		return
	}
	writeJSON(w, http.StatusOK, tokenReq)
}

func (s *Server) handleAgentConfig(w http.ResponseWriter, r *http.Request) {
	site, ok := siteFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         site.ID,
		"name":       site.Name,
		"domain":     site.Domain,
		"enabled":    site.Enabled,
		"status":     site.Status,
		"settings":   site.Settings,
		"updated_at": site.UpdatedAt,
	})
}

func (s *Server) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	site, ok := siteFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req model.HeartbeatRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	now := time.Now().UTC()
	nextStatus := model.SiteStatusOnline
	if req.Status != "" {
		nextStatus = req.Status
	}

	updated, err := s.store.UpdateSite(r.Context(), site.ID, func(cur *model.Site) error {
		cur.Status = nextStatus
		cur.LastSeenAt = &now
		cur.UpdatedAt = now
		if req.Version != "" {
			if cur.Metadata == nil {
				cur.Metadata = map[string]string{}
			}
			cur.Metadata["agent_version"] = req.Version
		}
		for k, v := range req.Extra {
			if cur.Metadata == nil {
				cur.Metadata = map[string]string{}
			}
			cur.Metadata[k] = v
		}
		return nil
	})
	if err != nil {
		handleStoreError(w, err)
		return
	}

	s.publishBestEffort(r.Context(), func(ctx context.Context) error {
		return s.broker.PublishAdminEvent(ctx, "site.heartbeat", map[string]any{
			"site_id":      updated.ID,
			"domain":       updated.Domain,
			"status":       updated.Status,
			"last_seen_at": updated.LastSeenAt,
			"metrics":      req.Metrics,
		})
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":      updated.ID,
		"status":       updated.Status,
		"last_seen_at": updated.LastSeenAt,
	})
}

func (s *Server) handleAgentAblyToken(w http.ResponseWriter, r *http.Request) {
	if !s.broker.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "ABLY_API_KEY is not configured")
		return
	}
	site, ok := siteFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	tokenReq, err := s.broker.CreateSiteTokenRequest(r.Context(), site.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create site ably token")
		return
	}
	writeJSON(w, http.StatusOK, tokenReq)
}

func (s *Server) publishBestEffort(ctx context.Context, fn func(context.Context) error) {
	if err := fn(ctx); err != nil {
		log.Printf("realtime publish warning: %v", err)
	}
}

func handleStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
