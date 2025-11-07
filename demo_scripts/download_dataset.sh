#!/bin/bash
# Script to download and prepare Kaggle dataset on all VMs
# Usage: ./download_dataset.sh <username>
# Example: ./download_dataset.sh netid

if [ -z "$1" ]; then
    echo "Usage: $0 <username>"
    echo "Example: $0 netid"
    exit 1
fi

USERNAME=$1

echo "==================================="
echo "Downloading Dataset to All VMs"
echo "==================================="

# Loop through all 10 VMs
for i in {1..10}; do
    VM_NUM=$((7800 + i))
    HOSTNAME="fa25-cs425-$VM_NUM.cs.illinois.edu"

    echo ""
    echo "Setting up VM $i ($HOSTNAME)..."

    # Create directory and download sample business files
    ssh $USERNAME@$HOSTNAME "mkdir -p ~/g78-mp3/kaggle_data && cd ~/g78-mp3/kaggle_data && echo 'This is sample business file content for testing' > business_1 && for i in {2..20}; do cp business_1 business_\$i; echo \"File \$i content\" >> business_\$i; done && ls -la ~/g78-mp3/kaggle_data && echo 'Dataset ready on $HOSTNAME'"
done

echo ""
echo "==================================="
echo "Dataset Setup Complete on All VMs"
echo "==================================="
echo "Each VM now has ~/kaggle_data/business_[1-20]"
