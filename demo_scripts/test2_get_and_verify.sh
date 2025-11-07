#!/bin/bash
# Test 2: Get file and verify correct replicas on ring
# Usage: ./test2_get_and_verify.sh <file_number> <reader_vm>
# Example: ./test2_get_and_verify.sh 3 5

if [ -z "$1" ] || [ -z "$2" ]; then
    echo "Usage: $0 <file_number> <reader_vm>"
    echo "Example: $0 3 5 (gets business_3 from VM5)"
    exit 1
fi

FILE_NUM=$1
READER_VM=$2
FILE_NAME="business_${FILE_NUM}"
HYDFS_NAME="hydfs_${FILE_NAME}"
READER_VM_NAME="fa25-cs425-780${READER_VM}.cs.illinois.edu"

echo "==================================="
echo "Test 2: Get and Verify"
echo "File: ${FILE_NAME}"
echo "Reader VM: VM${READER_VM}"
echo "==================================="

echo ""
echo "Step 1: Getting file from HyDFS..."
ssh $READER_VM_NAME "cd ~/g78-mp3 && echo 'get ${HYDFS_NAME} /tmp/fetched_${FILE_NAME}' | ./bin/client"
sleep 2

echo ""
echo "Step 2: Verifying file content with diff..."
ssh $READER_VM_NAME "diff ~/kaggle_data/${FILE_NAME} /tmp/fetched_${FILE_NAME} && echo 'Files are IDENTICAL!' || echo 'Files DIFFER!'"

echo ""
echo "Step 3: Checking file replicas on ring..."
ssh $READER_VM_NAME "cd ~/g78-mp3 && echo 'ls ${HYDFS_NAME}' | ./bin/client"

echo ""
echo "Step 4: Showing ring membership..."
ssh $READER_VM_NAME "cd ~/g78-mp3 && echo 'list_mem_ids' | ./bin/client"

echo ""
echo "Step 5: Checking liststore on a replica (VM1)..."
ssh fa25-cs425-7801.cs.illinois.edu "cd ~/g78-mp3 && echo 'liststore' | ./bin/client"

echo ""
echo "==================================="
echo "Test 2 Complete"
echo "==================================="
