# Build the application
all: build test

build:
	@echo "Building..."
	@go build -o tmp/main cmd/app/main.go

# Run the application
run:
	@go run cmd/app/main.go

docker-run:
	@docker compose up --build

docker-down:
	@docker compose down

test:
	@echo "Testing..."
	@go test ./... -v

clean:
	@echo "Cleaning binary..."
	@rm -f tmp/main

.PHONY: all build run test clean watch
