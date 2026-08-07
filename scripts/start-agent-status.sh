#!/bin/bash

# ============================================================
# NetSentinel Agent Status & Monitoring
# ============================================================
# Shows current agent work, processes being monitored, and flagged anomalies

API_URL="${API_URL:-http://localhost:8080}"
API_KEY="${API_KEY:-}"
REFRESH_INTERVAL="${REFRESH_INTERVAL:-30}"  # seconds

print_header() {
  echo ""
  echo "╔════════════════════════════════════════════════════════════════╗"
  echo "║  NetSentinel Agent - Real-Time Status Monitor                 ║"
  echo "╚════════════════════════════════════════════════════════════════╝"
  echo ""
}

get_agent_status() {
  local headers="-H 'Content-Type: application/json'"
  if [ -n "$API_KEY" ]; then
    headers="$headers -H 'Authorization: Bearer $API_KEY'"
  fi

  curl -s $headers "$API_URL/api/v1/agents" 2>/dev/null || echo "[]"
}

get_agent_snapshot() {
  local headers="-H 'Content-Type: application/json'"
  if [ -n "$API_KEY" ]; then
    headers="$headers -H 'Authorization: Bearer $API_KEY'"
  fi

  curl -s $headers "$API_URL/api/v1/snapshots/current" 2>/dev/null || echo "{}"
}

get_anomalies() {
  local headers="-H 'Content-Type: application/json'"
  if [ -n "$API_KEY" ]; then
    headers="$headers -H 'Authorization: Bearer $API_KEY'"
  fi

  curl -s $headers "$API_URL/api/v1/anomalies" 2>/dev/null || echo "[]"
}

display_agent_status() {
  echo "┌─ AGENT CONNECTIVITY ────────────────────────────────────────┐"
  
  local agents=$(get_agent_status)
  
  if [ "$agents" == "[]" ] || [ -z "$agents" ]; then
    echo "│ Status: ❌ NO AGENTS CONNECTED                             │"
    echo "│ Make sure API server is running: $API_URL"
    echo "└─────────────────────────────────────────────────────────────┘"
    return 1
  fi

  local online=$(echo "$agents" | grep -o '"status":"online"' | wc -l)
  local offline=$(echo "$agents" | grep -o '"status":"offline"' | wc -l)
  local total=$((online + offline))

  echo "│ Total Agents:  $total                                           │"
  echo "│ Online:        ✓ $online                                           │"
  echo "│ Offline:       ✗ $offline                                           │"
  echo "└─────────────────────────────────────────────────────────────┘"
}

display_processes() {
  echo ""
  echo "┌─ CURRENT PROCESS SNAPSHOT ──────────────────────────────────┐"
  
  local snapshot=$(get_agent_snapshot)
  local processes=$(echo "$snapshot" | grep -o '"processes"' | wc -l)
  
  if [ "$processes" -eq 0 ]; then
    echo "│ No process data available                                   │"
    echo "└─────────────────────────────────────────────────────────────┘"
    return 1
  fi

  # Parse and display key metrics
  echo "$snapshot" | grep -o '"name":"[^"]*"' | head -10 | sed 's/"name":"/  │ Process: /' | sed 's/"$//'
  echo "│ ... (showing top 10 processes)                              │"
  echo "└─────────────────────────────────────────────────────────────┘"
}

display_anomalies() {
  echo ""
  echo "┌─ FLAGGED ANOMALIES (Security Alerts) ───────────────────────┐"
  
  local anomalies=$(get_anomalies)
  local critical=$(echo "$anomalies" | grep -o '"severity":"CRITICAL"' | wc -l)
  local high=$(echo "$anomalies" | grep -o '"severity":"HIGH"' | wc -l)
  local medium=$(echo "$anomalies" | grep -o '"severity":"MEDIUM"' | wc -l)
  local low=$(echo "$anomalies" | grep -o '"severity":"LOW"' | wc -l)
  local total=$((critical + high + medium + low))

  if [ "$total" -eq 0 ]; then
    echo "│ ✓ No anomalies detected - System appears clean             │"
    echo "└─────────────────────────────────────────────────────────────┘"
    return 0
  fi

  echo "│ 🔴 CRITICAL: $critical                                        │"
  echo "│ 🟠 HIGH:     $high                                        │"
  echo "│ 🟡 MEDIUM:   $medium                                        │"
  echo "│ 🔵 LOW:      $low                                        │"
  echo "│                                                             │"
  
  # Show top 3 anomalies
  echo "$anomalies" | grep -o '"type":"[^"]*"' | head -3 | sed 's/"type":"/  │ Alert: /' | sed 's/"$//'
  
  if [ "$total" -gt 3 ]; then
    echo "│ ... and $((total - 3)) more anomalies                           │"
  fi
  
  echo "└─────────────────────────────────────────────────────────────┘"
}

show_help() {
  cat << 'HELP'
NetSentinel Agent Status Monitor

Usage:
  ./start-agent-status.sh [OPTIONS]

Options:
  --api-url URL          API server URL (default: http://localhost:8080)
  --api-key KEY          API authentication key
  --refresh N            Refresh interval in seconds (default: 30)
  --watch                Continuously monitor (updates every N seconds)
  --json                 Output raw JSON
  --help                 Show this help

Examples:
  # Show status once
  ./start-agent-status.sh

  # Continuous monitoring (updates every 10 seconds)
  ./start-agent-status.sh --watch --refresh 10

  # With authentication
  ./start-agent-status.sh --api-key your-key

  # Custom API endpoint
  ./start-agent-status.sh --api-url https://api.company.com
HELP
}

# Parse arguments
WATCH_MODE=false
JSON_MODE=false

while [[ $# -gt 0 ]]; do
  case $1 in
    --api-url)
      API_URL="$2"
      shift 2
      ;;
    --api-key)
      API_KEY="$2"
      shift 2
      ;;
    --refresh)
      REFRESH_INTERVAL="$2"
      shift 2
      ;;
    --watch)
      WATCH_MODE=true
      shift
      ;;
    --json)
      JSON_MODE=true
      shift
      ;;
    --help)
      show_help
      exit 0
      ;;
    *)
      echo "Unknown option: $1"
      show_help
      exit 1
      ;;
  esac
done

# Main loop
if [ "$WATCH_MODE" = true ]; then
  while true; do
    clear
    print_header
    echo "API: $API_URL | Refresh: ${REFRESH_INTERVAL}s | Press Ctrl+C to stop"
    echo ""
    display_agent_status
    display_processes
    display_anomalies
    echo ""
    sleep "$REFRESH_INTERVAL"
  done
else
  print_header
  display_agent_status
  display_processes
  display_anomalies
  echo ""
fi
