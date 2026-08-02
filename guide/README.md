# NetSentinel Setup Guides

This folder contains **step-by-step tutorials** to get you started with NetSentinel.

## Quick Navigation

### 🚀 **Start Here** → [GETTING_STARTED.md](GETTING_STARTED.md)
Complete end-to-end guide with copy-paste commands. Takes **5-10 minutes**.
- Navigate project
- Generate cryptographic keys (Ed25519)
- Create and verify licenses
- Build hardened agent binary
- Start monitoring with license verification
- Verification checklist

### 🔐 **Local Testing & Verification** → [LOCAL_LICENSE_GUIDE.md](LOCAL_LICENSE_GUIDE.md)
Comprehensive testing guide with real scenarios.
- 30-second quick start
- 5-phase setup walkthrough
- 4 verification test scenarios (valid, expired, tampered, wrong key)
- Agent startup procedures (local, Docker, systemd)
- Troubleshooting 6 common issues
- Testing scenarios for license rotation

### 🚢 **Production Deployment** → [DEPLOYMENT_READY.md](DEPLOYMENT_READY.md)
Deployment checklist and best practices.
- Pre-deployment validation
- Multi-node deployment strategies
- License rotation for production
- Monitoring and alerting setup
- Rollback procedures
- Security hardening steps

---

## Folder Structure

```
guide/
├── README.md                    ← You are here
├── GETTING_STARTED.md          (5-10 min quickstart)
├── LOCAL_LICENSE_GUIDE.md      (testing & verification)
└── DEPLOYMENT_READY.md         (production deployment)
```

---

## Typical Workflow

| Step | Guide | Time |
|------|-------|------|
| 1 | **GETTING_STARTED.md** | 5-10 min |
| 2 | **LOCAL_LICENSE_GUIDE.md** (test scenarios) | 10-15 min |
| 3 | **DEPLOYMENT_READY.md** | 15-30 min |

---

## For Reference & Deep Dives

See the **[../docs/](../docs/)** folder for:
- Architecture & cryptographic specifications
- Implementation details
- Phase completion reports
- Performance benchmarks
- Audit reports

---

## Quick Commands Cheat Sheet

```bash
# Navigate to project
cd ~/AI/netsentinel

# Generate keys (first time only)
./scripts/generate-license.sh generate-keys

# Create license
./scripts/generate-license.sh create-license \
  --company "your-company" \
  --nodes 100 \
  --days 365 \
  --private-key keys/private.key \
  --output licenses/your-company.json

# Verify license
./scripts/generate-license.sh verify-license \
  --license licenses/your-company.json

# Build agent
ED25519_PUBLIC_KEY=$(cat keys/public.key) ./scripts/build.sh

# Start agent
./bin/netsentinel-agent-linux-amd64 -license licenses/your-company.json -v
```

---

## Getting Help

1. **Can't run a command?** → See GETTING_STARTED.md "Troubleshooting" section
2. **License not verifying?** → See LOCAL_LICENSE_GUIDE.md "Testing Scenarios"
3. **Ready to deploy?** → See DEPLOYMENT_READY.md
4. **Need technical details?** → See ../docs/ folder

---

## Success Indicators

✅ All 5 phases logged on startup (License → Config → Collectors → Anomaly Engine → Ready)  
✅ License verification PASSED  
✅ Agent monitoring active  
✅ License file created with valid signature  
✅ Binary built with garble obfuscation  

---

**Next Step**: Open [GETTING_STARTED.md](GETTING_STARTED.md) and follow the 6-step process!

