package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"

	"netsentinel/internal/db"
)

// HTTPServer provides REST API and WebSocket endpoints
type HTTPServer struct {
	router    *chi.Mux
	repo      *db.Repository
	authMgr   *AuthManager
	addr      string
	broadcaster *AlertBroadcaster
	mu        sync.RWMutex
}

// AlertBroadcaster manages real-time WebSocket connections
type AlertBroadcaster struct {
	clients   map[*alertClient]bool
	broadcast chan interface{}
	register  chan *alertClient
	unregister chan *alertClient
	mu        sync.RWMutex
}

type alertClient struct {
	conn   *websocket.Conn
	send   chan interface{}
	done   chan struct{}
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
	AgentID      string    `json:"agent_id"`
	Hostname     string    `json:"hostname"`
	Status       string    `json:"status"`
	LastSeen     time.Time `json:"last_seen"`
	SocketsCount int       `json:"sockets_count"`
	ProcessCount int       `json:"process_count"`
}

type AnomalyResponse struct {
	ID             uint      `json:"id"`
	Type           string    `json:"type"`
	Severity       string    `json:"severity"`
	Confidence     float64   `json:"confidence"`
	Port           int       `json:"port"`
	ProcessName    string    `json:"process_name"`
	ProcessUser    string    `json:"process_user"`
	HostID         string    `json:"host_id"`
	FirstSeen      time.Time `json:"first_seen"`
	OccurrenceCount int      `json:"occurrence_count"`
	Resolved       bool      `json:"resolved"`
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

	// API routes with authentication
	hs.router.Route("/api/v1", func(r chi.Router) {
		r.Use(hs.authMiddleware)

		// Node/Host endpoints
		r.Get("/nodes", hs.handleGetNodes)
		r.Get("/nodes/{host_id}", hs.handleGetNode)

		// Snapshot endpoints
		r.Get("/snapshots/{host_id}", hs.handleGetSnapshots)
		r.Get("/snapshots/{host_id}/{seq_no}", hs.handleGetSnapshot)

		// Anomaly endpoints
		r.Get("/anomalies", hs.handleGetAnomalies)
		r.Get("/anomalies/{id}", hs.handleGetAnomaly)
		r.Post("/anomalies/{id}/resolve", hs.handleResolveAnomaly)

		// Allowlist endpoints
		r.Get("/allowlist", hs.handleGetAllowlist)
		r.Post("/allowlist", hs.handleAddAllowlist)
	})

	// WebSocket for real-time alerts
	hs.router.Get("/ws/alerts", hs.handleWebSocket)
}

// Start starts the HTTP server and broadcaster
func (hs *HTTPServer) Start() error {
	go hs.broadcaster.run()

	log.Printf("starting HTTP server on %s\n", hs.addr)
	return http.ListenAndServe(hs.addr, hs.router)
}

// Close gracefully shuts down the server
func (hs *HTTPServer) Close() error {
	hs.broadcaster.stop()
	return nil
}

// Middleware

func (hs *HTTPServer) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("Authorization")
		if token == "" {
			token = r.URL.Query().Get("token")
		}

		// Remove "Bearer " prefix if present
		if len(token) > 7 && token[:7] == "Bearer " {
			token = token[7:]
		}

		if token == "" {
			hs.writeError(w, http.StatusUnauthorized, "missing authentication token", 401)
			return
		}

		agentID, err := hs.authMgr.ValidateToken(token)
		if err != nil {
			hs.writeError(w, http.StatusUnauthorized, "invalid or expired token", 401)
			return
		}

		// Store agent ID in context for later use
		ctx := context.WithValue(r.Context(), "agent_id", agentID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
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

func (hs *HTTPServer) handleGetNodes(w http.ResponseWriter, r *http.Request) {
	var agents []db.AgentNode
	if err := hs.repo.db.Find(&agents).Error; err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	hosts := make([]HostInfo, 0, len(agents))
	for _, agent := range agents {
		// Get latest snapshot for this agent
		snapshot, _ := hs.repo.GetLatestSnapshot(agent.AgentID)
		sockCount := 0
		procCount := 0
		if snapshot != nil {
			sockCount = snapshot.SocketsCount
			procCount = snapshot.ProcessesCount
		}

		hosts = append(hosts, HostInfo{
			AgentID:      agent.AgentID,
			Hostname:     agent.Hostname,
			Status:       agent.Status,
			LastSeen:     agent.LastSeen,
			SocketsCount: sockCount,
			ProcessCount: procCount,
		})
	}

	hs.writeSuccess(w, hosts)
}

func (hs *HTTPServer) handleGetNode(w http.ResponseWriter, r *http.Request) {
	hostID := chi.URLParam(r, "host_id")

	var agent db.AgentNode
	if err := hs.repo.db.Where("agent_id = ?", hostID).First(&agent).Error; err != nil {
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
		AgentID:      agent.AgentID,
		Hostname:     agent.Hostname,
		Status:       agent.Status,
		LastSeen:     agent.LastSeen,
		SocketsCount: sockCount,
		ProcessCount: procCount,
	}

	hs.writeSuccess(w, host)
}

func (hs *HTTPServer) handleGetSnapshots(w http.ResponseWriter, r *http.Request) {
	hostID := chi.URLParam(r, "host_id")
	limit := 10

	var snapshots []db.SnapshotRecord
	if err := hs.repo.db.Where("host_id = ?", hostID).
		Order("created_at DESC").
		Limit(limit).
		Find(&snapshots).Error; err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	hs.writeSuccess(w, snapshots)
}

func (hs *HTTPServer) handleGetSnapshot(w http.ResponseWriter, r *http.Request) {
	hostID := chi.URLParam(r, "host_id")
	seqNo := chi.URLParam(r, "seq_no")

	var snapshot db.SnapshotRecord
	if err := hs.repo.db.Where("host_id = ? AND sequence_no = ?", hostID, seqNo).
		First(&snapshot).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			hs.writeError(w, http.StatusNotFound, "snapshot not found", 404)
			return
		}
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	hs.writeSuccess(w, snapshot)
}

func (hs *HTTPServer) handleGetAnomalies(w http.ResponseWriter, r *http.Request) {
	hostID := r.URL.Query().Get("host_id")
	unresolvedOnly := r.URL.Query().Get("unresolved") == "true"
	limit := 100

	query := hs.repo.db.Where("1=1")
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
			ID:             a.ID,
			Type:           a.AnomalyType,
			Severity:       a.Severity,
			Confidence:     a.Confidence,
			Port:           a.Port,
			ProcessName:    a.ProcessName,
			ProcessUser:    a.ProcessUser,
			HostID:         a.HostID,
			FirstSeen:      a.FirstSeen,
			OccurrenceCount: a.OccurrenceCount,
			Resolved:       a.Resolved,
		})
	}

	hs.writeSuccess(w, responses)
}

func (hs *HTTPServer) handleGetAnomaly(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var anomaly db.AnomalyRecord
	if err := hs.repo.db.Where("id = ?", id).First(&anomaly).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			hs.writeError(w, http.StatusNotFound, "anomaly not found", 404)
			return
		}
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	response := AnomalyResponse{
		ID:             anomaly.ID,
		Type:           anomaly.AnomalyType,
		Severity:       anomaly.Severity,
		Confidence:     anomaly.Confidence,
		Port:           anomaly.Port,
		ProcessName:    anomaly.ProcessName,
		ProcessUser:    anomaly.ProcessUser,
		HostID:         anomaly.HostID,
		FirstSeen:      anomaly.FirstSeen,
		OccurrenceCount: anomaly.OccurrenceCount,
		Resolved:       anomaly.Resolved,
	}

	hs.writeSuccess(w, response)
}

func (hs *HTTPServer) handleResolveAnomaly(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := hs.repo.ResolveAnomaly(id); err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to resolve anomaly: %v", err), 500)
		return
	}

	hs.writeSuccess(w, map[string]string{"status": "resolved"})
}

func (hs *HTTPServer) handleGetAllowlist(w http.ResponseWriter, r *http.Request) {
	var rules []db.AllowlistRule
	if err := hs.repo.db.Find(&rules).Error; err != nil {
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

	if err := hs.repo.db.Create(&rule).Error; err != nil {
		hs.writeError(w, http.StatusInternalServerError, fmt.Sprintf("database error: %v", err), 500)
		return
	}

	hs.writeSuccess(w, rule)
}

func (hs *HTTPServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Validate authentication token from query params
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Error(w, "missing token", http.StatusUnauthorized)
		return
	}

	_, err := hs.authMgr.ValidateToken(token)
	if err != nil {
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

// BroadcastAnomaly sends an anomaly to all connected WebSocket clients
func (hs *HTTPServer) BroadcastAnomaly(anomaly *db.AnomalyRecord) {
	response := AnomalyResponse{
		ID:             anomaly.ID,
		Type:           anomaly.AnomalyType,
		Severity:       anomaly.Severity,
		Confidence:     anomaly.Confidence,
		Port:           anomaly.Port,
		ProcessName:    anomaly.ProcessName,
		ProcessUser:    anomaly.ProcessUser,
		HostID:         anomaly.HostID,
		FirstSeen:      anomaly.FirstSeen,
		OccurrenceCount: anomaly.OccurrenceCount,
		Resolved:       anomaly.Resolved,
	}
	hs.broadcaster.broadcast <- response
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
		broadcast: make(chan interface{}, 100),
		register:  make(chan *alertClient),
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
