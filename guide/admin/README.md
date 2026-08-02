# NetSentinel Admin Guide

**For: IT Administrators, Sales Teams, and Deployment Managers**

This guide covers the complete admin workflow to:
- Generate cryptographic keys
- Create unique licenses for each client
- Compile the agent binary with embedded keys
- Package everything for client distribution
- Monitor and manage licenses

---

## Table of Contents

1. [Quick Overview](#quick-overview)
2. [Architecture & Security](#architecture--security)
3. [Admin Workflow (5 Steps)](#admin-workflow-5-steps)
4. [Client Delivery Package](#client-delivery-package)
5. [License Management](#license-management)
6. [Troubleshooting](#troubleshooting)

---

## Quick Overview

### What You'll Do
- Generate Ed25519 cryptographic keys (once)
- Create signed licenses for each client
- Compile the agent with public key embedded
- Give clients the compiled binary + their license file
- Clients run the binary with their license

### What Gets Generated
```
admin/
├── keys/
│   ├── public.key          (shared with all builds)
│   └── private.key         (kept secret, generates signatures)
├── licenses/
│   ├── acme-corp.json      (signed license for Acme Corp)
│   ├── tech-startup.json   (signed license for Tech Startup)
│   └── enterprise-co.json  (signed license for Enterprise Co)
└── clients/
    ├── acme-corp/
    │   ├── bin/netsentinel-agent-linux-amd64 (compiled binary)
    │   ├── LICENSE-acme-corp.json            (their license)
    │   └── INSTALL.md                        (setup instructions)
    ├── tech-startup/
    │   ├── bin/netsentinel-agent-linux-amd64
    │   ├── LICENSE-tech-startup.json
    │   └── INSTALL.md
    └── enterprise-co/
        ├── bin/netsentinel-agent-linux-amd64
        ├── LICENSE-enterprise-co.json
        └── INSTALL.md
```

---

## Architecture & Security

### Why This Approach?

**Offline Verification**: Each binary verifies its license WITHOUT calling home
- No network dependency
- Works in air-gapped networks
- No single point of failure
- Fast verification (<100µs)

**Ed25519 Signatures**: Military-grade cryptography (RFC 8032)
- Admin signs each license with private key
- Binary checks signature with public key
- Impossible to forge without private key
- Tamper-proof (any change breaks signature)

**Public Key Embedding**: Build-time injection via `-ldflags`
- Public key compiled into each binary
- No separate key files to manage
- Binary self-contained and portable

### Security Properties

✅ **Only admin can create licenses** (has private key)  
✅ **Clients cannot forge licenses** (don't have private key)  
✅ **Licenses cannot be modified** (signature validates everything)  
✅ **Offline verification works** (no server calls needed)  
✅ **Expiration enforced** (Unix timestamp comparison in binary)  

---

## Admin Workflow (5 Steps)

### Step 1: Initialize Keys (Once)

**Time**: <1 minute | **Frequency**: One-time setup

Navigate to NetSentinel project:
```bash
cd ~/AI/netsentinel
```

Generate cryptographic keys:
```bash
./scripts/generate-license.sh generate-keys
```

**Output**:
```
Public key:  ./keys/public.key
Private key: ./keys/private.key (mode 0600)

Public Key (base64):
AAAAAAAAAAA...AAAAAAAAA (44 characters)

Private Key (base64, keep secret):
AAAAAAAAAAA...AAAAAAAAA (88 characters)

[!] KEEP THE PRIVATE KEY SECRET [!]
```

**What happens**:
- Public key goes into every build
- Private key stays in `./keys/private.key` (mode 0600)
- **BACKUP THIS PRIVATE KEY** → Password manager or secure location

### Step 2: Create License for Client

**Time**: <30 seconds per client | **Frequency**: For each new client

Create a unique signed license:
```bash
./scripts/generate-license.sh create-license \
  --company "acme-corp" \
  --nodes 100 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/acme-corp.json
```

**Parameters**:
- `--company`: Client company name (alphanumeric, lowercase, hyphens OK)
- `--nodes`: Max monitored nodes they can run on (1-10000)
- `--days`: License validity period in days (1-3650)
- `--private-key`: Path to private key (auto-signs)
- `--output`: Where to save the signed license

**Output**:
```
License created: licenses/acme-corp.json

License Information:
  Company ID:  acme-corp
  License Key: LICENSE-1720000000
  Max Nodes:   100
  Expires:     2025-08-01 (365 days remaining)
  Status:      VALID
```

**License file** (`licenses/acme-corp.json`):
```json
{
  "company_id": "acme-corp",
  "license_key": "LICENSE-1720000000",
  "max_nodes": 100,
  "expires_at": 1751536000,
  "signature": "base64_encoded_ed25519_signature..."
}
```

### Step 3: Verify License (Optional)

**Time**: <1 second | **Frequency**: Before giving to client (recommended)

Verify the signature is valid:
```bash
./scripts/generate-license.sh verify-license \
  --license licenses/acme-corp.json
```

**Output**:
```
Verification PASSED

License Information:
  Company ID:  acme-corp
  License Key: LICENSE-1720000000
  Max Nodes:   100
  Expires:     2025-08-01 15:04:05 UTC (365 days remaining)
  Status:      VALID
```

### Step 4: Build Agent Binary with Public Key

**Time**: 15-30 seconds | **Frequency**: Once per public key release

Build the compiled binary with embedded public key:
```bash
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh
```

**What happens**:
- Reads public key from `keys/public.key`
- Compiles with `-X internal/license.PublicKeyEd25519=<public-key>`
- Applies garble obfuscation (binary hardening)
- Creates cross-platform binaries (amd64, arm64)

**Output**:
```
NetSentinel Obfuscated Build Pipeline
========================================
✓ garble found - Building with obfuscation...
  Building netsentinel-agent (Linux amd64, obfuscated)...
  ✓ netsentinel-agent-linux-amd64
  Building netsentinel-agent (Linux arm64, obfuscated)...
  ✓ netsentinel-agent-linux-arm64

Binary Output:
-rwxr-xr-x  15M  netsentinel-agent-linux-amd64
-rwxr-xr-x  15M  netsentinel-agent-linux-arm64
```

**Binaries created**:
- `bin/netsentinel-agent-linux-amd64` (for 64-bit x86)
- `bin/netsentinel-agent-linux-arm64` (for ARM-based systems)

### Step 5: Package for Client Delivery

**Time**: <2 minutes per client | **Frequency**: For each client

Create a delivery package:
```bash
# Create directory for this client
mkdir -p client-packages/acme-corp

# Copy binary
cp bin/netsentinel-agent-linux-amd64 client-packages/acme-corp/

# Copy their license
cp licenses/acme-corp.json client-packages/acme-corp/LICENSE.json

# Copy client guide (see Client Delivery Package section)
cp guide/admin/CLIENT-INSTALL-GUIDE.md client-packages/acme-corp/INSTALL.md

# Create a checksum for verification
cd client-packages/acme-corp && sha256sum * > CHECKSUMS.txt && cd -

# Create a tarball for delivery
tar -czf client-packages/acme-corp-deployment.tar.gz client-packages/acme-corp/

# Show what was created
ls -lah client-packages/acme-corp-deployment.tar.gz
```

**Package contents**:
```
acme-corp-deployment.tar.gz
├── netsentinel-agent-linux-amd64    (15MB compiled binary)
├── LICENSE.json                     (digitally signed license)
├── INSTALL.md                       (setup instructions for client)
└── CHECKSUMS.txt                    (verification checksums)
```

---

## Client Delivery Package

### What Clients Receive

Each client gets a compressed tarball:
```
client-name-deployment.tar.gz
├── netsentinel-agent-linux-amd64    (ready to run)
├── LICENSE.json                     (unique for them)
├── INSTALL.md                       (how to set up)
└── CHECKSUMS.txt                    (verify no corruption)
```

### Distribution Methods

**Option 1: Direct Download**
```bash
# Give them the URL
https://your-server.com/downloads/acme-corp-deployment.tar.gz
```

**Option 2: Email with Security**
```bash
# Split large files for email
split -b 5M client-packages/acme-corp-deployment.tar.gz \
  client-packages/acme-corp-deployment.tar.gz.part-

# Send parts via email
# Client reassembles:
cat acme-corp-deployment.tar.gz.part-* > deployment.tar.gz
```

**Option 3: Secure Transfer**
```bash
# Use secure channel
scp client-packages/acme-corp-deployment.tar.gz \
  admin@client-server:/tmp/

# Or use SFTP, S3, etc.
```

### Client Setup Process

Once client receives package, they:
```bash
# Extract
tar -xzf acme-corp-deployment.tar.gz

# Verify checksums
sha256sum -c CHECKSUMS.txt

# Move to system
sudo mv netsentinel-agent-linux-amd64 /opt/netsentinel-agent
sudo cp LICENSE.json /etc/netsentinel/license.json

# Run
/opt/netsentinel-agent -license /etc/netsentinel/license.json -v
```

---

## License Management

### Track All Licenses

Create a spreadsheet to track:
```
Company      | Nodes | Expires    | Status  | License File
-------------|-------|------------|---------|------------------
Acme Corp    | 100   | 2025-08-01 | Active  | licenses/acme-corp.json
Tech Startup | 50    | 2025-09-15 | Active  | licenses/tech-startup.json
Enterprise Co| 500   | 2026-02-28 | Expiring| licenses/enterprise-co.json
```

### Check Expiration

List all licenses with expiration dates:
```bash
for f in licenses/*.json; do
  echo "=== $(basename $f) ===" && \
  ./scripts/generate-license.sh verify-license --license "$f" | grep -E "Company|Max|Expires"
done
```

### Renewal Process

When a client's license is expiring:

1. **Notify client** (30 days before expiration)
2. **Create renewal license**:
   ```bash
   ./scripts/generate-license.sh create-license \
     --company "acme-corp" \
     --nodes 100 \
     --days 365 \
     --private-key keys/private.key \
     --output licenses/acme-corp-2025.json
   ```
3. **Deliver new package** with updated license
4. **Client updates** their license file and restarts

### Revocation (Emergency Only)

If a license needs to be revoked (client breached terms, unpaid, etc.):

1. **Remove from database** (if using server-side tracking)
2. **Document reason** in audit log
3. **Contact client** to stop using binary
4. **Create new license** for compliant client if applicable

**Note**: Offline verification cannot check revocation status. Revocation only works for server-based verification (optional addon).

---

## Common Admin Tasks

### Task 1: Audit Trail

See all licenses created and when:
```bash
ls -lah licenses/*.json
```

### Task 2: Generate Multiple Licenses

Create licenses for multiple clients at once:
```bash
cat << 'EOF' > clients.txt
acme-corp,100,365
tech-startup,50,180
enterprise-co,500,730
small-biz,10,90
EOF

while IFS=, read company nodes days; do
  echo "Creating license for $company..."
  ./scripts/generate-license.sh create-license \
    --company "$company" \
    --nodes "$nodes" \
    --days "$days" \
    --private-key keys/private.key \
    --output "licenses/$company.json"
done < clients.txt
```

### Task 3: Distribute to Multiple Clients

Batch package creation:
```bash
for company in acme-corp tech-startup enterprise-co; do
  mkdir -p "client-packages/$company"
  cp "bin/netsentinel-agent-linux-amd64" "client-packages/$company/"
  cp "licenses/$company.json" "client-packages/$company/LICENSE.json"
  cp "guide/admin/CLIENT-INSTALL-GUIDE.md" "client-packages/$company/INSTALL.md"
  cd "client-packages/$company" && sha256sum * > CHECKSUMS.txt && cd -
  tar -czf "client-packages/$company-deployment.tar.gz" "client-packages/$company/"
  echo "✓ $company package ready"
done
```

### Task 4: Key Backup

**CRITICAL**: Backup your private key securely:
```bash
# Copy to secure location
cp keys/private.key ~/backup/netsentinel-private-key-$(date +%Y%m%d).key

# Encrypt it
openssl enc -aes-256-cbc -in ~/backup/netsentinel-private-key-*.key \
  -out ~/backup/netsentinel-private-key-*.key.enc

# Store in password manager or HSM
# Keep encrypted copy in backup location
```

---

## Troubleshooting

### Problem: "Permission denied" on private key

**Error**:
```
./scripts/generate-license.sh: permission denied: ./keys/private.key
```

**Solution**:
```bash
# Fix permissions
chmod 0600 keys/private.key

# Verify
ls -la keys/private.key
# Should show: -rw------- 1 mausam mausam
```

### Problem: License verification fails

**Error**:
```
Verification FAILED
invalid signature - field was modified
```

**Solution**:
1. Check license file wasn't edited:
   ```bash
   cat licenses/acme-corp.json | jq .
   ```
2. Recreate license if corrupted:
   ```bash
   ./scripts/generate-license.sh create-license \
     --company "acme-corp" \
     --nodes 100 \
     --days 365 \
     --private-key keys/private.key \
     --output licenses/acme-corp.json
   ```

### Problem: Build fails to find garble

**Error**:
```
garble: command not found
```

**Solution**:
```bash
# Install garble
go install github.com/burrowers/garble@latest

# Or build without garble (uses standard Go build)
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh
# Will automatically detect and use standard build if garble unavailable
```

### Problem: Public key not embedding in binary

**Error**:
```
Binary verifies with empty public key
```

**Solution**:
1. Check public key file:
   ```bash
   cat keys/public.key
   # Should output 44-character base64 string
   ```
2. Rebuild with explicit public key:
   ```bash
   ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh
   echo "Public key used: $ED25519_PUBLIC_KEY"
   ```

---

## Best Practices

✅ **Backup private key** — Store in secure location (encrypted)  
✅ **Track all licenses** — Keep spreadsheet of clients and expiration dates  
✅ **Verify before delivery** — Always test license before giving to client  
✅ **Document package contents** — Include INSTALL.md with every delivery  
✅ **Version your builds** — Track which clients have which binary versions  
✅ **Set expiration reminders** — Notify clients 30 days before expiration  
✅ **Audit trail** — Keep logs of who created/approved each license  
✅ **Secure key storage** — Never share private key, never commit to git  

---

## Next Steps

1. **For first-time setup**: Follow steps 1-5 above
2. **To deliver to a client**: Follow "Package for Client Delivery" section
3. **For ongoing management**: Use "License Management" section
4. **For troubleshooting**: Refer to "Troubleshooting" section

---

**Admin Guide Complete!**

For client setup instructions, see [CLIENT-INSTALL-GUIDE.md](CLIENT-INSTALL-GUIDE.md)

