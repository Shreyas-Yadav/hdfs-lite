package main

import (
	"fmt"

	pb "project-1-bay-bridge/proto"
)

const replicationFactor = 3

// selectNodes picks up to count nodes for a given chunk using offset round-robin,
// ensuring different nodes are chosen when enough are available.
func selectNodes(nodes []*pb.NodeInfo, chunkIndex int, count int) []*pb.NodeInfo {
	n := len(nodes)
	if n < count {
		count = n
	}
	selected := make([]*pb.NodeInfo, count)
	for offset := 0; offset < count; offset++ {
		selected[offset] = nodes[(chunkIndex+offset)%n]
	}
	return selected
}

func (c *Controller) makePlacements(filename string, numChunks int32) ([]*pb.ChunkPlacement, error) {
	nodes := c.getNodes()
	if len(nodes) == 0 {
		return nil, fmt.Errorf("no storage nodes registered")
	}

	placements := make([]*pb.ChunkPlacement, numChunks)
	for i := int32(0); i < numChunks; i++ {
		placements[i] = &pb.ChunkPlacement{
			Filename:   filename,
			ChunkIndex: i,
			Nodes:      selectNodes(nodes, int(i), replicationFactor),
		}
	}

	return placements, nil
}
