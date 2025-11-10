#!/bin/bash
# Fully automated Plot A measurement script
# Runs locally and controls VMs via tmux

SESSION_NAME="interactive_dashboard"
USERNAME=$1

if [ -z "$USERNAME" ]; then
    echo "Usage: $0 <username>"
    exit 1
fi

# Configuration
FILE_SIZES=(10240 51200 102400 512000 1048576)
FILE_SIZE_NAMES=("10KB" "50KB" "100KB" "500KB" "1MB")
NUM_RUNS=5
VM1_HOST="fa25-cs425-7801.cs.illinois.edu"
CSV_FILE="results/plot_a_rereplicate_overhead.csv"

# VMs to potentially fail (VM 2-10, not VM1)
FAIL_VMS=(2 3 4 5 6 7 8 9 10)

echo "========================================"
echo "  Automated Plot A Measurement"
echo "========================================"
echo ""
echo "Configuration:"
echo "  File sizes: ${FILE_SIZE_NAMES[@]}"
echo "  Runs per size: $NUM_RUNS"
echo "  Total tests: $((${#FILE_SIZES[@]} * NUM_RUNS))"
echo ""

# Check if tmux session exists
if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
    echo "Error: Tmux session '$SESSION_NAME' not found"
    echo ""
    echo "Starting interactive dashboard..."
    echo ""
    
    # Check if the dashboard script exists
    if [ ! -f "./demo_scripts/interactive_dashboard.sh" ]; then
        echo "Error: demo_scripts/interactive_dashboard.sh not found"
        exit 1
    fi
    
    # Start the dashboard in detached mode
    ./demo_scripts/interactive_dashboard.sh $USERNAME --detached
    
    echo "Waiting for dashboard to initialize (15 seconds)..."
    sleep 15
    
    # Check again if session exists
    if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
        echo "Error: Failed to start tmux session"
        echo "Please run './demo_scripts/interactive_dashboard.sh $USERNAME' manually"
        exit 1
    fi
    
    echo "✓ Dashboard started successfully"
    echo ""
fi

# Build the plot_a_overheads binary on VM1
echo "Building plot_a_overheads on VM1..."
ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && mkdir -p bin && go build -o bin/plot_a_overheads ./cmd/plot_a_overheads"

if [ $? -ne 0 ]; then
    echo "Error: Failed to build plot_a_overheads on VM1"
    exit 1
fi

# Verify binary exists and is executable
echo "Verifying binary..."
ssh $USERNAME@$VM1_HOST "test -x ~/g78-mp3/bin/plot_a_overheads"
if [ $? -ne 0 ]; then
    echo "Error: Binary not found or not executable"
    exit 1
fi

echo "✓ Binary built successfully"
echo ""

# Create results directory on VM1
ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && mkdir -p results"

# Remove old CSV
ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && rm -f $CSV_FILE"

# Remove old control files
ssh $USERNAME@$VM1_HOST "rm -f /tmp/plot_a_*.txt"

TOTAL_TESTS=$((${#FILE_SIZES[@]} * NUM_RUNS))
CURRENT_TEST=0

# Loop through file sizes
for size_idx in "${!FILE_SIZES[@]}"; do
    FILE_SIZE=${FILE_SIZES[$size_idx]}
    SIZE_NAME=${FILE_SIZE_NAMES[$size_idx]}
    
    echo ""
    echo "=========================================="
    echo "  File Size: $SIZE_NAME ($FILE_SIZE bytes)"
    echo "=========================================="
    echo ""
    
    # Run 5 times for this size
    for run in $(seq 1 $NUM_RUNS); do
        CURRENT_TEST=$((CURRENT_TEST + 1))
        
        echo ""
        echo "-------------------------------------------"
        echo "  Run $run/$NUM_RUNS for $SIZE_NAME"
        echo "  Overall: $CURRENT_TEST/$TOTAL_TESTS"
        echo "-------------------------------------------"
        echo ""
        
        # Pick a random VM to fail (not VM1)
        FAIL_VM_IDX=$((RANDOM % ${#FAIL_VMS[@]}))
        FAIL_VM=${FAIL_VMS[$FAIL_VM_IDX]}
        FAIL_PANE=$((FAIL_VM - 1))
        
        echo "Step 1: Starting measurement program on VM1..."
        
        # Kill any existing plot_a_overheads processes
        ssh $USERNAME@$VM1_HOST "pkill -9 -f plot_a_overheads 2>/dev/null || true"
        sleep 1
        
        # Clean up old status and control files first
        ssh $USERNAME@$VM1_HOST "rm -f /tmp/plot_a_status.txt /tmp/plot_a_control.txt /tmp/plot_a_log.txt"
        
        # Start the Go program on VM1 in background using nohup
        ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && nohup ./bin/plot_a_overheads $FILE_SIZE $run $CSV_FILE > /tmp/plot_a_log.txt 2>&1 < /dev/null &"
        
        sleep 3
        
        # Verify the process started
        PROC_COUNT=$(ssh $USERNAME@$VM1_HOST "pgrep -fc plot_a_overheads")
        echo "  Process count: $PROC_COUNT"
        
        # Wait for READY_FOR_PRELOAD
        echo "Step 2: Waiting for measurement program to be ready..."
        TIMEOUT=30
        ELAPSED=0
        while true; do
            STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_a_status.txt 2>/dev/null")
            if [ "$STATUS" = "READY_FOR_PRELOAD" ]; then
                break
            fi
            
            ELAPSED=$((ELAPSED + 1))
            if [ $ELAPSED -ge $TIMEOUT ]; then
                echo "ERROR: Timeout waiting for READY_FOR_PRELOAD"
                echo "Checking log file:"
                ssh $USERNAME@$VM1_HOST "cat /tmp/plot_a_log.txt 2>/dev/null || echo 'No log file found'"
                echo "Checking if process is running:"
                ssh $USERNAME@$VM1_HOST "pgrep -f plot_a_overheads"
                exit 1
            fi
            
            sleep 1
        done
        
        echo "Step 3: Creating test files of size $FILE_SIZE bytes on VM1..."
        
        # Create 100 test files on VM1 in tmp directory
        ssh $USERNAME@$VM1_HOST "mkdir -p ~/g78-mp3/tmp"
        for i in $(seq 1 100); do
            TEST_FILE="tmp/test_${FILE_SIZE}_${run}_${i}.dat"
            # Create a file of exact size filled with random data
            ssh $USERNAME@$VM1_HOST "head -c $FILE_SIZE /dev/urandom > ~/g78-mp3/$TEST_FILE"
            
            # Show progress
            if [ $((i % 20)) -eq 0 ]; then
                echo "  Created $i/100 test files"
            fi
        done
        
        echo "  ✓ Created 100 test files"
        echo ""
        echo "Step 4: Preloading files into HyDFS..."
        
        # Preload files via VM1 tmux pane
        for i in $(seq 1 100); do
            TEST_FILE="tmp/test_${FILE_SIZE}_${run}_${i}.dat"
            HYDFS_NAME="test_${FILE_SIZE}_${run}_${i}"
            CMD="create $TEST_FILE $HYDFS_NAME"
            
            # Send to VM1's pane (pane 0)
            tmux send-keys -t "${SESSION_NAME}:0.0" "$CMD" C-m
            
            # Show progress
            if [ $((i % 10)) -eq 0 ]; then
                echo "  Preloaded $i/100 files"
            fi
            
            sleep 0.1
        done
        
        echo "  ✓ Preloaded 100 files"
        sleep 3  # Wait for background writes
        
        # Signal preload complete
        ssh $USERNAME@$VM1_HOST "echo 'PRELOAD_COMPLETE' > /tmp/plot_a_control.txt"
        
        echo "  Signaled PRELOAD_COMPLETE"
        
        # Wait for READY_FOR_FAILURE
        echo "Step 5: Waiting for baseline measurement..."
        TIMEOUT=30
        ELAPSED=0
        while true; do
            STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_a_status.txt 2>/dev/null")
            if [ "$STATUS" = "READY_FOR_FAILURE" ]; then
                break
            fi
            
            ELAPSED=$((ELAPSED + 1))
            if [ $ELAPSED -ge $TIMEOUT ]; then
                echo "ERROR: Timeout waiting for READY_FOR_FAILURE"
                echo "Current status: $STATUS"
                echo "Control file:"
                ssh $USERNAME@$VM1_HOST "cat /tmp/plot_a_control.txt 2>/dev/null || echo 'No control file'"
                echo "Log file:"
                ssh $USERNAME@$VM1_HOST "tail -20 /tmp/plot_a_log.txt 2>/dev/null || echo 'No log file'"
                echo "Process status:"
                ssh $USERNAME@$VM1_HOST "pgrep -fa plot_a_overheads || echo 'Process not running'"
                exit 1
            fi
            
            # Show progress every 5 seconds
            if [ $((ELAPSED % 5)) -eq 0 ]; then
                echo "  Still waiting... (${ELAPSED}s, status: $STATUS)"
            fi
            
            sleep 1
        done
        
        echo "Step 6: Failing VM$FAIL_VM (pane $FAIL_PANE)..."
        
        # Fail the selected VM
        tmux send-keys -t "${SESSION_NAME}:0.${FAIL_PANE}" "fail" C-m
        
        sleep 2
        
        # Signal failure complete
        ssh $USERNAME@$VM1_HOST "echo 'FAILURE_COMPLETE' > /tmp/plot_a_control.txt"
        
        echo "Step 7: Waiting for re-replication measurement (20 seconds)..."
        
        # Wait for MEASUREMENT_COMPLETE
        while true; do
            STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_a_status.txt 2>/dev/null")
            if [ "$STATUS" = "MEASUREMENT_COMPLETE" ]; then
                break
            fi
            sleep 1
        done
        
        echo "  ✓ Measurement complete"
        
        # Cleanup for next test (if not last)
        if [ $CURRENT_TEST -lt $TOTAL_TESTS ]; then
            echo "Step 8: Cleaning up test files..."
            
            # Remove test files from VM1
            ssh $USERNAME@$VM1_HOST "rm -f ~/g78-mp3/tmp/test_${FILE_SIZE}_${run}_*.dat"
            
            echo "Step 9: Restarting all VMs..."
            
            # Restart all VMs
            for vm_pane in {0..9}; do
                tmux send-keys -t "${SESSION_NAME}:0.${vm_pane}" "fail" C-m
                sleep 0.2
                tmux send-keys -t "${SESSION_NAME}:0.${vm_pane}" "start" C-m
                sleep 0.2
            done
            
            echo "  Waiting for nodes to rejoin (10 seconds)..."
            sleep 10
            
            # Verify membership
            echo "  Verifying membership..."
            tmux send-keys -t "${SESSION_NAME}:0.0" "list_mem_ids" C-m
            sleep 2
            
            echo "  ✓ All VMs restarted"
            
            # Clean up control files
            ssh $USERNAME@$VM1_HOST "rm -f /tmp/plot_a_*.txt"
        fi
        
        echo ""
        echo "✓ Test $CURRENT_TEST/$TOTAL_TESTS complete"
    done
done

echo ""
echo "========================================"
echo "  All Tests Complete!"
echo "========================================"
echo ""

# Download CSV from VM1
echo "Downloading results..."
scp $USERNAME@$VM1_HOST:~/g78-mp3/$CSV_FILE ./results/

echo ""
echo "Results saved to: ./results/plot_a_rereplicate_overhead.csv"
echo ""

# Display results
if [ -f "./results/plot_a_rereplicate_overhead.csv" ]; then
    echo "Summary:"
    cat ./results/plot_a_rereplicate_overhead.csv
fi