.PHONY: run test lint

run:
	go run ./cmd/smail

test:
	go test ./...

lint:
	go vet ./...
	@files=$$(gofmt -l .) || exit $$?; test -z "$$files" || { printf '以下文件需要 gofmt：\n%s\n' "$$files"; exit 1; }
