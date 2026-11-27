package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/ably/ably-go/ably"
)

const (
	// BroadcastChannel delivers global updates to every managed website.
	BroadcastChannel = "sites:broadcast"
	// AdminEventsChannel delivers live site heartbeats and changes to the admin dashboard.
	AdminEventsChannel = "admin:events"
)

// SiteCommandChannel returns the Ably channel name scoped to a single website.
func SiteCommandChannel(siteID string) string {
	return fmt.Sprintf("site:%s:commands", siteID)
}

// SiteStatusChannel returns the Ably channel name where a site publishes live status/presence.
func SiteStatusChannel(siteID string) string {
	return fmt.Sprintf("site:%s:status", siteID)
}

// Broker abstracts real-time Ably publishing and Token Auth issuance.
type Broker interface {
	Enabled() bool
	CreateAdminTokenRequest(ctx context.Context, clientID string) (any, error)
	CreateSiteTokenRequest(ctx context.Context, siteID string) (any, error)
	PublishSiteCommand(ctx context.Context, siteID, event string, data any) error
	PublishBroadcast(ctx context.Context, event string, data any) error
	PublishAdminEvent(ctx context.Context, event string, data any) error
}

// AblyBroker implements Broker using Ably's REST SDK.
type AblyBroker struct {
	rest *ably.REST
}

// NewAblyBroker initializes an Ably REST client when apiKey is non-empty,
// otherwise returning a NoopBroker so local development still runs cleanly.
func NewAblyBroker(apiKey string) (Broker, error) {
	if strings.TrimSpace(apiKey) == "" {
		return &NoopBroker{}, nil
	}
	rest, err := ably.NewREST(ably.WithKey(apiKey))
	if err != nil {
		return nil, fmt.Errorf("create ably rest client: %w", err)
	}
	return &AblyBroker{rest: rest}, nil
}

func (a *AblyBroker) Enabled() bool {
	return true
}

func (a *AblyBroker) CreateAdminTokenRequest(_ context.Context, clientID string) (any, error) {
	if strings.TrimSpace(clientID) == "" {
		clientID = "admin-dashboard"
	}
	capabilityBytes, err := json.Marshal(map[string][]string{
		AdminEventsChannel: {"subscribe", "history", "presence"},
		BroadcastChannel:   {"publish", "subscribe", "history"},
		"site:*":           {"publish", "subscribe", "history", "presence"},
	})
	if err != nil {
		return nil, err
	}
	return a.rest.Auth.CreateTokenRequest(&ably.TokenParams{
		ClientID:   clientID,
		Capability: string(capabilityBytes),
	})
}

func (a *AblyBroker) CreateSiteTokenRequest(_ context.Context, siteID string) (any, error) {
	capabilityBytes, err := json.Marshal(map[string][]string{
		SiteCommandChannel(siteID): {"subscribe", "history"},
		SiteStatusChannel(siteID):  {"publish", "presence"},
		BroadcastChannel:           {"subscribe"},
	})
	if err != nil {
		return nil, err
	}
	return a.rest.Auth.CreateTokenRequest(&ably.TokenParams{
		ClientID:   "site:" + siteID,
		Capability: string(capabilityBytes),
	})
}

func (a *AblyBroker) PublishSiteCommand(ctx context.Context, siteID, event string, data any) error {
	return a.rest.Channels.Get(SiteCommandChannel(siteID)).Publish(ctx, event, data)
}

func (a *AblyBroker) PublishBroadcast(ctx context.Context, event string, data any) error {
	return a.rest.Channels.Get(BroadcastChannel).Publish(ctx, event, data)
}

func (a *AblyBroker) PublishAdminEvent(ctx context.Context, event string, data any) error {
	return a.rest.Channels.Get(AdminEventsChannel).Publish(ctx, event, data)
}

// NoopBroker logs events locally when ABLY_API_KEY is not configured.
type NoopBroker struct{}

func (n *NoopBroker) Enabled() bool {
	return false
}

func (n *NoopBroker) CreateAdminTokenRequest(_ context.Context, clientID string) (any, error) {
	return nil, fmt.Errorf("ABLY_API_KEY is not configured")
}

func (n *NoopBroker) CreateSiteTokenRequest(_ context.Context, siteID string) (any, error) {
	return nil, fmt.Errorf("ABLY_API_KEY is not configured")
}

func (n *NoopBroker) PublishSiteCommand(_ context.Context, siteID, event string, data any) error {
	log.Printf("[ably-noop] channel=%s event=%s data=%v", SiteCommandChannel(siteID), event, data)
	return nil
}

func (n *NoopBroker) PublishBroadcast(_ context.Context, event string, data any) error {
	log.Printf("[ably-noop] channel=%s event=%s data=%v", BroadcastChannel, event, data)
	return nil
}

func (n *NoopBroker) PublishAdminEvent(_ context.Context, event string, data any) error {
	log.Printf("[ably-noop] channel=%s event=%s data=%v", AdminEventsChannel, event, data)
	return nil
}
