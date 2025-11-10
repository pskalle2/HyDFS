#!/bin/bash
# Fully automated Plot B measurement script
# Measures rebalancing overhead when a new node joins
# Runs locally and controls VMs via tmux
# Optimized: Only preloads files once per file count (runs 1, 4, 7, 10)

SESSION_NAME="interactive_dashboard"
USERNAME=$1

if [ -z "$USERNAME" ]; then
    echo "Usage: $0 <username>"
    exit 1
fi

# Configuration
FILE_COUNTS=(10 50 100 200)
FILE_SIZE=131072  # 128 KiB = 128 * 1024 bytes
NUM_RUNS=3  # 3 runs per file count
VM1_HOST="fa25-cs425-7801.cs.illinois.edu"
CSV_FILE="results/plot_b_rebalancing_overhead.csv"

# VM10 will be the one that joins (pane 9)
NEW_NODE_PANE=9

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

echo "========================================"
echo "  Automated Plot B Measurement"
echo "  (Rebalancing Overheads - Optimized)"
echo "========================================"
echo ""
echo "Configuration:"
echo "  File counts: ${FILE_COUNTS[@]}"
echo "  File size: 128 KiB per file"
echo "  Runs per count: $NUM_RUNS"
echo "  Total tests: $((${#FILE_COUNTS[@]} * NUM_RUNS))"
echo "  Optimization: Files preloaded only on first run of each count"
echo ""

# Check if tmux session exists
if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
    echo -e "${RED}Error: Tmux session '$SESSION_NAME' not found${NC}"
    echo ""
    echo "Starting interactive dashboard..."
    echo ""
    
    if [ ! -f "./demo_scripts/interactive_dashboard.sh" ]; then
        echo "Error: demo_scripts/interactive_dashboard.sh not found"
        exit 1
    fi
    
    ./demo_scripts/interactive_dashboard.sh $USERNAME --detached
    
    echo "Waiting for dashboard to initialize (15 seconds)..."
    sleep 15
    
    if ! tmux has-session -t $SESSION_NAME 2>/dev/null; then
        echo "Error: Failed to start tmux session"
        exit 1
    fi
    
    echo "✓ Dashboard started successfully"
    echo ""
fi

# Build the plot_b_rebalancing binary on VM1
echo "Building plot_b_rebalancing on VM1..."
ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && mkdir -p bin && go build -o bin/plot_b_rebalancing ./cmd/plot_b_rebalancing"

if [ $? -ne 0 ]; then
    echo -e "${RED}Error: Failed to build plot_b_rebalancing on VM1${NC}"
    exit 1
fi

echo "Verifying binary..."
ssh $USERNAME@$VM1_HOST "test -x ~/g78-mp3/bin/plot_b_rebalancing"
if [ $? -ne 0 ]; then
    echo -e "${RED}Error: Binary not found or not executable${NC}"
    exit 1
fi

echo -e "${GREEN}✓ Binary built successfully${NC}"
echo ""

# Create results directory
mkdir -p results
ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && mkdir -p results"

# Remove old CSV
ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && rm -f $CSV_FILE"

# Remove old control files
ssh $USERNAME@$VM1_HOST "rm -f /tmp/plot_b_*.txt"

TOTAL_TESTS=$((${#FILE_COUNTS[@]} * NUM_RUNS))
CURRENT_TEST=0

# Loop through file counts
for count_idx in "${!FILE_COUNTS[@]}"; do
    NUM_FILES=${FILE_COUNTS[$count_idx]}
    TOTAL_DATA_MIB=$(echo "scale=2; $NUM_FILES * 128 / 1024" | bc)
    
    echo ""
    echo -e "${BLUE}=========================================="
    echo -e "  File Count: $NUM_FILES files ($TOTAL_DATA_MIB MiB total)"
    echo -e "==========================================${NC}"
    echo ""
    
    # Variable to track if files are already preloaded for this count
    FILES_PRELOADED=false
    
    # Run 3 times for this file count
    for run in $(seq 1 $NUM_RUNS); do
        CURRENT_TEST=$((CURRENT_TEST + 1))
        
        echo ""
        echo -e "${GREEN}-------------------------------------------"
        echo -e "  Run $run/$NUM_RUNS for $NUM_FILES files"
        echo -e "  Overall: $CURRENT_TEST/$TOTAL_TESTS"
        
        if [ "$FILES_PRELOADED" = true ]; then
            echo -e "  ${BLUE}[REUSING EXISTING FILES]${NC}"
        else
            echo -e "  ${YELLOW}[PRELOADING NEW FILES]${NC}"
        fi
        
        echo -e "-------------------------------------------${NC}"
        echo ""
        
        echo -e "${YELLOW}Step 1: Starting with 9 VMs (VM10 will join later)...${NC}"
        
        # Ensure VM10 is stopped
        tmux send-keys -t "${SESSION_NAME}:0.${NEW_NODE_PANE}" "fail" C-m
        sleep 2
        
        # Ensure other 9 VMs are running
        for vm_pane in {0..8}; do
            tmux send-keys -t "${SESSION_NAME}:0.${vm_pane}" "start" C-m
            sleep 0.2
        done
        
        echo "  Waiting for 9 VMs to stabilize (10 seconds)..."
        sleep 10
        
        echo -e "${YELLOW}Step 2: Starting measurement program on VM1...${NC}"
        
        # Kill any existing processes
        ssh $USERNAME@$VM1_HOST "pkill -9 -f plot_b_rebalancing 2>/dev/null || true"
        sleep 1
        
        # Clean up old control files
        ssh $USERNAME@$VM1_HOST "rm -f /tmp/plot_b_status.txt /tmp/plot_b_control.txt /tmp/plot_b_log.txt"
        
        # Start the Go program
        ssh $USERNAME@$VM1_HOST "cd ~/g78-mp3 && nohup ./bin/plot_b_rebalancing $NUM_FILES $run $CSV_FILE > /tmp/plot_b_log.txt 2>&1 < /dev/null &"
        
        sleep 3
        
        # Wait for READY_FOR_PRELOAD
        echo -e "${YELLOW}Step 3: Waiting for measurement program to be ready...${NC}"
        TIMEOUT=30
        ELAPSED=0
        while true; do
            STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_b_status.txt 2>/dev/null")
            if [ "$STATUS" = "READY_FOR_PRELOAD" ]; then
                break
            fi
            
            ELAPSED=$((ELAPSED + 1))
            if [ $ELAPSED -ge $TIMEOUT ]; then
                echo -e "${RED}ERROR: Timeout waiting for READY_FOR_PRELOAD${NC}"
                ssh $USERNAME@$VM1_HOST "cat /tmp/plot_b_log.txt 2>/dev/null || echo 'No log file'"
                exit 1
            fi
            
            sleep 1
        done
        
        # Only preload files on the first run for this file count
        if [ "$FILES_PRELOADED" = false ]; then
            echo -e "${YELLOW}Step 4: Creating $NUM_FILES test files (128 KiB each)...${NC}"
            
            # Create test files on VM1
            ssh $USERNAME@$VM1_HOST "mkdir -p ~/g78-mp3/tmp"
            for i in $(seq 1 $NUM_FILES); do
                TEST_FILE="tmp/test_rebalance_${NUM_FILES}_${i}.dat"
                ssh $USERNAME@$VM1_HOST "head -c $FILE_SIZE /dev/urandom > ~/g78-mp3/$TEST_FILE"
                
                if [ $((i % 20)) -eq 0 ]; then
                    echo "  Created $i/$NUM_FILES test files"
                fi
            done
            
            echo -e "${GREEN}  ✓ Created $NUM_FILES test files${NC}"
            echo ""
            
            echo -e "${YELLOW}Step 5: Preloading files into HyDFS (9 VMs)...${NC}"
            
            # Preload files via VM1 tmux pane
            for i in $(seq 1 $NUM_FILES); do
                TEST_FILE="tmp/test_rebalance_${NUM_FILES}_${i}.dat"
                HYDFS_NAME="rebalance_${NUM_FILES}_${i}"
                CMD="create $TEST_FILE $HYDFS_NAME"
                
                tmux send-keys -t "${SESSION_NAME}:0.0" "$CMD" C-m
                
                if [ $((i % 10)) -eq 0 ]; then
                    echo "  Preloaded $i/$NUM_FILES files"
                fi
                
                sleep 0.1
            done
            
            echo -e "${GREEN}  ✓ Preloaded $NUM_FILES files${NC}"
            sleep 5  # Wait for background writes
            
            FILES_PRELOADED=true
        else
            echo -e "${BLUE}Step 4-5: Skipping preload (reusing existing $NUM_FILES files)${NC}"
        fi
        
        # Signal preload complete (whether we actually preloaded or not)
        ssh $USERNAME@$VM1_HOST "echo 'PRELOAD_COMPLETE' > /tmp/plot_b_control.txt"
        
        # Wait for READY_FOR_NODE_JOIN
        echo -e "${YELLOW}Step 6: Waiting for baseline measurement...${NC}"
        TIMEOUT=30
        ELAPSED=0
        while true; do
            STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_b_status.txt 2>/dev/null")
            if [ "$STATUS" = "READY_FOR_NODE_JOIN" ]; then
                break
            fi
            
            ELAPSED=$((ELAPSED + 1))
            if [ $ELAPSED -ge $TIMEOUT ]; then
                echo -e "${RED}ERROR: Timeout waiting for READY_FOR_NODE_JOIN${NC}"
                exit 1
            fi
            
            if [ $((ELAPSED % 5)) -eq 0 ]; then
                echo "  Still waiting... (${ELAPSED}s, status: $STATUS)"
            fi
            
            sleep 1
        done
        
        echo -e "${YELLOW}Step 7: Adding new node (VM10)...${NC}"
        
        # Start VM10
        tmux send-keys -t "${SESSION_NAME}:0.${NEW_NODE_PANE}" "start" C-m
        
        sleep 3
        
        # Signal node join complete
        ssh $USERNAME@$VM1_HOST "echo 'NODE_JOIN_COMPLETE' > /tmp/plot_b_control.txt"
        
        echo -e "${YELLOW}Step 8: Waiting for rebalancing measurement (30 seconds)...${NC}"
        
        # Wait for MEASUREMENT_COMPLETE
        TIMEOUT=60
        ELAPSED=0
        while true; do
            STATUS=$(ssh $USERNAME@$VM1_HOST "cat /tmp/plot_b_status.txt 2>/dev/null")
            if [ "$STATUS" = "MEASUREMENT_COMPLETE" ]; then
                break
            fi
            
            ELAPSED=$((ELAPSED + 1))
            if [ $ELAPSED -ge $TIMEOUT ]; then
                echo -e "${RED}ERROR: Timeout waiting for MEASUREMENT_COMPLETE${NC}"
                exit 1
            fi
            
            sleep 1
        done
        
        echo -e "${GREEN}  ✓ Measurement complete${NC}"
        
        # Cleanup between runs
        # Only restart VMs if:
        # 1. Moving to next file count (run 3 -> run 1 of next count), OR
        # 2. This is the last test
        LAST_RUN_OF_COUNT=$([ $run -eq $NUM_RUNS ] && echo true || echo false)
        LAST_TEST_OVERALL=$([ $CURRENT_TEST -eq $TOTAL_TESTS ] && echo true || echo false)
        
        if [ "$LAST_RUN_OF_COUNT" = true ] && [ "$LAST_TEST_OVERALL" = false ]; then
            echo -e "${YELLOW}Step 9: Cleaning up for next file count...${NC}"
            
            # Clean up test files for this count
            ssh $USERNAME@$VM1_HOST "rm -f ~/g78-mp3/tmp/test_rebalance_${NUM_FILES}_*.dat"
            
            echo -e "${YELLOW}Step 10: Restarting all VMs for new file count...${NC}"
            
            # Restart all 10 VMs
            for vm_pane in {0..9}; do
                tmux send-keys -t "${SESSION_NAME}:0.${vm_pane}" "fail" C-m
                sleep 0.2
            done
            
            sleep 2
            
            for vm_pane in {0..9}; do
                tmux send-keys -t "${SESSION_NAME}:0.${vm_pane}" "start" C-m
                sleep 0.2
            done
            
            echo "  Waiting for nodes to rejoin (15 seconds)..."
            sleep 15
            
            # Verify membership
            tmux send-keys -t "${SESSION_NAME}:0.0" "list_mem_ids" C-m
            sleep 2
            
            echo -e "${GREEN}  ✓ All VMs restarted${NC}"
            
            # Reset FILES_PRELOADED flag for next file count
            FILES_PRELOADED=false
        elif [ "$LAST_RUN_OF_COUNT" = false ]; then
            echo -e "${BLUE}Step 9-10: Keeping files for next run (run $((run + 1))/${NUM_RUNS})${NC}"
            
            # Just restart VMs to clean state but keep files in HyDFS
            echo "  Restarting VMs (keeping HyDFS data)..."
            
            for vm_pane in {0..9}; do
                tmux send-keys -t "${SESSION_NAME}:0.${vm_pane}" "fail" C-m
                sleep 0.2
            done
            
            sleep 2
            
            for vm_pane in {0..9}; do
                tmux send-keys -t "${SESSION_NAME}:0.${vm_pane}" "start" C-m
                sleep 0.2
            done
            
            sleep 10  # Shorter wait since files already exist
            
            echo -e "${GREEN}  ✓ VMs restarted (files preserved)${NC}"
        fi
        
        # Clean up control files
        ssh $USERNAME@$VM1_HOST "rm -f /tmp/plot_b_*.txt"
        
        echo ""
        echo -e "${GREEN}✓ Test $CURRENT_TEST/$TOTAL_TESTS complete${NC}"
    done
done

echo ""
echo -e "${GREEN}========================================"
echo "  All Tests Complete!"
echo "========================================${NC}"
echo ""

# Download CSV from VM1
echo "Downloading results..."
scp $USERNAME@$VM1_HOST:~/g78-mp3/$CSV_FILE ./results/

echo ""
echo -e "${GREEN}Results saved to: ./results/plot_b_rebalancing_overhead.csv${NC}"
echo ""

# Display results
if [ -f "./results/plot_b_rebalancing_overhead.csv" ]; then
    echo "Summary:"
    cat ./results/plot_b_rebalancing_overhead.csv | column -t -s','
fi

echo ""
echo -e "${GREEN}Test complete! You can now analyze the results.${NC}"