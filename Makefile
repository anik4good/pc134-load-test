# LoadTest Studio — k6 wrapper UI (separate Go module, stdlib only).

.PHONY: run build test vet clean

run:            ## start the UI on 127.0.0.1:8018 (from this folder)
	go run ./cmd/loadtest-ui

build:          ## build a single static binary into bin/
	go build -o bin/loadtest-ui ./cmd/loadtest-ui

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin
