#!/bin/bash
#
# This script creates a Tmux "Interactive Dashboard" with 10 panes.
# Each pane connects to a VM and runs the interactive client.
#
# Usage: ./interactive_dashboard.sh <username>
# Example: ./interactive_dashboard.sh netid
#
# Prerequisites:
#   1. Servers must be running (use ./build_and_start.sh first)
#   2. Client binaries must be built on all VMs
#
# Tmux commands:
#   - Switch between panes: Ctrl+b then arrow keys
#   - Detach from session: Ctrl+b then d
#   - Reattach to session: tmux attach -t interactive_dashboard
#   - Kill session: tmux kill-session -t interactive_dashboard
#

SESSION_NAME="interactive_dashboard"
USERNAME=$1

if [ -z "$USERNAME" ]; then
  echo "Error: Username required"
  echo "Usage: $0 <username>"
  exit 1
fi

# --- Kill any existing session with the same name ---
tmux kill-session -t $SESSION_NAME 2>/dev/null

echo ""
echo "========================================"
echo "Starting Interactive Dashboard"
echo "========================================"
echo ""

# --- Create a new detached session ---
# This creates the first pane (pane 0)
tmux new-session -d -s $SESSION_NAME -n "VMs"

# --- Create panes 1 through 9 ---
# We loop 9 times to create 9 more panes.
# After each split, 'select-layout tiled' re-balances all panes.
echo "Creating 10 panes..."
for i in {1..9}; do
  tmux split-window -v
  tmux select-layout tiled
done

# --- Send SSH commands to panes 0-9 ---
echo "Connecting to all VMs..."
for i in {0..9}; do
  VM_NUM=$((7801 + i))
  HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"

  # Command to SSH in, go to the repo, verify client exists, and run it
  # If client doesn't exist, show error message
  CMD="ssh -t $USERNAME@$HOSTNAME 'cd ~/g78-mp3 && clear && echo \"=== CONNECTED TO $HOSTNAME ===\" && echo \"\" && if [ -f ./bin/client ]; then ./bin/client; else echo \"ERROR: Client not found. Run build_and_start.sh first.\"; echo \"Press Enter to exit...\"; read; fi'"

  tmux send-keys -t $SESSION_NAME:0.$i "$CMD" C-m
done

# --- Final setup ---
echo ""
echo "Dashboard ready!"
echo ""
echo "Tmux commands:"
echo "  - Switch panes: Ctrl+b then arrow keys"
echo "  - Zoom pane: Ctrl+b then z"
echo "  - Detach: Ctrl+b then d"
echo "  - Reattach: tmux attach -t $SESSION_NAME"
echo ""

# Check if we should auto-attach or stay detached
if [ "$2" != "--detached" ]; then
    echo "Attaching to session in 2 seconds..."
    sleep 2
    
    tmux select-pane -t 0
    tmux attach-session -t $SESSION_NAME
else
    echo "Session created in detached mode."
    echo "To attach later: tmux attach -t $SESSION_NAME"
fi