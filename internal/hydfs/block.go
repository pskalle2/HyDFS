package hydfs

import (
	"encoding/json"
	"time"
)

// Block represents a single append operation to a file
type Block struct {
	BlockID   string    `json:"block_id"`   // Unique identifier for this block
	FileID    uint64    `json:"file_id"`    // Hash of the HyDFS filename
	FileName  string    `json:"file_name"`  // HyDFS filename
	ClientID  uint64    `json:"client_id"`  // Client that created this block
	SeqNum    uint64    `json:"seq_num"`    // Sequence number from this client
	Timestamp time.Time `json:"timestamp"`  // When the block was created
	Data      []byte    `json:"data"`       // Actual file content
	Size      int64     `json:"size"`       // Size of data in bytes
}

// Serialize converts a Block to JSON bytes
func (b *Block) Serialize() ([]byte, error) {
	return json.Marshal(b)
}

// DeserializeBlock converts JSON bytes back to a Block
func DeserializeBlock(data []byte) (*Block, error) {
	var block Block
	err := json.Unmarshal(data, &block)
	if err != nil {
		return nil, err
	}
	return &block, nil
}

// BlockMetadata represents minimal block info for efficient operations
type BlockMetadata struct {
	BlockID   string    `json:"block_id"`
	ClientID  uint64    `json:"client_id"`
	SeqNum    uint64    `json:"seq_num"`
	Timestamp time.Time `json:"timestamp"`
	Size      int64     `json:"size"`
}

// GetMetadata extracts metadata from a block
func (b *Block) GetMetadata() BlockMetadata {
	return BlockMetadata{
		BlockID:   b.BlockID,
		ClientID:  b.ClientID,
		SeqNum:    b.SeqNum,
		Timestamp: b.Timestamp,
		Size:      b.Size,
	}
}
