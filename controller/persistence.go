package main

import (
	"encoding/json"
	"os"

	pb "project-1-bay-bridge/proto"
)

type persistedNodeInfo struct {
	NodeId  string `json:"node_id"`
	Address string `json:"address"`
}

type persistedChunkPlacement struct {
	Filename   string              `json:"filename"`
	ChunkIndex int32               `json:"chunk_index"`
	Nodes      []persistedNodeInfo `json:"nodes"`
}

type persistedControllerState struct {
	Files map[string][]persistedChunkPlacement `json:"files"`
}

func (c *Controller) saveState() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	state := persistedControllerState{
		Files: make(map[string][]persistedChunkPlacement),
	}

	for filename, placements := range c.files {
		out := make([]persistedChunkPlacement, 0, len(placements))
		for _, p := range placements {
			pp := persistedChunkPlacement{
				Filename:   p.Filename,
				ChunkIndex: p.ChunkIndex,
				Nodes:      make([]persistedNodeInfo, 0, len(p.Nodes)),
			}
			for _, n := range p.Nodes {
				pp.Nodes = append(pp.Nodes, persistedNodeInfo{
					NodeId:  n.NodeId,
					Address: n.Address,
				})
			}
			out = append(out, pp)
		}
		state.Files[filename] = out
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(c.stateFile, data, 0644)
}

func (c *Controller) loadState() error {
	data, err := os.ReadFile(c.stateFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var state persistedControllerState
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}

	for filename, placements := range state.Files {
		out := make([]*pb.ChunkPlacement, 0, len(placements))
		for _, p := range placements {
			pp := &pb.ChunkPlacement{
				Filename:   p.Filename,
				ChunkIndex: p.ChunkIndex,
				Nodes:      make([]*pb.NodeInfo, 0, len(p.Nodes)),
			}
			for _, n := range p.Nodes {
				pp.Nodes = append(pp.Nodes, &pb.NodeInfo{
					NodeId:  n.NodeId,
					Address: n.Address,
				})
			}
			out = append(out, pp)
		}
		c.files[filename] = out
	}

	return nil
}