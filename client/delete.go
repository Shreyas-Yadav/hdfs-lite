package main

import (
	"fmt"

	pb "project-1-bay-bridge/proto"
)

func deleteFile(controllerAddr, filename string) error {
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.DeleteFileRequest{Filename: filename}); err != nil {
		return fmt.Errorf("failed to send DeleteFileRequest: %w", err)
	}

	resp, err := handler.ReceiveDeleteFileResponse()
	if err != nil {
		return fmt.Errorf("failed to receive DeleteFileResponse: %w", err)
	}
	if !resp.Ok {
		return fmt.Errorf("delete failed: %s", resp.Message)
	}

	fmt.Printf("deleted %s: %s\n", filename, resp.Message)
	return nil
}