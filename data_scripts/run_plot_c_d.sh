#!/bin/bash
# Automated Plot C & D measurement script
# Measures merge performance with concurrent appends

SESSION_NAME="interactive_dashboard"
USERNAME=$1

if [ -z "$USERNAME" ]; then
    echo "Usage: $0 <username>"
    exit 1
fi

# Configuration
NUM_CLIENTS_ARRAY=(1 2 5 10)
APPEND_SIZES=(4096 32768)  # 4KiB and 32KiB
APPEND_SIZE_NAMES=("4KiB" "32KiB")
NUM_TRIALS=3
INITIAL_FILE_SIZE=131072  # 128KiB
VM1_HOST="fa25-cs425-7801.cs.illinois.edu"
CSV_FILE="results/plot_c_merge_performance.csv"

echo "========================================"
echo "  Automated Plot C & D Measurement"
echo "  (Merge Performance)"
echo "========================================"
echo ""
echo "Configuration:"
echo "  Concurrent clients: ${NUM_CLIENTS_ARRAY[@]}"
echo "  Append sizes: ${APPEND_SIZE_NAMES[@]}"
echo "  Trials per config: $NUM_TRIALS"
echo "  Initial file size: 128KiB"
echo "  Total tests: $((${#NUM_CLIENTS_ARRAY[@]} * ${#APPEND_SIZES[@]} * NUM_TRIALS))"
echo ""

# Check if tmux session exists
if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
    echo "Error: Tmux session '$SESSION_NAME' not found"
    echo "Please start the dashboard first: ./demo_scripts/interactive_dashboard.sh $USERNAME"
    exit 1
fi

# Build the plot_c_merge binary on VM1
echo "Building plot_c_merge on VM1..."
ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && mkdir -p bin && go build -o bin/plot_c_merge ./cmd/plot_c_merge"

if [ $? -ne 0 ]; then
    echo "Error: Failed to build plot_c_merge on VM1"
    exit 1
fi

echo "✓ Binary built successfully"
echo ""

# Create results directory and remove old CSV
ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && mkdir -p results && rm -f $CSV_FILE"

TOTAL_TESTS=$((${#NUM_CLIENTS_ARRAY[@]} * ${#APPEND_SIZES[@]} * NUM_TRIALS))
CURRENT_TEST=0

# Loop through configurations
for client_idx in "${!NUM_CLIENTS_ARRAY[@]}"; do
    NUM_CLIENTS=${NUM_CLIENTS_ARRAY[$client_idx]}
    
    for size_idx in "${!APPEND_SIZES[@]}"; do
        APPEND_SIZE=${APPEND_SIZES[$size_idx]}
        SIZE_NAME=${APPEND_SIZE_NAMES[$size_idx]}
        
        echo ""
        echo "=========================================="
        echo "  Clients: $NUM_CLIENTS, Append: $SIZE_NAME"
        echo "=========================================="
        echo ""
        
        for trial in $(seq 1 $NUM_TRIALS); do
            CURRENT_TEST=$((CURRENT_TEST + 1))
            
            echo ""
            echo "-------------------------------------------"
            echo "  Trial $trial/$NUM_TRIALS"
            echo "  Overall: $CURRENT_TEST/$TOTAL_TESTS"
            echo "-------------------------------------------"
            echo ""
            
            # Kill any existing measurement processes
            ssh $USERNAME@$VM1_HOST "pkill -9 -f plot_c_merge 2>/dev/null || true"
            sleep 1
            
            # Clean up old files
            ssh $USERNAME@$VM1_HOST "rm -f /tmp/plot_c_*.txt ~/g78-mp3/tmp/initial_file.dat ~/g78-mp3/tmp/append_*.dat"
            
            # Start measurement program
            echo "Step 1: Starting measurement program on VM1..."
            ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && nohup ./bin/plot_c_merge $NUM_CLIENTS $APPEND_SIZE $trial $CSV_FILE > /tmp/plot_c_log.txt 2>&1 < /dev/null &"
            sleep 2
            
            # Wait for READY_FOR_INITIAL_FILE
            echo "Step 2: Waiting for measurement program..."
            TIMEOUT=30
            ELAPSED=0
            while true; do
                STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_c_status.txt 2>/dev/null")
                if [ "$STATUS" = "READY_FOR_INITIAL_FILE" ]; then
                    break
                fi
                
                ELAPSED=$((ELAPSED + 1))
                if [ $ELAPSED -ge $TIMEOUT ]; then
                    echo "ERROR: Timeout waiting for READY_FOR_INITIAL_FILE"
                    ssh $USERNAME@$VM1_HOST "cat /tmp/plot_c_log.txt 2>/dev/null"
                    exit 1
                fi
                sleep 1
            done
            
            # Create initial 128KiB file
            echo "Step 3: Creating initial 128KiB file..."
            ssh $USERNAME@$VM1_HOST "mkdir -p ~/g78-mp3/tmp && head -c $INITIAL_FILE_SIZE /dev/urandom > ~/g78-mp3/tmp/initial_file.dat"
            
            # Create the file in HyDFS via VM1
            tmux send-keys -t "${SESSION_NAME}:0.0" "create tmp/initial_file.dat testfile" C-m
            sleep 2
            
            # Signal initial file created
            ssh $USERNAME@$VM1_HOST "echo 'INITIAL_FILE_CREATED' > /tmp/plot_c_control.txt"
            
            # Wait for READY_FOR_APPENDS
            echo "Step 4: Waiting for ready signal..."
            ELAPSED=0
            while true; do
                STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_c_status.txt 2>/dev/null")
                if [ "$STATUS" = "READY_FOR_APPENDS" ]; then
                    break
                fi
                
                ELAPSED=$((ELAPSED + 1))
                if [ $ELAPSED -ge $TIMEOUT ]; then
                    echo "ERROR: Timeout waiting for READY_FOR_APPENDS"
                    exit 1
                fi
                sleep 1
            done
            
            # Create append files for each client
            echo "Step 5: Creating $NUM_CLIENTS append files of size $SIZE_NAME..."
            for i in $(seq 1 $NUM_CLIENTS); do
                ssh $USERNAME@$VM1_HOST "head -c $APPEND_SIZE /dev/urandom > ~/g78-mp3/tmp/append_${i}.dat"
            done
            
            # Launch concurrent appends from VM1...VMj
            echo "Step 6: Launching $NUM_CLIENTS concurrent appends..."
            for i in $(seq 1 $NUM_CLIENTS); do
                VM_PANE=$((i - 1))
                tmux send-keys -t "${SESSION_NAME}:0.${VM_PANE}" "append tmp/append_${i}.dat testfile" C-m
            done
            
            # Wait for appends to complete (estimate based on size)
            WAIT_TIME=$((NUM_CLIENTS + 3))
            echo "  Waiting ${WAIT_TIME}s for appends to complete..."
            sleep $WAIT_TIME
            
            # Signal appends complete
            ssh $USERNAME@$VM1_HOST "echo 'APPENDS_COMPLETE' > /tmp/plot_c_control.txt"
            
            # Wait for measurement to complete
            echo "Step 7: Measuring merge performance (both merges)..."
            TIMEOUT=120
            ELAPSED=0
            while true; do
                STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_c_status.txt 2>/dev/null")
                if [ "$STATUS" = "MEASUREMENT_COMPLETE" ]; then
                    break
                fi
                
                ELAPSED=$((ELAPSED + 1))
                if [ $ELAPSED -ge $TIMEOUT ]; then
                    echo "ERROR: Timeout waiting for MEASUREMENT_COMPLETE"
                    ssh $USERNAME@$VM1_HOST "tail -20 /tmp/plot_c_log.txt 2>/dev/null"
                    exit 1
                fi
                
                # Show progress every 10 seconds
                if [ $((ELAPSED % 10)) -eq 0 ]; then
                    echo "  Still measuring... (${ELAPSED}s, status: $STATUS)"
                fi
                
                sleep 1
            done
            
            echo "  ✓ Measurement complete"
            
            # Cleanup between trials
            echo "Step 8: Cleaning up..."
            
            # Delete the test file from HyDFS on all VMs
            for vm_pane in $(seq 0 $((NUM_CLIENTS - 1))); do
                tmux send-keys -t "${SESSION_NAME}:0.${vm_pane}" "ls testfile" C-m
            done
            sleep 1
            
            # Clean up temp files
            ssh $USERNAME@$VM1_HOST "rm -f ~/g78-mp3/tmp/initial_file.dat ~/g78-mp3/tmp/append_*.dat"
            
            echo ""
            echo "✓ Test $CURRENT_TEST/$TOTAL_TESTS complete"
        done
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
echo "Results saved to: ./results/plot_c_merge_performance.csv"
echo ""

# Display results
if [ -f "./results/plot_c_merge_performance.csv" ]; then
    echo "Summary:"
    cat ./results/plot_c_merge_performance.csv
fi
