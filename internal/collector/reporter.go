package collector

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"sync"
	"time"
)

// Reporter orchestrates snapshot submission with jitter and exponential backoff
type Reporter struct {
	client               SnapshotClient        // Interface for submitting to telemetry server
	buffer               *RingBuffer           // Local buffer for failed submissions
	reportInterval       time.Duration         // Base reporting interval (e.g., 30s)
	backoffMultiplier    float64               // Exponential backoff multiplier (default 1.5x)
	maxBackoff           time.Duration         // Cap on backoff (default 5 minutes)
	lastReportTime       time.Time
	consecutiveFailures  int
	jitterMax            time.Duration         // Max jitter (default 5 seconds)
	logger               *log.Logger
	mu                   sync.RWMutex
}

// SnapshotClient is the interface for submitting snapshots to telemetry server
type SnapshotClient interface {
	SubmitTelemetry(ctx context.Context, agentID string, snapshot *SocketSnapshot) error
}

// NewReporter creates a new reporter with default backoff/jitter settings
func NewReporter(client SnapshotClient, interval time.Duration) *Reporter {
	return &Reporter{
		client:            client,
		buffer:            NewRingBuffer(2 * 1024 * 1024), // 2MB default
		reportInterval:    interval,
		backoffMultiplier: 1.5,
		maxBackoff:        5 * time.Minute,
		jitterMax:         5 * time.Second,
		lastReportTime:    time.Now(),
		logger:            log.New(os.Stderr, "[reporter] ", log.LstdFlags),
	}
}

// ReportSnapshot submits a snapshot with jitter/backoff and buffering on failure
func (r *Reporter) ReportSnapshot(ctx context.Context, agentID string, snapshot *SocketSnapshot) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Calculate next report delay with jitter and backoff
	nextDelay := r.calculateDelay()

	// Attempt submission with timeout
	submitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	err := r.client.SubmitTelemetry(submitCtx, agentID, snapshot)
	if err != nil {
		// Buffer locally on failure
		r.buffer.Append(snapshot)
		r.consecutiveFailures++

		backoffStr := ""
		if r.consecutiveFailures > 1 {
			backoffStr = fmt.Sprintf(" (backoff: %d consecutive failures)", r.consecutiveFailures)
		}
		r.logger.Printf("submission failed%s: %v, buffered locally (%d/%d snapshots)", backoffStr, err, r.buffer.Count(), r.buffer.Capacity())
		return fmt.Errorf("submit telemetry: %w", err)
	}

	r.consecutiveFailures = 0
	r.lastReportTime = time.Now()

	r.logger.Printf("snapshot submitted successfully (next report in %v)", nextDelay)
	return nil
}

// FlushBuffer returns all buffered snapshots and clears the buffer
func (r *Reporter) FlushBuffer() []*SocketSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()

	snapshots := r.buffer.FetchAll()
	r.buffer.Clear()

	if len(snapshots) > 0 {
		r.logger.Printf("flushed %d buffered snapshots", len(snapshots))
	}

	return snapshots
}

// GetBufferSize returns current buffered snapshot count
func (r *Reporter) GetBufferSize() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.buffer.Count()
}

// calculateDelay computes next report delay with jitter and exponential backoff
func (r *Reporter) calculateDelay() time.Duration {
	// Start with base interval
	delay := r.reportInterval

	// Add jitter: random 0 to jitterMax
	jitter := time.Duration(rand.Intn(int(r.jitterMax))) // nolint:gosec
	delay += jitter

	// Apply exponential backoff for failures
	if r.consecutiveFailures > 0 {
		// backoff = base * multiplier^failures
		backoffMultiplier := math.Pow(r.backoffMultiplier, float64(r.consecutiveFailures))
		backoff := time.Duration(float64(time.Second) * backoffMultiplier)

		// Cap backoff at maxBackoff
		if backoff > r.maxBackoff {
			backoff = r.maxBackoff
		}

		delay = backoff
	}

	return delay
}

// GetNextReportDelay calculates the next report delay without consuming state
func (r *Reporter) GetNextReportDelay() time.Duration {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.calculateDelay()
}

// GetConsecutiveFailures returns current failure count
func (r *Reporter) GetConsecutiveFailures() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.consecutiveFailures
}

// SetBackoffConfig updates backoff multiplier and max backoff
func (r *Reporter) SetBackoffConfig(multiplier float64, maxBackoff time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if multiplier > 1.0 {
		r.backoffMultiplier = multiplier
	}
	if maxBackoff > 0 {
		r.maxBackoff = maxBackoff
	}
}

// SetJitterMax updates maximum jitter value
func (r *Reporter) SetJitterMax(max time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if max > 0 {
		r.jitterMax = max
	}
}
