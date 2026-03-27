package main

import (
	"fmt"
	"strings"

	pb "project-1-bay-bridge/proto"
)

func getFileMetadata(controllerAddr, filename string) error {
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.GetFileRequest{Filename: filename}); err != nil {
		return fmt.Errorf("failed to send GetFileRequest: %w", err)
	}

	res, err := handler.ReceiveGetFileResponse()
	if err != nil {
		return fmt.Errorf("failed to receive GetFileResponse: %w", err)
	}
	if !res.Ok {
		return fmt.Errorf("controller error: %s", res.Message)
	}

	fmt.Printf("file=%s num_chunks=%d\n", filename, res.NumChunks)
	for _, p := range res.Placements {
		addrs := make([]string, 0, len(p.Nodes))
		for _, n := range p.Nodes {
			addrs = append(addrs, fmt.Sprintf("%s(%s)", n.NodeId, n.Address))
		}
		fmt.Printf("  chunk %d -> %s\n", p.ChunkIndex, strings.Join(addrs, ", "))
	}

	return nil
}
