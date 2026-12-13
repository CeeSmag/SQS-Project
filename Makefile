BINARY := bin/server
CMD    := ./cmd/server

.PHONY: build run test race cover vet lint lint-fix fmt vuln secrets clean

build:
	@mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -o $(BINARY) $(CMD)

run:
	go run $(CMD)

test:
	go test -v ./...

race:
	go test -race -count=1 ./...

cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

vet:
	go vet ./...

lint:
	golangci-lint run ./...

lint-fix:
	golangci-lint run --fix ./...

fmt:
	gofmt -s -w .

vuln:
	govulncheck ./...

# Same scan as .github/workflows/secrets.yml.
secrets:
	gitleaks git --redact --verbose --no-banner

clean:
	rm -rf bin coverage.out
