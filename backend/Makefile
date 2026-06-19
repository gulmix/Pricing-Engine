DB_URL ?= postgres://postgres:postgres@localhost:5432/pricing?sslmode=disable

migrate-up:
	migrate -path ./migrations -database "$(DB_URL)" up

migrate-down:
	migrate -path ./migrations -database "$(DB_URL)" down

migrate-create:
	migrate create -ext sql -dir ./migrations -seq $(name)

PROTO_DIR := api/proto

.PHONY: proto
proto:
	protoc \
	  --go_out=. --go_opt=module=github.com/gulmix/pricing-engine \
	  --go-grpc_out=. --go-grpc_opt=module=github.com/gulmix/pricing-engine \
	  $(PROTO_DIR)/pricing.proto