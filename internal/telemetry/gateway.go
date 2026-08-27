package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/websocket"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"netsentinel/internal/db"
	"netsentinel/internal/report"
)

// HTTPServer provides REST API and WebSocket endpoints
type HTTPServer struct {
	router      *chi.Mux
	repo        *db.Repository
	authMgr     *AuthManager
	addr        string
	broadcaster *AlertBroadcaster
	srv         *http.Server
	mu          sync.RWMutex
}

// AlertBroadcaster manages real-time WebSocket connections
type AlertBroadcaster struct {
	clients    map[*alertClient]bool
	broadcast  chan interface{}
	register   chan *alertClient
	unregister chan *alertClient
	mu         sync.RWMutex
}

type alertClient struct {
	conn *websocket.Conn
	send chan interface{}
	done chan struct{}
}

// Response envelopes
type SuccessResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message,omitempty"`
}

type ErrorResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Code    int    `json:"code"`
}

// API response types
type HostInfo struct {
	AgentID        string    `json:"agent_id"`
	Hostname       string    `json:"hostname"`
	Status         string    `json:"status"`
	LastSeen       time.Time `json:"last_seen"`
	SocketsCount   int       `json:"sockets_count"`
	ProcessCount   int       `json:"process_count"`
	AnomaliesCount int       `json:"anomalies_count"`
}

type SnapshotResponse struct {
	ID             uint      `json:"id"`
	HostID         string    `json:"host_id"`
	SequenceNo     int64     `json:"sequence_no"`
	Timestamp      time.Time `json:"timestamp"`
	SnapshotHash   string    `json:"snapshot_hash"`
	SocketsCount   int       `json:"sockets_count"`
	ProcessesCount int       `json:"processes_count"`
	CreatedAt      time.Time `json:"created_at"`
}

// The snapshot endpoints used to write db.SnapshotRecord straight to the wire.
// That struct has no json tags, so it serialized as PascalCase and also exposed
// the joined AgentNode (including its APIKey).
func newSnapshotResponse(r db.SnapshotRecord) SnapshotResponse {
	return SnapshotResponse{
		ID:             r.ID,
		HostID:         r.HostID,
		SequenceNo:     r.SequenceNo,
		Timestamp:      r.Timestamp,
		SnapshotHash:   r.SnapshotHash,
		SocketsCount:   r.SocketsCount,
		ProcessesCount: r.ProcessesCount,
		CreatedAt:      r.CreatedAt,
	}
}

type AnomalyResponse struct {
	ID              uint      `json:"id"`
	Type            string    `json:"type"`
	Severity        string    `json:"severity"`
	Confidence      float64   `json:"confidence"`
	Port            int       `json:"port"`
	ProcessName     string    `json:"process_name"`
	ProcessUser     string    `json:"process_user"`
	HostID          string    `json:"host_id"`
	FirstSeen       time.Time `json:"first_seen"`
	OccurrenceCount int       `json:"occurrence_count"`
	Resolved        bool      `json:"resolved"`
}

// NewHTTPServer creates a new REST API server
func NewHTTPServer(addr string, repo *db.Repository, authMgr *AuthManager) *HTTPServer {
	hs := &HTTPServer{
		router:      chi.NewRouter(),
		repo:        repo,
		authMgr:     authMgr,
		addr:        addr,
		broadcaster: NewAlertBroadcaster(),
	}

	hs.setupRoutes()
	return hs
}

// setupRoutes configures all HTTP endpoints
func (hs *HTTPServer) setupRoutes() {
	hs.router.Use(middleware.Logger)
	hs.router.Use(middleware.Recoverer)

	// Health check (no auth)
	hs.router.Get("/health", hs.handleHealth)

	// Token exchange for the dashboard. The dashboard only holds the agent API
	// key (from .env.local); this endpoint mints a short-lived token so the key
	// is not embedded in every REST/WS request. Must be registered outside the
	// auth-protected route group.
	hs.router.Post("/api/v1/auth", hs.handleAuthLogin)

	// API routes with authentication
	hs.router.Route("/api/v1", func(r chi.Router) {
		r.Use(hs.authMiddleware)

		// Node/Host endpoints
		r.Get("/nodes", hs.handleGetNodes)
		r.Get("/nodes/{host_id}", hs.handleGetNode)

		// Snapshot endpoints
		r.Get("/snapshots/{host_id}", hs.handleGetSnapshots)
		r.Get("/snapshots/{host_id}/{seq_no}", hs.handleGetSnapshot)
		r.Post("/snapshots", hs.handleIngestSnapshot)

		// Anomaly endpoints
		r.Get("/anomalies", hs.handleGetAnomalies)
		r.Get("/anomalies/{id}", hs.handleGetAnomaly)
		r.Post("/anomalies/{id}/resolve", hs.handleResolveAnomaly)

		// Allowlist endpoints
		r.Get("/allowlist", hs.handleGetAllowlist)
		r.Post("/allowlist", hs.handleAddAllowlist)

		// Report and export endpoints (CRITICAL FIX: Bug 1.2 - missing endpoints)
		r.Post("/reports/generate", hs.handleGenerateReport)
		r.Get("/reports/{report_id}", hs.handleGetReport)
		r.Post("/exports/json", hs.handleExportJSON)
		r.Post("/exports/csv", hs.handleExportCSV)
		r.Get("/exports/{id}/download", hs.handleDownloadExport)
	})

	// WebSocket for real-time alerts
	hs.router.Get("/ws/alerts", hs.handleWebSocket)
}

// Start starts the HTTP server and broadcaster
func (hs *HTTPServer) Start() error {
	go hs.broadcaster.run()

	hs.mu.Lock()
	hs.srv = &http.Server{Addr: hs.addr, Handler: hs.router}
	srv := hs.srv
	hs.mu.Unlock()

	log.Printf("starting HTTP server on %s\n", hs.addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Close gracefully shuts down the server
func (hs *HTTPServer) Close() error {
	hs.broadcaster.stop()

	hs.mu.RLock()
	srv := hs.srv
	hs.mu.RUnlock()
	if srv == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// Middleware

func (hs *HTTPServer) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agentID, err := hs.authenticateAgentID(r)
		if err != nil {
			hs.writeError(w, http.StatusUnauthorized, err.Error(), 401)
			return
		}

		// Store agent ID in context for later use
		ctx := context.WithValue(r.Context(), "agent_id", agentID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// authenticateAgentID resolves the caller's identity from either a valid token
// or a registered agent API key. Agents send their API key as a Bearer header;
// the dashboard and CLI send a token minted by /api/v1/auth.
func (hs *HTTPServer) authenticateAgentID(r *http.Request) (string, error) {
	credential := r.Header.Get("Authorization")
	if credential == "" {
		credential = r.URL.Query().Get("token")
	}

	// Remove "Bearer " prefix if present
	if len(credential) > 7 && credential[:7] == "Bearer " {
		credential = credential[7:]
	}

	if credential == "" {
		return "", fmt.Errorf("missing authentication token")
	}

	if agentID, err := hs.authMgr.ValidateToken(credential); err == nil {
		return agentID, nil
	}

	if agentID, err := hs.authMgr.AuthenticateKey(credential); err == nil {
		return agentID, nil
	}

	return "", fmt.Errorf("invalid or expired token")
}

// Handlers

func (hs *HTTPServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(SuccessResponse{
		Success: true,
		Message: "server healthy",
	})
}

// AuthLoginRequest is the payload for POST /api/v1/auth.
type AuthLoginRequest struct {
	AgentID string `json:"agent_id"`
	APIKey  string `json:"api_key"`
}

// handleAuthLogin exchanges an agent's API key for a short-lived token. The
// dashboard calls this once at startup and keeps the token in localStorage.
func (hs *HTTPServer) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req AuthLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		hs.writeError(w, http.StatusBadRequest, "invalid JSON body", 400)
		return
	}
	if req.AgentID == "" || req.APIKey == "" {
		hs.writeError(w, http.StatusBadRequest, "agent_id and api_key required", 400)
		return
	}

	if err := hs.authMgr.AuthenticateAgent(req.AgentID, req.APIKey); err != nil {
		hs.writeError(w, http.StatusUnauthorized, "invalid credentials", 401)
		return
	}

	token, err := hs.authMgr.CreateToken(req.AgentID, 1*time.Hour)
	if err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("could not create token: %v", err), 500)
		return
	}

	hs.writeSuccess(w, map[string]interface{}{
		"token":      token,
		"expires_at": time.Now().Add(1 * time.Hour).Unix(),
	})
}

func (hs *HTTPServer) handleGetNodes(w http.ResponseWriter, r *http.Request) {
	var agents []db.AgentNode
	if err := hs.repo.DB().Find(&agents).Error; err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	hosts := make([]HostInfo, 0, len(agents))
	for _, agent := range agents {
		// Get latest snapshot for this agent. Snapshots are stored under the
		// agent's host_id (machine hostname), not the license company ID.
		snapshot, _ := hs.repo.GetLatestSnapshot(agent.Hostname)
		sockCount := 0
		procCount := 0
		if snapshot != nil {
			sockCount = snapshot.SocketsCount
			procCount = snapshot.ProcessesCount
		}

		hosts = append(hosts, HostInfo{
			AgentID:        agent.AgentID,
			Hostname:       agent.Hostname,
			Status:         agent.Status,
			LastSeen:       agent.LastSeen,
			SocketsCount:   sockCount,
			ProcessCount:   procCount,
			AnomaliesCount: hs.unresolvedAnomalyCount(agent.Hostname),
		})
	}

	hs.writeSuccess(w, hosts)
}

func (hs *HTTPServer) handleGetNode(w http.ResponseWriter, r *http.Request) {
	hostID := chi.URLParam(r, "host_id")

	var agent db.AgentNode
	if err := hs.repo.DB().Where("agent_id = ?", hostID).First(&agent).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			hs.writeError(w, http.StatusNotFound, "host not found", 404)
			return
		}
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	snapshot, _ := hs.repo.GetLatestSnapshot(agent.AgentID)
	sockCount := 0
	procCount := 0
	if snapshot != nil {
		sockCount = snapshot.SocketsCount
		procCount = snapshot.ProcessesCount
	}

	host := HostInfo{
		AgentID:        agent.AgentID,
		Hostname:       agent.Hostname,
		Status:         agent.Status,
		LastSeen:       agent.LastSeen,
		SocketsCount:   sockCount,
		ProcessCount:   procCount,
		AnomaliesCount: hs.unresolvedAnomalyCount(agent.AgentID),
	}

	hs.writeSuccess(w, host)
}

func (hs *HTTPServer) unresolvedAnomalyCount(hostID string) int {
	var count int64
	if err := hs.repo.DB().Model(&db.AnomalyRecord{}).
		Where("host_id = ? AND resolved = ?", hostID, false).
		Count(&count).Error; err != nil {
		return 0
	}
	return int(count)
}

func (hs *HTTPServer) handleGetSnapshots(w http.ResponseWriter, r *http.Request) {
	hostID := chi.URLParam(r, "host_id")
	limit := 10

	var snapshots []db.SnapshotRecord
	if err := hs.repo.DB().Where("host_id = ?", hostID).
		Order("created_at DESC").
		Limit(limit).
		Find(&snapshots).Error; err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	responses := make([]SnapshotResponse, 0, len(snapshots))
	for _, s := range snapshots {
		responses = append(responses, newSnapshotResponse(s))
	}

	hs.writeSuccess(w, responses)
}

func (hs *HTTPServer) handleGetSnapshot(w http.ResponseWriter, r *http.Request) {
	hostID := chi.URLParam(r, "host_id")
	seqNo := chi.URLParam(r, "seq_no")

	var snapshot db.SnapshotRecord
	if err := hs.repo.DB().Where("host_id = ? AND sequence_no = ?", hostID, seqNo).
		First(&snapshot).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			hs.writeError(w, http.StatusNotFound, "snapshot not found", 404)
			return
		}
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	hs.writeSuccess(w, newSnapshotResponse(snapshot))
}

func (hs *HTTPServer) handleGetAnomalies(w http.ResponseWriter, r *http.Request) {
	hostID := r.URL.Query().Get("host_id")
	unresolvedOnly := r.URL.Query().Get("unresolved") == "true"
	limit := 100

	query := hs.repo.DB().Where("1=1")
	if hostID != "" {
		query = query.Where("host_id = ?", hostID)
	}
	if unresolvedOnly {
		query = query.Where("resolved = ?", false)
	}

	var anomalies []db.AnomalyRecord
	if err := query.Order("created_at DESC").Limit(limit).Find(&anomalies).Error; err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	// Convert to API response format
	responses := make([]AnomalyResponse, 0, len(anomalies))
	for _, a := range anomalies {
		responses = append(responses, AnomalyResponse{
			ID:              a.ID,
			Type:            a.AnomalyType,
			Severity:        a.Severity,
			Confidence:      a.Confidence,
			Port:            a.Port,
			ProcessName:     a.ProcessName,
			ProcessUser:     a.ProcessUser,
			HostID:          a.HostID,
			FirstSeen:       a.FirstSeen,
			OccurrenceCount: a.OccurrenceCount,
			Resolved:        a.Resolved,
		})
	}

	hs.writeSuccess(w, responses)
}

func (hs *HTTPServer) handleGetAnomaly(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var anomaly db.AnomalyRecord
	if err := hs.repo.DB().Where("id = ?", id).First(&anomaly).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			hs.writeError(w, http.StatusNotFound, "anomaly not found", 404)
			return
		}
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	response := AnomalyResponse{
		ID:              anomaly.ID,
		Type:            anomaly.AnomalyType,
		Severity:        anomaly.Severity,
		Confidence:      anomaly.Confidence,
		Port:            anomaly.Port,
		ProcessName:     anomaly.ProcessName,
		ProcessUser:     anomaly.ProcessUser,
		HostID:          anomaly.HostID,
		FirstSeen:       anomaly.FirstSeen,
		OccurrenceCount: anomaly.OccurrenceCount,
		Resolved:        anomaly.Resolved,
	}

	hs.writeSuccess(w, response)
}

func (hs *HTTPServer) handleResolveAnomaly(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		hs.writeError(w, http.StatusBadRequest, "anomaly id must be a positive integer", 400)
		return
	}

	if err := hs.repo.ResolveAnomaly(uint(id)); err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to resolve anomaly: %v", err), 500)
		return
	}

	hs.writeSuccess(w, map[string]string{"status": "resolved"})
}

func (hs *HTTPServer) handleGetAllowlist(w http.ResponseWriter, r *http.Request) {
	var rules []db.AllowlistRule
	if err := hs.repo.DB().Find(&rules).Error; err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	hs.writeSuccess(w, rules)
}

func (hs *HTTPServer) handleAddAllowlist(w http.ResponseWriter, r *http.Request) {
	var rule db.AllowlistRule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		hs.writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request: %v", err), 400)
		return
	}

	if err := hs.repo.DB().Create(&rule).Error; err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	hs.writeSuccess(w, rule)
}

// Report and Export Handlers (CRITICAL FIX: Bug 1.2 - implement missing endpoints)

func (hs *HTTPServer) handleGenerateReport(w http.ResponseWriter, r *http.Request) {
	hostID := r.URL.Query().Get("host_id")

	// If no host_id, get the first agent
	if hostID == "" {
		var agent db.AgentNode
		if err := hs.repo.DB().First(&agent).Error; err != nil {
			hs.writeError(w, http.StatusNotFound, "no agents found in database", 404)
			return
		}
		hostID = agent.AgentID
	}

	auditReport, err := report.NewAuditReport(hs.repo.DB(), hostID)
	if err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to generate report: %v", err), 500)
		return
	}

	reportID := fmt.Sprintf("report-%s-%d", hostID, time.Now().Unix())
	outputDir := "/tmp/netsentinel-reports"
	os.MkdirAll(outputDir, 0755)

	pdfPath := filepath.Join(outputDir, reportID+".pdf")
	if err := auditReport.GeneratePDF(pdfPath); err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to generate PDF: %v", err), 500)
		return
	}

	// Verify the PDF was created
	if _, err := os.Stat(pdfPath); err != nil {
		hs.writeError(w, http.StatusInternalServerError, "PDF file was not created on disk", 500)
		return
	}

	hs.writeSuccess(w, map[string]string{
		"report_id": reportID,
		"status":    "generated",
		"path":      pdfPath,
		"format":    "pdf",
		"message":   fmt.Sprintf("PDF report generated at %s", pdfPath),
	})
}

func (hs *HTTPServer) handleGetReport(w http.ResponseWriter, r *http.Request) {
	reportID := chi.URLParam(r, "report_id")

	outputDir := "/tmp/netsentinel-reports"
	pdfPath := filepath.Join(outputDir, reportID+".pdf")

	if _, err := os.Stat(pdfPath); err != nil {
		hs.writeError(w, http.StatusNotFound, "report not found", 404)
		return
	}

	hs.writeSuccess(w, map[string]string{
		"report_id": reportID,
		"status":    "ready",
		"path":      pdfPath,
	})
}

func (hs *HTTPServer) handleExportJSON(w http.ResponseWriter, r *http.Request) {
	hostID := r.URL.Query().Get("host_id")

	// If no host_id, get the first agent
	if hostID == "" {
		var agent db.AgentNode
		if err := hs.repo.DB().First(&agent).Error; err != nil {
			hs.writeError(w, http.StatusNotFound, "no agents found in database", 404)
			return
		}
		hostID = agent.AgentID
	}

	auditReport, err := report.NewAuditReport(hs.repo.DB(), hostID)
	if err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to generate report: %v", err), 500)
		return
	}

	jsonData, err := auditReport.GenerateJSON()
	if err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to marshal JSON: %v", err), 500)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=report-%s.json", hostID))
	w.WriteHeader(http.StatusOK)
	w.Write(jsonData)
}

func (hs *HTTPServer) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	hostID := r.URL.Query().Get("host_id")
	if hostID == "" {
		// If no host_id specified, export all snapshots (fallback)
		var allSnapshots []db.SnapshotRecord
		if err := hs.repo.DB().Order("created_at DESC").Limit(100).Find(&allSnapshots).Error; err != nil {
			hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
			return
		}

		if len(allSnapshots) == 0 {
			hs.writeError(w, http.StatusNotFound, "no snapshots found in database", 404)
			return
		}

		// Export the latest snapshot
		csv := allSnapshots[0].ExportAsCSV()
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment; filename=snapshot-latest.csv")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(csv))
		return
	}

	var snapshot db.SnapshotRecord
	if err := hs.repo.DB().Where("host_id = ?", hostID).
		Order("created_at DESC").
		First(&snapshot).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			hs.writeError(w, http.StatusNotFound, fmt.Sprintf("no snapshots found for host: %s", hostID), 404)
			return
		}
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	csv := snapshot.ExportAsCSV()

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=snapshot-%s.csv", hostID))
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(csv))
}

func (hs *HTTPServer) handleDownloadExport(w http.ResponseWriter, r *http.Request) {
	exportID := chi.URLParam(r, "id")
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "pdf"
	}

	// Both segments land in a filesystem path, and filepath.Join resolves "..",
	// so unvalidated input here would serve any file the process can read.
	mimeTypes := map[string]string{
		"pdf":  "application/pdf",
		"csv":  "text/csv",
		"json": "application/json",
	}
	mimeType, ok := mimeTypes[format]
	if !ok {
		hs.writeError(w, http.StatusBadRequest, "format must be one of: pdf, csv, json", 400)
		return
	}
	if exportID == "" || exportID != filepath.Base(exportID) || strings.ContainsAny(exportID, `/\`) {
		hs.writeError(w, http.StatusBadRequest, "invalid export id", 400)
		return
	}

	outputDir := "/tmp/netsentinel-reports"
	filePath := filepath.Join(outputDir, exportID+"."+format)

	if _, err := os.Stat(filePath); err != nil {
		hs.writeError(w, http.StatusNotFound, "export file not found", 404)
		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to open file: %v", err), 500)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.%s", exportID, format))
	w.WriteHeader(http.StatusOK)
	io.Copy(w, file)
}

func (hs *HTTPServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Validate the caller using the same token-or-API-key logic as the REST
	// middleware. The dashboard passes the API key or a token in the query
	// string because WebSocket URLs cannot carry Authorization headers.
	if _, err := hs.authenticateAgentID(r); err != nil {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}

	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			// In production, validate origin against whitelist
			return true
		},
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade error: %v", err)
		return
	}

	client := &alertClient{
		conn: conn,
		send: make(chan interface{}, 10),
		done: make(chan struct{}),
	}

	hs.broadcaster.register <- client

	// Read messages (client -> server) in a goroutine
	go func() {
		defer func() {
			hs.broadcaster.unregister <- client
			conn.Close()
		}()

		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		for {
			var msg interface{}
			err := conn.ReadJSON(&msg)
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					log.Printf("websocket error: %v", err)
				}
				return
			}
		}
	}()

	// Write messages (server -> client) in a goroutine
	go func() {
		defer conn.Close()

		for {
			select {
			case msg := <-client.send:
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteJSON(msg); err != nil {
					return
				}
			case <-client.done:
				return
			}
		}
	}()
}

// BroadcastAnomaly sends an anomaly to all connected WebSocket clients.
//
// The send is non-blocking: this runs on the telemetry ingestion path, and the
// broadcast channel is only drained once Start has run. Dropping an alert is
// preferable to stalling snapshot processing, and matches how run() treats a
// client whose send buffer is full.
func (hs *HTTPServer) BroadcastAnomaly(anomaly *db.AnomalyRecord) {
	response := AnomalyResponse{
		ID:              anomaly.ID,
		Type:            anomaly.AnomalyType,
		Severity:        anomaly.Severity,
		Confidence:      anomaly.Confidence,
		Port:            anomaly.Port,
		ProcessName:     anomaly.ProcessName,
		ProcessUser:     anomaly.ProcessUser,
		HostID:          anomaly.HostID,
		FirstSeen:       anomaly.FirstSeen,
		OccurrenceCount: anomaly.OccurrenceCount,
		Resolved:        anomaly.Resolved,
	}

	select {
	case hs.broadcaster.broadcast <- response:
	default:
	}
}

// Response helpers

func (hs *HTTPServer) writeSuccess(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(SuccessResponse{
		Success: true,
		Data:    data,
	})
}

func (hs *HTTPServer) writeError(w http.ResponseWriter, status int, message string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(ErrorResponse{
		Success: false,
		Error:   message,
		Code:    code,
	})
}

// AlertBroadcaster implementation

func NewAlertBroadcaster() *AlertBroadcaster {
	return &AlertBroadcaster{
		clients:    make(map[*alertClient]bool),
		broadcast:  make(chan interface{}, 100),
		register:   make(chan *alertClient),
		unregister: make(chan *alertClient),
	}
}

func (ab *AlertBroadcaster) run() {
	for {
		select {
		case client := <-ab.register:
			ab.mu.Lock()
			ab.clients[client] = true
			ab.mu.Unlock()

		case client := <-ab.unregister:
			ab.mu.Lock()
			delete(ab.clients, client)
			ab.mu.Unlock()
			close(client.done)

		case msg := <-ab.broadcast:
			ab.mu.RLock()
			for client := range ab.clients {
				select {
				case client.send <- msg:
				default:
					// Client's send channel full; skip this message
				}
			}
			ab.mu.RUnlock()
		}
	}
}

func (ab *AlertBroadcaster) stop() {
	ab.mu.Lock()
	defer ab.mu.Unlock()

	for client := range ab.clients {
		delete(ab.clients, client)
		close(client.done)
	}
}

// IngestRequest is the payload sent by the agent on each collection cycle.
type IngestRequest struct {
	AgentID    string          `json:"agent_id"`
	HostID     string          `json:"host_id"`
	SequenceNo int64           `json:"sequence_no"`
	Timestamp  int64           `json:"timestamp"`
	Hash       string          `json:"hash"`
	Sockets    json.RawMessage `json:"sockets"`
	Processes  json.RawMessage `json:"processes"`
}

// handleIngestSnapshot accepts POST /api/v1/snapshots from agents.
func (hs *HTTPServer) handleIngestSnapshot(w http.ResponseWriter, r *http.Request) {
	var req IngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		hs.writeError(w, http.StatusBadRequest, "invalid JSON body", 400)
		return
	}
	if req.AgentID == "" || req.HostID == "" {
		hs.writeError(w, http.StatusBadRequest, "agent_id and host_id required", 400)
		return
	}

	agent := &db.AgentNode{
		AgentID:  req.AgentID,
		Hostname: req.HostID,
		Status:   "active",
		LastSeen: time.Now(),
	}
	if err := hs.repo.CreateOrUpdateAgent(agent); err != nil {
		hs.writeError(w, http.StatusInternalServerError, "could not register agent", 500)
		return
	}

	rec := db.SnapshotRecord{
		AgentNodeID:    agent.ID,
		HostID:         req.HostID,
		SequenceNo:     req.SequenceNo,
		Timestamp:      time.Unix(0, req.Timestamp),
		SnapshotHash:   req.Hash,
		SocketsCount:   countJSONArray(req.Sockets),
		ProcessesCount: countJSONArray(req.Processes),
		Data:           datatypes.JSON(req.Sockets),
	}
	if err := hs.repo.BatchInsertSnapshots([]db.SnapshotRecord{rec}, 1); err != nil {
		hs.writeError(w, http.StatusInternalServerError, "snapshot storage failed", 500)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(SuccessResponse{Message: "snapshot accepted"})
}

// countJSONArray returns the number of elements in a JSON array payload, or
// the number of keys when the payload is an object (processes arrive as a
// PID->info map). A missing or malformed payload counts as zero so bad ingest
// requests never fail the snapshot write.
func countJSONArray(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err == nil {
		return len(items)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err == nil {
		return len(obj)
	}
	return 0
}
