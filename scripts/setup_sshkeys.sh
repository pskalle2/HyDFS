USERNAME="vmadhan2"

# Check if a public key already exists
if [ ! -f ~/.ssh/id_rsa.pub ]; then
  echo "No SSH key found. Generating a new one..."
  # Generate a new 4096-bit RSA key
  ssh-keygen -t rsa -b 4096 -N "" -f ~/.ssh/id_rsa
  echo "New SSH key generated."
else
  echo "Existing SSH key found."
fi

echo ""
echo "You will now be prompted for your password for each VM."
echo "This is the LAST time you'll need to do this if it succeeds."
echo ""

# --- Step 2: Copy the Key to Each VM ---
for i in {7801..7810}
do
  HOSTNAME="fa25-cs425-$i.cs.illinois.edu"
  echo "--- Copying key to $HOSTNAME ---"
  
  # ssh-copy-id automatically adds your public key to the VM's authorized_keys file
  ssh-copy-id "$USERNAME@$HOSTNAME"
  
  echo "--- Key copied to $HOSTNAME ---"
  echo ""
done

echo "All keys copied."