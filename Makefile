default: build

BINARY  := terraform-provider-testudo
TESTARGS ?=

.PHONY: build install test testacc lint fmt generate docs check-generated ci clean

build:
	go build -o $(BINARY) .

install:
	go install .

test:
	go test -count=1 -race -timeout=10m ./... $(TESTARGS)

# Acceptance tests run against a live Testudo; see scripts/testenv.sh.
testacc:
	TF_ACC=1 go test -count=1 -v -timeout=60m ./... $(TESTARGS)

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .

generate:
	go generate ./...

# The generator and tfplugindocs run as go:generate directives in
# internal/provider/generate.go.
docs: generate

# Fails when go.mod/go.sum or generated files (docs, generated resources)
# are not up to date. Run it on a clean working tree.
check-generated:
	go mod tidy
	go generate ./...
	git diff --compact-summary --exit-code || \
		(echo; echo "Generated files are out of date: run 'make generate' and commit."; exit 1)

# What .github/workflows/test.yml runs, for running it locally.
ci: build lint test check-generated

clean:
	rm -f $(BINARY)
