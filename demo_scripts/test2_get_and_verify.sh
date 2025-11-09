#!/bin/bash
# Test 2: Get file and verify using tmux send-keys to interactive dashboard
# Usage: ./test2_get_and_verify.sh
# Prerequisites: interactive_dashboard.sh must be running

SESSION_NAME="interactive_dashboard"

# Check if the tmux session exists
if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
    echo "Error: Tmux session '$SESSION_NAME' not found."
    echo "Please run ./interactive_dashboard.sh first."
    exit 1
fi

echo "==================================="
echo "Test 2: Get and Verify"
echo "==================================="
echo ""

# Ask for the HyDFS file to get
read -p "Enter HyDFS filename to get (e.g., 'hydfs_business_1'): " HYDFS_FILE

# Validate input
if [ -z "$HYDFS_FILE" ]; then
    echo "Error: HyDFS filename cannot be empty."
    exit 1
fi

# Ask for the local file to create
read -p "Enter local filename to create (e.g., 'fetched_business_1'): " LOCAL_FILE

# Validate input
if [ -z "$LOCAL_FILE" ]; then
    echo "Error: Local filename cannot be empty."
    exit 1
fi

# Ask for VM number
read -p "Enter reader VM number (1-10): " VM_NUM

# Validate VM number
if [ "$VM_NUM" -lt 1 ] || [ "$VM_NUM" -gt 10 ]; then
    echo "Error: VM number must be between 1 and 10"
    exit 1
fi

# Calculate pane index (VM 1 = pane 0, VM 2 = pane 1, etc.)
PANE_INDEX=$((VM_NUM - 1))

# Construct the get command
CMD="get ${HYDFS_FILE} ${LOCAL_FILE}"

echo ""
echo "Sending command to VM${VM_NUM}: $CMD"

# Send the command to the tmux pane
tmux send-keys -t "${SESSION_NAME}:0.${PANE_INDEX}" "$CMD" C-m

echo "Command sent! Check the tmux session to see the result."
echo ""
echo "==================================="
echo "Test 2 Complete"
echo "==================================="
echo ""
echo "You can switch to the tmux session to see the results:"
echo "  tmux attach -t $SESSION_NAME"