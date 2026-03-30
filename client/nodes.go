package main

import (
	"fmt"

	pb "project-1-bay-bridge/proto"
)

func listNodes(controllerAddr string) error {
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.ListNodesRequest{}); err != nil {
		return fmt.Errorf("failed to send ListNodesRequest: %w", err)
	}

	resp, err := handler.ReceiveListNodesResponse()
	if err != nil {
		return fmt.Errorf("failed to receive ListNodesResponse: %w", err)
	}
	if !resp.Ok {
		return fmt.Errorf("nodes command failed: %s", resp.Message)
	}

	if len(resp.Nodes) == 0 {
		fmt.Println("no active nodes")
		return nil
	}

	for _, node := range resp.Nodes {
		gb := float64(node.FreeSpaceBytes) / (1024 * 1024 * 1024)

		fmt.Printf("%s  free=%.2f GB  requests=%d\n",
    	node.Address,
    	gb,
    	node.RequestsHandled,
		)
	}
	return nil
}