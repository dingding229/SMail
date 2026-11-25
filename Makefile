.PHONY: run test lint

run:
	go run ./cmd/smail

test:
	go test ./...

lint:
	go vet ./...
	@files=$$(gofmt -l .) || exit $$?; test -z "$$files" || { printf '以下文件需要 gofmt：\n%s\n' "$$files"; exit 1; }

# 发布构建可传 VERSION=...；带 Git 元数据的源码默认取描述，源码包回退 dev。
.PHONY: image
IMAGE ?= smail:local
SOURCE ?= urn:smail:source
image:
	@release='$(VERSION)'; \
	if [ -z "$$release" ] && [ -e .git ] && command -v git >/dev/null 2>&1; then \
	  release=$$(git describe --tags --always --dirty 2>/dev/null) || release=; \
	fi; \
	docker build --build-arg "VERSION=$${release:-dev}" --build-arg 'SOURCE=$(SOURCE)' -t '$(IMAGE)' .
