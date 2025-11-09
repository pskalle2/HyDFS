#!/bin/bash
# Test 1: Create 5 files using tmux send-keys to interactive dashboard
# Usage: ./test1_create.sh
# Prerequisites: interactive_dashboard.sh must be running

SESSION_NAME="interactive_dashboard"

# Check if the tmux session exists
if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
    echo "Error: Tmux session '$SESSION_NAME' not found."
    echo "Please run ./interactive_dashboard.sh first."
    exit 1
fi

echo "==================================="
echo "Test 1: Create 5 files"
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

# Create 5 files
for i in {1..5}; do
    echo "-----------------------------------"
    echo "File ${i}/5"
    echo "-----------------------------------"
    
    # Ask for file number and name
    read -p "Enter file number and HyDFS filename (e.g., '1 hydfs_business_1'): " FILE_INPUT
    
    # Parse input
    FILE_NUM=$(echo $FILE_INPUT | awk '{print $1}')
    FILE_NAME=$(echo $FILE_INPUT | awk '{print $2}')
    
    # Validate input
    if [ -z "$FILE_NUM" ] || [ -z "$FILE_NAME" ]; then
        echo "Error: Invalid input format. Please provide both file number and filename."
        echo "Example: 1 hydfs_business_1"
        exit 1
    fi
    
    # Construct the create command
    CMD="create ${FILE_NUM} ${FILE_NAME}"
    
    echo "Sending command to VM${VM_NUM}: $CMD"
    
    # Send the command to the tmux pane
    tmux send-keys -t "${SESSION_NAME}:0.${PANE_INDEX}" "$CMD" C-m
    
    # Wait for the operation to complete
    echo "Waiting 3 seconds for create to complete..."
    sleep 3
    echo ""
done

echo "==================================="
echo "Test 1 Complete: 5 files created"
echo "==================================="
echo ""
echo "You can switch to the tmux session to see the results:"
echo "  tmux attach -t $SESSION_NAME"