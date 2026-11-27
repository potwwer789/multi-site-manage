package model

import "time"

// SiteStatus represents the operational state of a managed website.
type SiteStatus string

const (
	SiteStatusOnline      SiteStatus = "online"
	SiteStatusOffline     SiteStatus = "offline"
	SiteStatusMaintenance SiteStatus = "maintenance"
)

// Site represents a managed website record stored in Firestore.
type Site struct {
	ID          string            `json:"id" firestore:"id"`
	Name        string            `json:"name" firestore:"name"`
	Domain      string            `json:"domain" firestore:"domain"`
	Description string            `json:"description,omitempty" firestore:"description,omitempty"`
	APIKey      string            `json:"api_key,omitempty" firestore:"api_key"`
	Status      SiteStatus        `json:"status" firestore:"status"`
	Enabled     bool              `json:"enabled" firestore:"enabled"`
	Settings    map[string]any    `json:"settings" firestore:"settings"`
	Tags        []string          `json:"tags,omitempty" firestore:"tags,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty" firestore:"metadata,omitempty"`
	LastSeenAt  *time.Time        `json:"last_seen_at,omitempty" firestore:"last_seen_at,omitempty"`
	CreatedAt   time.Time         `json:"created_at" firestore:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at" firestore:"updated_at"`
}

// SanitizedCopy returns a copy of Site with the API key masked for list/read responses.
func (s Site) SanitizedCopy() Site {
	if len(s.APIKey) > 8 {
		s.APIKey = s.APIKey[:4] + "****" + s.APIKey[len(s.APIKey)-4:]
	} else if s.APIKey != "" {
		s.APIKey = "****"
	}
	return s
}

// CreateSiteRequest defines the payload for registering a new website.
type CreateSiteRequest struct {
	Name        string            `json:"name"`
	Domain      string            `json:"domain"`
	Description string            `json:"description,omitempty"`
	Enabled     *bool             `json:"enabled,omitempty"`
	Settings    map[string]any    `json:"settings,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// UpdateSiteRequest defines mutable fields for updating an existing website.
type UpdateSiteRequest struct {
	Name        *string           `json:"name,omitempty"`
	Domain      *string           `json:"domain,omitempty"`
	Description *string           `json:"description,omitempty"`
	Status      *SiteStatus       `json:"status,omitempty"`
	Enabled     *bool             `json:"enabled,omitempty"`
	Settings    map[string]any    `json:"settings,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// CommandRequest represents a real-time command pushed to one or all websites via Ably.
type CommandRequest struct {
	Action  string         `json:"action"`
	Payload map[string]any `json:"payload,omitempty"`
}

// CommandRecord logs a command dispatched to a site.
type CommandRecord struct {
	ID        string         `json:"id" firestore:"id"`
	SiteID    string         `json:"site_id" firestore:"site_id"`
	Action    string         `json:"action" firestore:"action"`
	Payload   map[string]any `json:"payload,omitempty" firestore:"payload,omitempty"`
	CreatedAt time.Time      `json:"created_at" firestore:"created_at"`
}

// HeartbeatRequest is sent by a managed website to report live status/metrics.
type HeartbeatRequest struct {
	Status  SiteStatus        `json:"status,omitempty"`
	Metrics map[string]any    `json:"metrics,omitempty"`
	Version string            `json:"version,omitempty"`
	Extra   map[string]string `json:"extra,omitempty"`
}
