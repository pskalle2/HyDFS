package hydfs

import (
	"fmt"
	"g78-mp3/internal/member"
	"g78-mp3/internal/ring"
	"io/ioutil"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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

// Create creates a new file in HyDFS
func (c *Coordinator) Create(localPath, hydfsFilename string, clientID uint64) error {
	// Convert simple number input to full kaggle file path
	if num, err := strconv.Atoi(localPath); err == nil {
		localPath = fmt.Sprintf("kaggle_data_/business_%d.txt", num)
	}

	c.writeDebug(fmt.Sprintf("Ring State:\n%s", c.ring.PrintRing()))

	// Compute file ID
	fileID := ring.HashFilename(hydfsFilename)

	// Get replicas
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)
	if len(replicas) == 0 {
		ringState := c.ring.PrintRing()
		return fmt.Errorf("no replicas available. Ring state: \n%s", ringState)
	}

	// Add more detailed replica logging
	fmt.Println("[CREATE] Found replicas:")
	for i, replica := range replicas {
		fmt.Printf("  Replica %d: %+v\n", i, replica)
	}

	// Check if file already exists on any replica
	for _, replica := range replicas {
		exists, err := c.rpcClient.CallFileExists(replica.Hostname, RPCPort, fileID)
		if err == nil && exists {
			return fmt.Errorf("file already exists")
		}
	}

	// Read local file
	data, err := ioutil.ReadFile(localPath)
	if err != nil {
		return fmt.Errorf("failed to read local file: %v", err)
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

	// Add debug logging for block creation
	log.Printf("[CREATE] Created block: ID=%s, Size=%d bytes", block.BlockID, block.Size)

	// Send to all replicas in parallel
	errors := c.sendToReplicas(replicas, block)

	// Add debug logging for replication errors
	for i, err := range errors {
		if err != nil {
			log.Printf("[CREATE] Replication failed to %s: %v", replicas[i].Hostname, err)
		}
	}

	// Print results
	successReplicas := []string{}
	for i, replica := range replicas {
		if errors[i] == nil {
			successReplicas = append(successReplicas, fmt.Sprintf("%s:%d", replica.Hostname, replica.Port))
		}
	}

	if len(successReplicas) == 0 {
		return fmt.Errorf("replication failed. Attempted replicas: %v, Ring state: \n%s",
			replicas, c.ring.PrintRing())
	}

	log.Printf("[CREATE] Completed: hydfs=%s, replicas=%v", hydfsFilename, successReplicas)
	fmt.Printf("File created successfully. Replicated to: %v\n", successReplicas)

	return nil
}

// Get fetches a file from HyDFS
func (c *Coordinator) Get(hydfsFilename, localPath string, clientID uint64) error {
	log.Printf("[GET] Starting: hydfs=%s, local=%s, client=%d", hydfsFilename, localPath, clientID)

	fileID := ring.HashFilename(hydfsFilename)

	// Get replicas
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)
	if len(replicas) == 0 {
		return fmt.Errorf("no replicas available")
	}

	// Try to fetch from each replica
	var blocks []Block
	var fetchErr error

	for _, replica := range replicas {
		blocks, fetchErr = c.rpcClient.CallReadBlocks(replica.Hostname, RPCPort, fileID)
		if fetchErr == nil && len(blocks) > 0 {
			break
		}
	}

	if fetchErr != nil || len(blocks) == 0 {
		return fmt.Errorf("failed to fetch file from any replica")
	}

	// Add client's own cached blocks (read-my-writes)
	c.cacheLock.RLock()
	if fileCache, exists := c.clientCache[fileID]; exists {
		if clientBlocks, exists := fileCache[clientID]; exists {
			blocks = append(blocks, clientBlocks...)
		}
	}
	c.cacheLock.RUnlock()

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
	for _, block := range blocks {
		allData = append(allData, block.Data...)
	}

	// Write to local file
	err := ioutil.WriteFile(localPath, allData, 0644)
	if err != nil {
		return fmt.Errorf("failed to write local file: %v", err)
	}

	log.Printf("[GET] Completed: hydfs=%s, size=%d bytes", hydfsFilename, len(allData))
	fmt.Printf("File fetched successfully: %d bytes written to %s\n", len(allData), localPath)

	return nil
}

// Append appends data to a file in HyDFS
func (c *Coordinator) Append(localPath, hydfsFilename string, clientID uint64) error {
	log.Printf("[APPEND] Starting: local=%s, hydfs=%s, client=%d", localPath, hydfsFilename, clientID)

	fileID := ring.HashFilename(hydfsFilename)

	// Get replicas
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)
	if len(replicas) == 0 {
		return fmt.Errorf("no replicas available")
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
		return fmt.Errorf("file does not exist, use create first")
	}

	// Read local file
	data, err := ioutil.ReadFile(localPath)
	if err != nil {
		return fmt.Errorf("failed to read local file: %v", err)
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

	// Cache this block for read-my-writes
	c.cacheLock.Lock()
	if _, exists := c.clientCache[fileID]; !exists {
		c.clientCache[fileID] = make(map[uint64][]Block)
	}
	c.clientCache[fileID][clientID] = append(c.clientCache[fileID][clientID], *block)
	c.cacheLock.Unlock()

	// Print results
	successReplicas := []string{}
	for i, replica := range replicas {
		if errors[i] == nil {
			successReplicas = append(successReplicas, fmt.Sprintf("%s:%d", replica.Hostname, replica.Port))
		}
	}

	if len(successReplicas) == 0 {
		return fmt.Errorf("failed to replicate to any node")
	}

	log.Printf("[APPEND] Completed: hydfs=%s, replicas=%v", hydfsFilename, successReplicas)
	fmt.Printf("Append completed successfully. Replicated to: %v\n", successReplicas)

	return nil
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
func (c *Coordinator) Ls(hydfsFilename string) error {
	fileID := ring.HashFilename(hydfsFilename)
	replicas := c.ring.GetSuccessors(fileID, ReplicationFactor)

	fmt.Printf("File: %s\n", hydfsFilename)
	fmt.Printf("FileID: %d\n", fileID)
	fmt.Printf("Replicas:\n")

	for _, replica := range replicas {
		nodeID := member.HashInfo(replica)
		fmt.Printf("  VM: %s:%d, NodeID: %d\n", replica.Hostname, replica.Port, nodeID)
	}

	return nil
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
	err = ioutil.WriteFile(localPath, allData, 0644)
	if err != nil {
		return fmt.Errorf("failed to write local file: %v", err)
	}

	log.Printf("[GET_FROM_REPLICA] Completed: size=%d bytes", len(allData))
	fmt.Printf("File fetched from replica: %d bytes written to %s\n", len(allData), localPath)

	return nil
}

// ListStore lists all files stored locally
func (c *Coordinator) ListStore() error {
	files := c.storage.ListFiles()

	nodeID := member.HashInfo(c.myInfo)
	fmt.Printf("Node ID: %d\n", nodeID)
	fmt.Printf("Stored files:\n")

	if len(files) == 0 {
		fmt.Printf("  (no files stored)\n")
		return nil
	}

	for _, file := range files {
		fmt.Printf("  File: %s, FileID: %d, Blocks: %d, Size: %d bytes\n",
			file.FileName, file.FileID, len(file.Blocks), file.TotalSize)
	}

	return nil
}

// sendToReplicas sends a block to multiple replicas in parallel
func (c *Coordinator) sendToReplicas(replicas []member.Info, block *Block) []error {
	errors := make([]error, len(replicas))
	var wg sync.WaitGroup
	var successCount int32 // Add atomic counter

	for i, replica := range replicas {
		wg.Add(1)
		go func(idx int, rep member.Info) {
			defer wg.Done()
			// Try multiple times
			for retries := 0; retries < 3; retries++ {
				err := c.rpcClient.CallWriteBlock(rep.Hostname, RPCPort, block)
				if err == nil {
					atomic.AddInt32(&successCount, 1)
					return
				}
				errors[idx] = fmt.Errorf("attempt %d failed: %v", retries+1, err)
				time.Sleep(time.Millisecond * 100) // Small delay between retries
			}
		}(i, replica)
	}

	wg.Wait()

	// Add detailed error reporting
	if atomic.LoadInt32(&successCount) == 0 {
		var errDetails strings.Builder
		errDetails.WriteString("Replication failed:\n")
		for i, err := range errors {
			if err != nil {
				errDetails.WriteString(fmt.Sprintf("  %s: %v\n",
					replicas[i].Hostname, err))
			}
		}
		errors = append(errors, fmt.Errorf(errDetails.String()))
	}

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
		// Check if we should still store this file
		shouldStore := c.ring.ShouldStoreFile(file.FileID, c.myNodeID, ReplicationFactor)

		if shouldStore {
			// Check if we need to replicate to new nodes
			replicas := c.ring.GetSuccessors(file.FileID, ReplicationFactor)

			// Find new replicas that don't have the file
			blocks, err := c.storage.GetFileBlocks(file.FileID)
			if err != nil {
				log.Printf("[RE-REPLICATION] Error getting blocks for %s: %v", file.FileName, err)
				continue
			}

			// Send all blocks to all replicas (they'll deduplicate)
			for _, block := range blocks {
				c.sendToReplicas(replicas, block)
			}

			log.Printf("[RE-REPLICATION] Re-replicated file %s to %d replicas", file.FileName, len(replicas))
		}
	}
}

// MultiAppend initiates appends from multiple VMs simultaneously
func (c *Coordinator) MultiAppend(hydfsFilename string, vms []string, localFiles []string, clientIDs []uint64) error {
	if len(vms) != len(localFiles) || len(vms) != len(clientIDs) {
		return fmt.Errorf("mismatched number of VMs, files, and client IDs")
	}

	log.Printf("[MULTIAPPEND] Starting concurrent appends: file=%s, vms=%d", hydfsFilename, len(vms))

	// For simplicity, we'll just call Append sequentially from this coordinator
	// In a real implementation, you'd use SSH or RPC to trigger appends on remote VMs
	var wg sync.WaitGroup
	errors := make([]error, len(vms))

	for i := range vms {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			// This is a simplified version - in real demo, you'd SSH to the VM
			// For now, we'll just do local appends with different client IDs
			errors[idx] = c.Append(localFiles[idx], hydfsFilename, clientIDs[idx])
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
	fmt.Printf("Multi-append completed: %d/%d successful\n", successCount, len(vms))

	return nil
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

func (c *Coordinator) writeDebug(message string) error {
	debugFile := "debug.log"
	return os.WriteFile(debugFile, []byte(message+"\n"), 0644)
}
