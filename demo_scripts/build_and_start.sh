#!/bin/bash
#
# This script builds and starts the server on all 10 VMs.
# It assumes you have already cloned the 'g78-mp3' repo in your home dir.
#
# Usage: ./build_and_start.sh <username>
# Example: ./build_and_start.sh netid

set -e  # Exit on error

USERNAME=$1

if [ -z "$USERNAME" ]; then
  echo "Error: Username required"
  echo "Usage: $0 <username>"
  exit 1
fi

# Stagger the start: Introducer first, then the rest.
HOSTS_INTRO="fa25-cs425-7801.cs.illinois.edu"
HOSTS_OTHERS=(
"fa25-cs425-7802.cs.illinois.edu"
"fa25-cs425-7803.cs.illinois.edu"
"fa25-cs425-7804.cs.illinois.edu"
"fa25-cs425-7805.cs.illinois.edu"
"fa25-cs425-7806.cs.illinois.edu"
"fa25-cs425-7807.cs.illinois.edu"
"fa25-cs425-7808.cs.illinois.edu"
"fa25-cs425-7809.cs.illinois.edu"
"fa25-cs425-7810.cs.illinois.edu"
)

# --- Define the remote command to run ---
# This command does:
# 1. cd into the cloned repo
# 2. Create bin directory if it doesn't exist
# 3. Build the server
# 4. Build the client
# 5. Kill any old server process
# 6. Start the new server in the background using 'nohup'
#    (Logs will go to ~/server.log)
REMOTE_CMD="
  set -e;
  echo '=== Building on \$(hostname) ===';
  cd ~/g78-mp3 || exit 1;
  mkdir -p bin;

  echo 'Building server...';
  go build -o bin/server ./cmd/server || exit 1;

  echo 'Building client...';
  go build -o bin/client ./cmd/client || exit 1;

  echo 'Building plot measurement tools...';
  go build -o bin/plot_a_overheads ./cmd/plot_a_overheads 2>/dev/null || true;
  go build -o bin/plot_b_rebalancing ./cmd/plot_b_rebalancing 2>/dev/null || true;
  go build -o bin/plot_c_merge ./cmd/plot_c_merge 2>/dev/null || true;
  go build -o bin/plot_d_submerge ./cmd/plot_d_submerge 2>/dev/null || true;

  echo 'Stopping any existing server...';
  pkill -9 server 2>/dev/null || true;
  sleep 1;

  echo 'Starting server...';
  rm -f ~/server.log;
  nohup ./bin/server > ~/server.log 2>&1 &
  sleep 1;

  echo '=== Server started on \$(hostname) ===';
  tail -n 3 ~/server.log;
"

# --- Start the Introducer (7801) ---
echo ""
echo "========================================"
echo "STEP 1: Starting Introducer"
echo "========================================"
echo "Connecting to: $HOSTS_INTRO"
echo ""

ssh -t "$USERNAME@$HOSTS_INTRO" "$REMOTE_CMD"

echo ""
echo "Introducer is UP!"
echo ""

# --- Wait for introducer to be ready ---
echo "Waiting 3 seconds for introducer to initialize..."
sleep 3

# --- Start all other VMs ---
echo ""
echo "========================================"
echo "STEP 2: Starting Other Nodes"
echo "========================================"
echo ""

for HOSTNAME in "${HOSTS_OTHERS[@]}"; do
  echo "Starting: $HOSTNAME"
  ssh "$USERNAME@$HOSTNAME" "$REMOTE_CMD" &
  sleep 0.5  # Small stagger to avoid overwhelming the introducer
done

echo ""
echo "Waiting for all nodes to start..."
wait

echo ""
echo "========================================"
echo "ALL SERVERS ARE UP!"
echo "========================================"
echo ""
