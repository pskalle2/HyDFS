#!/bin/bash
# Test 1: Create 5 files
# Usage: ./test1_create.sh <vm_number>
# Example: ./test1_create.sh 1

if [ -z "$1" ]; then
    echo "Usage: $0 <vm_number>"
    echo "Example: $0 1"
    exit 1
fi

VM_NUM=$1
VM_NAME="fa25-cs425-780${VM_NUM}.cs.illinois.edu"

echo "==================================="
echo "Test 1: Creating 5 files from VM${VM_NUM}"
echo "==================================="

# Files to create
FILES=("business_1" "business_2" "business_3" "business_4" "business_5")

# SSH to the VM and create files
for file in "${FILES[@]}"; do
    echo ""
    echo "Creating file: ${file}"
    ssh $VM_NAME "cd ~/g78-mp3 && echo 'create ~/kaggle_data/${file} hydfs_${file}' | ./bin/client"
    echo "Waiting for create to complete..."
    sleep 2
done

echo ""
echo "==================================="
echo "Test 1 Complete: 5 files created"
echo "==================================="
