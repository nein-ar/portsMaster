.PHONY: test clean

test:
	cd core && go test ./...

clean:
	cd core && go clean ./...
