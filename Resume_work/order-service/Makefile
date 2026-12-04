.PHONY: run test check integration api-test swagger proto up down
run:
	go run ./cmd/api
test:
	go test ./...
check:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...
	go build ./...
integration:
	go test -tags=integration -count=1 ./tests/integration/...
api-test:
	go test -tags=blackbox -count=1 ./tests/blackbox/...
swagger:
	go run github.com/swaggo/swag/cmd/swag@v1.16.4 init -g cmd/api/main.go -o docs --requiredByDefault
proto:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.5
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.3.0
	PATH="$$(go env GOPATH)/bin:$$PATH" protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/shop.proto
up:
	docker compose up --build -d --wait
down:
	docker compose down
