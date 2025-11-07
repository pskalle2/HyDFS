#!/bin/bash
# Test 3: Fail 2 VMs and verify re-replication
# Usage: ./test3_failure_rereplicate.sh <file_number> <vm1_to_fail> <vm2_to_fail>
# Example: ./test3_failure_rereplicate.sh 3 2 4

if [ -z "$1" ] || [ -z "$2" ] || [ -z "$3" ]; then
    echo "Usage: $0 <file_number> <vm1_to_fail> <vm2_to_fail>"
    echo "Example: $0 3 2 4 (fails VM2 and VM4 for business_3)"
    exit 1
fi

FILE_NUM=$1
VM1=$2
VM2=$3
FILE_NAME="business_${FILE_NUM}"
HYDFS_NAME="hydfs_${FILE_NAME}"
VM1_NAME="fa25-cs425-780${VM1}.cs.illinois.edu"
VM2_NAME="fa25-cs425-780${VM2}.cs.illinois.edu"

echo "==================================="
echo "Test 3: Post-Failure Re-replication"
echo "File: ${FILE_NAME}"
echo "Failing VMs: VM${VM1}, VM${VM2}"
echo "==================================="

echo ""
echo "Step 1: Showing replicas BEFORE failure..."
ssh fa25-cs425-7801.cs.illinois.edu "cd ~/g78-mp3 && echo 'ls ${HYDFS_NAME}' | ./bin/client"

echo ""
echo "Step 2: Failing VM${VM1}..."
ssh $VM1_NAME "cd ~/g78-mp3 && echo 'fail' | ./bin/client"
sleep 2

echo ""
echo "Step 3: Failing VM${VM2}..."
ssh $VM2_NAME "cd ~/g78-mp3 && echo 'fail' | ./bin/client"
sleep 2

echo ""
echo "Step 4: Waiting for failure detection and re-replication (15 seconds)..."
sleep 15

echo ""
echo "Step 5: Showing replicas AFTER failure and re-replication..."
ssh fa25-cs425-7801.cs.illinois.edu "cd ~/g78-mp3 && echo 'ls ${HYDFS_NAME}' | ./bin/client"

echo ""
echo "Step 6: Showing updated ring membership..."
ssh fa25-cs425-7801.cs.illinois.edu "cd ~/g78-mp3 && echo 'list_mem_ids' | ./bin/client"

echo ""
echo "Step 7: Verifying file is on correct replicas with liststore..."
ssh fa25-cs425-7801.cs.illinois.edu "cd ~/g78-mp3 && echo 'liststore' | ./bin/client"

echo ""
echo "==================================="
echo "Test 3 Complete"
echo "NOTE: You may need to restart failed VMs for next tests"
echo "==================================="
