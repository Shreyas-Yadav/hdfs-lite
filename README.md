# Distributed File System (DFS)

## Overview

This project implements a **Distributed File System (DFS)** in Go. The system consists of three components: a **Controller**, **Storage Nodes**, and a **Client**.

The Controller manages metadata and coordinates storage operations. Storage Nodes store file chunks on local disk. The Client splits files into chunks, stores them across nodes, and reassembles them on retrieval.

Communication between all components uses **TCP sockets with Protocol Buffers** and a custom length-prefixed message framing layer.

---

## System Components

### Controller

The central coordinator of the system — analogous to HDFS NameNode.

- Registers storage nodes on startup
- Maintains a list of active nodes
- Tracks file metadata and chunk placements
- Assigns storage nodes for each chunk using **round-robin placement**
- Responds to client store and retrieval metadata requests
- Never sees actual file data — metadata only

### Storage Node

Responsible for storing and retrieving file chunks on local disk.

- Registers itself with the Controller on startup via a persistent TCP connection
- Accepts chunk store and retrieve requests from clients
- Reads/writes chunk data to a configured local storage directory
- Advertises its hostname and port to the Controller so clients can connect directly

### Client

The user-facing interface to the DFS.

- Splits files into fixed-size chunks (`store`)
- Asks the Controller for chunk placement assignments
- Sends each chunk directly to its assigned storage node
- Retrieves chunk placements from the Controller (`get`, `getmeta`)
- Fetches each chunk from its storage node and reassembles the file

---

## Architecture

```
                  ┌────────────┐
    store/get ───>│ Controller │<─── node registration
                  └─────┬──────┘
                        │ placement decisions
                        │
          ┌─────────────┼─────────────┐
          v             v             v
     ┌─────────┐  ┌─────────┐  ┌─────────┐
     │ Node 1  │  │ Node 2  │  │ Node 3  │
     └─────────┘  └─────────┘  └─────────┘
          ^             ^             ^
          └─────────────┼─────────────┘
                        │ chunk data (direct)
                   ┌────┴────┐
                   │ Client  │
                   └─────────┘
```

The client talks to the Controller only for metadata. Chunk data flows directly between the client and storage nodes.

---

## Quick Start

### Build everything

```bash
make build
```

### Start the cluster (controller + 3 storage nodes)

```bash
make start
```

### Stop the cluster

```bash
make stop
```

---

## Client Commands

### Store a file

```bash
./bin/client store <controller-address> <filepath> <chunk-size-bytes>
```

```bash
./bin/client store localhost:25000 ./video.mp4 1048576
```

The client computes file size and number of chunks automatically.

### Retrieve a file

```bash
./bin/client get <controller-address> <filename> <output-path>
```

```bash
./bin/client get localhost:25000 video.mp4 ./received/video.mp4
# output-path can also be a directory — file is written as <dir>/<filename>
./bin/client get localhost:25000 video.mp4 ./received/
```

### Query file metadata

```bash
./bin/client getmeta <controller-address> <filename>
```

```bash
./bin/client getmeta localhost:25000 video.mp4
```

Output:

```
file=video.mp4 num_chunks=4
  chunk 0 -> localhost:25001(localhost:25001)
  chunk 1 -> localhost:25002(localhost:25002)
  chunk 2 -> localhost:25003(localhost:25003)
  chunk 3 -> localhost:25001(localhost:25001)
```

---

## Running on a Cluster (orion / mc)

Build on the cluster:

```bash
make build
```

Start controller on one node:

```bash
./bin/controller 25000
```

Start storage nodes on other nodes (no `localhost` override needed — hostname resolves automatically):

```bash
./bin/storagenode 25001 ./data1 orion01:25000
./bin/storagenode 25002 ./data2 orion01:25000
./bin/storagenode 25003 ./data3 orion01:25000
```

Run the client:

```bash
./bin/client store orion01:25000 ./myfile.txt 1048576
./bin/client get   orion01:25000 myfile.txt ./output/
```

---

## Makefile Targets

| Target | Description |
| --- | --- |
| `make build` | Build all binaries into `bin/` |
| `make start` | Build + launch controller and 3 storage nodes |
| `make stop` | Kill all running DFS processes |
| `make logs` | Print logs from all processes |
| `make test-store` | Store `test-files/testfile.txt` into the cluster |
| `make test-get` | Retrieve `testfile.txt` → `test-files/retrieved.txt` |
| `make test-meta` | Query metadata for `testfile.txt` |
| `make test-all` | Run store + get + meta + show disk contents |
| `make clean-data` | Wipe all stored chunks |
| `make clean` | Stop + wipe chunks + remove binaries and logs |

---

## Logging

Each component writes structured logs to `logs/`:

| File | Component |
| --- | --- |
| `logs/controller-25000.log` | Controller |
| `logs/storagenode-25001.log` | Storage node on port 25001 |
| `logs/storagenode-25002.log` | Storage node on port 25002 |
| `logs/storagenode-25003.log` | Storage node on port 25003 |
| `logs/client.log` | Client |

View all logs at once:

```bash
make logs
```

---

## Current Features

- Storage node registration with the controller
- Round-robin chunk placement across nodes
- Real file chunking — splits any file into fixed-size chunks
- Store chunks to assigned storage nodes
- Retrieve and reassemble file from chunks (`get`)
- File metadata query (`getmeta`)
- Structured leveled logging (DEBUG / INFO / WARN / ERROR) to per-component log files
- Makefile-based cluster orchestration

---

## Pending

- Heartbeat messages from storage nodes to controller (every 5s)
- Replication — 3 copies per chunk across different nodes
- Checksums — corruption detection and repair from replica
- Parallel chunk retrieval
- Controller metadata persistence across restarts
