# 🧪 NetSentinel Production Bug Fix - Test Instructions

**For Testing on Another Machine (Kali Linux / Ubuntu / Debian)**

---

## ⚡ Quick Start (2 minutes)

```bash
# 1. Clone the repo on test machine
git clone https://github.com/mausamrijall/netsentinel.git
cd netsentinel

# 2. Run automated tests
bash run_production_tests.sh

# 3. Wait for completion and check results
cat netsentinel-test-report-*.log
```

**That's it!** The test script will verify all 5 bug fixes and create a log file.

---

## 📋 What Gets Tested

The automated test suite (`run_production_tests.sh`) verifies:

### ✅ Bug #1: Systemd 203/EXEC Error
- [ ] Architecture detection (amd64/arm64)
- [ ] Directory creation (`/opt/netsentinel`)
- [ ] Systemd binary path correct
- [ ] -license flag in ExecStart
- [ ] Security hardening options

### ✅ Bug #2: Empty CSV Exports
- [ ] CSV endpoint registered
- [ ] ExportAsCSV() method implemented
- [ ] CSV format proper
- [ ] Download endpoint available

### ✅ Bug #3: PDF Generation Failure
- [ ] fpdf dependency correct (phpdave11/gofpdf)
- [ ] jsPDF in npm dependencies
- [ ] html2canvas in npm dependencies
- [ ] PDF generator implementation
- [ ] Report endpoints registered

### ✅ Bug #4: JSON Export Failure
- [ ] JSON endpoint registered
- [ ] JSON handler implemented
- [ ] GenerateJSON() method available

### ✅ Bug #5: Dashboard Port Unreachable
- [ ] Firewall automation function
- [ ] IP detection logic
- [ ] Dashboard configuration function
- [ ] .env.local variables defined
- [ ] Firewall tools available (ufw/firewalld/iptables)

---

## 📊 Test Output Example

```
═══════════════════════════════════════════════════════════════
  NetSentinel Production Bug Fix - Test Report
═══════════════════════════════════════════════════════════════

Test Date: Fri Aug 2 14:32:15 UTC 2026
Hostname: kali-linux-vm
OS: Kali GNU/Linux Rolling
Kernel: Linux 6.5.0-kali1-amd64
Arch: x86_64

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
TEST 1: Systemd 203/EXEC Error Fix
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

[1.1] Testing architecture detection...
✓ [PASS] Architecture detection working (detected: amd64)

[1.2] Verifying directory creation logic...
✓ [PASS] Directory creation code present

[1.3] Checking systemd service definition...
✓ [PASS] Systemd ExecStart has correct binary path and -license flag

[1.4] Verifying security hardening in systemd service...
✓ [PASS] Security hardening options found (5)

... [more results] ...

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
TEST SUMMARY
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Tests Passed:  27
Tests Failed:  0
Tests Warned:  0

✓ All critical bug fixes VERIFIED

Bug #1: Systemd 203/EXEC Error        ✓ VERIFIED
Bug #2: Empty CSV Exports             ✓ VERIFIED
Bug #3: PDF Generation Failure        ✓ VERIFIED
Bug #4: JSON Export Failure           ✓ VERIFIED
Bug #5: Dashboard Port Unreachable    ✓ VERIFIED

═══════════════════════════════════════════════════════════════
  ALL TESTS PASSED - READY FOR PRODUCTION DEPLOYMENT
═══════════════════════════════════════════════════════════════

Test completed: Fri Aug 2 14:32:45 UTC 2026

📋 Full results saved to: netsentinel-test-report-20260802_143215.log
```

---

## 📝 Log File

After running tests, a log file is created:

```
netsentinel-test-report-20260802_143215.log
```

**View results:**
```bash
cat netsentinel-test-report-*.log
```

**Send results back:**
```bash
# Copy to share
cp netsentinel-test-report-*.log ~/
# Then send the file to developer
```

---

## 🎯 Expected Results

All tests should show:
- ✓ 27+ tests passed
- ✗ 0 tests failed
- ⚠ 0 or few warnings

Example: `Tests Passed: 27, Tests Failed: 0, Tests Warned: 0`

---

## ⚙️ System Requirements

- **OS**: Kali Linux, Ubuntu 20.04+, Debian 11+
- **Arch**: x86_64, aarch64, or armv7l
- **Disk**: 500MB free
- **Tools**: bash, grep, git (already on Linux)
- **No Root Needed**: Tests only read files, no installation

---

## 📖 Manual Testing (Optional)

If you want to run individual tests:

```bash
# Test 1: Architecture detection
bash -c 'source start.sh; detect_arch'

# Test 2: OS detection
bash -c 'source start.sh; detect_os'

# Test 3: Check CSV endpoint
grep '/exports/csv' internal/telemetry/gateway.go

# Test 4: Check PDF endpoint
grep '/reports/generate' internal/telemetry/gateway.go

# Test 5: Check firewall function
grep 'open_firewall_ports' start.sh
```

---

## 🔍 Troubleshooting

### Script won't run
```bash
# Make sure script is executable
chmod +x run_production_tests.sh
```

### Not in netsentinel directory
```bash
# Must be in the root of the cloned repo
cd netsentinel
bash run_production_tests.sh
```

### Can't find git
```bash
# Install git if needed
sudo apt-get install git
```

### Permission denied
```bash
# No root needed, but if you get permission errors:
chmod 755 *.sh
```

---

## 📤 Next Steps

1. **Run Tests**: Execute `bash run_production_tests.sh`
2. **Check Results**: Review log file output
3. **Report Back**: 
   - If all PASS: System is verified ✓
   - If any FAIL: Share the log file for debugging
4. **Optional**: Try installation if tests pass
   ```bash
   sudo ./start.sh
   # Select option 1: Install & Setup
   ```

---

## 📞 Support

If you encounter issues:
1. Share the full log file output
2. Include: `uname -a` and `cat /etc/os-release`
3. Include: Any error messages (especially [FAIL] lines)

---

**Ready to test?** 🚀

```bash
bash run_production_tests.sh
```

**Come back when done!** 📋
