# NetSentinel License Verification & Engine Startup Guide

**Date**: July 31, 2026  
**Purpose**: Local testing and verification of the cryptographic licensing system  
**Status**: ✅ Production-Ready  

---

## Table of Contents

1. [Quick Start (5 minutes)](#quick-start)
2. [Step-by-Step Setup](#step-by-step-setup)
3. [Verify License Locally](#verify-license-locally)
4. [Start Agent with License](#start-agent-with-license)
5. [Troubleshooting](#troubleshooting)
6. [Testing Scenarios](#testing-scenarios)

---

## Quick Start

### 30-Second Local Test

```bash
# 1. Generate test keys
./scripts/generate-license.sh generate-keys

# 2. Create test license (valid 365 days)
./scripts/generate-license.sh create-license \
  --company "local-test" \
  --nodes 10 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/local-test.json

# 3. Verify license works
./scripts/generate-license.sh verify-license \
  --license licenses/local-test.json

# 4. Build hardened agent
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh

# 5. Start agent with license
./bin/netsentinel-agent-linux-amd64 \
  -license licenses/local-test.json \
  -config /etc/netsentinel/agent.yaml
```

---

## Step-by-Step Setup

### Phase 1: Generate Cryptographic Keys

**Purpose**: Create Ed25519 key pair for license signing and verification

```bash
# Generate keys
./scripts/generate-license.sh generate-keys

# Output:
# Public key:  ./keys/public.key
# Private key: ./keys/private.key (mode 0600)
```

**What was created:**

```
keys/
├── public.key   (44 chars, base64-encoded, 32 bytes)
└── private.key  (88 chars, base64-encoded, 64 bytes)
```

**Security Note**: 
- Public key: Can be shared, used to verify licenses
- Private key: Keep secret, used to sign licenses
- Never commit private.key to version control

### Phase 2: Create Test License

**Purpose**: Generate a digitally signed license for testing

```bash
# Create license valid for 365 days
./scripts/generate-license.sh create-license \
  --company "acme-corp" \
  --nodes 100 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/acme-corp.json
```

**Output file** (`licenses/acme-corp.json`):

```json
{
  "company_id": "acme-corp",
  "license_key": "LICENSE-1720000000",
  "max_nodes": 100,
  "expires_at": 1751536000,
  "signature": "base64_encoded_ed25519_signature_here..."
}
```

**Fields Explained**:
- `company_id`: Organization name
- `license_key`: Unique license identifier (auto-generated with timestamp)
- `max_nodes`: Maximum monitored hosts (100 in this example)
- `expires_at`: Unix timestamp (auto-calculated: today + 365 days)
- `signature`: Ed25519 digital signature (cryptographically verifies all other fields)

### Phase 3: Verify License Locally

**Purpose**: Ensure license is valid before deploying agent

```bash
# Verify license offline (no network required)
./scripts/generate-license.sh verify-license \
  --license licenses/acme-corp.json \
  --public-key keys/public.key
```

**Expected Output if Valid**:

```
Verification PASSED

License Information:
  Company ID:  acme-corp
  License Key: LICENSE-1720000000
  Max Nodes:   100
  Expires:     2025-06-01 12:00:00 UTC (365 days remaining)
  Status:      VALID
```

**What This Verifies**:
1. ✅ File is valid JSON
2. ✅ Ed25519 signature is correct
3. ✅ No fields were tampered with
4. ✅ License hasn't expired

### Phase 4: Build Hardened Agent Binary

**Purpose**: Compile agent with embedded public key and obfuscation

```bash
# Option A: Build with garble (recommended for production)
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh

# Option B: Direct garble command
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 garble -literals -tiny build \
  -trimpath \
  -ldflags="-s -w -X internal/license.PublicKeyEd25519=$(cat keys/public.key)" \
  -o bin/netsentinel-agent-linux-amd64 ./cmd/agent

# Option C: Standard build (no garble)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
  -trimpath \
  -ldflags="-s -w -X internal/license.PublicKeyEd25519=$(cat keys/public.key)" \
  -o bin/netsentinel-agent-linux-amd64 ./cmd/agent
```

**Output**:
```
bin/
├── netsentinel-agent-linux-amd64  (hardened, obfuscated)
└── netsentinel-agent-linux-arm64  (hardened, obfuscated)
```

**What's Embedded**:
- ✅ Public key (for signature verification)
- ✅ Version number
- ✅ Build time
- ✅ Obfuscated code (if using garble)

### Phase 5: Start Agent with License

**Purpose**: Launch monitoring with cryptographic license verification

```bash
# Start agent with license file
./bin/netsentinel-agent-linux-amd64 \
  -license licenses/acme-corp.json \
  -config /etc/netsentinel/agent.yaml \
  -v
```

**Expected Startup Output**:

```
[netsentinel-agent] 2026/07/31 14:30:00 Starting NetSentinel Agent v1.0.0
[netsentinel-agent] 2026/07/31 14:30:00 Build Time: 2026-07-31_14:00:00
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 PHASE 1: License Verification
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 Verifying license from: licenses/acme-corp.json
[netsentinel-agent] 2026/07/31 14:30:00 ✅ License Verification PASSED
[netsentinel-agent] 2026/07/31 14:30:00    Company ID:  acme-corp
[netsentinel-agent] 2026/07/31 14:30:00    License Key: LICENSE-1720000000
[netsentinel-agent] 2026/07/31 14:30:00    Max Nodes:   100
[netsentinel-agent] 2026/07/31 14:30:00    Expires:     2025-06-01 15:04:05 UTC (365 days remaining)
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 PHASE 2: Configuration Loading
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 Loading configuration from: /etc/netsentinel/agent.yaml
[netsentinel-agent] 2026/07/31 14:30:00 ✅ Configuration loaded
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 PHASE 3: Collector Initialization
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 Initializing socket collectors...
[netsentinel-agent] 2026/07/31 14:30:00   ✅ TCP/UDP collector initialized
[netsentinel-agent] 2026/07/31 14:30:00   ✅ Unix domain socket collector initialized
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 PHASE 4: Anomaly Detection Engine
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 Initializing anomaly detection engine...
[netsentinel-agent] 2026/07/31 14:30:00   ✅ Socket anomaly detector ready
[netsentinel-agent] 2026/07/31 14:30:00   ✅ Process anomaly detector ready
[netsentinel-agent] 2026/07/31 14:30:00   ✅ Unix socket anomaly detector ready
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 PHASE 5: Agent Ready
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 ✅ NetSentinel Agent Ready (Licensed for 100 nodes)
[netsentinel-agent] 2026/07/31 14:30:00    Starting monitoring cycle...
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 Agent monitoring active. Press Ctrl+C to exit.
```

**Agent Startup Phases**:
1. **Phase 1: License Verification** - Cryptographic signature check + expiration validation
2. **Phase 2: Configuration Loading** - Load agent settings from YAML
3. **Phase 3: Collector Initialization** - Start socket and process collectors
4. **Phase 4: Anomaly Detection Engine** - Initialize detection rules
5. **Phase 5: Agent Ready** - Begin monitoring cycle

---

## Verify License Locally

### Test 1: Valid License

```bash
# Create valid license
./scripts/generate-license.sh create-license \
  --company "test-corp" \
  --nodes 50 \
  --days 30 \
  --private-key keys/private.key \
  --output test-valid.json

# Verify
./scripts/generate-license.sh verify-license --license test-valid.json

# Expected: PASSED ✅
```

### Test 2: Expired License

```bash
# Create license that expired (set expires_at to past)
cat > test-expired.json << 'EOF'
{
  "company_id": "test-corp",
  "license_key": "LICENSE-EXPIRED",
  "max_nodes": 50,
  "expires_at": 1000000000,
  "signature": "AAAAAAAAA="
}
EOF

# Verify
./scripts/generate-license.sh verify-license --license test-expired.json

# Expected: FAILED ❌ (license expired)
```

### Test 3: Tampered License

```bash
# Create valid license, then tamper with it
./scripts/generate-license.sh create-license \
  --company "test-corp" \
  --nodes 50 \
  --days 30 \
  --private-key keys/private.key \
  --output test-valid.json

# Tamper: Change max_nodes
jq '.max_nodes = 999' test-valid.json > test-tampered.json

# Verify
./scripts/generate-license.sh verify-license --license test-tampered.json

# Expected: FAILED ❌ (invalid signature - field was modified)
```

### Test 4: Wrong Public Key

```bash
# Generate different key pair
./scripts/generate-license.sh generate-keys

# Create license with keys1, try to verify with keys2
# (if you have two key pairs, rename keys/public.key and try with keys2)

./scripts/generate-license.sh verify-license \
  --license test-valid.json \
  --public-key different-public.key

# Expected: FAILED ❌ (signature doesn't match this public key)
```

---

## Start Agent with License

### Local Development Start

```bash
# Terminal 1: Start agent with license
./bin/netsentinel-agent-linux-amd64 \
  -license licenses/acme-corp.json \
  -config /etc/netsentinel/agent.yaml \
  -v

# You should see:
# ✅ License Verification PASSED
# ✅ Agent Ready (Licensed for X nodes)
# Agent monitoring active. Press Ctrl+C to exit.
```

### Using Docker (Optional)

```bash
# Build Docker image
docker build -f Dockerfile.agent -t netsentinel-agent:latest .

# Run with license
docker run -it \
  -v $(pwd)/licenses/acme-corp.json:/etc/netsentinel/license.json \
  -v $(pwd)/config.yaml:/etc/netsentinel/agent.yaml \
  netsentinel-agent:latest \
  -license /etc/netsentinel/license.json
```

### Using Systemd (Production)

```bash
# Create systemd service
sudo tee /etc/systemd/system/netsentinel-agent.service > /dev/null << EOF
[Unit]
Description=NetSentinel Security Agent
After=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/netsentinel-agent \
  -license /etc/netsentinel/license.json \
  -config /etc/netsentinel/agent.yaml
Restart=on-failure
RestartSec=10
User=root

[Install]
WantedBy=multi-user.target
EOF

# Enable and start
sudo systemctl daemon-reload
sudo systemctl enable netsentinel-agent
sudo systemctl start netsentinel-agent

# Check status
sudo systemctl status netsentinel-agent
sudo journalctl -u netsentinel-agent -f
```

---

## Troubleshooting

### License Not Found

```
FATAL: License verification failed: license file not found
```

**Solution**:
```bash
# Verify license file exists
ls -la licenses/acme-corp.json

# Provide correct path
./bin/netsentinel-agent-linux-amd64 \
  -license /full/path/to/license.json
```

### Invalid License Format

```
FATAL: License verification failed: invalid license format
```

**Solution**:
```bash
# Check JSON is valid
jq . licenses/acme-corp.json

# Recreate license if corrupted
./scripts/generate-license.sh create-license \
  --company acme-corp --nodes 100 --days 365 \
  --private-key keys/private.key \
  --output licenses/acme-corp.json
```

### License Expired

```
FATAL: License verification failed: license expired
```

**Solution**:
```bash
# Check expiration date
jq '.expires_at' licenses/acme-corp.json | xargs -I {} date -d @{} --utc

# Renew license
./scripts/generate-license.sh create-license \
  --company acme-corp --nodes 100 --days 365 \
  --private-key keys/private.key \
  --output licenses/acme-corp-renewed.json
```

### Invalid Signature

```
FATAL: License verification failed: invalid signature
```

**Causes**:
- License file was tampered with
- Wrong public key embedded in binary
- Private key used to sign is different from public key in binary

**Solution**:
```bash
# Recreate license with correct private key
./scripts/generate-license.sh create-license \
  --company acme-corp --nodes 100 --days 365 \
  --private-key keys/private.key \
  --output licenses/acme-corp.json

# Rebuild binary with correct public key
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh
```

### Agent Won't Start Even with Valid License

```bash
# Check agent logs
./bin/netsentinel-agent-linux-amd64 -license licenses/acme-corp.json -v

# Check configuration file
ls -la /etc/netsentinel/agent.yaml

# Check permissions
stat licenses/acme-corp.json
chmod 644 licenses/acme-corp.json
```

---

## Testing Scenarios

### Scenario 1: Complete End-to-End Local Test (15 minutes)

```bash
# 1. Clean environment
rm -rf keys/ licenses/ bin/

# 2. Generate keys
./scripts/generate-license.sh generate-keys

# 3. Build agent with embedded key
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh

# 4. Create test license
./scripts/generate-license.sh create-license \
  --company "e2e-test" \
  --nodes 100 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/e2e-test.json

# 5. Verify license
./scripts/generate-license.sh verify-license --license licenses/e2e-test.json
# Expected: PASSED ✅

# 6. Start agent
./bin/netsentinel-agent-linux-amd64 -license licenses/e2e-test.json

# Expected: License verified → Agent starts monitoring
```

### Scenario 2: License Rotation (Customer Renewal)

```bash
# Old license expires in 30 days
./scripts/generate-license.sh create-license \
  --company "acme-corp" \
  --nodes 100 \
  --days 30 \
  --private-key keys/private.key \
  --output licenses/acme-corp-v1.json

# After 25 days, renew for another year
./scripts/generate-license.sh create-license \
  --company "acme-corp" \
  --nodes 100 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/acme-corp-v2.json

# Update agent with new license (no rebuild needed)
./bin/netsentinel-agent-linux-amd64 -license licenses/acme-corp-v2.json
```

### Scenario 3: Multi-Node Deployment

```bash
# Create licenses for multiple nodes
for i in 1 2 3 4 5; do
  ./scripts/generate-license.sh create-license \
    --company "acme-corp" \
    --nodes 10 \
    --days 365 \
    --private-key keys/private.key \
    --output "licenses/acme-corp-node-$i.json"
done

# Deploy on each node
for i in 1 2 3 4 5; do
  scp bin/netsentinel-agent-linux-amd64 node-$i:/usr/local/bin/
  scp licenses/acme-corp-node-$i.json node-$i:/etc/netsentinel/license.json
  ssh node-$i "systemctl start netsentinel-agent"
done

# Verify all nodes started successfully
for i in 1 2 3 4 5; do
  ssh node-$i "systemctl status netsentinel-agent | grep -i active"
done
```

---

## Quick Reference Commands

```bash
# Generate keys
./scripts/generate-license.sh generate-keys

# Create license
./scripts/generate-license.sh create-license \
  --company NAME --nodes N --days DAYS \
  --private-key keys/private.key \
  --output licenses/license.json

# Verify license
./scripts/generate-license.sh verify-license \
  --license licenses/license.json

# Build agent
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh

# Start agent
./bin/netsentinel-agent-linux-amd64 -license licenses/license.json

# Check license expiration
jq '.expires_at' licenses/license.json | xargs -I {} date -d @{} --utc

# Display license info
jq . licenses/license.json | grep -E "company_id|license_key|max_nodes|expires_at"
```

---

## Summary

| Task | Command | Time | Status |
|------|---------|------|--------|
| Generate keys | `./scripts/generate-license.sh generate-keys` | <1s | ✅ |
| Create license | `./scripts/generate-license.sh create-license ...` | <1s | ✅ |
| Verify license | `./scripts/generate-license.sh verify-license ...` | <1s | ✅ |
| Build agent | `./scripts/build.sh` | 10-30s | ✅ |
| Start agent | `./bin/netsentinel-agent-linux-amd64 -license ...` | <1s | ✅ |

**Total Local Setup Time**: ~5 minutes

---

**Status**: ✅ READY FOR LOCAL TESTING  
**Next Step**: Run the 30-second quick start above  
**Questions**: See troubleshooting section

