#!/bin/bash
#
# This script kills all 'server' processes on all 10 VMs.
#

USERNAME="vmadhan2"
for i in {7801..7810}; do
  HOSTNAME="fa25-cs425-$i.cs.illinois.edu"
  echo "--- Stopping server on $HOSTNAME ---"
  ssh "$USERNAME@$HOSTNAME" "pkill server" &
done

echo "--- Sending kill commands... ---"
wait
echo "--- All server processes stopped. ---"