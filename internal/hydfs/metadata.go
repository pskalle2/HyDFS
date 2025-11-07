package hydfs

import (
	"encoding/json"
	"sync"
	"time"
)

// FileMetadata stores metadata about a file in HyDFS
type FileMetadata struct {
	FileName     string          `json:"file_name"`
	FileID       uint64          `json:"file_id"`
	Blocks       []BlockMetadata `json:"blocks"` // Ordered list of block metadata
	TotalSize    int64           `json:"total_size"`
	CreatedAt    time.Time       `json:"created_at"`
	LastModified time.Time       `json:"last_modified"`
	lock         sync.RWMutex    `json:"-"`
}

// NewFileMetadata creates a new FileMetadata instance
func NewFileMetadata(fileName string, fileID uint64) *FileMetadata {
	now := time.Now()
	return &FileMetadata{
		FileName:     fileName,
		FileID:       fileID,
		Blocks:       []BlockMetadata{},
		TotalSize:    0,
		CreatedAt:    now,
		LastModified: now,
	}
}

// AddBlock adds a block to the metadata
func (fm *FileMetadata) AddBlock(blockMeta BlockMetadata) {
	fm.lock.Lock()
	defer fm.lock.Unlock()

	fm.Blocks = append(fm.Blocks, blockMeta)
	fm.TotalSize += blockMeta.Size
	fm.LastModified = time.Now()
}

// SetBlocks replaces all blocks (used during merge)
func (fm *FileMetadata) SetBlocks(blocks []BlockMetadata) {
	fm.lock.Lock()
	defer fm.lock.Unlock()

	fm.Blocks = blocks
	fm.TotalSize = 0
	for _, block := range blocks {
		fm.TotalSize += block.Size
	}
	fm.LastModified = time.Now()
}

// GetBlocks returns a copy of the block list
func (fm *FileMetadata) GetBlocks() []BlockMetadata {
	fm.lock.RLock()
	defer fm.lock.RUnlock()

	blocksCopy := make([]BlockMetadata, len(fm.Blocks))
	copy(blocksCopy, fm.Blocks)
	return blocksCopy
}

// Serialize converts FileMetadata to JSON
func (fm *FileMetadata) Serialize() ([]byte, error) {
	fm.lock.RLock()
	defer fm.lock.RUnlock()
	return json.Marshal(fm)
}

// DeserializeFileMetadata converts JSON back to FileMetadata
func DeserializeFileMetadata(data []byte) (*FileMetadata, error) {
	var metadata FileMetadata
	err := json.Unmarshal(data, &metadata)
	if err != nil {
		return nil, err
	}
	return &metadata, nil
}
