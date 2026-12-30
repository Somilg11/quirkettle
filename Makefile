.PHONY: demo setup api web check go-test go-race go-lint web-check e2e suite eval capture fuzz clean

# Run a second copy beside another one with, for example:
#   make demo WEB_PORT=3100 API_PORT=8788
WEB_PORT ?= 3000
API_PORT ?= 8787
export PORT = $(WEB_PORT)
export QUIRKETTLE_API = http://127.0.0.1:$(API_PORT)
ifneq ($(WEB_PORT)$(API_PORT),30008787)
export QUIRKETTLE_DIST = .next-alt
endif

STATICCHECK = go run honnef.co/go/tools/cmd/staticcheck@v0.8.2
# Load optional settings such as API keys without printing them.
ENV = set -a; [ ! -f .env ] || . ./.env; set +a

# The web server never needs the provider keys.
NO_KEYS = env -u GEMINI_API_KEY -u GROQ_API_KEY

## demo: install, build and run the API and dashboard at http://127.0.0.1:3000, or WEB_PORT
demo: setup
	@$(ENV); cd web && $(NO_KEYS) npm run build
	go build -o bin/api-$(API_PORT) ./cmd/api
	@$(ENV); trap 'kill 0' INT TERM EXIT; ./bin/api-$(API_PORT) --listen 127.0.0.1:$(API_PORT) & cd web && $(NO_KEYS) npm run start

setup: web/node_modules
	go mod download

web/node_modules: web/package-lock.json
	cd web && npm ci
	@touch web/node_modules

api:
	@$(ENV); go run ./cmd/api --listen 127.0.0.1:$(API_PORT)

web:
	cd web && npm run dev

## check: everything CI runs except the browser tests; use make -j4 check
check: go-test go-race go-lint web-check suite

go-test:
	go test ./...

go-race:
	go test -race ./...

go-lint:
	@test -z "$$(gofmt -l cmd demo internal scenarios tests)" || { gofmt -l cmd demo internal scenarios tests; exit 1; }
	go vet ./...
	$(STATICCHECK) ./...

web-check: web/node_modules
	cd web && npm run lint && npm test && npm run build && npm run typecheck

e2e: web/node_modules
	cd web && npm run build && npm run e2e

## suite: the fixed merchant must pass and the buggy one must fail
suite:
	@mkdir -p bin reports && go build -o bin/quirkettle ./cmd/quirkettle
	./bin/quirkettle suite --data .quirkettle/suite --target demo-fixed --junit reports/fixed.xml --json reports/fixed.json
	./bin/quirkettle suite --data .quirkettle/suite --target demo-buggy --junit reports/buggy.xml --json reports/buggy.json; test $$? -eq 1

eval:
	@$(ENV); go run ./cmd/quirkettle eval --data .quirkettle/eval --json reports/eval.json

fuzz:
	go test ./internal/scenario -run '^$$' -fuzz FuzzParseCompile -fuzztime 20s

## capture: record the demo video and README screenshots from the real app
capture: web/node_modules
	cd web && npm run build && DEMO_PAUSE_MS=6000 npm run capture

clean:
	rm -rf bin reports web/.next web/.next-alt web/test-results
