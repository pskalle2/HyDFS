#!/bin/bash
#
# This script creates a Tmux "Interactive Dashboard" with 10 panes.
# It first creates 10 equal-sized panes, then sends the SSH commands to each.
#

SESSION_NAME="interactive_dashboard"
USERNAME="vmadhan2"

# --- Kill any existing session with the same name ---
tmux kill-session -t $SESSION_NAME 2>/dev/null
echo "Starting $SESSION_NAME..."

# --- Create a new detached session ---
# This creates the first pane (pane 0)
tmux new-session -d -s $SESSION_NAME -n "VMs"

# --- Create panes 2 through 10 ---
# This is the NEW "tmux logic"
# We loop 9 times to create 9 more panes.
# After each split, 'select-layout tiled' re-balances all panes.
echo "Creating 9 additional panes..."
for i in {1..9}; do
  tmux split-window -v
  tmux select-layout tiled
done

# --- Send SSH commands to panes 0-9 ---
# This is the ORIGINAL "ssh logic" from your script
echo "Sending SSH commands to all 10 panes..."
for i in {0..9}; do
  VM_NUM=$((7801 + i))
  HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"
  
  # Command to SSH in, go to the repo, and RUN THE CLIENT
  CMD="ssh -t $USERNAME@$HOSTNAME 'cd ~/g78-mp3; clear; echo *** CONNECTED TO $HOSTNAME ***; ./bin/client'"
  
  tmux send-keys -t $SESSION_NAME:0.$i "$CMD" C-m
done

# --- Final setup ---
tmux select-pane -t 0
tmux attach-session -t $SESSION_NAME