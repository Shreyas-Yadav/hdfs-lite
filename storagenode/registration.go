package main

import (
	"fmt"
	"net"

	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
)

// registerWithController opens a persistent TCP connection to the controller,
// sends RegisterNode, and stores the handler for future use (e.g. heartbeats).
func (s *StorageNode) registerWithController(controllerAddr string) error {
	conn, err := net.Dial("tcp", controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	// Note: connection is intentionally kept open — stored in s.controllerHandler

	handler := messages.NewMessageHandler(conn)

	if err := handler.Send(&pb.RegisterNode{
		Node: &pb.NodeInfo{
			NodeId:  s.nodeID,
			Address: s.address,
		},
	}); err != nil {
		conn.Close()
		return fmt.Errorf("failed to send RegisterNode: %w", err)
	}

	ack, err := handler.ReceiveRegisterAck()
	if err != nil {
		conn.Close()
		return fmt.Errorf("failed to receive RegisterAck: %w", err)
	}

	if !ack.Ok {
		conn.Close()
		return fmt.Errorf("controller rejected registration: %s", ack.Message)
	}

	log.Info("registered with controller: %s", ack.Message)
	s.controllerHandler = handler
	return nil
}

// handleControllerMessages keeps the controller connection alive and processes
// any messages sent from the controller (placeholder for heartbeat responses, etc.)
func (s *StorageNode) handleControllerMessages() {
	for {
		msg, err := s.controllerHandler.ReadMsg()
		if err != nil {
			log.Info("controller connection closed: %v", err)
			return
		}
		log.Debug("received message from controller: %T", msg.Msg)
	}
}
