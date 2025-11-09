#!/bin/bash
#
# This script creates a Tmux "Tmp Directory Dashboard" with 10 panes.
# Each pane connects to a VM and navigates to g78-mp3/tmp.
#
# Usage: ./tmp_dashboard.sh <username>
# Example: ./tmp_dashboard.sh netid
#
# Tmux commands:
#   - Switch between panes: Ctrl+b then arrow keys
#   - Detach from session: Ctrl+b then d
#   - Reattach to session: tmux attach -t tmp_dashboard
#   - Kill session: tmux kill-session -t tmp_dashboard
#

SESSION_NAME="tmp_dashboard"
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
echo "Starting Tmp Directory Dashboard"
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

  # Command to SSH in, go to the tmp directory
  CMD="ssh -t $USERNAME@$HOSTNAME 'cd ~/g78-mp3/tmp && clear && echo \"=== CONNECTED TO $HOSTNAME ===\" && echo \"=== Current directory: ~/g78-mp3/tmp ===\" && echo \"\" && bash'"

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
echo "Attaching to session in 2 seconds..."
sleep 2

tmux select-pane -t 0
tmux attach-session -t $SESSION_NAME
