package hydfs

import (
	"fmt"
	"log"
	"net/rpc"
	"os"
	"time"
)

// RPC argument and reply structures

type WriteBlockArgs struct {
	Block Block
}

type WriteBlockReply struct {
	Success bool
	Error   string
}

type ReadBlocksArgs struct {
	FileID uint64
}

type ReadBlocksReply struct {
	Blocks  []Block
	Success bool
	Error   string
}

type FileExistsArgs struct {
	FileID uint64
}

type FileExistsReply struct {
	Exists bool
}

type ListFilesArgs struct {
}

type ListFilesReply struct {
	Files []FileMetadata
}

type MergeBlocksArgs struct {
	FileID uint64
	Blocks []Block
}

type MergeBlocksReply struct {
	Success bool
	Error   string
}

type GetFileInfoArgs struct {
	FileID uint64
}

type GetFileInfoReply struct {
	Metadata *FileMetadata
	Success  bool
	Error    string
}

type DeleteFileArgs struct {
	FileID uint64
}

type DeleteFileReply struct {
	Success bool
	Error   string
}

// HyDFSService provides RPC methods for HyDFS operations
type HyDFSService struct {
	storage *StorageManager
}

// NewHyDFSService creates a new HyDFS RPC service
func NewHyDFSService(storage *StorageManager) *HyDFSService {
	return &HyDFSService{
		storage: storage,
	}
}

// Add new function to notify client terminal
func (rc *RPCClient) NotifyClientTerminal(hostname string, port int, message string) error {
	client, err := rpc.Dial("tcp", fmt.Sprintf("%s:%d", hostname, port))
	if err != nil {
		// Don't fail if client terminal is not available
		log.Printf("Warning: Could not notify client terminal on %s:%d: %v", hostname, port, err)
		return nil
	}
	defer client.Close()

	args := &struct {
		Message string
	}{Message: message}

	reply := &struct {
		Success bool
	}{}

	// Use a short timeout for notifications
	call := client.Go("ClientNotificationService.Notify", args, reply, nil)

	select {
	case <-call.Done:
		return call.Error
	case <-time.After(1 * time.Second):
		return nil // Don't block on notification failures
	}
}

// WriteBlock handles block write RPC
func (h *HyDFSService) WriteBlock(args *WriteBlockArgs, reply *WriteBlockReply) error {
	log.Printf("[RPC RECEIVED] WriteBlock: FileID=%d, BlockID=%s, ClientID=%d, SeqNum=%d",
		args.Block.FileID, args.Block.BlockID, args.Block.ClientID, args.Block.SeqNum)

	// Get hostname for client notification
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown"
	}

	// Notify client terminal on this VM
	rpcClient := NewRPCClient()
	notifyMsg := fmt.Sprintf("\n>>> REPLICA %s: APPEND STARTED <<<\nFile: %s (FileID=%d), Size: %d bytes",
		hostname, args.Block.FileName, args.Block.FileID, args.Block.Size)
	rpcClient.NotifyClientTerminal("localhost", 12346, notifyMsg)

	err = h.storage.WriteBlock(&args.Block)
	if err != nil {
		reply.Success = false
		reply.Error = err.Error()
		log.Printf("[RPC ERROR] WriteBlock failed: %v", err)

		// Notify failure
		notifyMsg = fmt.Sprintf(">>> REPLICA %s: APPEND FAILED <<<\nError: %v", hostname, err)
		rpcClient.NotifyClientTerminal("localhost", 12346, notifyMsg)
		return nil
	}

	reply.Success = true
	log.Printf("[RPC COMPLETED] WriteBlock: FileID=%d, BlockID=%s", args.Block.FileID, args.Block.BlockID)

	// Notify completion
	notifyMsg = fmt.Sprintf(">>> REPLICA %s: APPEND COMPLETED <<<\nFile: %s successfully stored",
		hostname, args.Block.FileName)
	rpcClient.NotifyClientTerminal("localhost", 12346, notifyMsg)

	return nil
}

// ReadBlocks handles reading all blocks for a file
func (h *HyDFSService) ReadBlocks(args *ReadBlocksArgs, reply *ReadBlocksReply) error {
	fmt.Printf("\n>>> REPLICA RECEIVED GET REQUEST <<<\n")
	fmt.Printf("FileID: %d\n", args.FileID)

	log.Printf("[RPC RECEIVED] ReadBlocks: FileID=%d", args.FileID)

	blocks, err := h.storage.GetFileBlocks(args.FileID)
	if err != nil {
		reply.Success = false
		reply.Error = err.Error()
		log.Printf("[RPC ERROR] ReadBlocks failed: %v", err)
		fmt.Printf(">>> REPLICA GET FAILED: %v <<<\n\n", err)
		return nil
	}

	// Convert to value slice
	reply.Blocks = make([]Block, len(blocks))
	totalSize := int64(0)
	for i, block := range blocks {
		reply.Blocks[i] = *block
		totalSize += block.Size
	}
	reply.Success = true

	log.Printf("[RPC COMPLETED] ReadBlocks: FileID=%d, BlockCount=%d", args.FileID, len(blocks))
	fmt.Printf(">>> REPLICA GET COMPLETED <<<\n")
	fmt.Printf("Blocks read: %d, Total size: %d bytes\n\n", len(blocks), totalSize)
	return nil
}

// FileExists checks if a file exists
func (h *HyDFSService) FileExists(args *FileExistsArgs, reply *FileExistsReply) error {
	reply.Exists = h.storage.FileExists(args.FileID)
	return nil
}

// ListFiles returns all files stored on this node
func (h *HyDFSService) ListFiles(args *ListFilesArgs, reply *ListFilesReply) error {
	reply.Files = h.storage.ListFiles()
	return nil
}

// MergeBlocks replaces all blocks for a file with canonical set
func (h *HyDFSService) MergeBlocks(args *MergeBlocksArgs, reply *MergeBlocksReply) error {
	log.Printf("[RPC RECEIVED] MergeBlocks: FileID=%d, BlockCount=%d", args.FileID, len(args.Blocks))

	// Convert to pointer slice
	blocks := make([]*Block, len(args.Blocks))
	for i := range args.Blocks {
		blocks[i] = &args.Blocks[i]
	}

	err := h.storage.ReplaceBlocks(args.FileID, blocks)
	if err != nil {
		reply.Success = false
		reply.Error = err.Error()
		log.Printf("[RPC ERROR] MergeBlocks failed: %v", err)
		return nil
	}

	reply.Success = true
	log.Printf("[RPC COMPLETED] MergeBlocks: FileID=%d", args.FileID)
	return nil
}

// GetFileInfo returns metadata about a file
func (h *HyDFSService) GetFileInfo(args *GetFileInfoArgs, reply *GetFileInfoReply) error {
	metadata, err := h.storage.GetFileMetadata(args.FileID)
	if err != nil {
		reply.Success = false
		reply.Error = err.Error()
		return nil
	}

	reply.Metadata = metadata
	reply.Success = true
	return nil
}

// DeleteFile deletes a file from storage
func (h *HyDFSService) DeleteFile(args *DeleteFileArgs, reply *DeleteFileReply) error {
	log.Printf("[RPC RECEIVED] DeleteFile: FileID=%d", args.FileID)

	err := h.storage.DeleteFile(args.FileID)
	if err != nil {
		reply.Success = false
		reply.Error = err.Error()
		return nil
	}

	reply.Success = true
	log.Printf("[RPC COMPLETED] DeleteFile: FileID=%d", args.FileID)
	return nil
}

// RPCClient provides helper functions for making RPC calls
type RPCClient struct {
	timeout time.Duration
}

// NewRPCClient creates a new RPC client with default timeout
func NewRPCClient() *RPCClient {
	return &RPCClient{
		timeout: 10 * time.Second,
	}
}

// CallWriteBlock sends a write block RPC
func (rc *RPCClient) CallWriteBlock(hostname string, port int, block *Block) error {
	client, err := rpc.Dial("tcp", fmt.Sprintf("%s:%d", hostname, port))
	if err != nil {
		return fmt.Errorf("failed to connect: %v", err)
	}
	defer client.Close()

	args := &WriteBlockArgs{Block: *block}
	reply := &WriteBlockReply{}

	call := client.Go("HyDFSService.WriteBlock", args, reply, nil)

	select {
	case <-call.Done:
		if call.Error != nil {
			return call.Error
		}
		if !reply.Success {
			return fmt.Errorf("write failed: %s", reply.Error)
		}
		return nil
	case <-time.After(rc.timeout):
		return fmt.Errorf("RPC timeout")
	}
}

// CallReadBlocks reads all blocks for a file from a replica
func (rc *RPCClient) CallReadBlocks(hostname string, port int, fileID uint64) ([]Block, error) {
	client, err := rpc.Dial("tcp", fmt.Sprintf("%s:%d", hostname, port))
	if err != nil {
		return nil, fmt.Errorf("failed to connect: %v", err)
	}
	defer client.Close()

	args := &ReadBlocksArgs{FileID: fileID}
	reply := &ReadBlocksReply{}

	call := client.Go("HyDFSService.ReadBlocks", args, reply, nil)

	select {
	case <-call.Done:
		if call.Error != nil {
			return nil, call.Error
		}
		if !reply.Success {
			return nil, fmt.Errorf("read failed: %s", reply.Error)
		}
		return reply.Blocks, nil
	case <-time.After(rc.timeout):
		return nil, fmt.Errorf("RPC timeout")
	}
}

// CallFileExists checks if a file exists on a replica
func (rc *RPCClient) CallFileExists(hostname string, port int, fileID uint64) (bool, error) {
	client, err := rpc.Dial("tcp", fmt.Sprintf("%s:%d", hostname, port))
	if err != nil {
		return false, fmt.Errorf("failed to connect: %v", err)
	}
	defer client.Close()

	args := &FileExistsArgs{FileID: fileID}
	reply := &FileExistsReply{}

	call := client.Go("HyDFSService.FileExists", args, reply, nil)

	select {
	case <-call.Done:
		if call.Error != nil {
			return false, call.Error
		}
		return reply.Exists, nil
	case <-time.After(rc.timeout):
		return false, fmt.Errorf("RPC timeout")
	}
}

// CallListFiles lists all files on a replica
func (rc *RPCClient) CallListFiles(hostname string, port int) ([]FileMetadata, error) {
	client, err := rpc.Dial("tcp", fmt.Sprintf("%s:%d", hostname, port))
	if err != nil {
		return nil, fmt.Errorf("failed to connect: %v", err)
	}
	defer client.Close()

	args := &ListFilesArgs{}
	reply := &ListFilesReply{}

	call := client.Go("HyDFSService.ListFiles", args, reply, nil)

	select {
	case <-call.Done:
		if call.Error != nil {
			return nil, call.Error
		}
		return reply.Files, nil
	case <-time.After(rc.timeout):
		return nil, fmt.Errorf("RPC timeout")
	}
}

// CallMergeBlocks sends canonical block list to a replica
func (rc *RPCClient) CallMergeBlocks(hostname string, port int, fileID uint64, blocks []Block) error {
	client, err := rpc.Dial("tcp", fmt.Sprintf("%s:%d", hostname, port))
	if err != nil {
		return fmt.Errorf("failed to connect: %v", err)
	}
	defer client.Close()

	args := &MergeBlocksArgs{FileID: fileID, Blocks: blocks}
	reply := &MergeBlocksReply{}

	call := client.Go("HyDFSService.MergeBlocks", args, reply, nil)

	select {
	case <-call.Done:
		if call.Error != nil {
			return call.Error
		}
		if !reply.Success {
			return fmt.Errorf("merge failed: %s", reply.Error)
		}
		return nil
	case <-time.After(rc.timeout):
		return fmt.Errorf("RPC timeout")
	}
}

// CallDeleteFile deletes a file from a replica
func (rc *RPCClient) CallDeleteFile(hostname string, port int, fileID uint64) error {
	client, err := rpc.Dial("tcp", fmt.Sprintf("%s:%d", hostname, port))
	if err != nil {
		return fmt.Errorf("failed to connect: %v", err)
	}
	defer client.Close()

	args := &DeleteFileArgs{FileID: fileID}
	reply := &DeleteFileReply{}

	call := client.Go("HyDFSService.DeleteFile", args, reply, nil)

	select {
	case <-call.Done:
		if call.Error != nil {
			return call.Error
		}
		if !reply.Success {
			return fmt.Errorf("delete failed: %s", reply.Error)
		}
		return nil
	case <-time.After(rc.timeout):
		return fmt.Errorf("RPC timeout")
	}
}
