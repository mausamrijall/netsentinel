#!/bin/bash

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║     NetSentinel Deadlock Fix - Copy Fixed Binary              ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Check if running as root
if [[ $EUID -ne 0 ]]; then
   echo "❌ This script must be run as root (use: sudo ./QUICK-FIX.sh)"
   exit 1
fi

echo "🔄 Stopping service..."
systemctl stop netsentinel
sleep 1

echo "📦 Copying fixed binary..."
cp /home/mausam/AI/netsentinel/bin/netsentinel-agent-linux-amd64 /opt/netsentinel/agent
chmod +x /opt/netsentinel/agent

echo "✅ Binary updated"
echo ""

echo "🚀 Starting service..."
systemctl start netsentinel
sleep 2

echo ""
echo "📊 Checking status..."
systemctl status netsentinel --no-pager

echo ""
echo "📈 Monitoring logs..."
journalctl -u netsentinel -n 10 --no-pager

echo ""
echo "✨ Service should now be running without deadlock!"
echo ""
echo "Verify with:"
echo "  sudo systemctl status netsentinel"
echo "  sudo journalctl -u netsentinel -f"
