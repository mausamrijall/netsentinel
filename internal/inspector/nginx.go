package inspector

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NginxInspector parses Nginx configurations and monitors activity
type NginxInspector struct {
	configDirs []string // Paths to scan: /etc/nginx/sites-enabled, /etc/nginx/conf.d
	logPath    string   // /var/log/nginx/access.log
	model      *NginxModel
	modelMu    sync.RWMutex
}

// NewNginxInspector creates a new Nginx inspector
func NewNginxInspector(configDirs []string, logPath string) *NginxInspector {
	return &NginxInspector{
		configDirs: configDirs,
		logPath:    logPath,
		model: &NginxModel{
			ListenPorts: make(map[uint16]bool),
			Routes:      make([]NginxRoute, 0, 32),
			UpstreamMap: make(map[string][]UpstreamServer),
			ReloadTime:  time.Now(),
		},
	}
}

// LoadConfig parses all Nginx config files and builds the route model
func (ni *NginxInspector) LoadConfig(ctx context.Context) error {
	ni.modelMu.Lock()
	defer ni.modelMu.Unlock()

	newModel := &NginxModel{
		ListenPorts: make(map[uint16]bool),
		Routes:      make([]NginxRoute, 0, 32),
		UpstreamMap: make(map[string][]UpstreamServer),
		ReloadTime:  time.Now(),
	}

	for _, configDir := range ni.configDirs {
		if err := ni.parseDir(configDir, newModel); err != nil {
			return fmt.Errorf("parse %s: %w", configDir, err)
		}
	}

	ni.model = newModel
	return nil
}

// parseDir recursively parses all .conf files in a directory
func (ni *NginxInspector) parseDir(dir string, model *NginxModel) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			_ = ni.parseDir(path, model)
		} else if strings.HasSuffix(entry.Name(), ".conf") {
			if err := ni.parseFile(path, model); err != nil {
				// Log but don't fail entire parse
				fmt.Fprintf(os.Stderr, "parse %s: %v\n", path, err)
			}
		}
	}

	return nil
}

// parseFile parses a single Nginx config file
func (ni *NginxInspector) parseFile(path string, model *NginxModel) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 64*1024)

	var (
		lineNo       = 0
		upstreamName string
		serverBlock  *NginxRoute
		inUpstream   bool
		inServer     bool
	)

	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())

		// Remove inline comments
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}

		// Skip empty lines
		if line == "" {
			continue
		}

		// Parse upstream blocks
		if strings.HasPrefix(line, "upstream ") {
			upstreamName = extractWord(line, "upstream")
			inUpstream = true
			if _, ok := model.UpstreamMap[upstreamName]; !ok {
				model.UpstreamMap[upstreamName] = make([]UpstreamServer, 0, 4)
			}
			continue
		}

		if inUpstream {
			if strings.HasPrefix(line, "server ") {
				servers := ni.parseUpstreamServer(line)
				model.UpstreamMap[upstreamName] = append(model.UpstreamMap[upstreamName], servers...)
			}
			if strings.Contains(line, "}") {
				inUpstream = false
			}
			continue
		}

		// Parse server blocks
		if strings.HasPrefix(line, "server ") && strings.Contains(line, "{") {
			inServer = true
			serverBlock = &NginxRoute{
				ConfigPath: path,
				LineNo:     lineNo,
				Methods:    make([]string, 0, 4),
			}
			continue
		}

		if inServer && serverBlock != nil {
			if strings.HasPrefix(line, "listen ") {
				ni.parseListenDirective(serverBlock, model, line)
			}
			if strings.HasPrefix(line, "server_name ") {
				serverBlock.ServerName = extractValue(line, "server_name")
			}
			if strings.HasPrefix(line, "location ") {
				ni.parseLocationBlock(serverBlock, line)
			}
			if strings.HasPrefix(line, "proxy_pass ") {
				serverBlock.ProxyPass = extractValue(line, "proxy_pass")
			}
			// Check for closing brace of server block (but not nested)
			if strings.HasPrefix(line, "}") && !strings.HasPrefix(line, "} ") {
				inServer = false
				if serverBlock.Listen > 0 {
					model.Routes = append(model.Routes, *serverBlock)
				}
				serverBlock = nil
			}
		}
	}

	return scanner.Err()
}

// parseListenDirective extracts port from "listen 80;" or "listen [::]:443 ssl;"
func (ni *NginxInspector) parseListenDirective(route *NginxRoute, model *NginxModel, line string) {
	// Remove trailing semicolon and "listen" keyword
	addr := strings.TrimPrefix(strings.TrimSuffix(line, ";"), "listen")
	addr = strings.TrimSpace(addr)

	// Remove flags like "ssl", "default_server"
	fields := strings.Fields(addr)
	if len(fields) == 0 {
		return
	}

	addrPart := fields[0]

	// Parse port: could be "80", "[::]:443", "127.0.0.1:8080"
	if strings.Contains(addrPart, ":") {
		parts := strings.Split(addrPart, ":")
		portStr := parts[len(parts)-1]
		portStr = strings.Trim(portStr, "[]")
		if port, err := strconv.ParseUint(portStr, 10, 16); err == nil && port > 0 && port < 65536 {
			route.Listen = uint16(port)
			model.ListenPorts[uint16(port)] = true
		}
	} else {
		// Just a port number
		if port, err := strconv.ParseUint(addrPart, 10, 16); err == nil && port > 0 && port < 65536 {
			route.Listen = uint16(port)
			model.ListenPorts[uint16(port)] = true
		}
	}
}

// parseLocationBlock extracts location path from "location /api/v1 {"
func (ni *NginxInspector) parseLocationBlock(route *NginxRoute, line string) {
	// Remove "location", "{", and trailing whitespace
	location := strings.TrimPrefix(line, "location")
	location = strings.TrimSuffix(location, "{")
	location = strings.TrimSpace(location)

	// Remove modifiers like ~ or ~*
	if strings.HasPrefix(location, "~") {
		location = strings.TrimPrefix(location, "~")
		location = strings.TrimPrefix(location, "*")
		location = strings.TrimSpace(location)
	}

	if location == "" {
		location = "/"
	}
	route.Location = location
}

// parseUpstreamServer extracts backend server from "server 127.0.0.1:8080 weight=2;"
func (ni *NginxInspector) parseUpstreamServer(line string) []UpstreamServer {
	// Format: "server 127.0.0.1:8080 weight=2;"
	line = strings.TrimPrefix(strings.TrimSuffix(line, ";"), "server")
	line = strings.TrimSpace(line)

	server := UpstreamServer{
		Weight:   1,
		MaxFails: 1,
	}

	fields := strings.Fields(line)
	if len(fields) > 0 {
		addrPart := fields[0]
		server.Addr = addrPart

		// Check if unix socket
		if strings.HasPrefix(addrPart, "unix:") {
			server.IsUnix = true
		} else {
			// Parse port
			if strings.Contains(addrPart, ":") {
				parts := strings.Split(addrPart, ":")
				portStr := parts[len(parts)-1]
				portStr = strings.Trim(portStr, "[]")
				if port, err := strconv.ParseUint(portStr, 10, 16); err == nil {
					server.Port = uint16(port)
				}
			}
		}

		// Parse additional params (weight, max_fails, fail_timeout)
		for i := 1; i < len(fields); i++ {
			if strings.HasPrefix(fields[i], "weight=") {
				if w, err := strconv.Atoi(strings.TrimPrefix(fields[i], "weight=")); err == nil {
					server.Weight = w
				}
			}
			if strings.HasPrefix(fields[i], "max_fails=") {
				if mf, err := strconv.Atoi(strings.TrimPrefix(fields[i], "max_fails=")); err == nil {
					server.MaxFails = mf
				}
			}
		}
	}

	return []UpstreamServer{server}
}

// GetModel returns the current Nginx model
func (ni *NginxInspector) GetModel() *NginxModel {
	ni.modelMu.RLock()
	defer ni.modelMu.RUnlock()
	// Return a shallow copy of the model
	return ni.model
}

// extractWord extracts a single word after a keyword
// e.g., "upstream myname {" -> "myname"
func extractWord(line, keyword string) string {
	line = strings.TrimPrefix(line, keyword)
	line = strings.TrimSpace(line)
	// Get first word (up to space, semicolon, or brace)
	fields := strings.Fields(line)
	if len(fields) > 0 {
		return strings.Trim(fields[0], "{}; ")
	}
	return ""
}

// extractValue extracts value between keyword and delimiter
// e.g., "server_name example.com;" -> "example.com"
func extractValue(line, keyword string) string {
	line = strings.TrimPrefix(line, keyword)
	line = strings.TrimSpace(line)
	// Remove trailing semicolon
	line = strings.TrimSuffix(line, ";")
	line = strings.TrimSpace(line)
	return line
}
