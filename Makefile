.PHONY: all build test integration generate_proto install install-tools install-service dist run
all: build
build:
	go build -o gosync ./cmd/server
test:
	CGO_ENABLED=1 go test -race ./...
integration:
	python3 integration/smoke.py
	python3 integration/startup.py
	python3 integration/sessions.py
install-tools:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.1
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
generate_proto:
	protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/filesync.proto proto/session.proto proto/download.proto
run: build
	./gosync --sync-folder ./sync_folder --insecure
benchmark:
	go test ./internal/servers -run '^$$' -bench BenchmarkTransferWorkloads -benchtime=1x -count=1

.PHONY: benchmark-shifted
benchmark-shifted:
	go test ./internal/servers -run '^$$' -bench BenchmarkShiftedTransferWorkloads -benchtime=1x -count=3

.PHONY: benchmark-growing
benchmark-growing:
	go test ./internal/servers -run '^$$' -bench '^BenchmarkGrowingSnapshots$$' -benchtime=1x -count=3

PREFIX ?= $(HOME)/.local
install: build
	install -Dm755 gosync "$(DESTDIR)$(PREFIX)/bin/gosync"
install-service:
	install -Dm644 deploy/gosync.service "$(DESTDIR)$(HOME)/.config/systemd/user/gosync.service"
	install -Dm644 deploy/gosync@.service "$(DESTDIR)$(HOME)/.config/systemd/user/gosync@.service"
dist:
	./scripts/build-release.sh

.PHONY: desktop
desktop:
	./scripts/build-tray.sh

GUIDE_PYTHON ?= python3
.PHONY: check-setup
check-setup:
	PYTHON="$(GUIDE_PYTHON)" bash integration/check-setup.sh

.PHONY: check-peer
check-peer:
	PYTHON="$(GUIDE_PYTHON)" bash integration/check-peer.sh

.PHONY: check-guides
check-guides:
	$(GUIDE_PYTHON) docs/demo/controls.py
	$(GUIDE_PYTHON) docs/demo/guides.py
	$(GUIDE_PYTHON) docs/demo/links.py
	$(GUIDE_PYTHON) -m unittest discover -s docs/demo -p 'test_*.py'

.PHONY: guide
guide: check-guides
	$(GUIDE_PYTHON) docs/demo/offline.py --zip dist/gosync-walkthroughs.zip

.PHONY: qualification
qualification: test integration
	python3 integration/operations.py
	python3 integration/mesh.py --fanout 2 --all-origins --growing --relay-failure
	python3 integration/faults.py
	go vet ./...
