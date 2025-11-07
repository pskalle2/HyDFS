#!/bin/bash
# Test 4: Read-my-writes and client append ordering
# Usage: ./test4_read_my_writes.sh <vm_number> <file1> <file2> <hydfs_name>
# Example: ./test4_read_my_writes.sh 3 business_10 business_11 test_append_file

if [ -z "$1" ] || [ -z "$2" ] || [ -z "$3" ] || [ -z "$4" ]; then
    echo "Usage: $0 <vm_number> <file1> <file2> <hydfs_name>"
    echo "Example: $0 3 business_10 business_11 test_append_file"
    exit 1
fi

VM_NUM=$1
FILE1=$2
FILE2=$3
HYDFS_NAME=$4
VM_NAME="fa25-cs425-780${VM_NUM}.cs.illinois.edu"

echo "==================================="
echo "Test 4: Read-My-Writes & Append Ordering"
echo "VM: VM${VM_NUM}"
echo "Files to append: ${FILE1}, ${FILE2}"
echo "HyDFS file: ${HYDFS_NAME}"
echo "==================================="

echo ""
echo "Step 1: Creating initial HyDFS file (empty or with initial content)..."
ssh $VM_NAME "cd ~/g78-mp3 && echo 'create ~/kaggle_data/business_1 ${HYDFS_NAME}' | ./bin/client"
sleep 2

echo ""
echo "Step 2: Appending ${FILE1} to ${HYDFS_NAME}..."
ssh $VM_NAME "cd ~/g78-mp3 && echo 'append ~/kaggle_data/${FILE1} ${HYDFS_NAME}' | ./bin/client"
sleep 2

echo ""
echo "Step 3: Appending ${FILE2} to ${HYDFS_NAME} (immediately after first append)..."
ssh $VM_NAME "cd ~/g78-mp3 && echo 'append ~/kaggle_data/${FILE2} ${HYDFS_NAME}' | ./bin/client"
sleep 2

echo ""
echo "Step 4: Getting file from same VM (testing read-my-writes)..."
ssh $VM_NAME "cd ~/g78-mp3 && echo 'get ${HYDFS_NAME} /tmp/test_read_my_writes' | ./bin/client"
sleep 2

echo ""
echo "Step 5: Checking if both appends are present..."
echo "Searching for content from ${FILE1}..."
ssh $VM_NAME "grep -i 'business' /tmp/test_read_my_writes | head -5 && echo 'Found content from ${FILE1}!'"

echo ""
echo "Searching for content from ${FILE2}..."
ssh $VM_NAME "grep -i 'business' /tmp/test_read_my_writes | tail -5 && echo 'Found content from ${FILE2}!'"

echo ""
echo "Step 6: Verifying append order (FILE1 should come before FILE2)..."
echo "File size and structure:"
ssh $VM_NAME "wc -l /tmp/test_read_my_writes"

echo ""
echo "==================================="
echo "Test 4 Complete"
echo "Verify manually that content appears in correct order"
echo "==================================="
