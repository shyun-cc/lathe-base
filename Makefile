.PHONY: agent-check
agent-check:
	go generate ./src/api/pkg/errcode
	git diff --exit-code -- src/api/pkg/errcode/codes.gen.go apps/web/src/generated/errorCodes.gen.ts
	test -z "$$(git ls-files '*.go' | xargs gofmt -l)"
	go build ./...
	go vet ./...
	go test ./...
	npm --prefix apps/web run typecheck
	npm --prefix apps/web run lint
	npm --prefix apps/web run build
	gitleaks git --redact
