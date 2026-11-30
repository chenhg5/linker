# sing-box features compiled into Linker. QUIC protocols (Hysteria2, TUIC)
# need with_quic, uTLS/REALITY need with_utls, TUN needs with_gvisor.
TAGS ?= with_gvisor,with_quic,with_utls,with_wireguard,with_clash_api
SINGBOX_VERSION := $(shell go list -m -f '{{.Version}}' github.com/sagernet/sing-box)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w \
	-X github.com/chenhg5/linker/internal/version.Version=$(VERSION) \
	-X github.com/sagernet/sing-box/constant.Version=$(SINGBOX_VERSION)

.PHONY: build vet test check cross clean

build:
	go build -tags "$(TAGS)" -trimpath -ldflags "$(LDFLAGS)" -o bin/linker ./cmd/linker

vet:
	@test -z "$$(gofmt -l cmd internal)" || (echo "gofmt needed:"; gofmt -l cmd internal; exit 1)
	go vet -tags "$(TAGS)" ./...

test:
	go test -race -tags "$(TAGS)" ./...

check: vet test

cross:
	@for t in darwin/arm64 darwin/amd64 windows/amd64 windows/arm64 linux/amd64 linux/arm64; do \
		os=$${t%/*}; arch=$${t#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		echo "build $$t"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -tags "$(TAGS)" -trimpath -ldflags "$(LDFLAGS)" \
			-o bin/linker-$$os-$$arch$$ext ./cmd/linker || exit 1; \
	done

clean:
	rm -rf bin
