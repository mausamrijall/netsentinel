package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"netsentinel/internal/collector"
)

// AgentClient implements collector.SnapshotClient by POSTing to the server's
// ingest endpoint. It is the only outbound HTTP caller the agent needs.
type AgentClient struct {
	serverURL  string
	apiKey     string
	httpClient *http.Client
}

// NewAgentClient creates a client pointed at serverURL.
func NewAgentClient(serverURL, apiKey string, timeout time.Duration) *AgentClient {
	return &AgentClient{
		serverURL: serverURL,
		apiKey:    apiKey,
		httpClient: &http.Client{Timeout: timeout},
	}
}

// SubmitTelemetry satisfies collector.SnapshotClient.
func (c *AgentClient) SubmitTelemetry(ctx context.Context, agentID string, snap *collector.SocketSnapshot) error {
	sockJSON, err := json.Marshal(snap.Sockets)
	if err != nil {
		return fmt.Errorf("marshal sockets: %w", err)
	}
	procJSON, err := json.Marshal(snap.Processes)
	if err != nil {
		return fmt.Errorf("marshal processes: %w", err)
	}

	req := IngestRequest{
		AgentID:    agentID,
		HostID:     snap.HostID,
		SequenceNo: int64(snap.SequenceNo),
		Timestamp:  snap.Timestamp,
		Hash:       snap.Hash,
		Sockets:    json.RawMessage(sockJSON),
		Processes:  json.RawMessage(procJSON),
	}

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.serverURL+"/api/v1/snapshots", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("POST snapshot: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("server returned %d", resp.StatusCode)
	}
	return nil
}
