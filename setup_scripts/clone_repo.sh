#!/bin/bash

# This script clones or updates a specified git repository on multiple VMs
# using SSH agent forwarding for authentication.
# It is "idempotent" - safe to run multiple times.

# --- Configuration ---
REPO_URL="git@gitlab.engr.illinois.edu:vmadhan2/g78-mp3.git"
REPO_DIR="g78-mp3" # The name of the directory git will create
USERNAME="vmadhan2"
# --- End Configuration ---

# Ensure the ssh-agent has the key loaded
if [ -z "$SSH_AUTH_SOCK" ]; then
   echo "Warning: ssh-agent does not appear to be running."
   echo "If the script fails, please run 'ssh-add ~/.ssh/id_rsa' first."
fi

echo "Starting repository sync on all VMs..."
echo "Repository: $REPO_URL"
echo ""

# Loop through each VM number from 7801 to 7810
for i in {7801..7810}
do
  # Construct the full hostname
  HOSTNAME="fa25-cs425-$i.cs.illinois.edu"
  
  echo "--- Connecting to $HOSTNAME ($USERNAME) ---"
  
  # This command will be executed on the remote VM
  # It checks if the repo directory exists.
  # If YES: It enters the directory, runs the quick fix, and pulls.
  # If NO: It clones the repository.
  REMOTE_COMMAND="
  if [ -d '$REPO_DIR' ]; then
    echo 'Repo directory $REPO_DIR found. Pulling changes...';
    cd $REPO_DIR;
    echo 'Applying quick fix: removing bin/ and resetting HEAD...';
    rm -rf bin;
    git reset --hard HEAD;
    GIT_SSH_COMMAND='ssh -o StrictHostKeyChecking=no' git pull;
  else
    echo 'Repo directory $REPO_DIR not found. Cloning...';
    GIT_SSH_COMMAND='ssh -o StrictHostKeyChecking=no' git clone $REPO_URL;
  fi
  "
  
  # Execute the remote command
  ssh -A -t "$USERNAME@$HOSTNAME" "$REMOTE_COMMAND"
  
  echo "--- Disconnected from $HOSTNAME ---"
  echo "" # Add a blank line for readability
done

echo "Script finished. All VMs processed."