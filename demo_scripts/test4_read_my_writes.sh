#!/bin/bash
# Test 4: Read-my-writes and client append ordering using tmux send-keys
# Usage: ./test4_read_my_writes.sh
# Prerequisites: interactive_dashboard.sh must be running

SESSION_NAME="interactive_dashboard"

# Check if the tmux session exists
if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
    echo "Error: Tmux session '$SESSION_NAME' not found."
    echo "Please run ./interactive_dashboard.sh first."
    exit 1
fi

echo "==================================="
echo "Test 4: Read-My-Writes & Append Ordering"
echo "==================================="
echo ""

# Ask for VM number
read -p "Enter VM number (1-10): " VM_NUM

# Validate VM number
if [ "$VM_NUM" -lt 1 ] || [ "$VM_NUM" -gt 10 ]; then
    echo "Error: VM number must be between 1 and 10"
    exit 1
fi

# Calculate pane index (VM 1 = pane 0, VM 2 = pane 1, etc.)
PANE_INDEX=$((VM_NUM - 1))

# Ask for HyDFS filename
read -p "Enter HyDFS filename (e.g., 'test_append_file'): " HYDFS_NAME

# Validate input
if [ -z "$HYDFS_NAME" ]; then
    echo "Error: HyDFS filename cannot be empty."
    exit 1
fi

# Ask for two file numbers
read -p "Enter two file numbers to append (e.g., '10 11'): " FILE_INPUT

# Parse input
FILE_NUM_K=$(echo $FILE_INPUT | awk '{print $1}')
FILE_NUM_J=$(echo $FILE_INPUT | awk '{print $2}')

# Validate input
if [ -z "$FILE_NUM_K" ] || [ -z "$FILE_NUM_J" ]; then
    echo "Error: Please provide two file numbers."
    echo "Example: 10 11"
    exit 1
fi

echo ""
echo "Targeting VM${VM_NUM} (pane ${PANE_INDEX})"
echo ""

# Construct first append command
CMD1="append kaggle_data_/business_${FILE_NUM_K}.txt ${HYDFS_NAME}"
echo "Step 1: Sending first append command: $CMD1"
tmux send-keys -t "${SESSION_NAME}:0.${PANE_INDEX}" "$CMD1" C-m

echo "Waiting 3 seconds for first append to complete..."
sleep 3

# Construct second append command
CMD2="append kaggle_data_/business_${FILE_NUM_J}.txt ${HYDFS_NAME}"
echo ""
echo "Step 2: Sending second append command: $CMD2"
tmux send-keys -t "${SESSION_NAME}:0.${PANE_INDEX}" "$CMD2" C-m

echo "Waiting 3 seconds for second append to complete..."
sleep 3

# Ask for local filename to create
echo ""
read -p "Enter local filename to create (e.g., 'fetched_appends'): " LOCAL_FILE

# Validate input
if [ -z "$LOCAL_FILE" ]; then
    echo "Error: Local filename cannot be empty."
    exit 1
fi

# Construct get command
CMD3="get ${HYDFS_NAME} ${LOCAL_FILE}"
echo ""
echo "Step 3: Sending get command to verify read-my-writes: $CMD3"
tmux send-keys -t "${SESSION_NAME}:0.${PANE_INDEX}" "$CMD3" C-m

echo "Waiting 3 seconds for get to complete..."
sleep 3

echo ""
echo "==================================="
echo "Test 4 Complete"
echo "==================================="
echo ""
echo "Commands sent to VM${VM_NUM}:"
echo "  1. append kaggle_data_/business_${FILE_NUM_K}.txt ${HYDFS_NAME}"
echo "  2. append kaggle_data_/business_${FILE_NUM_J}.txt ${HYDFS_NAME}"
echo "  3. get ${HYDFS_NAME} ${LOCAL_FILE}"
echo ""
echo "You can switch to the tmux session to see the results:"
echo "  tmux attach -t $SESSION_NAME"
echo ""
echo "To verify the file was fetched correctly, check ${LOCAL_FILE} in the VM"