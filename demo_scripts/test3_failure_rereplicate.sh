#!/bin/bash
# Test 3: Fail 2 VMs and verify re-replication using tmux send-keys
# Usage: ./test3_failure_rereplicate.sh
# Prerequisites: interactive_dashboard.sh must be running

SESSION_NAME="interactive_dashboard"

# Check if the tmux session exists
if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
    echo "Error: Tmux session '$SESSION_NAME' not found."
    echo "Please run ./interactive_dashboard.sh first."
    exit 1
fi

echo "==================================="
echo "Test 3: Fail 2 VMs"
echo "==================================="
echo ""

# Ask for two VM numbers
read -p "Enter two VM numbers to fail (e.g., '3 8'): " VM_INPUT

# Parse input
VM1=$(echo $VM_INPUT | awk '{print $1}')
VM2=$(echo $VM_INPUT | awk '{print $2}')

# Validate input
if [ -z "$VM1" ] || [ -z "$VM2" ]; then
    echo "Error: Please provide two VM numbers."
    echo "Example: 3 8"
    exit 1
fi

# Validate VM numbers
if [ "$VM1" -lt 1 ] || [ "$VM1" -gt 10 ] || [ "$VM2" -lt 1 ] || [ "$VM2" -gt 10 ]; then
    echo "Error: VM numbers must be between 1 and 10"
    exit 1
fi

# Calculate pane indices (VM 1 = pane 0, VM 2 = pane 1, etc.)
PANE1=$((VM1 - 1))
PANE2=$((VM2 - 1))

echo ""
echo "Failing VM${VM1}..."
# Send fail command to first VM
tmux send-keys -t "${SESSION_NAME}:0.${PANE1}" "fail" C-m

echo "Waiting 2 seconds..."
sleep 2

echo ""
echo "Failing VM${VM2}..."
# Send fail command to second VM
tmux send-keys -t "${SESSION_NAME}:0.${PANE2}" "fail" C-m

echo ""
echo "Both VMs have been sent the fail command."
echo ""
echo "==================================="
echo "Test 3 Complete"
echo "==================================="
echo ""
echo "You can switch to the tmux session to see the results:"
echo "  tmux attach -t $SESSION_NAME"
echo ""
echo "NOTE: Wait 15+ seconds for failure detection and re-replication"
echo "Then you can verify with 'ls <filename>' and 'liststore' commands"