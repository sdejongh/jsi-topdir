BIN := jsi-topdir
DIST := dist
PKG := ./cmd/jsi-topdir

.PHONY: build test release clean

build:
	go build -o $(BIN) $(PKG)

test:
	go test ./... -race

clean:
	rm -rf $(DIST) $(BIN) $(BIN).exe

release: clean
	mkdir -p $(DIST)
	GOOS=linux   GOARCH=amd64 go build -o $(DIST)/$(BIN)-linux-amd64    $(PKG)
	GOOS=linux   GOARCH=arm64 go build -o $(DIST)/$(BIN)-linux-arm64    $(PKG)
	GOOS=darwin  GOARCH=amd64 go build -o $(DIST)/$(BIN)-darwin-amd64   $(PKG)
	GOOS=darwin  GOARCH=arm64 go build -o $(DIST)/$(BIN)-darwin-arm64   $(PKG)
	GOOS=windows GOARCH=amd64 go build -o $(DIST)/$(BIN)-windows-amd64.exe $(PKG)
