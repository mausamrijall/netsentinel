# Export Functions - Debug & Fix Guide

**Problem**: CSV, PDF, and JSON exports are not working

---

## 🔍 Root Cause Analysis

The export functions depend on:
1. **API Server Running** - Handles export endpoints
2. **Database Connected** - Stores snapshot data
3. **Snapshot Data** - Must exist in database
4. **CSV ExportAsCSV()** - Had bugs (FIXED)
5. **PDF Generator** - Needs fpdf library compiled

---

## ✅ Fixes Applied

### Fix 1: CSV Export Method (schema.go)
- **Bug**: Empty row from `w.Write([]string{})`  ✓ FIXED
- **Bug**: Missing error check on `w.Flush()` ✓ FIXED
- **Bug**: No handling for empty/null Data field ✓ FIXED
- **Improvement**: Better null/error handling for socket data ✓ ADDED

### Fix 2: Export Handlers (gateway.go)
- **Bug**: Required host_id but would fail without data ✓ FIXED
- **Bug**: No fallback if database had data but query failed ✓ FIXED
- **Improvement**: Auto-detect first available host if not specified ✓ ADDED
- **Improvement**: Better error messages ✓ ADDED

### Fix 3: PDF Handler (gateway.go)
- **Bug**: No verification file was created ✓ FIXED
- **Improvement**: Confirms PDF exists before returning success ✓ ADDED

---

## 🚀 Step-by-Step Test & Fix

### Step 1: Check What's Running

```bash
# Check if API server is running
curl -s http://localhost:8080/health
# Expected: {"success":true,"message":"server healthy"}

# If not working, check:
sudo systemctl status netsentinel
sudo journalctl -u netsentinel -n 30

# Check if database is running
psql -h localhost -U postgres -d netsentinel -c "SELECT count(*) FROM agent_nodes;" 2>/dev/null || echo "Database not accessible"
```

### Step 2: Check Data in Database

```bash
# If you have psql access:
psql -h localhost -U postgres -d netsentinel << 'SQL'
SELECT agent_id, sockets_count, processes_count FROM agent_nodes LIMIT 5;
SELECT host_id, sockets_count, processes_count FROM snapshot_records LIMIT 5;
SQL

# If not, check via API:
curl "http://localhost:8080/api/v1/nodes?token=YOUR_TOKEN"
```

### Step 3: Test CSV Export

**Test without authentication (simple):**
```bash
# Export latest snapshot as CSV (no host_id needed)
curl "http://localhost:8080/api/v1/exports/csv" -o snapshot.csv

# Check result
file snapshot.csv
wc -l snapshot.csv
head snapshot.csv
```

**Test with host_id:**
```bash
# Get a host_id first
curl "http://localhost:8080/api/v1/nodes" -H "Authorization: Bearer TOKEN" | jq '.data[0].agent_id'

# Export specific host
curl "http://localhost:8080/api/v1/exports/csv?host_id=AGENT_ID" -o snapshot-HOST.csv
cat snapshot-HOST.csv
```

### Step 4: Test JSON Export

```bash
# Export as JSON (auto-detects first agent)
curl "http://localhost:8080/api/v1/exports/json" -o report.json

# Verify it's valid JSON
jq . report.json | head -20

# Check file size (should not be empty)
ls -lh report.json
wc -l report.json
```

### Step 5: Test PDF Report

```bash
# Generate PDF report
curl -X POST "http://localhost:8080/api/v1/reports/generate" \
  -o report-generation-response.json

# Check response
cat report-generation-response.json

# Verify PDF was created
ls -lh /tmp/netsentinel-reports/report-*.pdf
file /tmp/netsentinel-reports/report-*.pdf
```

### Step 6: Download Generated Export

```bash
# Download the PDF
REPORT_ID=$(curl -s -X POST "http://localhost:8080/api/v1/reports/generate" | jq -r '.data.report_id')
curl "http://localhost:8080/api/v1/exports/${REPORT_ID}/download?format=pdf" -o downloaded.pdf

# Verify PDF
file downloaded.pdf
ls -lh downloaded.pdf
```

---

## 🐛 Common Issues & Solutions

### Issue: CSV File is Empty

**Symptoms**: File created but 0 bytes or only headers

**Causes**:
1. No snapshot data in database
2. SnapshotRecord.Data field is NULL or empty
3. JSON in Data field is malformed

**Solution**:
```bash
# Check database
psql -h localhost -U postgres -d netsentinel -c \
  "SELECT id, host_id, length(data) as data_size FROM snapshot_records LIMIT 3;"

# If data_size is 0 or NULL, no snapshot data exists
# Generate some snapshots:
# - Run the agent: sudo systemctl start netsentinel-agent
# - Wait 30 seconds for first snapshot
# - Check again
```

### Issue: PDF Generation Fails

**Symptoms**: 500 error when calling /api/v1/reports/generate

**Causes**:
1. fpdf library not compiled (go.sum missing)
2. Database has no anomalies (normal for new setup)
3. /tmp/netsentinel-reports not writable

**Solution**:
```bash
# Check directory permissions
ls -ld /tmp/netsentinel-reports
chmod 777 /tmp/netsentinel-reports

# Check fpdf is available
go mod graph 2>/dev/null | grep -i fpdf || echo "fpdf dependency issue"

# Rebuild if needed
go mod tidy
go build ./cmd/server

# Check error logs
curl -s "http://localhost:8080/api/v1/reports/generate" 2>&1 | jq '.error'
```

### Issue: JSON Export is Empty/Invalid

**Symptoms**: JSON file exists but is `null` or missing data

**Causes**:
1. No agents in database
2. No anomalies to report
3. Report generation failed silently

**Solution**:
```bash
# Check agents exist
curl "http://localhost:8080/api/v1/nodes" | jq '.data | length'

# Check anomalies exist
curl "http://localhost:8080/api/v1/anomalies" | jq '.data | length'

# If no anomalies, that's OK - report will have empty findings
# If no agents, register one:
# curl -X POST http://localhost:8080/api/v1/agents \
#   -H "Content-Type: application/json" \
#   -d '{"agent_id":"test-agent","hostname":"localhost"}'
```

### Issue: "no snapshots found"

**Symptoms**: 404 when trying to export

**Causes**:
1. No snapshot data collected yet
2. Agent hasn't sent any data
3. Database not storing snapshots

**Solution**:
```bash
# Check if agent is running
sudo systemctl status netsentinel-agent

# Check agent logs
sudo journalctl -u netsentinel-agent -n 20

# Wait for snapshot collection
sleep 30

# Try export again
curl "http://localhost:8080/api/v1/exports/csv"
```

---

## 🧪 Full Test Sequence

Run these commands in order:

```bash
#!/bin/bash

echo "=== Test 1: API Health ==="
curl -s http://localhost:8080/health | jq .
echo ""

echo "=== Test 2: List Agents ==="
curl -s http://localhost:8080/api/v1/nodes | jq '.data | length'
echo ""

echo "=== Test 3: CSV Export ==="
curl -s "http://localhost:8080/api/v1/exports/csv" -o /tmp/test.csv
echo "CSV size: $(wc -c < /tmp/test.csv) bytes"
head -3 /tmp/test.csv
echo ""

echo "=== Test 4: JSON Export ==="
curl -s "http://localhost:8080/api/v1/exports/json" -o /tmp/test.json
echo "JSON size: $(wc -c < /tmp/test.json) bytes"
jq '.findings | length' /tmp/test.json 2>/dev/null || echo "Not valid JSON"
echo ""

echo "=== Test 5: PDF Report Generation ==="
RESPONSE=$(curl -s -X POST "http://localhost:8080/api/v1/reports/generate")
echo "$RESPONSE" | jq .
REPORT_ID=$(echo "$RESPONSE" | jq -r '.data.report_id' 2>/dev/null)
if [ -n "$REPORT_ID" ] && [ "$REPORT_ID" != "null" ]; then
  PDF_PATH="/tmp/netsentinel-reports/${REPORT_ID}.pdf"
  [ -f "$PDF_PATH" ] && echo "✓ PDF created at $PDF_PATH" || echo "✗ PDF file not found"
  ls -lh "$PDF_PATH" 2>/dev/null || echo "PDF missing"
fi
```

---

## 📝 Commit & Push

Changes have been made to fix the export functions:

```bash
git add internal/db/schema.go internal/telemetry/gateway.go
git commit -m "Fix export endpoints: CSV empty file, JSON/PDF handlers, better error handling

- Fix ExportAsCSV() empty row and error checking (schema.go)
- Add fallback for missing host_id in export handlers
- Add database file creation verification in PDF handler
- Better error messages and null handling
- Auto-detect first agent if host_id not specified"

git push origin main
```

---

## ✅ Verification Checklist

After applying fixes:

- [ ] CSV export creates non-empty file with proper format
- [ ] JSON export returns valid JSON with report data
- [ ] PDF report generates at `/tmp/netsentinel-reports/`
- [ ] Download endpoint returns proper file
- [ ] Error messages are clear and actionable
- [ ] Fallback to first agent if no host_id specified
- [ ] Empty snapshots handled gracefully

---

## 📋 Next: Generate Test Data

If no data exists, generate some:

```bash
# 1. Make sure agent is running
sudo systemctl start netsentinel-agent

# 2. Wait for snapshots
sleep 30

# 3. Check snapshot count
curl "http://localhost:8080/api/v1/snapshots/$(hostname)" | jq '.data | length'

# 4. Try exports again
curl "http://localhost:8080/api/v1/exports/csv" -o latest.csv
cat latest.csv
```

---

**Ready to test?** Run the test sequence above and report any issues!
