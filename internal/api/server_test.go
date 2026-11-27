package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"multi-site-manager/internal/api"
	"multi-site-manager/internal/config"
	"multi-site-manager/internal/model"
	"multi-site-manager/internal/store"
)

type publishedEvent struct {
	Target string
	Event  string
	Data   any
}

type fakeBroker struct {
	enabled bool
	events  []publishedEvent
}

func (f *fakeBroker) Enabled() bool { return f.enabled }

func (f *fakeBroker) CreateAdminTokenRequest(_ context.Context, clientID string) (any, error) {
	return map[string]string{"clientId": clientID, "role": "admin"}, nil
}

func (f *fakeBroker) CreateSiteTokenRequest(_ context.Context, siteID string) (any, error) {
	return map[string]string{"clientId": "site:" + siteID, "role": "site"}, nil
}

func (f *fakeBroker) PublishSiteCommand(_ context.Context, siteID, event string, data any) error {
	f.events = append(f.events, publishedEvent{Target: "site:" + siteID, Event: event, Data: data})
	return nil
}

func (f *fakeBroker) PublishBroadcast(_ context.Context, event string, data any) error {
	f.events = append(f.events, publishedEvent{Target: "broadcast", Event: event, Data: data})
	return nil
}

func (f *fakeBroker) PublishAdminEvent(_ context.Context, event string, data any) error {
	f.events = append(f.events, publishedEvent{Target: "admin", Event: event, Data: data})
	return nil
}

func newTestServer(broker *fakeBroker) *api.Server {
	cfg := config.Config{
		AdminToken:    "test-admin-token",
		StorageDriver: "memory",
	}
	return api.NewServer(cfg, store.NewMemoryStore(), broker)
}

func doReq(t *testing.T, h http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAdminAuthRequired(t *testing.T) {
	srv := newTestServer(&fakeBroker{enabled: true})
	rec := doReq(t, srv.Handler(), http.MethodGet, "/api/v1/sites", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestSiteLifecycleAndAblyFlow(t *testing.T) {
	broker := &fakeBroker{enabled: true}
	srv := newTestServer(broker)
	adminHeaders := map[string]string{"X-Admin-Token": "test-admin-token"}

	// 1. Create a site
	rec := doReq(t, srv.Handler(), http.MethodPost, "/api/v1/sites", map[string]any{
		"name":   "Main Site",
		"domain": "Example.COM",
		"settings": map[string]any{
			"banner": "Welcome",
		},
	}, adminHeaders)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var created model.Site
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created site: %v", err)
	}
	if created.ID == "" || created.APIKey == "" || created.Domain != "example.com" {
		t.Fatalf("unexpected created site: %+v", created)
	}

	// 2. Duplicate domain rejected
	dupRec := doReq(t, srv.Handler(), http.MethodPost, "/api/v1/sites", map[string]any{
		"name":   "Dup Site",
		"domain": "example.com",
	}, adminHeaders)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d", dupRec.Code)
	}

	// 3. Site agent fetches config and sends heartbeat using X-Site-Key
	siteHeaders := map[string]string{"X-Site-Key": created.APIKey}
	cfgRec := doReq(t, srv.Handler(), http.MethodGet, "/api/v1/agent/config", nil, siteHeaders)
	if cfgRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for agent config, got %d: %s", cfgRec.Code, cfgRec.Body.String())
	}

	hbRec := doReq(t, srv.Handler(), http.MethodPost, "/api/v1/agent/heartbeat", map[string]any{
		"version": "1.0.0",
		"metrics": map[string]any{"cpu": 0.25},
	}, siteHeaders)
	if hbRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for heartbeat, got %d: %s", hbRec.Code, hbRec.Body.String())
	}

	// 4. Site agent obtains scoped Ably token
	tokRec := doReq(t, srv.Handler(), http.MethodGet, "/api/v1/agent/ably-token", nil, siteHeaders)
	if tokRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for agent ably token, got %d: %s", tokRec.Code, tokRec.Body.String())
	}

	// 5. Admin dispatches command to site
	cmdRec := doReq(t, srv.Handler(), http.MethodPost, "/api/v1/sites/"+created.ID+"/commands", map[string]any{
		"action":  "purge_cache",
		"payload": map[string]any{"scope": "all"},
	}, adminHeaders)
	if cmdRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for command, got %d: %s", cmdRec.Code, cmdRec.Body.String())
	}

	// 6. Admin sends global broadcast
	bcRec := doReq(t, srv.Handler(), http.MethodPost, "/api/v1/sites/broadcast", map[string]any{
		"action": "announcement",
		"payload": map[string]any{
			"message": "Maintenance at 02:00 UTC",
		},
	}, adminHeaders)
	if bcRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for broadcast, got %d", bcRec.Code)
	}

	// Verify Ably broker received expected events
	if len(broker.events) < 4 {
		t.Fatalf("expected at least 4 ably events, got %d", len(broker.events))
	}

	// 7. Rotate API key invalidates old key
	rotRec := doReq(t, srv.Handler(), http.MethodPost, "/api/v1/sites/"+created.ID+"/rotate-key", nil, adminHeaders)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for key rotation, got %d", rotRec.Code)
	}
	oldRec := doReq(t, srv.Handler(), http.MethodGet, "/api/v1/agent/config", nil, siteHeaders)
	if oldRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old site key to return 401, got %d", oldRec.Code)
	}
}
