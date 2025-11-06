#!/bin/bash
#
# This script creates a Tmux "Interactive Dashboard" with 10 panes.
# Each pane is an SSH session that logs in, CAs to the repo,
# and starts the interactive client.
#

SESSION_NAME="interactive_dashboard"
USERNAME="vmadhan2"

# --- Kill any existing session with the same name ---
tmux kill-session -t $SESSION_NAME 2>/dev/null
echo "Starting $SESSION_NAME..."

# --- Create a new detached session ---
tmux new-session -d -s $SESSION_NAME -n "VMs"

# --- Create the 10 panes (Tiled Layout) ---
tmux select-layout tiled
tmux split-window -v
tmux split-window -h
tmux select-pane -t 0
tmux split-window -h
tmux select-pane -t 2
tmux split-window -v
tmux select-pane -t 0
tmux split-window -v
tmux select-pane -t 4
tmux split-window -h
tmux select-pane -t 6
tmux split-window -v
tmux select-pane -t 4
tmux split-window -v

# --- Send SSH commands to panes 0-9 ---
for i in {0..9}; do
  VM_NUM=$((7801 + i))
  HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"
  
  # Command to SSH in, go to the repo, and RUN THE CLIENT
  # The server is already running thanks to build_and_start.sh
  CMD="ssh -t $USERNAME@$HOSTNAME 'cd ~/g78-mp3; clear; echo *** CONNECTED TO $HOSTNAME ***; ./bin/client'"
  
  tmux send-keys -t $SESSION_NAME:0.$i "$CMD" C-m
done

# --- Final setup ---
tmux select-pane -t 0
tmux attach-session -t $SESSION_NAME