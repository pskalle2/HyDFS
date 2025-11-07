package ring

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"g78-mp3/internal/member"
	"sort"
	"sync"
)

type Ring struct {
	membership *member.Membership
	lock       sync.RWMutex
}

func NewRing(membership *member.Membership) *Ring {
	return &Ring{
		membership: membership,
	}
}

// HashFilename computes a 64-bit hash for a filename to determine its position on the ring
func HashFilename(filename string) uint64 {
	hash := sha256.Sum256([]byte(filename))
	return uint64(binary.BigEndian.Uint64(hash[:8]))
}

// GetSuccessors returns the first n nodes after fileID on the ring
// If there are fewer than n alive nodes, returns all alive nodes
func (r *Ring) GetSuccessors(fileID uint64, n int) []member.Info {
	r.lock.RLock()
	defer r.lock.RUnlock()

	infoMap := r.membership.GetInfoMap()

	// Get all alive nodes
	var aliveNodes []uint64
	for id, info := range infoMap {
		if info.State == member.Alive {
			aliveNodes = append(aliveNodes, id)
		}
	}

	if len(aliveNodes) == 0 {
		return []member.Info{}
	}

	// Sort nodes by ID
	sort.Slice(aliveNodes, func(i, j int) bool {
		return aliveNodes[i] < aliveNodes[j]
	})

	// Find first n successors (nodes with ID >= fileID, wrapping around)
	var successors []member.Info

	// First, collect nodes with ID >= fileID
	for _, nodeID := range aliveNodes {
		if nodeID >= fileID && len(successors) < n {
			successors = append(successors, infoMap[nodeID])
		}
	}

	// If we need more, wrap around from the beginning
	for _, nodeID := range aliveNodes {
		if len(successors) >= n {
			break
		}
		if nodeID < fileID {
			successors = append(successors, infoMap[nodeID])
		}
	}

	// If still not enough, we have fewer than n nodes total
	if len(successors) > n {
		successors = successors[:n]
	}

	return successors
}

// GetRingPosition returns all alive node IDs sorted by their position on the ring
func (r *Ring) GetRingPosition() []uint64 {
	r.lock.RLock()
	defer r.lock.RUnlock()

	infoMap := r.membership.GetInfoMap()

	var nodeIDs []uint64
	for id, info := range infoMap {
		if info.State == member.Alive {
			nodeIDs = append(nodeIDs, id)
		}
	}

	sort.Slice(nodeIDs, func(i, j int) bool {
		return nodeIDs[i] < nodeIDs[j]
	})

	return nodeIDs
}

// GetAllNodes returns all alive nodes with their info
func (r *Ring) GetAllNodes() []member.Info {
	r.lock.RLock()
	defer r.lock.RUnlock()

	infoMap := r.membership.GetInfoMap()

	var nodes []member.Info
	for _, info := range infoMap {
		if info.State == member.Alive {
			nodes = append(nodes, info)
		}
	}

	return nodes
}

// ShouldStoreFile determines if a given node should store a file based on ring position
func (r *Ring) ShouldStoreFile(fileID uint64, myNodeID uint64, replicationFactor int) bool {
	successors := r.GetSuccessors(fileID, replicationFactor)

	for _, successor := range successors {
		if member.HashInfo(successor) == myNodeID {
			return true
		}
	}

	return false
}

// PrintRing returns a string representation of the ring
func (r *Ring) PrintRing() string {
	nodeIDs := r.GetRingPosition()
	infoMap := r.membership.GetInfoMap()

	result := "Ring Position (sorted by Node ID):\n"
	for _, nodeID := range nodeIDs {
		info := infoMap[nodeID]
		result += fmt.Sprintf("  NodeID: %d, Hostname: %s, Port: %d\n",
			nodeID, info.Hostname, info.Port)
	}

	return result
}
