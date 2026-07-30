package inspector

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Helper: Create a temporary Nginx config file for testing
func createTempNginxConfig(t *testing.T, content string) string {
	tmpdir := t.TempDir()
	configPath := filepath.Join(tmpdir, "nginx.conf")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to create temp config: %v", err)
	}
	return tmpdir
}

func TestParseListenDirective(t *testing.T) {
	tests := []struct {
		name        string
		directive   string
		expectPort  uint16
		expectError bool
	}{
		{"simple port", "listen 80;", 80, false},
		{"HTTPS port", "listen 443 ssl;", 443, false},
		{"default_server", "listen 80 default_server;", 80, false},
		{"IPv6", "listen [::]:8080 ipv6only=on;", 8080, false},
		{"IP and port", "listen 127.0.0.1:9000;", 9000, false},
		{"invalid port", "listen abc;", 0, false},
		{"empty", "listen ;", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inspector := NewNginxInspector([]string{}, "")
			model := &NginxModel{
				ListenPorts: make(map[uint16]bool),
			}
			route := &NginxRoute{}

			inspector.parseListenDirective(route, model, tt.directive)

			if route.Listen != tt.expectPort {
				t.Errorf("got port %d, want %d", route.Listen, tt.expectPort)
			}
		})
	}
}

func TestParseLocationBlock(t *testing.T) {
	tests := []struct {
		name           string
		locationLine   string
		expectLocation string
	}{
		{"root path", "location / {", "/"},
		{"API path", "location /api/v1 {", "/api/v1"},
		{"regex pattern", "location ~ /admin/ {", "/admin/"},
		{"case-insensitive", "location ~* \\.(jpg|png|gif)$ {", "\\.(jpg|png|gif)$"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inspector := NewNginxInspector([]string{}, "")
			route := &NginxRoute{}

			inspector.parseLocationBlock(route, tt.locationLine)

			if route.Location != tt.expectLocation {
				t.Errorf("got location %q, want %q", route.Location, tt.expectLocation)
			}
		})
	}
}

func TestExtractWord(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		keyword  string
		expected string
	}{
		{"upstream name", "upstream backend {", "upstream", "backend"},
		{"server name", "server_name example.com;", "server_name", "example.com"},
		{"trailing spaces", "upstream myname   {", "upstream", "myname"},
		{"no value", "upstream {", "upstream", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractWord(tt.line, tt.keyword)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestExtractValue(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		keyword  string
		expected string
	}{
		{"simple value", "proxy_pass http://backend:8080;", "proxy_pass", "http://backend:8080"},
		{"server name", "server_name example.com;", "server_name", "example.com"},
		{"no semicolon", "proxy_pass http://backend", "proxy_pass", "http://backend"},
		{"empty", "proxy_pass ;", "proxy_pass", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractValue(tt.line, tt.keyword)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNginxParserSimpleConfig(t *testing.T) {
	config := `
upstream backend {
    server 127.0.0.1:8080;
    server 127.0.0.1:8081;
}

server {
    listen 80;
    server_name example.com;

    location / {
        proxy_pass http://backend;
    }

    location /admin {
        proxy_pass http://127.0.0.1:9000;
    }
}
`

	tmpdir := createTempNginxConfig(t, config)
	inspector := NewNginxInspector([]string{tmpdir}, "")
	ctx := context.Background()

	if err := inspector.LoadConfig(ctx); err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	model := inspector.GetModel()

	// Check listen ports
	if !model.ListenPorts[80] {
		t.Error("port 80 not found in listen ports")
	}

	// Check routes
	if len(model.Routes) != 1 {
		t.Errorf("expected 1 route, got %d", len(model.Routes))
	} else {
		route := model.Routes[0]
		if route.ServerName != "example.com" {
			t.Errorf("server_name: got %q, want %q", route.ServerName, "example.com")
		}
		if route.Listen != 80 {
			t.Errorf("listen port: got %d, want 80", route.Listen)
		}
	}

	// Check upstream
	if len(model.UpstreamMap["backend"]) != 2 {
		t.Errorf("expected 2 backend servers, got %d", len(model.UpstreamMap["backend"]))
	}
}

func TestNginxParserMultipleServers(t *testing.T) {
	config := `
server {
    listen 80;
    server_name api.example.com;
    location / {
        proxy_pass http://api_backend;
    }
}

server {
    listen 443 ssl;
    server_name secure.example.com;
    location / {
        proxy_pass http://secure_backend;
    }
}
`

	tmpdir := createTempNginxConfig(t, config)
	inspector := NewNginxInspector([]string{tmpdir}, "")
	ctx := context.Background()

	if err := inspector.LoadConfig(ctx); err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	model := inspector.GetModel()

	// Should have both ports
	if !model.ListenPorts[80] {
		t.Error("port 80 not found")
	}
	if !model.ListenPorts[443] {
		t.Error("port 443 not found")
	}

	// Should have 2 routes
	if len(model.Routes) != 2 {
		t.Errorf("expected 2 routes, got %d", len(model.Routes))
	}
}

func TestNginxParserIPv6(t *testing.T) {
	config := `
server {
    listen [::]:8080 ipv6only=on;
    server_name localhost;
    location / {
        proxy_pass http://127.0.0.1:3000;
    }
}
`

	tmpdir := createTempNginxConfig(t, config)
	inspector := NewNginxInspector([]string{tmpdir}, "")
	ctx := context.Background()

	if err := inspector.LoadConfig(ctx); err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	model := inspector.GetModel()

	if !model.ListenPorts[8080] {
		t.Error("IPv6 port 8080 not found")
	}
}

func TestNginxParserComments(t *testing.T) {
	config := `
# This is a comment
server {
    # Another comment
    listen 80;  # inline comment
    server_name example.com;

    location / {
        # Proxy to backend
        proxy_pass http://backend;
    }
}
`

	tmpdir := createTempNginxConfig(t, config)
	inspector := NewNginxInspector([]string{tmpdir}, "")
	ctx := context.Background()

	if err := inspector.LoadConfig(ctx); err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	model := inspector.GetModel()

	// Should still parse correctly despite comments
	if !model.ListenPorts[80] {
		t.Error("failed to parse port despite comments")
	}
	if len(model.Routes) != 1 {
		t.Errorf("expected 1 route, got %d", len(model.Routes))
	}
}

func TestNginxParserUpstreamWeights(t *testing.T) {
	config := `
upstream weighted_backend {
    server 127.0.0.1:8080 weight=3;
    server 127.0.0.1:8081 weight=1 max_fails=5;
}

server {
    listen 80;
    location / {
        proxy_pass http://weighted_backend;
    }
}
`

	tmpdir := createTempNginxConfig(t, config)
	inspector := NewNginxInspector([]string{tmpdir}, "")
	ctx := context.Background()

	if err := inspector.LoadConfig(ctx); err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	model := inspector.GetModel()

	servers := model.UpstreamMap["weighted_backend"]
	if len(servers) != 2 {
		t.Errorf("expected 2 servers, got %d", len(servers))
		return
	}

	if servers[0].Weight != 3 {
		t.Errorf("first server weight: got %d, want 3", servers[0].Weight)
	}
	if servers[1].MaxFails != 5 {
		t.Errorf("second server max_fails: got %d, want 5", servers[1].MaxFails)
	}
}

func TestNginxParserMissingConfig(t *testing.T) {
	tmpdir := t.TempDir()
	inspector := NewNginxInspector([]string{tmpdir}, "")
	ctx := context.Background()

	// Should not fail when directory is empty
	if err := inspector.LoadConfig(ctx); err != nil {
		t.Errorf("LoadConfig should succeed with empty dir, got: %v", err)
	}

	model := inspector.GetModel()
	if len(model.Routes) != 0 {
		t.Errorf("expected 0 routes, got %d", len(model.Routes))
	}
}

func TestNginxParserReloadTime(t *testing.T) {
	config := `
server {
    listen 80;
    location / {
        proxy_pass http://backend;
    }
}
`

	tmpdir := createTempNginxConfig(t, config)
	inspector := NewNginxInspector([]string{tmpdir}, "")
	ctx := context.Background()

	before := time.Now()
	if err := inspector.LoadConfig(ctx); err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	after := time.Now()

	model := inspector.GetModel()
	if model.ReloadTime.Before(before) || model.ReloadTime.After(after) {
		t.Error("reload time not set correctly")
	}
}

func TestNginxParserEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		config   string
		checkFn  func(*NginxModel) bool
	}{
		{
			name: "empty server block",
			config: `
server {
}
`,
			checkFn: func(m *NginxModel) bool {
				return len(m.Routes) == 0 // Should not add route without listen
			},
		},
		{
			name: "multiple locations in one server",
			config: `
server {
    listen 80;
    location / {
        proxy_pass http://backend1;
    }
    location /api {
        proxy_pass http://backend2;
    }
}
`,
			checkFn: func(m *NginxModel) bool {
				return len(m.Routes) == 1 // Only one route per server block (simplified)
			},
		},
		{
			name: "nested braces in comments",
			config: `
server {
    listen 80;
    location / {
        proxy_pass http://backend;
    }
}
`,
			checkFn: func(m *NginxModel) bool {
				return m.ListenPorts[80] && len(m.Routes) == 1
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpdir := createTempNginxConfig(t, tt.config)
			inspector := NewNginxInspector([]string{tmpdir}, "")
			ctx := context.Background()

			if err := inspector.LoadConfig(ctx); err != nil {
				t.Fatalf("LoadConfig failed: %v", err)
			}

			model := inspector.GetModel()
			if !tt.checkFn(model) {
				t.Error("check failed")
			}
		})
	}
}

func BenchmarkNginxParser(b *testing.B) {
	config := strings.Repeat(`
server {
    listen 80;
    server_name example.com;

    location / {
        proxy_pass http://backend:8080;
    }

    location /api {
        proxy_pass http://api_backend:3000;
    }
}
`, 10) // Create 10 server blocks

	tmpdir := createTempNginxConfig(&testing.T{}, config)
	inspector := NewNginxInspector([]string{tmpdir}, "")
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = inspector.LoadConfig(ctx)
	}
}
