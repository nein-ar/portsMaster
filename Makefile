.PHONY: build run test clean

build:
	go build -o portsMaster .

test:
	go test ./... ./core/...

run: build
	./portsMaster

clean:
	rm -rf ./public ./.cache ./content ./data ./portsMaster
