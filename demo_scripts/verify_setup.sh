#!/bin/bash
# Script to verify MP3 setup is complete
# Usage: ./verify_setup.sh <username>

if [ -z "$1" ]; then
    echo "Usage: $0 <username>"
    echo "Example: $0 netid"
    exit 1
fi

USERNAME=$1

echo "==================================="
echo "MP3 Setup Verification"
echo "==================================="

PASSED=0
FAILED=0

# Test 1: Check all VMs are reachable
echo ""
echo "Test 1: Checking VM connectivity..."
for i in {1..10}; do
    VM_NUM=$((7800 + i))
    HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"

    if ssh -o ConnectTimeout=5 $USERNAME@$HOSTNAME "echo 'ok'" > /dev/null 2>&1; then
        echo "  ✓ VM$i ($HOSTNAME) - reachable"
        ((PASSED++))
    else
        echo "  ✗ VM$i ($HOSTNAME) - UNREACHABLE"
        ((FAILED++))
    fi
done

# Test 2: Check if code is present on all VMs
echo ""
echo "Test 2: Checking if code exists on all VMs..."
for i in {1..10}; do
    VM_NUM=$((7800 + i))
    HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"

    if ssh $USERNAME@$HOSTNAME "test -d ~/g78-mp3" > /dev/null 2>&1; then
        echo "  ✓ VM$i - Code directory exists"
        ((PASSED++))
    else
        echo "  ✗ VM$i - Code directory MISSING"
        ((FAILED++))
    fi
done

# Test 3: Check if binaries are built
echo ""
echo "Test 3: Checking if binaries are built..."
for i in {1..10}; do
    VM_NUM=$((7800 + i))
    HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"

    if ssh $USERNAME@$HOSTNAME "test -f ~/g78-mp3/bin/server && test -f ~/g78-mp3/bin/client" > /dev/null 2>&1; then
        echo "  ✓ VM$i - Binaries built"
        ((PASSED++))
    else
        echo "  ✗ VM$i - Binaries MISSING (run build_and_start.sh)"
        ((FAILED++))
    fi
done

# Test 4: Check if dataset is present
echo ""
echo "Test 4: Checking if dataset exists on all VMs..."
for i in {1..10}; do
    VM_NUM=$((7800 + i))
    HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"

    FILE_COUNT=$(ssh $USERNAME@$HOSTNAME "ls ~/g78-mp3/kaggle_data_/business_* 2>/dev/null | wc -l")

    if [ "$FILE_COUNT" -ge 20 ]; then
        echo "  ✓ VM$i - Dataset present ($FILE_COUNT files)"
        ((PASSED++))
    else
        echo "  ✗ VM$i - Dataset INCOMPLETE ($FILE_COUNT files, need 20)"
        ((FAILED++))
    fi
done

# Test 5: Check if servers are running
echo ""
echo "Test 5: Checking if servers are running..."
for i in {1..10}; do
    VM_NUM=$((7800 + i))
    HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"

    if ssh $USERNAME@$HOSTNAME "pgrep -f 'bin/server' > /dev/null" 2>/dev/null; then
        echo "  ✓ VM$i - Server running"
        ((PASSED++))
    else
        echo "  ✗ VM$i - Server NOT running (use build_and_start.sh or client > start)"
        ((FAILED++))
    fi
done

# Test 6: Check if test scripts are executable
echo ""
echo "Test 6: Checking if test scripts are executable..."
SCRIPTS=("test1_create.sh" "test2_get_and_verify.sh" "test3_failure_rereplicate.sh" "test4_read_my_writes.sh" "test5_concurrent_merge.sh")

for script in "${SCRIPTS[@]}"; do
    if [ -x "$(dirname $0)/$script" ]; then
        echo "  ✓ $script is executable"
        ((PASSED++))
    else
        echo "  ✗ $script NOT executable (chmod +x demo_scripts/*.sh)"
        ((FAILED++))
    fi
done

# Summary
echo ""
echo "==================================="
echo "Verification Summary"
echo "==================================="
echo "Total Tests: $((PASSED + FAILED))"
echo "Passed: $PASSED"
echo "Failed: $FAILED"

if [ $FAILED -eq 0 ]; then
    echo ""
    echo "✓ ALL CHECKS PASSED! Ready for demo!"
    echo ""
    echo "Next steps:"
    echo "  1. Review DEMO_QUICK_GUIDE.md"
    echo "  2. Practice running test scripts"
    echo "  3. Verify membership: ssh to any VM, run: cd ~/g78-mp3 && ./bin/client, then: list_mem"
    exit 0
else
    echo ""
    echo "✗ SOME CHECKS FAILED. Fix issues above before demo."
    echo ""
    echo "Common fixes:"
    echo "  - Missing code: Clone repo on all VMs"
    echo "  - Missing binaries: Run ./build_and_start.sh <netid>"
    echo "  - Missing dataset: Run ./download_dataset.sh <netid>"
    echo "  - Servers not running: Run ./build_and_start.sh <netid>"
    exit 1
fi
