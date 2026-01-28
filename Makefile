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

# Live reload using 'air'
watch:
	@echo "Watching..."
	@air -c ./.air.toml

# Run dbmate commands via docker compose (uses postgres 18)
dbmate-migrate:
	@docker compose run --rm dbmate up

dbmate-rollback:
	@docker compose run --rm dbmate down

dbmate-dump-docker:
	@docker compose run --rm dbmate dump

dbmate-new:
	@docker compose run --rm dbmate new $(name)

worker.build:
	@echo "Building worker..."
	@go build -o tmp/worker cmd/worker/main.go

worker.run:
	@go run cmd/worker/main.go

worker.watch:
	@echo "Watching worker..."
	@air -c ./.air.worker.toml

format:
	@echo "formating go files"
	@gofumpt -w .
	@golines -m 120 -w .
	@echo "formating sql files"
	sqlfluff fix db/migrations/ db/queries
	@echo "formating templ files"
	@templ fmt .
	@pnpm run format-tailwind-classes
	@echo "formating css and js files"
	pnpm run format

.PHONY: all build run test clean watch docker-run docker-down itest worker.build worker.run
