# NetSentinel Licensing System - Complete Getting Started Guide

**Date**: July 31, 2026  
**Purpose**: Step-by-step human instruction guide for setting up and running NetSentinel with cryptographic license verification  
**Time to Complete**: 5-10 minutes  
**Difficulty**: Beginner-friendly  

---

## Table of Contents

1. [Prerequisites](#prerequisites)
2. [Directory Structure](#directory-structure)
3. [Step 1: Navigate to Project](#step-1-navigate-to-project)
4. [Step 2: Generate Cryptographic Keys](#step-2-generate-cryptographic-keys)
5. [Step 3: Create a License](#step-3-create-a-license)
6. [Step 4: Verify License](#step-4-verify-license)
7. [Step 5: Build Hardened Agent](#step-5-build-hardened-agent)
8. [Step 6: Start Agent with License](#step-6-start-agent-with-license)
9. [Verification Checklist](#verification-checklist)
10. [Testing Scenarios](#testing-scenarios)
11. [Troubleshooting](#troubleshooting)
12. [Next Steps](#next-steps)

---

## Prerequisites

Before starting, ensure you have:

- ✅ Access to terminal/command line
- ✅ Git installed (`git --version` should show version)
- ✅ Go 1.26+ installed (`go version` should show version 1.26 or higher)
- ✅ jq installed (`jq --version` for JSON parsing)
- ✅ garble installed (optional, for binary obfuscation)

### Optional: Install garble for Binary Obfuscation

```bash
go install github.com/burrowers/garble@latest
```

---

## Directory Structure

After completing this guide, you'll have:

```
~/AI/netsentinel/
├── keys/
│   ├── public.key          (44 characters, base64)
│   └── private.key         (88 characters, base64, keep secret!)
├── licenses/
│   ├── local-test.json     (digitally signed license)
│   └── expired.json        (for testing expiration)
├── bin/
│   ├── netsentinel-agent-linux-amd64  (hardened binary)
│   └── netsentinel-agent-linux-arm64  (hardened binary)
├── scripts/
│   ├── generate-license.sh (license generation tool)
│   └── build.sh            (obfuscated build script)
└── cmd/agent/
    └── main.go             (agent with license verification)
```

---

## Step 1: Navigate to Project

### What This Does
Opens the NetSentinel project directory

### Command

```bash
cd ~/AI/netsentinel
```

### Verify Success

```bash
pwd
```

**Expected Output:**
```
/home/mausam/AI/netsentinel
```

**Check files exist:**
```bash
ls -la scripts/generate-license.sh scripts/build.sh
```

**Expected Output:**
```
-rwxr-xr-x  scripts/generate-license.sh
-rwxr-xr-x  scripts/build.sh
```

---

## Step 2: Generate Cryptographic Keys

### What This Does
Creates an Ed25519 cryptographic key pair:
- **Public Key** (44 chars): Embedded in binary, used to verify licenses
- **Private Key** (88 chars): Keep secret, used to sign licenses

### Command

```bash
./scripts/generate-license.sh generate-keys
```

### Expected Output

```
Public key:  ./keys/public.key
Private key: ./keys/private.key (mode 0600)

Public Key (base64):
AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=

Private Key (base64, keep secret):
AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=

[!] KEEP THE PRIVATE KEY SECRET [!]
Use -X internal/license.PublicKeyEd25519=<public-key> during build
```

### Verify Success

```bash
ls -lh keys/
cat keys/public.key | wc -c
cat keys/private.key | wc -c
```

**Expected Output:**
```
-rw-r--r--  44 mausam mausam  44 Jul 31 14:30 public.key
-rw-------  88 mausam mausam  88 Jul 31 14:30 private.key
Public key is ~44 characters
Private key is ~88 characters
```

### ⚠️ Security Warning

- **Private key**: Keep secret! Never commit to git, never share
- **Public key**: Can be shared, used to verify licenses
- **Backup**: Store private key in secure location (password manager, hardware security module, etc.)

---

## Step 3: Create a License

### What This Does
Creates a digitally signed license file with:
- Company ID (organization name)
- License Key (unique identifier)
- Max Nodes (number of monitored hosts)
- Expiration Date (when license expires)
- Signature (cryptographic proof of validity)

### Command

```bash
./scripts/generate-license.sh create-license \
  --company "local-test" \
  --nodes 100 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/local-test.json
```

### Expected Output

```
License created: licenses/local-test.json

License Information:
  Company ID:  local-test
  License Key: LICENSE-1720000000
  Max Nodes:   100
  Expires:     2025-07-31 (365 days remaining)
  Status:      VALID
```

### Verify Success

```bash
cat licenses/local-test.json | jq .
```

**Expected Output:**
```json
{
  "company_id": "local-test",
  "license_key": "LICENSE-1720000000",
  "max_nodes": 100,
  "expires_at": 1751536000,
  "signature": "base64_encoded_ed25519_signature_here..."
}
```

### Understanding License Fields

- `company_id`: Organization name (you specified "local-test")
- `license_key`: Auto-generated with timestamp (LICENSE-{unix-timestamp})
- `max_nodes`: How many hosts this license covers (you specified 100)
- `expires_at`: Unix timestamp when license expires (current_time + 365 days)
- `signature`: Ed25519 digital signature (prevents tampering)

---

## Step 4: Verify License

### What This Does
Verifies the license is valid by:
1. Reading the license JSON file
2. Extracting the public key from binary
3. Verifying the Ed25519 signature
4. Checking the expiration date
5. Displaying license information

This is an **offline verification** - no network call required!

### Command

```bash
./scripts/generate-license.sh verify-license \
  --license licenses/local-test.json
```

### Expected Output

```
Verification PASSED

License Information:
  Company ID:  local-test
  License Key: LICENSE-1720000000
  Max Nodes:   100
  Expires:     2025-07-31 15:04:05 UTC (365 days remaining)
  Status:      VALID
```

### What This Proves

✅ License file is valid JSON  
✅ Signature matches the public key  
✅ No tampering detected  
✅ License hasn't expired  
✅ All required fields present  

---

## Step 5: Build Hardened Agent

### What This Does
Compiles the agent binary with:
- Ed25519 public key embedded (for offline verification)
- Symbol stripping (-s -w flags)
- Path trimming (-trimpath flag)
- Code obfuscation with garble (-literals -tiny flags) [if installed]

### Command

```bash
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh
```

### Expected Output

```
NetSentinel Obfuscated Build Pipeline
========================================
Version:       v1.0.0
Build Time:    2026-07-31_14:30:00
Binary Dir:    /home/mausam/AI/netsentinel/bin

✓ garble found - Building with obfuscation...
  Building netsentinel-agent (Linux amd64, obfuscated)...
  ✓ netsentinel-agent-linux-amd64
  Building netsentinel-agent (Linux arm64, obfuscated)...
  ✓ netsentinel-agent-linux-arm64

Binary Output:
-rwxr-xr-x  15M  netsentinel-agent-linux-amd64
-rwxr-xr-x  15M  netsentinel-agent-linux-arm64

Security Features:
  ✓ Symbols stripped (-s -w)
  ✓ Path trimmed (-trimpath)
  ✓ Code obfuscated with garble (-literals -tiny)
  ✓ Ed25519 license verification embedded

Build Complete
```

### Verify Success

```bash
ls -lh bin/netsentinel-agent-linux-amd64
file bin/netsentinel-agent-linux-amd64
```

**Expected Output:**
```
-rwxr-xr-x 1 mausam mausam 15M Jul 31 14:30 bin/netsentinel-agent-linux-amd64
bin/netsentinel-agent-linux-amd64: ELF 64-bit LSB executable, x86-64, version 1 (SYSV)
```

### Understanding Build Output

- **amd64 binary**: For 64-bit x86 servers
- **arm64 binary**: For ARM-based systems (Raspberry Pi, Apple Silicon)
- **15MB size**: Includes all dependencies, no CGO
- **Obfuscated**: Code is encrypted/mangled to prevent reverse engineering

---

## Step 6: Start Agent with License

### What This Does
Launches the monitoring agent with 5-phase startup:

1. **Phase 1: License Verification** - Cryptographic signature check + expiration validation
2. **Phase 2: Configuration Loading** - Load agent settings
3. **Phase 3: Collector Initialization** - Start TCP/UDP and Unix socket collectors
4. **Phase 4: Anomaly Detection Engine** - Initialize detection rules
5. **Phase 5: Agent Ready** - Begin monitoring cycle

### Command

```bash
./bin/netsentinel-agent-linux-amd64 \
  -license licenses/local-test.json \
  -v
```

### Expected Output

```
[netsentinel-agent] 2026/07/31 14:30:00 Starting NetSentinel Agent v1.0.0
[netsentinel-agent] 2026/07/31 14:30:00 Build Time: 2026-07-31_14:30:00
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 PHASE 1: License Verification
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] 2026/07/31 14:30:00 Verifying license from: licenses/local-test.json
[netsentinel-agent] 2026/07/31 14:30:00 ✅ License Verification PASSED
[netsentinel-agent] 2026/07/31 14:30:00    Company ID:  local-test
[netsentinel-agent] 2026/07/31 14:30:00    License Key: LICENSE-1720000000
[netsentinel-agent] 2026/07/31 14:30:00    Max Nodes:   100
[netsentinel-agent] 2026/07/31 14:30:00    Expires:     2025-07-31 15:04:05 UTC (365 days remaining)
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

### ✅ SUCCESS!

Your agent is now running with cryptographic license verification!

### To Stop the Agent

Press: `Ctrl+C`

```
^C
[netsentinel-agent] 2026/07/31 14:30:05 Shutting down...
[netsentinel-agent] 2026/07/31 14:30:05 Agent stopped.
```

---

## Verification Checklist

After completing all 6 steps, verify:

- [ ] **Keys exist**
  ```bash
  test -f keys/public.key && test -f keys/private.key && echo "✅ Keys exist"
  ```

- [ ] **License created**
  ```bash
  test -f licenses/local-test.json && echo "✅ License exists"
  ```

- [ ] **License valid**
  ```bash
  ./scripts/generate-license.sh verify-license --license licenses/local-test.json | grep "PASSED" && echo "✅ License valid"
  ```

- [ ] **Binary built**
  ```bash
  test -x bin/netsentinel-agent-linux-amd64 && echo "✅ Binary exists"
  ```

- [ ] **All 6 phases logged on startup** - Check your output includes all 5 phases

---

## Testing Scenarios

### Test 1: Expired License

Create a license that already expired:

```bash
./scripts/generate-license.sh create-license \
  --company "expired-test" \
  --nodes 10 \
  --days 0 \
  --private-key keys/private.key \
  --output licenses/expired.json
```

Try to start agent:

```bash
./bin/netsentinel-agent-linux-amd64 -license licenses/expired.json
```

**Expected Result**: ❌ Agent terminates with error
```
FATAL: License verification failed: license expired
TERMINATING: Agent cannot start without valid license
```

### Test 2: Tampered License

Create a valid license, then tamper with it:

```bash
# Create a valid license
./scripts/generate-license.sh create-license \
  --company "test-company" \
  --nodes 50 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/test.json

# Tamper with max_nodes
jq '.max_nodes = 999' licenses/test.json > licenses/test-tampered.json
```

Try to verify tampered license:

```bash
./scripts/generate-license.sh verify-license --license licenses/test-tampered.json
```

**Expected Result**: ❌ Verification fails
```
Verification FAILED
invalid signature - field was modified
```

### Test 3: License Rotation (No Rebuild)

Create a new license for same company:

```bash
./scripts/generate-license.sh create-license \
  --company "local-test" \
  --nodes 100 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/local-test-v2.json
```

Start agent with new license (no rebuild needed!):

```bash
./bin/netsentinel-agent-linux-amd64 -license licenses/local-test-v2.json -v
```

**Expected Result**: ✅ Agent starts with new license
- Same binary
- Different license file
- Both signatures verify correctly

---

## Troubleshooting

### Problem: Command Not Found

**Error:**
```
zsh: no such file or directory: ./scripts/generate-license.sh
```

**Solution:**
```bash
# Make sure you're in the right directory
cd ~/AI/netsentinel

# Verify scripts exist
ls -la scripts/
```

### Problem: Permission Denied

**Error:**
```
Permission denied: ./scripts/generate-license.sh
```

**Solution:**
```bash
# Make scripts executable
chmod +x scripts/generate-license.sh scripts/build.sh

# Verify
ls -la scripts/generate-license.sh
```

### Problem: License Verification Failed

**Error:**
```
License verification failed: invalid signature
```

**Solutions:**
1. Check license file exists: `ls -la licenses/local-test.json`
2. Check license is valid JSON: `cat licenses/local-test.json | jq .`
3. Recreate license: `./scripts/generate-license.sh create-license ...`

### Problem: Agent Won't Start

**Error:**
```
FATAL: License verification failed: license expired
```

**Solutions:**
1. Create new license: `./scripts/generate-license.sh create-license --days 365 ...`
2. Verify license: `./scripts/generate-license.sh verify-license --license licenses/your-license.json`

### Problem: jq Command Not Found

**Error:**
```
jq: command not found
```

**Solution:**
```bash
# Ubuntu/Debian
sudo apt-get install jq

# macOS
brew install jq

# Verify
jq --version
```

---

## Common Commands Reference

### Generate Keys
```bash
./scripts/generate-license.sh generate-keys
```

### Create License
```bash
./scripts/generate-license.sh create-license \
  --company "company-name" \
  --nodes 100 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/company-name.json
```

### Verify License
```bash
./scripts/generate-license.sh verify-license \
  --license licenses/company-name.json
```

### Build Agent
```bash
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh
```

### Start Agent
```bash
./bin/netsentinel-agent-linux-amd64 \
  -license licenses/company-name.json \
  -v
```

### Check License Expiration
```bash
jq '.expires_at' licenses/company-name.json | xargs -I {} date -d @{} --utc
```

### View All Keys
```bash
cat keys/public.key
cat keys/private.key
```

---

## Next Steps

### 1. Customize Your License

Create a license for your organization:

```bash
./scripts/generate-license.sh create-license \
  --company "your-company-name" \
  --nodes 50 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/your-company-name.json
```

### 2. Deploy to Multiple Nodes

The same binary works with different license files - no rebuild needed!

```bash
# Node 1
./bin/netsentinel-agent-linux-amd64 -license licenses/node-1.json

# Node 2
./bin/netsentinel-agent-linux-amd64 -license licenses/node-2.json

# Node 3
./bin/netsentinel-agent-linux-amd64 -license licenses/node-3.json
```

### 3. Read Full Documentation

For more details, see:
```bash
cat LOCAL_LICENSE_GUIDE.md
cat LICENSE_SYSTEM.md
cat LICENSING_IMPLEMENTATION.md
```

### 4. Explore Agent Logs

The agent logs all 5 startup phases. Use with verbose mode:

```bash
./bin/netsentinel-agent-linux-amd64 \
  -license licenses/your-company.json \
  -v
```

---

## Quick Summary

| Step | What | Time | Command |
|------|------|------|---------|
| 1 | Navigate to project | <1s | `cd ~/AI/netsentinel` |
| 2 | Generate keys | <1s | `./scripts/generate-license.sh generate-keys` |
| 3 | Create license | <1s | `./scripts/generate-license.sh create-license ...` |
| 4 | Verify license | <1s | `./scripts/generate-license.sh verify-license ...` |
| 5 | Build binary | 10-30s | `ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh` |
| 6 | Start agent | <1s | `./bin/netsentinel-agent-linux-amd64 -license ...` |
| **Total** | **Complete setup** | **~5 min** | - |

---

## Security Checklist

Before deploying to production:

- [ ] Private key stored securely (password manager, HSM, etc.)
- [ ] Private key NOT committed to git
- [ ] Public key distributed with build artifacts
- [ ] License files generated per customer/environment
- [ ] License expiration monitored (set renewal reminder 30 days before)
- [ ] Garble obfuscation enabled in builds
- [ ] Agent binary symbol-stripped and path-trimmed
- [ ] License verification tested (expired, tampered, valid)

---

## Support & Documentation

For additional help:

1. **Verify License**: `cat LOCAL_LICENSE_GUIDE.md`
2. **Understand Cryptography**: `cat LICENSE_SYSTEM.md`
3. **Implementation Details**: `cat LICENSING_IMPLEMENTATION.md`
4. **Source Code**: `cat cmd/agent/main.go`

---

## Final Notes

✅ **All 6 steps complete** - You now have a fully functional licensing system  
✅ **Offline verification** - No network calls required  
✅ **Cryptographically secure** - Ed25519 signatures prevent tampering  
✅ **Production ready** - Built with garble obfuscation  
✅ **Scalable** - Deploy same binary with different licenses  

Happy monitoring! 🚀

