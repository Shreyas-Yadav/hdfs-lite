# Distributed File System (DFS)

## Overview

This project implements the foundation of a **Distributed File System (DFS)** in Go. The system consists of three main components: a **Controller**, **Storage Nodes**, and a **Client**.

The Controller manages metadata and coordinates storage operations. Storage Nodes store file chunks, while the Client interacts with the system to store files and retrieve file metadata.

Communication between components is implemented using **TCP sockets and Google Protocol Buffers**, without using RPC frameworks such as gRPC.

This implementation focuses on building the **core infrastructure** of a DFS, including node registration, chunk placement, and message-based communication. More advanced features will be added in later stages.

---

## System Components

### Controller

The Controller acts as the central coordinator of the system.

Responsibilities:

- registers storage nodes
- maintains a list of active nodes
- tracks file metadata and chunk placements
- assigns storage nodes for each file chunk
- responds to client metadata requests

Chunk placement is currently implemented using a **round-robin algorithm** across available storage nodes.

---

### Storage Node

Storage Nodes are responsible for storing file chunks.

Each node:

- registers itself with the Controller on startup
- listens for chunk storage requests
- stores chunk data in a local storage directory
- responds to chunk retrieval requests

Each storage node can run on a different machine.

---

### Client

The Client interacts with the DFS by:

- sending file storage requests to the Controller
- receiving chunk placement information
- sending chunk data to the assigned storage nodes
- requesting file metadata from the Controller

Currently, chunk data is generated for testing communication between components.

---

## Architecture

```
Client
   |
   |  Store / Metadata Requests
   v
Controller
   |
   |  Chunk Placement Decisions
   v
Storage Nodes
```

Communication is implemented using **Protocol Buffers messages over TCP connections** with a custom message handler.

---

## Project Structure

```
project-1-bay-bridge/
├── client/
│   └── main.go
├── controller/
│   └── main.go
├── storagenode/
│   └── main.go
├── messages/
│   └── message_handler.go
├── proto/
│   ├── messages.proto
│   └── messages.pb.go
├── go.mod
├── go.sum
└── README.md
```

---

## How to Run

### Start the Controller

```bash
go run ./controller 25000
```

---

### Start Storage Nodes

```bash
go run ./storagenode 25001 ./data1 orion01:25000
go run ./storagenode 25002 ./data2 orion01:25000
```

Arguments:

```
<port> <storage-directory> <controller-address>
```

Example:

```bash
go run ./storagenode 25001 ./data1 orion01:25000
```

---

### Store a File

```bash
go run ./client store orion01:25000 test.txt 300 100 3
```

Arguments:

```
store <controller-address> <filename> <file-size> <chunk-size> <num-chunks>
```

Example:

```bash
go run ./client store orion01:25000 test.txt 300 100 3
```

---

### Retrieve File Metadata

```bash
go run ./client getmeta orion01:25000 test.txt
```

---

## Current Features

- storage node registration with the controller
- controller tracking of active storage nodes
- simple round-robin chunk placement
- chunk storage requests from client to storage nodes
- metadata retrieval from the controller
- TCP + Protocol Buffers communication layer

---

## Next Steps

The next development stages include:

- implementing real file chunking in the client
- retrieving and reconstructing files from chunks
- parallel chunk retrieval
- replication of chunks across multiple storage nodes
- heartbeat messages for node monitoring
- failure detection and re-replication
- checksums for corruption detection
- controller metadata persistence

