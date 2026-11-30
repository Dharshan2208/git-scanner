BINARY := git-scanner

.PHONY: build fmt vet test test-all bench lint clean

build:
	go build -trimpath -o $(BINARY) .

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test -race -short ./...

test-all:
	go test -race ./...

bench:
	go test -bench=. -benchmem -benchtime=3x ./tests/

lint:
	golangci-lint run ./...

clean:
	rm -f $(BINARY) coverage.out report.md report.json
	rm -rf temp/
