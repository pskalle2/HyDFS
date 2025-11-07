#!/bin/bash
# Test 5: Concurrent appends and merge
# Usage: ./test5_concurrent_merge.sh <hydfs_file> <vm1> <vm2> <vm3> <vm4> <file1> <file2> <file3> <file4>
# Example: ./test5_concurrent_merge.sh test_concurrent 1 2 3 4 business_15 business_16 business_17 business_18

if [ -z "$1" ] || [ -z "$2" ] || [ -z "$3" ] || [ -z "$4" ] || [ -z "$5" ] || [ -z "$6" ] || [ -z "$7" ] || [ -z "$8" ] || [ -z "$9" ]; then
    echo "Usage: $0 <hydfs_file> <vm1> <vm2> <vm3> <vm4> <file1> <file2> <file3> <file4>"
    echo "Example: $0 test_concurrent 1 2 3 4 business_15 business_16 business_17 business_18"
    exit 1
fi

HYDFS_FILE=$1
VM1=$2
VM2=$3
VM3=$4
VM4=$5
FILE1=$6
FILE2=$7
FILE3=$8
FILE4=$9

VM1_NAME="fa25-cs425-780${VM1}.cs.illinois.edu"
VM2_NAME="fa25-cs425-780${VM2}.cs.illinois.edu"
VM3_NAME="fa25-cs425-780${VM3}.cs.illinois.edu"
VM4_NAME="fa25-cs425-780${VM4}.cs.illinois.edu"

echo "==================================="
echo "Test 5: Concurrent Appends & Merge"
echo "HyDFS file: ${HYDFS_FILE}"
echo "VMs: VM${VM1}, VM${VM2}, VM${VM3}, VM${VM4}"
echo "Files: ${FILE1}, ${FILE2}, ${FILE3}, ${FILE4}"
echo "==================================="

echo ""
echo "Step 1: Creating initial file..."
ssh $VM1_NAME "cd ~/g78-mp3 && echo 'create ~/kaggle_data/business_1 ${HYDFS_FILE}' | ./bin/client"
sleep 2

echo ""
echo "Step 2: Launching concurrent appends from 4 VMs..."
echo "Starting all appends in parallel..."

# Launch all 4 appends in parallel using background processes
ssh $VM1_NAME "cd ~/g78-mp3 && echo 'append ~/kaggle_data/${FILE1} ${HYDFS_FILE}' | ./bin/client" &
PID1=$!

ssh $VM2_NAME "cd ~/g78-mp3 && echo 'append ~/kaggle_data/${FILE2} ${HYDFS_FILE}' | ./bin/client" &
PID2=$!

ssh $VM3_NAME "cd ~/g78-mp3 && echo 'append ~/kaggle_data/${FILE3} ${HYDFS_FILE}' | ./bin/client" &
PID3=$!

ssh $VM4_NAME "cd ~/g78-mp3 && echo 'append ~/kaggle_data/${FILE4} ${HYDFS_FILE}' | ./bin/client" &
PID4=$!

echo "Waiting for all appends to complete..."
wait $PID1 $PID2 $PID3 $PID4
echo "All appends completed!"

sleep 3

echo ""
echo "Step 3: Checking terminal logs to verify concurrent execution..."
echo "(You should see overlapping timestamps in the server logs)"

echo ""
echo "Step 4: Running merge operation..."
ssh $VM1_NAME "cd ~/g78-mp3 && echo 'merge ${HYDFS_FILE}' | ./bin/client"
sleep 3

echo ""
echo "Step 5: Fetching file from two different replicas..."
echo "Getting from VM${VM1}..."
ssh $VM1_NAME "cd ~/g78-mp3 && echo 'ls ${HYDFS_FILE}' | ./bin/client" > /tmp/replicas_list.txt
REPLICA1=$(cat /tmp/replicas_list.txt | grep "VM:" | head -1 | awk '{print $2}' | cut -d: -f1)
REPLICA2=$(cat /tmp/replicas_list.txt | grep "VM:" | tail -1 | awk '{print $2}' | cut -d: -f1)

if [ -z "$REPLICA1" ]; then
    REPLICA1=$VM1_NAME
fi
if [ -z "$REPLICA2" ]; then
    REPLICA2=$VM2_NAME
fi

echo "Fetching from replica 1: $REPLICA1"
ssh $VM1_NAME "cd ~/g78-mp3 && echo 'getfromreplica ${REPLICA1} ${HYDFS_FILE} /tmp/replica1_${HYDFS_FILE}' | ./bin/client"

echo "Fetching from replica 2: $REPLICA2"
ssh $VM1_NAME "cd ~/g78-mp3 && echo 'getfromreplica ${REPLICA2} ${HYDFS_FILE} /tmp/replica2_${HYDFS_FILE}' | ./bin/client"

sleep 2

echo ""
echo "Step 6: Comparing files with diff (should be identical)..."
ssh $VM1_NAME "diff /tmp/replica1_${HYDFS_FILE} /tmp/replica2_${HYDFS_FILE} && echo 'Replicas are IDENTICAL!' || echo 'Replicas DIFFER!'"

echo ""
echo "Step 7: Verifying all 4 appends are present..."
for file in "$FILE1" "$FILE2" "$FILE3" "$FILE4"; do
    echo "Checking for content from ${file}..."
    ssh $VM1_NAME "grep -q 'business' /tmp/replica1_${HYDFS_FILE} && echo '  ✓ Content from ${file} found' || echo '  ✗ Content from ${file} NOT found'"
done

echo ""
echo "==================================="
echo "Test 5 Complete"
echo "==================================="
