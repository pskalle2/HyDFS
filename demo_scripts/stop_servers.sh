#!/bin/bash
#
# This script kills all 'server' processes on all 10 VMs.
#
# Usage: ./stop_servers.sh <username>
# Example: ./stop_servers.sh netid

USERNAME=$1

if [ -z "$USERNAME" ]; then
  echo "Error: Username required"
  echo "Usage: $0 <username>"
  exit 1
fi

echo ""
echo "========================================"
echo "Stopping All Servers"
echo "========================================"
echo ""

for i in {7801..7810}; do
  HOSTNAME="fa25-cs425-$i.cs.illinois.edu"
  echo "Stopping server on $HOSTNAME"
  ssh "$USERNAME@$HOSTNAME" "pkill -9 server 2>/dev/null || true" &
done

echo ""
echo "Sending kill commands..."
wait

echo ""
echo "========================================"
echo "All server processes stopped"
echo "========================================"
echo ""