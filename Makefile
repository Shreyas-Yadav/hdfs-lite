CONTROLLER_PORT = 25000
NODE1_PORT      = 25001
NODE2_PORT      = 25002
NODE3_PORT      = 25003
CONTROLLER_ADDR = localhost:$(CONTROLLER_PORT)

BIN_DIR   = ./bin
DATA_DIR1 = ./data1
DATA_DIR2 = ./data2
DATA_DIR3 = ./data3
LOG_DIR   = ./logs

# ─────────────────────────────────────────
# Build
# ─────────────────────────────────────────

.PHONY: build
build:
	@mkdir -p $(BIN_DIR)
	@go build -o $(BIN_DIR)/controller  ./controller
	@go build -o $(BIN_DIR)/storagenode ./storagenode
	@go build -o $(BIN_DIR)/client      ./client
	@echo "build ok  →  bin/{controller, storagenode, client}"

# ─────────────────────────────────────────
# Start / Stop
# ─────────────────────────────────────────

.PHONY: start
start: build
	@mkdir -p $(LOG_DIR) $(DATA_DIR1) $(DATA_DIR2) $(DATA_DIR3)
	@echo "Starting controller on port $(CONTROLLER_PORT)..."
	@$(BIN_DIR)/controller $(CONTROLLER_PORT) & echo $$! > $(LOG_DIR)/controller.pid
	@sleep 0.3
	@echo "Starting storage node 1 on port $(NODE1_PORT)..."
	@$(BIN_DIR)/storagenode $(NODE1_PORT) $(DATA_DIR1) $(CONTROLLER_ADDR) localhost & echo $$! > $(LOG_DIR)/node1.pid
	@echo "Starting storage node 2 on port $(NODE2_PORT)..."
	@$(BIN_DIR)/storagenode $(NODE2_PORT) $(DATA_DIR2) $(CONTROLLER_ADDR) localhost & echo $$! > $(LOG_DIR)/node2.pid
	@echo "Starting storage node 3 on port $(NODE3_PORT)..."
	@$(BIN_DIR)/storagenode $(NODE3_PORT) $(DATA_DIR3) $(CONTROLLER_ADDR) localhost & echo $$! > $(LOG_DIR)/node3.pid
	@sleep 0.5
	@echo ""
	@echo "System up. Logs are in $(LOG_DIR)/"
	@ls $(LOG_DIR)/*.log 2>/dev/null || echo "(no log files yet)"

.PHONY: stop
stop:
	@echo "Stopping all DFS processes..."
	@for pid_file in $(LOG_DIR)/*.pid; do \
		if [ -f "$$pid_file" ]; then \
			pid=$$(cat $$pid_file); \
			kill $$pid 2>/dev/null && echo "  killed PID $$pid ($$pid_file)"; \
			rm -f $$pid_file; \
		fi; \
	done
	@echo "Done."

# ─────────────────────────────────────────
# Logs
# ─────────────────────────────────────────

.PHONY: logs
logs:
	@echo "═══════════ CONTROLLER ════════════"
	@cat $(LOG_DIR)/controller-$(CONTROLLER_PORT).log 2>/dev/null || echo "(no log)"
	@echo ""
	@echo "═══════════ NODE 1 ($(NODE1_PORT)) ════"
	@cat $(LOG_DIR)/storagenode-$(NODE1_PORT).log 2>/dev/null || echo "(no log)"
	@echo ""
	@echo "═══════════ NODE 2 ($(NODE2_PORT)) ════"
	@cat $(LOG_DIR)/storagenode-$(NODE2_PORT).log 2>/dev/null || echo "(no log)"
	@echo ""
	@echo "═══════════ NODE 3 ($(NODE3_PORT)) ════"
	@cat $(LOG_DIR)/storagenode-$(NODE3_PORT).log 2>/dev/null || echo "(no log)"
	@echo ""
	@echo "═══════════ CLIENT ════════════════"
	@cat $(LOG_DIR)/client.log 2>/dev/null || echo "(no log)"

# ─────────────────────────────────────────
# Test
# ─────────────────────────────────────────

TEST_FILE      = ./testfile.txt
TEST_CHUNKSIZE = 100

.PHONY: test-store
test-store: $(TEST_FILE)
	@echo "Storing $(TEST_FILE) with chunk size $(TEST_CHUNKSIZE) bytes..."
	@$(BIN_DIR)/client store $(CONTROLLER_ADDR) $(TEST_FILE) $(TEST_CHUNKSIZE)

# Auto-generate a 250-byte test file if it doesn't exist
$(TEST_FILE):
	@python3 -c "import random,string; open('$(TEST_FILE)','w').write(''.join(random.choices(string.ascii_letters+string.digits+' \n',k=250)))"
	@echo "Generated $(TEST_FILE)"

.PHONY: test-meta
test-meta:
	@echo "Fetching metadata for testfile.txt..."
	@$(BIN_DIR)/client getmeta $(CONTROLLER_ADDR) testfile.txt

.PHONY: test-all
test-all: test-store test-meta
	@echo ""
	@echo "═══════════ Data on disk ══════════"
	@echo "Node 1 ($(DATA_DIR1)):" && ls -lh $(DATA_DIR1)/ 2>/dev/null
	@echo "Node 2 ($(DATA_DIR2)):" && ls -lh $(DATA_DIR2)/ 2>/dev/null
	@echo "Node 3 ($(DATA_DIR3)):" && ls -lh $(DATA_DIR3)/ 2>/dev/null

# ─────────────────────────────────────────
# Clean
# ─────────────────────────────────────────

.PHONY: clean-data
clean-data:
	@rm -rf $(DATA_DIR1)/* $(DATA_DIR2)/* $(DATA_DIR3)/*
	@echo "Cleared all chunk data."

.PHONY: clean
clean: stop clean-data
	@rm -rf $(BIN_DIR)
	@echo "Removed binaries."

# ─────────────────────────────────────────
# Help
# ─────────────────────────────────────────

.PHONY: help
help:
	@echo "Usage:"
	@echo "  make build        Build all binaries"
	@echo "  make start        Build + launch controller and 3 storage nodes"
	@echo "  make stop         Kill all running DFS processes"
	@echo "  make logs         Print logs from all processes"
	@echo "  make test-store   Store testfile.txt into the cluster"
	@echo "  make test-meta    Query metadata for testfile.txt"
	@echo "  make test-all     Run store + meta + show disk contents"
	@echo "  make clean-data   Wipe all stored chunks"
	@echo "  make clean        Stop + wipe chunks + remove binaries"
