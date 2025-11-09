package hydfs

import (
	"fmt"
	"g78-mp3/internal/member"
	"g78-mp3/internal/ring"
	"io/ioutil"
	"log"
	"net"
	"net/rpc"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	ReplicationFactor = 3
	RPCPort           = 12345
)

// Coordinator handles file operations and coordinates with replicas
type Coordinator struct {
	ring        *ring.Ring
	storage     *StorageManager
	membership  *member.Membership
	rpcClient   *RPCClient
	myInfo      member.Info
	myNodeID    uint64
	clientCache map[uint64]map[uint64][]Block // FileID -> ClientID -> Blocks (for read-my-writes)
	cacheLock   sync.RWMutex
}

// NewCoordinator creates a new coordinator
func NewCoordinator(r *ring.Ring, storage *StorageManager, membership *member.Membership, myInfo member.Info) *Coordinator {
	return &Coordinator{
		ring:        r,
		storage:     storage,
		membership:  membership,
		rpcClient:   NewRPCClient(),
		myInfo:      myInfo,
		myNodeID:    member.HashInfo(myInfo),
		clientCache: make(map[uint64]map[uint64][]Block),
	}
}

// Create creates a new file in HyDFS and returns a status message
func (c *Coordinator) Create(localPath, hydfsFilename string, clientID uint64) (string, error) {
	// Convert simple number input to full kaggle file path
	if num, err := strconv.Atoi(localPath); err == nil {
		localPath = fmt.Sprintf("kaggle_data_/business_%d.txt", num)
	}

	log.Printf("[CREATE] Starting: local=%s, hydfs=%s, client=%d", localPath, hydfsFilename, clientID)

	// Compute file ID
	fileID := ring.HashFilename(hydfsFilename)

	// Get replicas
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)
	if len(replicas) == 0 {
		return "", fmt.Errorf("no replicas available")
	}

	// Check if file already exists on any replica
	for _, replica := range replicas {
		exists, err := c.rpcClient.CallFileExists(replica.Hostname, RPCPort, fileID)
		if err == nil && exists {
			return "", fmt.Errorf("file already exists")
		}
	}

	// Read local file
	data, err := ioutil.ReadFile(localPath)
	if err != nil {
		return "", fmt.Errorf("failed to read local file: %v", err)
	}

	// Create initial block
	seqNum := c.storage.GetNextSeqNum(clientID)
	block := &Block{
		BlockID:   uuid.New().String(),
		FileID:    fileID,
		FileName:  hydfsFilename,
		ClientID:  clientID,
		SeqNum:    seqNum,
		Timestamp: time.Now(),
		Data:      data,
		Size:      int64(len(data)),
	}

	// Send to all replicas in parallel
	errors := c.sendToReplicas(replicas, block)

	// Print results
	successReplicas := []string{}
	for i, replica := range replicas {
		if errors[i] == nil {
			successReplicas = append(successReplicas, fmt.Sprintf("%s:%d", replica.Hostname, replica.Port))
		}
	}

	if len(successReplicas) == 0 {
		return "", fmt.Errorf("failed to replicate to any node")
	}

	log.Printf("[CREATE] Completed: hydfs=%s, replicas=%v", hydfsFilename, successReplicas)

	// Build message for client terminal
	msg := "\n=== CREATE COMPLETED ===\n"
	msg += fmt.Sprintf("File: %s\n", hydfsFilename)
	msg += "Replicated to VMs:\n"
	for _, replica := range successReplicas {
		msg += fmt.Sprintf("  - %s\n", replica)
	}
	msg += "========================\n"

	return msg, nil
}

// Get fetches a file from HyDFS and returns a status message
func (c *Coordinator) Get(hydfsFilename, localPath string, clientID uint64) (string, error) {
	// Always store files in tmp directory
	tmpDir := "tmp"
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create tmp directory: %v", err)
	}

	// Use only the base filename, ignore any directory path provided
	baseFilename := filepath.Base(localPath)
	actualPath := filepath.Join(tmpDir, baseFilename)

	log.Printf("[GET] Starting: hydfs=%s, storing to=%s, client=%d", hydfsFilename, actualPath, clientID)

	fileID := ring.HashFilename(hydfsFilename)
	log.Printf("[GET] Computed FileID: %d", fileID)

	// Get replicas
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)
	if len(replicas) == 0 {
		return "", fmt.Errorf("no replicas available")
	}
	log.Printf("[GET] Found %d replicas", len(replicas))

	// Try to fetch from each replica
	var blocks []Block
	var fetchErr error

	for i, replica := range replicas {
		log.Printf("[GET] Attempting to fetch from replica %d: %s:%d", i+1, replica.Hostname, replica.Port)
		blocks, fetchErr = c.rpcClient.CallReadBlocks(replica.Hostname, RPCPort, fileID)
		if fetchErr == nil && len(blocks) > 0 {
			log.Printf("[GET] Successfully fetched %d blocks from %s", len(blocks), replica.Hostname)
			break
		}
		log.Printf("[GET] Failed to fetch from %s: %v", replica.Hostname, fetchErr)
	}

	if fetchErr != nil || len(blocks) == 0 {
		log.Printf("[GET] Failed to fetch file from any replica. Last error: %v, blocks: %d", fetchErr, len(blocks))
		return "", fmt.Errorf("failed to fetch file from any replica")
	}

	log.Printf("[GET] Total blocks before sorting: %d", len(blocks))

	// Sort blocks by (ClientID, SeqNum, Timestamp)
	sort.Slice(blocks, func(i, j int) bool {
		if blocks[i].ClientID != blocks[j].ClientID {
			return blocks[i].ClientID < blocks[j].ClientID
		}
		if blocks[i].SeqNum != blocks[j].SeqNum {
			return blocks[i].SeqNum < blocks[j].SeqNum
		}
		return blocks[i].Timestamp.Before(blocks[j].Timestamp)
	})

	// Combine data
	var allData []byte
	for i, block := range blocks {
		log.Printf("[GET] Block[%d]: ClientID=%d, SeqNum=%d, Size=%d bytes",
			i, block.ClientID, block.SeqNum, block.Size)
		allData = append(allData, block.Data...)
	}
	log.Printf("[GET] Total data size: %d bytes", len(allData))

	// Write to local file in tmp directory
	log.Printf("[GET] Writing %d bytes to %s", len(allData), actualPath)
	err := ioutil.WriteFile(actualPath, allData, 0644)
	if err != nil {
		log.Printf("[GET] Failed to write file: %v", err)
		return "", fmt.Errorf("failed to write local file: %v", err)
	}

	// Verify file was written
	if fileInfo, err := os.Stat(actualPath); err == nil {
		log.Printf("[GET] File successfully written: %s (size: %d bytes)", actualPath, fileInfo.Size())
	} else {
		log.Printf("[GET] Warning: couldn't stat file after writing: %v", err)
	}

	log.Printf("[GET] Completed: hydfs=%s, size=%d bytes", hydfsFilename, len(allData))

	// Build message for client terminal
	msg := "\n=== GET COMPLETED ===\n"
	msg += fmt.Sprintf("File: %s\n", hydfsFilename)
	msg += fmt.Sprintf("Size: %d bytes\n", len(allData))
	msg += fmt.Sprintf("Saved to: %s\n", actualPath)
	msg += "=====================\n"

	return msg, nil
}

// Append appends data to a file in HyDFS and returns a status message
func (c *Coordinator) Append(localPath, hydfsFilename string, clientID uint64) (string, error) {
	log.Printf("[APPEND] Starting: local=%s, hydfs=%s, client=%d", localPath, hydfsFilename, clientID)

	fileID := ring.HashFilename(hydfsFilename)

	// Get replicas
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)
	if len(replicas) == 0 {
		return "", fmt.Errorf("no replicas available")
	}

	// Check if file exists
	fileExists := false
	for _, replica := range replicas {
		exists, err := c.rpcClient.CallFileExists(replica.Hostname, RPCPort, fileID)
		if err == nil && exists {
			fileExists = true
			break
		}
	}

	if !fileExists {
		return "", fmt.Errorf("file does not exist, use create first")
	}

	// Read local file
	data, err := ioutil.ReadFile(localPath)
	if err != nil {
		return "", fmt.Errorf("failed to read local file: %v", err)
	}

	// Create append block
	seqNum := c.storage.GetNextSeqNum(clientID)
	block := &Block{
		BlockID:   uuid.New().String(),
		FileID:    fileID,
		FileName:  hydfsFilename,
		ClientID:  clientID,
		SeqNum:    seqNum,
		Timestamp: time.Now(),
		Data:      data,
		Size:      int64(len(data)),
	}

	// Send to all replicas
	errors := c.sendToReplicas(replicas, block)

	// Print results
	successReplicas := []string{}
	for i, replica := range replicas {
		if errors[i] == nil {
			successReplicas = append(successReplicas, fmt.Sprintf("%s:%d", replica.Hostname, replica.Port))
		}
	}

	if len(successReplicas) == 0 {
		return "", fmt.Errorf("failed to replicate to any node")
	}

	log.Printf("[APPEND] Completed: hydfs=%s, replicas=%v", hydfsFilename, successReplicas)

	// Build message for client terminal
	msg := "\n=== APPEND COMPLETED ===\n"
	msg += fmt.Sprintf("File: %s\n", hydfsFilename)
	msg += "Replicated to VMs:\n"
	for _, replica := range successReplicas {
		msg += fmt.Sprintf("  - %s\n", replica)
	}
	msg += "========================\n"

	return msg, nil
}

// Merge merges all replicas of a file to ensure consistency
func (c *Coordinator) Merge(hydfsFilename string) error {
	log.Printf("[MERGE] Starting: hydfs=%s", hydfsFilename)
	startTime := time.Now()

	fileID := ring.HashFilename(hydfsFilename)

	// Get replicas
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)
	if len(replicas) == 0 {
		return fmt.Errorf("no replicas available")
	}

	// Fetch blocks from all replicas
	allBlocksMap := make(map[string]Block) // BlockID -> Block (for deduplication)

	for _, replica := range replicas {
		blocks, err := c.rpcClient.CallReadBlocks(replica.Hostname, RPCPort, fileID)
		if err != nil {
			log.Printf("[MERGE] Warning: failed to fetch from %s: %v", replica.Hostname, err)
			continue
		}

		for _, block := range blocks {
			// Deduplicate by BlockID
			if _, exists := allBlocksMap[block.BlockID]; !exists {
				allBlocksMap[block.BlockID] = block
			}
		}
	}

	if len(allBlocksMap) == 0 {
		return fmt.Errorf("no blocks found for file")
	}

	// Convert to sorted slice
	canonicalBlocks := make([]Block, 0, len(allBlocksMap))
	for _, block := range allBlocksMap {
		canonicalBlocks = append(canonicalBlocks, block)
	}

	// Sort by (ClientID, SeqNum, Timestamp) for deterministic ordering
	sort.Slice(canonicalBlocks, func(i, j int) bool {
		if canonicalBlocks[i].ClientID != canonicalBlocks[j].ClientID {
			return canonicalBlocks[i].ClientID < canonicalBlocks[j].ClientID
		}
		if canonicalBlocks[i].SeqNum != canonicalBlocks[j].SeqNum {
			return canonicalBlocks[i].SeqNum < canonicalBlocks[j].SeqNum
		}
		return canonicalBlocks[i].Timestamp.Before(canonicalBlocks[j].Timestamp)
	})

	// Send canonical block list to all replicas
	var wg sync.WaitGroup
	errorsChan := make(chan error, len(replicas))

	for _, replica := range replicas {
		wg.Add(1)
		go func(rep member.Info) {
			defer wg.Done()
			err := c.rpcClient.CallMergeBlocks(rep.Hostname, RPCPort, fileID, canonicalBlocks)
			if err != nil {
				errorsChan <- fmt.Errorf("failed to merge on %s: %v", rep.Hostname, err)
			}
		}(replica)
	}

	wg.Wait()
	close(errorsChan)

	// Check for errors
	var mergeErrors []error
	for err := range errorsChan {
		mergeErrors = append(mergeErrors, err)
	}

	if len(mergeErrors) > 0 {
		log.Printf("[MERGE] Completed with errors: %v", mergeErrors)
		return fmt.Errorf("merge completed with %d errors", len(mergeErrors))
	}

	duration := time.Since(startTime)
	log.Printf("[MERGE] Completed successfully: hydfs=%s, blocks=%d, duration=%v",
		hydfsFilename, len(canonicalBlocks), duration)
	fmt.Printf("Merge completed successfully. %d blocks synchronized across %d replicas (took %v)\n",
		len(canonicalBlocks), len(replicas), duration)

	return nil
}

// Ls lists the replicas storing a file
func (c *Coordinator) Ls(hydfsFilename string) string {
	fileID := ring.HashFilename(hydfsFilename)
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)

	result := "File Info:\n---------------\n"

	result += fmt.Sprintf("File: %s\n", hydfsFilename)
	result += fmt.Sprintf("FileID: %d\n", fileID)
	replica_info := ""

	for _, replica := range replicas {
		nodeID := member.HashInfo(replica)
		replica_info += fmt.Sprintf("  VM: %s:%d, NodeID: %d, \n", replica.Hostname, replica.Port, nodeID)
	}
	replica_info = replica_info[:len(replica_info)-2] + "\n" // remove last comma and add newline

	result += fmt.Sprintf("Replicas:\n%s", replica_info)

	return result
}

// GetFromReplica fetches a file from a specific replica
func (c *Coordinator) GetFromReplica(vmAddress string, hydfsFilename, localPath string) error {
	log.Printf("[GET_FROM_REPLICA] Starting: vm=%s, hydfs=%s, local=%s", vmAddress, hydfsFilename, localPath)

	fileID := ring.HashFilename(hydfsFilename)

	// Fetch blocks from specified replica
	blocks, err := c.rpcClient.CallReadBlocks(vmAddress, RPCPort, fileID)
	if err != nil {
		return fmt.Errorf("failed to fetch from replica: %v", err)
	}

	if len(blocks) == 0 {
		return fmt.Errorf("no blocks found")
	}

	// Sort blocks
	sort.Slice(blocks, func(i, j int) bool {
		if blocks[i].ClientID != blocks[j].ClientID {
			return blocks[i].ClientID < blocks[j].ClientID
		}
		if blocks[i].SeqNum != blocks[j].SeqNum {
			return blocks[i].SeqNum < blocks[j].SeqNum
		}
		return blocks[i].Timestamp.Before(blocks[j].Timestamp)
	})

	// Combine data
	var allData []byte
	for _, block := range blocks {
		allData = append(allData, block.Data...)
	}

	// Write to local file
	tmpDir := "tmp"
	baseFilename := filepath.Base(localPath)
	actualPath := filepath.Join(tmpDir, baseFilename)

	err = ioutil.WriteFile(actualPath, allData, 0644)
	if err != nil {
		return fmt.Errorf("failed to write local file: %v", err)
	}

	log.Printf("[GET_FROM_REPLICA] Completed: size=%d bytes", len(allData))
	fmt.Printf("File fetched from replica: %d bytes written to %s\n", len(allData), actualPath)

	return nil
}

// ListStore lists all files stored locally
func (c *Coordinator) ListStore() string {
	log.Printf("[LISTSTORE] Starting ListStore operation")
	log.Printf("[LISTSTORE] NodeID: %d, Hostname: %s", c.myNodeID, c.myInfo.Hostname)

	files := c.storage.ListFiles()
	log.Printf("[LISTSTORE] Retrieved %d files from storage", len(files))

	result := "Stored Files:\n"
	nodeID := member.HashInfo(c.myInfo)
	result += fmt.Sprintf("Node ID: %d\n", nodeID)
	stored_file_info := ""

	if len(files) == 0 {
		log.Printf("[LISTSTORE] No files found in storage")
		result += "  (no files stored)\n"
		return result
	}

	for i, file := range files {
		log.Printf("[LISTSTORE] File[%d]: Name=%s, FileID=%d, Blocks=%d, Size=%d",
			i, file.FileName, file.FileID, len(file.Blocks), file.TotalSize)
		stored_file_info += fmt.Sprintf("  File: %s, FileID: %d, Blocks: %d, Size: %d bytes\n",
			file.FileName, file.FileID, len(file.Blocks), file.TotalSize)
	}
	result += fmt.Sprintf("Stored files:\n%s", stored_file_info)

	log.Printf("[LISTSTORE] Completed successfully")
	return result
}

// sendToReplicas sends a block to multiple replicas in parallel
func (c *Coordinator) sendToReplicas(replicas []member.Info, block *Block) []error {
	errors := make([]error, len(replicas))
	var wg sync.WaitGroup

	for i, replica := range replicas {
		wg.Add(1)
		go func(idx int, rep member.Info) {
			defer wg.Done()
			errors[idx] = c.rpcClient.CallWriteBlock(rep.Hostname, RPCPort, block)
			if errors[idx] != nil {
				log.Printf("[COORDINATOR] Failed to send to %s: %v", rep.Hostname, errors[idx])
			}
		}(i, replica)
	}

	wg.Wait()
	return errors
}

// CleanupRejoin cleans up all files when node rejoins
func (c *Coordinator) CleanupRejoin() error {
	log.Printf("[COORDINATOR] Cleaning up files for node rejoin")
	return c.storage.DeleteAll()
}

// CheckAndRebalance checks if files should be deleted or transferred after membership change
func (c *Coordinator) CheckAndRebalance() {
	files := c.storage.ListFiles()

	for _, file := range files {
		shouldStore := c.ring.ShouldStoreFile(file.FileID, c.myNodeID, ReplicationFactor)

		if !shouldStore {
			// Should not store this file anymore, delete it
			log.Printf("[REBALANCE] Deleting file %s (no longer a replica)", file.FileName)
			c.storage.DeleteFile(file.FileID)
		}
	}
}

// HandleFailure re-replicates files after a node failure
func (c *Coordinator) HandleFailure(failedNodeID uint64) {
	log.Printf("[RE-REPLICATION] Handling failure of node %d", failedNodeID)

	files := c.storage.ListFiles()

	for _, file := range files {
		// Get current replicas (after failure)
		currentReplicas := c.ring.GetSuccessors(file.FileID, ReplicationFactor)

		// Check if we're still supposed to be a replica
		shouldStore := c.ring.ShouldStoreFile(file.FileID, c.myNodeID, ReplicationFactor)

		if !shouldStore {
			// We're no longer a replica, delete the file
			log.Printf("[RE-REPLICATION] Deleting file %s (no longer a replica)", file.FileName)
			c.storage.DeleteFile(file.FileID)
			continue
		}

		// Get all blocks for this file
		blocks, err := c.storage.GetFileBlocks(file.FileID)
		if err != nil {
			log.Printf("[RE-REPLICATION] Error getting blocks for %s: %v", file.FileName, err)
			continue
		}

		log.Printf("[RE-REPLICATION] Re-replicating file %s to new replicas", file.FileName)

		// Send to all current replicas (they'll handle deduplication)
		// But especially important for NEW replicas that joined the ring
		for _, replica := range currentReplicas {
			replicaID := member.HashInfo(replica)

			// Skip ourselves
			if replicaID == c.myNodeID {
				continue
			}

			// Send all blocks
			for _, block := range blocks {
				err := c.rpcClient.CallWriteBlock(replica.Hostname, RPCPort, block)
				if err != nil {
					log.Printf("[RE-REPLICATION] Failed to send block to %s: %v", replica.Hostname, err)
				} else {
					log.Printf("[RE-REPLICATION] Sent block %s to %s", block.BlockID, replica.Hostname)
				}
			}
		}

		log.Printf("[RE-REPLICATION] Re-replicated file %s to %d replicas", file.FileName, len(currentReplicas))
	}
}

// MultiAppend initiates appends from multiple VMs simultaneously and returns a status message
func (c *Coordinator) MultiAppend(hydfsFilename string, vms []string, localFiles []string, clientIDs []uint64) (string, error) {
	if len(vms) != len(localFiles) || len(vms) != len(clientIDs) {
		return "", fmt.Errorf("mismatched number of VMs, files, and client IDs")
	}

	log.Printf("[MULTIAPPEND] Starting concurrent appends: file=%s, vms=%d", hydfsFilename, len(vms))

	// Build initiation message
	initiationMsg := "\n=== MULTIAPPEND INITIATED ===\n"
	initiationMsg += fmt.Sprintf("File: %s\n", hydfsFilename)
	initiationMsg += fmt.Sprintf("Number of concurrent appends: %d\n", len(vms))
	initiationMsg += "VMs:\n"
	for i, vm := range vms {
		initiationMsg += fmt.Sprintf("  %d. %s (local file: %s)\n", i+1, vm, localFiles[i])
	}
	initiationMsg += "Starting concurrent appends...\n"
	initiationMsg += "=============================\n"

	// Print initiation message immediately
	fmt.Print(initiationMsg)

	// Trigger appends on remote VMs concurrently via RPC
	var wg sync.WaitGroup
	errors := make([]error, len(vms))
	results := make([]string, len(vms))

	for i := range vms {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			// Build the append command for the remote VM
			appendCmd := fmt.Sprintf("append %s %s", localFiles[idx], hydfsFilename)

			// Make RPC call to the remote VM's server
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", vms[idx], RPCPort), 5*time.Second)
			if err != nil {
				errors[idx] = fmt.Errorf("failed to connect to %s: %v", vms[idx], err)
				log.Printf("[MULTIAPPEND] Failed to connect to %s: %v", vms[idx], err)
				return
			}
			defer conn.Close()

			client := rpc.NewClient(conn)

			// Create args for the remote server's CLI method
			type Args struct {
				Command string
				Rate    float64
			}
			args := Args{
				Command: appendCmd,
				Rate:    0.0,
			}

			var reply string
			err = client.Call("Server.CLI", args, &reply)
			if err != nil {
				errors[idx] = fmt.Errorf("RPC call to %s failed: %v", vms[idx], err)
				log.Printf("[MULTIAPPEND] RPC call to %s failed: %v", vms[idx], err)
			} else {
				results[idx] = reply
				log.Printf("[MULTIAPPEND] Successfully triggered append on %s", vms[idx])
			}
		}(i)
	}

	wg.Wait()

	// Check for errors
	successCount := 0
	for _, err := range errors {
		if err == nil {
			successCount++
		}
	}

	log.Printf("[MULTIAPPEND] Completed: %d/%d successful", successCount, len(vms))

	// Build completion message
	completionMsg := "\n=== ALL MULTIAPPENDS COMPLETED ===\n"
	completionMsg += fmt.Sprintf("File: %s\n", hydfsFilename)
	completionMsg += fmt.Sprintf("Total appends attempted: %d\n", len(vms))
	completionMsg += fmt.Sprintf("Successful appends: %d\n", successCount)
	completionMsg += fmt.Sprintf("Failed appends: %d\n", len(vms)-successCount)

	// Show individual results
	completionMsg += "\nResults from each VM:\n"
	for i := range vms {
		if errors[i] != nil {
			completionMsg += fmt.Sprintf("  %s: ✗ FAILED - %v\n", vms[i], errors[i])
		} else {
			completionMsg += fmt.Sprintf("  %s: ✓ SUCCESS\n", vms[i])
		}
	}

	if successCount == len(vms) {
		completionMsg += "\nStatus: ✓ All appends successful\n"
	} else if successCount > 0 {
		completionMsg += "\nStatus: ⚠ Partial success\n"
	} else {
		completionMsg += "\nStatus: ✗ All appends failed\n"
	}
	completionMsg += "==================================\n"

	return initiationMsg + completionMsg, nil
}

// IsRejoin checks if this is a rejoin by looking for version changes
func IsRejoin(basePath string) bool {
	// Check if storage directory exists and has files
	if _, err := os.Stat(basePath); os.IsNotExist(err) {
		return false
	}

	files, err := ioutil.ReadDir(basePath)
	if err != nil {
		return false
	}

	return len(files) > 0
}
