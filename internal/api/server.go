package api

import (
	"embed"
	"io/fs"
	"net/http"

	"multi-site-manager/internal/config"
	"multi-site-manager/internal/realtime"
	"multi-site-manager/internal/store"
)

//go:embed web/index.html
var webFS embed.FS

// Server exposes HTTP endpoints for multi-site administration and site agents.
type Server struct {
	cfg     config.Config
	store   store.SiteStore
	broker  realtime.Broker
	handler http.Handler
}

// NewServer constructs an HTTP server with configured routes and middleware.
func NewServer(cfg config.Config, st store.SiteStore, broker realtime.Broker) *Server {
	s := &Server{
		cfg:    cfg,
		store:  st,
		broker: broker,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)

	// Embedded lightweight admin console
	webRoot, _ := fs.Sub(webFS, "web")
	fileServer := http.FileServer(http.FS(webRoot))
	mux.Handle("GET /", fileServer)

	// Admin endpoints (protected by X-Admin-Token or Bearer token)
	mux.HandleFunc("GET /api/v1/sites", s.requireAdmin(s.handleListSites))
	mux.HandleFunc("POST /api/v1/sites", s.requireAdmin(s.handleCreateSite))
	mux.HandleFunc("GET /api/v1/sites/{id}", s.requireAdmin(s.handleGetSite))
	mux.HandleFunc("PUT /api/v1/sites/{id}", s.requireAdmin(s.handleUpdateSite))
	mux.HandleFunc("DELETE /api/v1/sites/{id}", s.requireAdmin(s.handleDeleteSite))
	mux.HandleFunc("POST /api/v1/sites/{id}/rotate-key", s.requireAdmin(s.handleRotateSiteKey))
	mux.HandleFunc("POST /api/v1/sites/{id}/commands", s.requireAdmin(s.handleSendCommand))
	mux.HandleFunc("GET /api/v1/sites/{id}/commands", s.requireAdmin(s.handleListCommands))
	mux.HandleFunc("POST /api/v1/sites/broadcast", s.requireAdmin(s.handleBroadcast))
	mux.HandleFunc("GET /api/v1/ably/token", s.requireAdmin(s.handleAdminAblyToken))

	// Site Agent endpoints (protected by X-Site-Key)
	mux.HandleFunc("GET /api/v1/agent/config", s.requireSiteKey(s.handleAgentConfig))
	mux.HandleFunc("POST /api/v1/agent/heartbeat", s.requireSiteKey(s.handleAgentHeartbeat))
	mux.HandleFunc("GET /api/v1/agent/ably-token", s.requireSiteKey(s.handleAgentAblyToken))

	s.handler = withLogging(withCORS(cfg.CORSAllowedOrigins, mux))
	return s
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.handler
}
