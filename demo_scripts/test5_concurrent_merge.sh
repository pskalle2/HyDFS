#!/bin/bash
# Test 5: Concurrent appends (multiappend) and merge using tmux send-keys
# Usage: ./test5_concurrent_merge.sh
# Prerequisites: interactive_dashboard.sh must be running

SESSION_NAME="interactive_dashboard"

# Check if the tmux session exists
if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
    echo "Error: Tmux session '$SESSION_NAME' not found."
    echo "Please run ./interactive_dashboard.sh first."
    exit 1
fi

echo "==================================="
echo "Test 5: Concurrent Appends & Merge"
echo "==================================="
echo ""

# Ask for 4 VM numbers
read -p "Enter 4 VM numbers (e.g., '2 9 4 1'): " VM_INPUT
VM1=$(echo $VM_INPUT | awk '{print $1}')
VM2=$(echo $VM_INPUT | awk '{print $2}')
VM3=$(echo $VM_INPUT | awk '{print $3}')
VM4=$(echo $VM_INPUT | awk '{print $4}')

# Validate input
if [ -z "$VM1" ] || [ -z "$VM2" ] || [ -z "$VM3" ] || [ -z "$VM4" ]; then
    echo "Error: Please provide 4 VM numbers."
    exit 1
fi

# Construct hostnames (VM number maps to 7800+VM, so VM1->7801, VM10->7810)
VM1_HOST="fa25-cs425-78$(printf "%02d" $VM1).cs.illinois.edu"
VM2_HOST="fa25-cs425-78$(printf "%02d" $VM2).cs.illinois.edu"
VM3_HOST="fa25-cs425-78$(printf "%02d" $VM3).cs.illinois.edu"
VM4_HOST="fa25-cs425-78$(printf "%02d" $VM4).cs.illinois.edu"

# Ask for 4 data file numbers
read -p "Enter 4 data file numbers (e.g., '3 5 9 10'): " FILE_INPUT
FILE1=$(echo $FILE_INPUT | awk '{print $1}')
FILE2=$(echo $FILE_INPUT | awk '{print $2}')
FILE3=$(echo $FILE_INPUT | awk '{print $3}')
FILE4=$(echo $FILE_INPUT | awk '{print $4}')

# Validate input
if [ -z "$FILE1" ] || [ -z "$FILE2" ] || [ -z "$FILE3" ] || [ -z "$FILE4" ]; then
    echo "Error: Please provide 4 file numbers."
    exit 1
fi

# Ask for HyDFS filename
read -p "Enter HyDFS filename (e.g., 'test_concurrent'): " HYDFS_FILE

# Validate input
if [ -z "$HYDFS_FILE" ]; then
    echo "Error: HyDFS filename cannot be empty."
    exit 1
fi

# Ask for initiator VM
read -p "Enter VM number to initiate multiappend (1-10): " INIT_VM

# Validate VM number
if [ "$INIT_VM" -lt 1 ] || [ "$INIT_VM" -gt 10 ]; then
    echo "Error: VM number must be between 1 and 10"
    exit 1
fi

# Calculate pane index
INIT_PANE=$((INIT_VM - 1))

# Construct multiappend command
MULTIAPPEND_CMD="multiappend ${HYDFS_FILE} ${VM1_HOST} ${VM2_HOST} ${VM3_HOST} ${VM4_HOST} kaggle_data_/business_${FILE1}.txt kaggle_data_/business_${FILE2}.txt kaggle_data_/business_${FILE3}.txt kaggle_data_/business_${FILE4}.txt"

echo ""
echo "Step 1: Sending multiappend command to VM${INIT_VM}..."
echo "Command: $MULTIAPPEND_CMD"
tmux send-keys -t "${SESSION_NAME}:0.${INIT_PANE}" "$MULTIAPPEND_CMD" C-m

echo "Waiting 5 seconds for multiappend to complete..."
sleep 5

# Ask if user wants to run merge
echo ""
read -p "Do you want to run merge? (y/n): " MERGE_CHOICE

if [ "$MERGE_CHOICE" = "y" ] || [ "$MERGE_CHOICE" = "Y" ]; then
    MERGE_CMD="merge ${HYDFS_FILE}"
    echo ""
    echo "Step 2: Sending merge command to VM${INIT_VM}..."
    echo "Command: $MERGE_CMD"
    tmux send-keys -t "${SESSION_NAME}:0.${INIT_PANE}" "$MERGE_CMD" C-m

    echo "Waiting 3 seconds for merge to complete..."
    sleep 3
fi

# First getfromreplica
echo ""
echo "-----------------------------------"
echo "First getfromreplica"
echo "-----------------------------------"
read -p "Enter VM number to fetch from (1-10): " REPLICA_VM1

# Validate VM number
if [ "$REPLICA_VM1" -lt 1 ] || [ "$REPLICA_VM1" -gt 10 ]; then
    echo "Error: VM number must be between 1 and 10"
    exit 1
fi

# Construct hostname correctly
REPLICA1_HOST="fa25-cs425-78$(printf "%02d" $REPLICA_VM1).cs.illinois.edu"

read -p "Enter local filename to create (e.g., 'replica1_file'): " LOCAL_FILE1

# Validate input
if [ -z "$LOCAL_FILE1" ]; then
    echo "Error: Local filename cannot be empty."
    exit 1
fi

GET_CMD1="getfromreplica ${REPLICA1_HOST} ${HYDFS_FILE} ${LOCAL_FILE1}"
echo ""
echo "Step 3: Sending first getfromreplica command to VM${INIT_VM}..."
echo "Command: $GET_CMD1"
tmux send-keys -t "${SESSION_NAME}:0.${INIT_PANE}" "$GET_CMD1" C-m

echo "Waiting 3 seconds..."
sleep 3

# Second getfromreplica
echo ""
echo "-----------------------------------"
echo "Second getfromreplica"
echo "-----------------------------------"
read -p "Enter VM number to fetch from (1-10): " REPLICA_VM2

# Validate VM number
if [ "$REPLICA_VM2" -lt 1 ] || [ "$REPLICA_VM2" -gt 10 ]; then
    echo "Error: VM number must be between 1 and 10"
    exit 1
fi

# Construct hostname correctly
REPLICA2_HOST="fa25-cs425-78$(printf "%02d" $REPLICA_VM2).cs.illinois.edu"

read -p "Enter local filename to create (e.g., 'replica2_file'): " LOCAL_FILE2

# Validate input
if [ -z "$LOCAL_FILE2" ]; then
    echo "Error: Local filename cannot be empty."
    exit 1
fi

GET_CMD2="getfromreplica ${REPLICA2_HOST} ${HYDFS_FILE} ${LOCAL_FILE2}"
echo ""
echo "Step 4: Sending second getfromreplica command to VM${INIT_VM}..."
echo "Command: $GET_CMD2"
tmux send-keys -t "${SESSION_NAME}:0.${INIT_PANE}" "$GET_CMD2" C-m

echo "Waiting 3 seconds..."
sleep 3

echo ""
echo "==================================="
echo "Test 5 Complete"
echo "==================================="
echo ""
echo "Commands sent to VM${INIT_VM}:"
echo "  1. multiappend ${HYDFS_FILE} (4 VMs, 4 files)"
if [ "$MERGE_CHOICE" = "y" ] || [ "$MERGE_CHOICE" = "Y" ]; then
    echo "  2. merge ${HYDFS_FILE}"
fi
echo "  3. getfromreplica from VM${REPLICA_VM1} -> ${LOCAL_FILE1}"
echo "  4. getfromreplica from VM${REPLICA_VM2} -> ${LOCAL_FILE2}"
echo ""
echo "You can switch to the tmux session to see the results:"
echo "  tmux attach -t $SESSION_NAME"