#!/bin/bash
#
# This script builds and starts the server on all 10 VMs.
# It assumes you have already cloned the 'g78-mp3' repo in your home dir.
#

USERNAME="vmadhan2"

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
# This command does 5 things:
# 1. cd into the cloned repo
# 2. Build the server
# 3. Build the client
# 4. Kill any old server process
# 5. Start the new server in the background using 'nohup'
#    (Logs will go to ~/server.log)
REMOTE_CMD="
  echo '--- Building on \$(hostname) ---';
  cd ~/g78-mp3;
  go build -o bin/server ./cmd/server;
  go build -o bin/client ./cmd/client;
  
  echo '--- Starting server on \$(hostname) ---';
  pkill server;
  rm -f ~/server.log;
  nohup ./bin/server > ~/server.log 2>&1 &
  echo '--- Server started ---';
"

# --- Start the Introducer (7801) ---
echo "--- Connecting to Introducer: $HOSTS_INTRO ---"
ssh -t "$USERNAME@$HOSTS_INTRO" "$REMOTE_CMD"
echo "--- Introducer is UP ---"
echo ""

# --- Wait 5 seconds ---
echo "--- Waiting 5 seconds before starting other nodes... ---"
sleep 5

# --- Start all other VMs ---
for HOSTNAME in "${HOSTS_OTHERS[@]}"; do
  echo "--- Connecting to: $HOSTNAME ---"
  ssh -t "$USERNAME@$HOSTNAME" "$REMOTE_CMD" &
done

echo "--- All server processes are being started. Waiting for jobs to finish... ---"
wait
echo "--- All VMs are UP! ---"