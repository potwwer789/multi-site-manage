package store

import (
	"context"
	"errors"

	"multi-site-manager/internal/model"
)

var (
	// ErrNotFound is returned when a requested site or record does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrConflict is returned when creating a site with a duplicate domain.
	ErrConflict = errors.New("resource already exists")
)

// SiteStore defines persistence operations for managing multiple websites.
type SiteStore interface {
	CreateSite(ctx context.Context, site *model.Site) error
	GetSite(ctx context.Context, id string) (*model.Site, error)
	GetSiteByAPIKey(ctx context.Context, apiKey string) (*model.Site, error)
	ListSites(ctx context.Context) ([]model.Site, error)
	UpdateSite(ctx context.Context, id string, mutate func(*model.Site) error) (*model.Site, error)
	DeleteSite(ctx context.Context, id string) error
	RecordCommand(ctx context.Context, cmd *model.CommandRecord) error
	ListCommands(ctx context.Context, siteID string, limit int) ([]model.CommandRecord, error)
	Close() error
}
