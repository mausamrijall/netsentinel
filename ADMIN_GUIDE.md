# NetSentinel Admin Build Guide

**For Creating Deployment Packages for New Clients**

---

## 🎯 What is admin_build.sh?

A complete automated tool for admins to create deployment packages for clients in a single command.

**One command creates everything:**
- ✅ Unique digital license (Ed25519 signed)
- ✅ Compiled binary (with embedded public key)
- ✅ Installation guide
- ✅ Control center script
- ✅ Complete documentation
- ✅ SHA256 checksums
- ✅ Compressed tar.gz package (ready to ship)

---

## 📋 Quick Reference

**Simplest form:**
```bash
./admin_build.sh --company "Acme Corp" --nodes 100 --days 365
```

**Full form with all options:**
```bash
./admin_build.sh \
  --company "Acme Corp" \
  --company-id acme-corp \
  --nodes 100 \
  --days 365 \
  --subscription annual \
  --version 1.0.1
```

---

## 🚀 Common Use Cases

### Case 1: Create Trial License (Prospect)

```bash
./admin_build.sh \
  --company "ProspectXYZ" \
  --nodes 10 \
  --days 30 \
  --subscription trial
```

**Result:**
- Package: `prospectxyz-deployment-v1.0.1.tar.gz`
- License: 30 days, 10 nodes
- Company ID: auto-generated as `prospectxyz`
- All in `delivery/` folder

### Case 2: Create Annual License (Paying Customer)

```bash
./admin_build.sh \
  --company "TechCorp Inc" \
  --company-id techcorp \
  --nodes 100 \
  --days 365 \
  --subscription annual \
  --version 1.0.1
```

**Result:**
- Package: `techcorp-deployment-v1.0.1.tar.gz`
- License: 365 days, 100 nodes
- Company ID: `techcorp`
- Annual subscription tier

### Case 3: Create Enterprise License

```bash
./admin_build.sh \
  --company "MegaCorp Industries" \
  --company-id megacorp \
  --nodes 500 \
  --days 730 \
  --subscription enterprise \
  --version 1.0.1
```

**Result:**
- Package: `megacorp-deployment-v1.0.1.tar.gz`
- License: 730 days (2 years), 500 nodes
- Company ID: `megacorp`
- Enterprise tier

### Case 4: Monthly Renewal

```bash
./admin_build.sh \
  --company "MonthlyClient" \
  --company-id monthly-client \
  --nodes 50 \
  --days 30 \
  --subscription monthly
```

**Result:**
- Package: `monthly-client-deployment-v1.0.1.tar.gz`
- License: 30 days, 50 nodes
- Can be repeated each month

---

## 📝 Required vs Optional Parameters

### Required:
| Parameter | Description | Example |
|-----------|-------------|---------|
| `--company` | Display name of company | `"Acme Corp"` |
| `--nodes` | Max nodes to monitor | `100` |
| `--days` | License validity in days | `365` |

### Optional:
| Parameter | Description | Default | Example |
|-----------|-------------|---------|---------|
| `--company-id` | Unique ID (auto-generated if not provided) | Auto | `acme-corp` |
| `--subscription` | License tier | `trial` | `annual` |
| `--version` | Version string | `1.0.1` | `1.0.1` |
| `--output` | Output directory | `delivery/` | `/tmp/packages` |
| `--private-key` | Path to private key | `keys/private.key` | `./keys/admin.key` |

---

## 🔑 Subscription Types

| Type | Duration | Price Tier | Use Case |
|------|----------|-----------|----------|
| `trial` | 30 days (usually) | Free | Prospects, POC |
| `monthly` | 30 days | $499/mo | Flexible customers |
| `annual` | 365 days | $5,000/yr | Committed customers |
| `enterprise` | Custom | Custom | Large deployments |

**Example:**
```bash
# Trial
./admin_build.sh --company "Test Corp" --nodes 10 --days 30 --subscription trial

# Monthly
./admin_build.sh --company "Client A" --nodes 50 --days 30 --subscription monthly

# Annual
./admin_build.sh --company "Client B" --nodes 100 --days 365 --subscription annual

# Enterprise (2-year deal)
./admin_build.sh --company "BigCorp" --nodes 500 --days 730 --subscription enterprise
```

---

## 📦 What Gets Generated

### Package Structure:
```
{company-id}-deployment-v{version}.tar.gz
│
├── netsentinel-agent-linux-amd64      (2.3MB compiled binary)
│   ├── Ed25519 license verification embedded
│   ├── Binary obfuscation & hardening
│   └── Symbol stripping for security
│
├── LICENSE.json                       (Unique digital license)
│   ├── Company ID
│   ├── License key
│   ├── Max nodes
│   ├── Expiration date
│   └── Ed25519 digital signature
│
├── start.sh                           (Interactive control center)
│   ├── 14 menu-driven operations
│   ├── Automatic installation
│   └── Service management
│
├── Documentation                      (Complete guides)
│   ├── README.md - Quick start (30 seconds)
│   ├── START_GUIDE.md - Detailed menu guide
│   ├── INSTALL.md - Feature list
│   └── DEPLOYMENT-INFO.txt - Package info
│
└── CHECKSUMS.txt                      (SHA256 verification)
    └── Verify files aren't corrupted
```

### Package Size:
- Typical: **1.1 MB** (compressed)
- Expands to: **~3.5 MB** when extracted

---

## 🔄 Step-by-Step Example

### Scenario: Create package for "Acme Corp"

**Step 1: Run the admin tool**
```bash
./admin_build.sh --company "Acme Corp" --nodes 100 --days 365
```

**Step 2: Confirm configuration**
```
═══════════════════════════════════════════════════════
  NetSentinel Admin Build Tool - Configuration
═══════════════════════════════════════════════════════

Building deployment package with:

  Company:          Acme Corp
  Company ID:       acme-corp
  Max Nodes:        100
  License Type:     trial
  Duration:         365 days
  Version:          1.0.1
  Output:           delivery/

Proceed with creating deployment package? (y/N): y
```

**Step 3: Watch the build process**
```
[✓] Directories created
[✓] License created
[✓] License verification passed
[✓] Binary built
[✓] Deployment directory created
[✓] SHA256 checksums generated
[✓] Package compressed
```

**Step 4: Get the output**
```
═══════════════════════════════════════════════════════
✅ DEPLOYMENT PACKAGE CREATED SUCCESSFULLY
═══════════════════════════════════════════════════════

Package Details:

  Package Name:    acme-corp-deployment-v1.0.1
  Full Name:       acme-corp-deployment-v1.0.1.tar.gz
  Location:        delivery/acme-corp-deployment-v1.0.1.tar.gz
  Size:            1.1M

Package Ready for Distribution! 🚀
```

---

## 📧 After Creating Package

### Option 1: Email to Customer
```bash
mail -s "NetSentinel Deployment Package" admin@acmecorp.com \
  -a delivery/acme-corp-deployment-v1.0.1.tar.gz
```

### Option 2: Upload to Server
```bash
scp delivery/acme-corp-deployment-v1.0.1.tar.gz \
  admin@server:/var/www/downloads/
```

### Option 3: Upload to Cloud
```bash
aws s3 cp delivery/acme-corp-deployment-v1.0.1.tar.gz \
  s3://your-bucket/netsentinel/
```

### Option 4: Create Download Link
```bash
# Copy to web server
cp delivery/acme-corp-deployment-v1.0.1.tar.gz /var/www/html/downloads/

# Send customer: https://yoursite.com/downloads/acme-corp-deployment-v1.0.1.tar.gz
```

---

## 👥 Customer Instructions (Include with Package)

When you send the package, include these instructions:

```
1. Extract the package:
   tar -xzf acme-corp-deployment-v1.0.1.tar.gz
   cd acme-corp-deployment-v1.0.1

2. Verify files (important for security):
   sha256sum -c CHECKSUMS.txt

3. Install the agent:
   sudo ./start.sh --install

4. Follow the interactive wizard:
   • Verify license
   • Install binary
   • Create configuration
   • Setup systemd service
   • Start monitoring

5. Done! Agent is now monitoring your system.

For help:
   ./start.sh --help
   ./start.sh --status
```

---

## 🔒 Security Considerations

### Backup Private Key
```bash
# NEVER lose this! (Already stored in keys/private.key)
cp keys/private.key keys/private.key.backup-$(date +%Y%m%d)
chmod 600 keys/private.key.backup-*
```

### Verify Package Integrity
```bash
# Before sending to customer, verify:
cd delivery/acme-corp-deployment-v1.0.1/
sha256sum -c CHECKSUMS.txt
# Should show all OK
```

### Keep Package File Secure
```bash
# These contain unique licenses - don't share publicly
ls -la delivery/*.tar.gz
chmod 600 delivery/*.tar.gz
```

---

## 📊 Managing Multiple Clients

### Create a client list:
```bash
# Create and track clients
cat > clients.txt << 'EOF'
Company,Company ID,Nodes,Days,Type,Version,Created
Acme Corp,acme-corp,100,365,annual,1.0.1,2026-08-02
TechCorp,techcorp,50,30,monthly,1.0.1,2026-08-02
StartupXYZ,startupxyz,10,30,trial,1.0.1,2026-08-02
EOF
```

### Create all packages in a loop:
```bash
# Create packages for multiple clients
./admin_build.sh --company "Acme Corp" --nodes 100 --days 365 --subscription annual
./admin_build.sh --company "TechCorp" --nodes 50 --days 30 --subscription monthly
./admin_build.sh --company "StartupXYZ" --nodes 10 --days 30 --subscription trial

# View all packages
ls -lh delivery/*.tar.gz
```

---

## 🆘 Troubleshooting

### "Private key not found"
```bash
# Check key exists
ls -la keys/private.key

# If missing, you need to generate keys first:
./scripts/generate-license.sh generate-keys
```

### "Package already exists"
```bash
# The tool will overwrite existing packages
# If you want to keep old version, rename it first:
mv delivery/acme-corp-deployment-v1.0.1.tar.gz \
   delivery/acme-corp-deployment-v1.0.0.tar.gz
```

### "Checksum verification failed"
```bash
# Customer should verify:
cd extracted-directory/
sha256sum -c CHECKSUMS.txt

# If failed, download package again
# May be corrupted during transfer
```

### License won't verify
```bash
# Check binary and license match:
./bin/netsentinel-agent-linux-amd64 -license LICENSE.json -v

# If fails, regenerate package:
./admin_build.sh --company "Name" --nodes 100 --days 365 --version 1.0.1
```

---

## 📈 Common Workflows

### Daily: Create New Trial Package
```bash
# 1. Get company name from sales
COMPANY="New Prospect Inc"

# 2. Create package
./admin_build.sh --company "$COMPANY" --nodes 10 --days 30 --subscription trial

# 3. Send to prospect
# (Sales team sends download link)
```

### Weekly: Create Paying Customer Package
```bash
# 1. Deal closed, company signs up for annual
COMPANY="Signing Company"
NODES=100

# 2. Create package
./admin_build.sh --company "$COMPANY" --nodes $NODES --days 365 --subscription annual

# 3. Send to customer
scp delivery/*deployment*.tar.gz admin@customer.com:/tmp/
```

### Monthly: Create Renewal Packages
```bash
# For monthly subscribers, create fresh packages each month

# Client A renewal
./admin_build.sh --company "MonthlyClient" --nodes 50 --days 30 --subscription monthly

# Send updated license
```

---

## 🎯 Best Practices

✅ **DO:**
- Create unique company ID (lowercase, hyphens)
- Verify checksums before sending
- Backup private key regularly
- Track all created packages
- Test packages locally before sending
- Set license expiration 30 days in future (for renewals)

❌ **DON'T:**
- Expose private key
- Use version number for company ID
- Skip checksum verification
- Mix subscription types per client
- Send unverified packages
- Hardcode paths (use relative paths)

---

## 📚 Related Files

- **admin_build.sh** - This tool (executable)
- **scripts/generate-license.sh** - License generation utility
- **keys/private.key** - KEEP SECURE
- **keys/public.key** - Used in binary
- **delivery/** - Output location for packages
- **licenses/** - All generated licenses stored here
- **bin/netsentinel-agent-linux-amd64** - Latest compiled binary

---

## 🔗 Quick Links

```bash
# View all packages
ls -lh delivery/*.tar.gz

# View all licenses
ls -lh licenses/*.json

# View package contents without extracting
tar -tzf delivery/acme-corp-deployment-v1.0.1.tar.gz

# Verify package integrity
cd delivery/acme-corp-deployment-v1.0.1/
sha256sum -c CHECKSUMS.txt
```

---

## 📞 Support

**For admins building packages:**
- Check syntax: `./admin_build.sh --help`
- See example: `./admin_build.sh --company "Test" --nodes 10 --days 30`

**For customers using packages:**
- Include START_GUIDE.md in package
- Provide email: support@netsentinel.io
- Point to included docs

---

## ✨ Summary

**One command does everything:**
```bash
./admin_build.sh --company "Company Name" --nodes 100 --days 365
```

**You get:**
- ✅ Unique license file
- ✅ Compiled binary (v1.0.1)
- ✅ All documentation
- ✅ Ready-to-ship package

**Customer gets:**
- ✅ Easy installation (sudo ./start.sh --install)
- ✅ Instant monitoring
- ✅ Complete guides

**Everyone wins!** 🚀

---

**Created:** August 2, 2026  
**Version:** 1.0.1  
**Tool:** admin_build.sh
