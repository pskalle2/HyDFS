package hydfs

import (
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/google/uuid"
)

// StorageManager handles local file storage for HyDFS
type StorageManager struct {
	basePath  string                       // Base directory for HyDFS storage
	files     map[uint64]*FileMetadata     // FileID -> metadata
	blocks    map[string]*Block            // BlockID -> block
	clientSeq map[uint64]uint64            // ClientID -> last sequence number used
	lock      sync.RWMutex                 // Protects maps
}

// NewStorageManager creates a new StorageManager
func NewStorageManager(basePath string) *StorageManager {
	sm := &StorageManager{
		basePath:  basePath,
		files:     make(map[uint64]*FileMetadata),
		blocks:    make(map[string]*Block),
		clientSeq: make(map[uint64]uint64),
	}

	// Create base directory if it doesn't exist
	err := os.MkdirAll(basePath, 0755)
	if err != nil {
		log.Fatalf("Failed to create HyDFS storage directory: %v", err)
	}

	// Load existing files from disk
	sm.loadFromDisk()

	return sm
}

// GetNextSeqNum returns the next sequence number for a client
func (sm *StorageManager) GetNextSeqNum(clientID uint64) uint64 {
	sm.lock.Lock()
	defer sm.lock.Unlock()

	sm.clientSeq[clientID]++
	return sm.clientSeq[clientID]
}

// WriteBlock writes a block to disk and updates metadata
func (sm *StorageManager) WriteBlock(block *Block) error {
	sm.lock.Lock()
	defer sm.lock.Unlock()

	// Generate unique block ID if not set
	if block.BlockID == "" {
		block.BlockID = uuid.New().String()
	}

	// Create file directory if it doesn't exist
	fileDir := filepath.Join(sm.basePath, fmt.Sprintf("%d", block.FileID))
	err := os.MkdirAll(fileDir, 0755)
	if err != nil {
		return fmt.Errorf("failed to create file directory: %v", err)
	}

	// Write block to disk
	blockPath := filepath.Join(fileDir, fmt.Sprintf("%s.block", block.BlockID))
	blockData, err := block.Serialize()
	if err != nil {
		return fmt.Errorf("failed to serialize block: %v", err)
	}

	err = ioutil.WriteFile(blockPath, blockData, 0644)
	if err != nil {
		return fmt.Errorf("failed to write block file: %v", err)
	}

	// Update in-memory structures
	sm.blocks[block.BlockID] = block

	// Update or create file metadata
	metadata, exists := sm.files[block.FileID]
	if !exists {
		metadata = NewFileMetadata(block.FileName, block.FileID)
		sm.files[block.FileID] = metadata
	}

	metadata.AddBlock(block.GetMetadata())

	// Save metadata to disk
	err = sm.saveMetadata(metadata)
	if err != nil {
		return fmt.Errorf("failed to save metadata: %v", err)
	}

	log.Printf("[STORAGE] Block written: FileID=%d, BlockID=%s, Size=%d bytes",
		block.FileID, block.BlockID, block.Size)

	return nil
}

// ReadBlock reads a block from disk
func (sm *StorageManager) ReadBlock(blockID string) (*Block, error) {
	sm.lock.RLock()
	defer sm.lock.RUnlock()

	// Check in-memory cache first
	if block, exists := sm.blocks[blockID]; exists {
		return block, nil
	}

	return nil, fmt.Errorf("block not found: %s", blockID)
}

// GetFileBlocks returns all blocks for a file, sorted by client and sequence number
func (sm *StorageManager) GetFileBlocks(fileID uint64) ([]*Block, error) {
	sm.lock.RLock()
	defer sm.lock.RUnlock()

	metadata, exists := sm.files[fileID]
	if !exists {
		return nil, fmt.Errorf("file not found: %d", fileID)
	}

	blockMetas := metadata.GetBlocks()
	blocks := make([]*Block, 0, len(blockMetas))

	for _, meta := range blockMetas {
		block, exists := sm.blocks[meta.BlockID]
		if exists {
			blocks = append(blocks, block)
		}
	}

	return blocks, nil
}

// GetFileMetadata returns metadata for a file
func (sm *StorageManager) GetFileMetadata(fileID uint64) (*FileMetadata, error) {
	sm.lock.RLock()
	defer sm.lock.RUnlock()

	metadata, exists := sm.files[fileID]
	if !exists {
		return nil, fmt.Errorf("file not found: %d", fileID)
	}

	return metadata, nil
}

// FileExists checks if a file exists in storage
func (sm *StorageManager) FileExists(fileID uint64) bool {
	sm.lock.RLock()
	defer sm.lock.RUnlock()

	_, exists := sm.files[fileID]
	return exists
}

// DeleteFile removes a file and all its blocks
func (sm *StorageManager) DeleteFile(fileID uint64) error {
	sm.lock.Lock()
	defer sm.lock.Unlock()

	metadata, exists := sm.files[fileID]
	if !exists {
		return nil // Already deleted
	}

	// Delete all blocks
	for _, blockMeta := range metadata.Blocks {
		delete(sm.blocks, blockMeta.BlockID)
	}

	// Delete file directory
	fileDir := filepath.Join(sm.basePath, fmt.Sprintf("%d", fileID))
	err := os.RemoveAll(fileDir)
	if err != nil {
		log.Printf("Warning: failed to delete file directory: %v", err)
	}

	delete(sm.files, fileID)

	log.Printf("[STORAGE] File deleted: FileID=%d", fileID)

	return nil
}

// DeleteAll removes all files (used when node rejoins)
func (sm *StorageManager) DeleteAll() error {
	sm.lock.Lock()
	defer sm.lock.Unlock()

	// Clear in-memory structures
	sm.files = make(map[uint64]*FileMetadata)
	sm.blocks = make(map[string]*Block)
	sm.clientSeq = make(map[uint64]uint64)

	// Delete all files from disk
	err := os.RemoveAll(sm.basePath)
	if err != nil {
		return fmt.Errorf("failed to delete storage directory: %v", err)
	}

	// Recreate base directory
	err = os.MkdirAll(sm.basePath, 0755)
	if err != nil {
		return fmt.Errorf("failed to recreate storage directory: %v", err)
	}

	log.Printf("[STORAGE] All files deleted (node rejoin cleanup)")

	return nil
}

// ListFiles returns metadata for all stored files
func (sm *StorageManager) ListFiles() []FileMetadata {
	sm.lock.RLock()
	defer sm.lock.RUnlock()

	files := make([]FileMetadata, 0, len(sm.files))
	for _, metadata := range sm.files {
		files = append(files, *metadata)
	}

	return files
}

// ReplaceBlocks replaces all blocks for a file (used during merge)
func (sm *StorageManager) ReplaceBlocks(fileID uint64, newBlocks []*Block) error {
	sm.lock.Lock()
	defer sm.lock.Unlock()

	// Get or create metadata
	metadata, exists := sm.files[fileID]
	if !exists {
		if len(newBlocks) == 0 {
			return nil
		}
		metadata = NewFileMetadata(newBlocks[0].FileName, fileID)
		sm.files[fileID] = metadata
	}

	// Delete old blocks
	oldBlockMetas := metadata.GetBlocks()
	for _, blockMeta := range oldBlockMetas {
		delete(sm.blocks, blockMeta.BlockID)
		blockPath := filepath.Join(sm.basePath, fmt.Sprintf("%d", fileID), fmt.Sprintf("%s.block", blockMeta.BlockID))
		os.Remove(blockPath)
	}

	// Write new blocks
	newBlockMetas := make([]BlockMetadata, 0, len(newBlocks))
	for _, block := range newBlocks {
		// Write to disk
		fileDir := filepath.Join(sm.basePath, fmt.Sprintf("%d", fileID))
		os.MkdirAll(fileDir, 0755)

		blockPath := filepath.Join(fileDir, fmt.Sprintf("%s.block", block.BlockID))
		blockData, err := block.Serialize()
		if err != nil {
			return fmt.Errorf("failed to serialize block: %v", err)
		}

		err = ioutil.WriteFile(blockPath, blockData, 0644)
		if err != nil {
			return fmt.Errorf("failed to write block: %v", err)
		}

		sm.blocks[block.BlockID] = block
		newBlockMetas = append(newBlockMetas, block.GetMetadata())
	}

	// Update metadata
	metadata.SetBlocks(newBlockMetas)

	// Save metadata
	err := sm.saveMetadata(metadata)
	if err != nil {
		return fmt.Errorf("failed to save metadata: %v", err)
	}

	log.Printf("[STORAGE] Blocks replaced for FileID=%d, NewBlockCount=%d", fileID, len(newBlocks))

	return nil
}

// saveMetadata saves file metadata to disk
func (sm *StorageManager) saveMetadata(metadata *FileMetadata) error {
	fileDir := filepath.Join(sm.basePath, fmt.Sprintf("%d", metadata.FileID))
	metadataPath := filepath.Join(fileDir, "metadata.json")

	data, err := metadata.Serialize()
	if err != nil {
		return err
	}

	return ioutil.WriteFile(metadataPath, data, 0644)
}

// loadFromDisk loads all files and blocks from disk into memory
func (sm *StorageManager) loadFromDisk() {
	files, err := ioutil.ReadDir(sm.basePath)
	if err != nil {
		log.Printf("Warning: failed to read storage directory: %v", err)
		return
	}

	for _, fileInfo := range files {
		if !fileInfo.IsDir() {
			continue
		}

		fileDir := filepath.Join(sm.basePath, fileInfo.Name())

		// Load metadata
		metadataPath := filepath.Join(fileDir, "metadata.json")
		metadataData, err := ioutil.ReadFile(metadataPath)
		if err != nil {
			log.Printf("Warning: failed to read metadata for %s: %v", fileInfo.Name(), err)
			continue
		}

		metadata, err := DeserializeFileMetadata(metadataData)
		if err != nil {
			log.Printf("Warning: failed to deserialize metadata for %s: %v", fileInfo.Name(), err)
			continue
		}

		sm.files[metadata.FileID] = metadata

		// Load blocks
		blockFiles, err := ioutil.ReadDir(fileDir)
		if err != nil {
			log.Printf("Warning: failed to read blocks for %s: %v", fileInfo.Name(), err)
			continue
		}

		for _, blockFile := range blockFiles {
			if blockFile.Name() == "metadata.json" {
				continue
			}

			blockPath := filepath.Join(fileDir, blockFile.Name())
			blockData, err := ioutil.ReadFile(blockPath)
			if err != nil {
				log.Printf("Warning: failed to read block %s: %v", blockFile.Name(), err)
				continue
			}

			block, err := DeserializeBlock(blockData)
			if err != nil {
				log.Printf("Warning: failed to deserialize block %s: %v", blockFile.Name(), err)
				continue
			}

			sm.blocks[block.BlockID] = block
		}

		log.Printf("[STORAGE] Loaded file: %s (FileID=%d, Blocks=%d)",
			metadata.FileName, metadata.FileID, len(metadata.Blocks))
	}
}
