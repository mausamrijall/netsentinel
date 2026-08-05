package telemetry

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newTestGateway returns a server with a valid bearer token for the auth
// middleware. repo is nil: the export-download path never touches the database.
func newTestGateway(t *testing.T) (*HTTPServer, string) {
	t.Helper()

	am := NewAuthManager()
	token, err := am.CreateToken("agent-1", time.Hour)
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	return NewHTTPServer("127.0.0.1:0", nil, am), token
}

func doDownload(t *testing.T, hs *HTTPServer, token, target string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	hs.router.ServeHTTP(rec, req)
	return rec
}

// TestDownloadExportRejectsTraversal pins the path-traversal fix. Both the id
// and the format segment are concatenated into a filesystem path, and
// filepath.Join resolves "..", so unvalidated input served arbitrary readable
// files: format="/../../../../etc/passwd" resolved to /etc/passwd exactly.
func TestDownloadExportRejectsTraversal(t *testing.T) {
	hs, token := newTestGateway(t)

	// A real file outside the export directory, to prove it stays unreachable.
	secret := filepath.Join(t.TempDir(), "secret.pdf")
	if err := os.WriteFile(secret, []byte("%PDF-1.4 classified"), 0600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cases := []struct {
		name   string
		target string
	}{
		{"traversal via format", "/api/v1/exports/report-1/download?format=/../../../../etc/passwd"},
		{"traversal via id", "/api/v1/exports/..%2F..%2F..%2F..%2Fetc%2Fpasswd/download"},
		{"absolute path in format", "/api/v1/exports/report-1/download?format=" + secret},
		{"unknown format", "/api/v1/exports/report-1/download?format=exe"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doDownload(t, hs, token, tc.target)

			if rec.Code == http.StatusOK {
				t.Fatalf("served a file for %q; body=%q", tc.target, rec.Body.String())
			}
			if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want 400 or 404", rec.Code)
			}
		})
	}
}

// TestDownloadExportServesLegitimateFile confirms the validation did not break
// the normal path.
func TestDownloadExportServesLegitimateFile(t *testing.T) {
	hs, token := newTestGateway(t)

	outputDir := "/tmp/netsentinel-reports"
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(outputDir, "gateway-test-export.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4 report"), 0600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	t.Cleanup(func() { os.Remove(path) })

	rec := doDownload(t, hs, token, "/api/v1/exports/gateway-test-export/download?format=pdf")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "%PDF-1.4 report" {
		t.Errorf("body = %q, want the fixture contents", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type = %q, want application/pdf", ct)
	}
}

// TestExportRoutesRequireAuth guards the middleware on the export surface.
func TestExportRoutesRequireAuth(t *testing.T) {
	hs, _ := newTestGateway(t)

	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/reports/generate"},
		{http.MethodGet, "/api/v1/reports/some-id"},
		{http.MethodPost, "/api/v1/exports/json"},
		{http.MethodPost, "/api/v1/exports/csv"},
		{http.MethodGet, "/api/v1/exports/some-id/download"},
	}

	for _, rt := range routes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			hs.router.ServeHTTP(rec, httptest.NewRequest(rt.method, rt.path, nil))

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401 without a token", rec.Code)
			}
		})
	}
}
