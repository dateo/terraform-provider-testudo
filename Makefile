default: build

BINARY  := terraform-provider-testudo
TESTARGS ?=

.PHONY: build install test testacc lint fmt generate docs clean

build:
	go build -o $(BINARY) .

install:
	go install .

test:
	go test -count=1 -race -timeout=5m ./... $(TESTARGS)

# Acceptance tests run against a live Testudo; see scripts/testenv.sh.
testacc:
	TF_ACC=1 go test -count=1 -v -timeout=60m ./... $(TESTARGS)

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .

generate:
	go generate ./...

# tfplugindocs runs as a go:generate directive in main.go.
docs:
	go generate .

clean:
	rm -f $(BINARY)
