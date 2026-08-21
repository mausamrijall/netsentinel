package telemetry

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"netsentinel/internal/db"
)

// TestBroadcastAnomalyDoesNotBlockWithoutStart pins the non-blocking send.
// BroadcastAnomaly is called from the telemetry ingestion path, but the
// broadcast channel is only drained once Start runs. A blocking send would
// stall snapshot processing permanently after the buffer filled.
func TestBroadcastAnomalyDoesNotBlockWithoutStart(t *testing.T) {
	hs := &HTTPServer{broadcaster: NewAlertBroadcaster()}
	record := &db.AnomalyRecord{ID: 1, AnomalyType: "unmapped_port", Severity: "high"}

	done := make(chan struct{})
	go func() {
		// Well past the channel's 100-slot buffer.
		for i := 0; i < 500; i++ {
			hs.BroadcastAnomaly(record)
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("BroadcastAnomaly blocked with no reader draining the channel")
	}
}

func TestBroadcastAnomalyDeliversToRunningBroadcaster(t *testing.T) {
	hs := &HTTPServer{broadcaster: NewAlertBroadcaster()}
	hs.BroadcastAnomaly(&db.AnomalyRecord{ID: 7, AnomalyType: "shadow_endpoint", Severity: "critical"})

	select {
	case msg := <-hs.broadcaster.broadcast:
		resp, ok := msg.(AnomalyResponse)
		if !ok {
			t.Fatalf("broadcast carried %T, want AnomalyResponse", msg)
		}
		if resp.ID != 7 {
			t.Errorf("ID = %d, want 7", resp.ID)
		}
		if resp.Type != "shadow_endpoint" {
			t.Errorf("Type = %q, want shadow_endpoint", resp.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("anomaly was dropped despite free buffer capacity")
	}
}

// TestCloseShutsDownListener pins graceful shutdown. Start previously called
// http.ListenAndServe, which retains no server handle, so Close could not stop
// it: Start blocked forever and the port stayed bound. The mgo runner contract
// requires Run to return once its context is cancelled.
func TestCloseShutsDownListener(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	addr := probe.Addr().String()
	probe.Close()

	hs := NewHTTPServer(addr, nil, NewAuthManager())

	started := make(chan error, 1)
	go func() { started <- hs.Start() }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get("http://" + addr + "/health")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became reachable on %s: %v", addr, err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := hs.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	select {
	case err := <-started:
		if err != nil {
			t.Errorf("Start returned %v, want nil after graceful shutdown", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Start did not return after Close: the listener is unshutdownable")
	}

	if resp, err := http.Get("http://" + addr + "/health"); err == nil {
		resp.Body.Close()
		t.Error("server still serving after Close")
	}
}

// TestMiddlewareAcceptsAPIKey verifies agents can authenticate with their API
// key directly (Bearer header), matching how AgentClient submits telemetry.
func TestMiddlewareAcceptsAPIKey(t *testing.T) {
	am := NewAuthManager()
	if err := am.RegisterAgent("agent-1", "secret-key"); err != nil {
		t.Fatalf("RegisterAgent: %v", err)
	}
	hs := NewHTTPServer("127.0.0.1:0", nil, am)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/nodes", nil)
	req.Header.Set("Authorization", "Bearer secret-key")
	rec := httptest.NewRecorder()
	hs.router.ServeHTTP(rec, req)

	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("API key rejected: %s", rec.Body.String())
	}
}

// TestMiddlewareRejectsUnknownKey verifies an unregistered API key is denied.
func TestMiddlewareRejectsUnknownKey(t *testing.T) {
	am := NewAuthManager()
	hs := NewHTTPServer("127.0.0.1:0", nil, am)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/nodes", nil)
	req.Header.Set("Authorization", "Bearer not-registered")
	rec := httptest.NewRecorder()
	hs.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

// TestAuthLoginExchangesAPIKeyForToken verifies POST /api/v1/auth mints a
// token that the middleware then accepts.
func TestAuthLoginExchangesAPIKeyForToken(t *testing.T) {
	am := NewAuthManager()
	if err := am.RegisterAgent("agent-1", "secret-key"); err != nil {
		t.Fatalf("RegisterAgent: %v", err)
	}
	hs := NewHTTPServer("127.0.0.1:0", nil, am)

	body := bytes.NewBufferString(`{"agent_id":"agent-1","api_key":"secret-key"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	hs.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Success bool   `json:"success"`
		Data    struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if resp.Data.Token == "" {
		t.Fatal("expected non-empty token")
	}

	// Minted token must authenticate against a protected route.
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/nodes", nil)
	req2.Header.Set("Authorization", "Bearer "+resp.Data.Token)
	rec2 := httptest.NewRecorder()
	hs.router.ServeHTTP(rec2, req2)
	if rec2.Code == http.StatusUnauthorized {
		t.Fatalf("minted token rejected: %s", rec2.Body.String())
	}
}

// TestAuthLoginRejectsBadCredentials verifies wrong keys are denied.
func TestAuthLoginRejectsBadCredentials(t *testing.T) {
	am := NewAuthManager()
	if err := am.RegisterAgent("agent-1", "secret-key"); err != nil {
		t.Fatalf("RegisterAgent: %v", err)
	}
	hs := NewHTTPServer("127.0.0.1:0", nil, am)

	body := bytes.NewBufferString(`{"agent_id":"agent-1","api_key":"wrong"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	hs.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}
