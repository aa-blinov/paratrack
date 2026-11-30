# paratrack — common dev tasks.
#
#   make ui           install npm deps + build legacy CSS and React UI via Tailwind/Vite
#   make build        compile a /tmp/paratrack binary (auto-runs `make ui` first)
#   make install      go install into $GOBIN
#   make run          build + run the CLI (pass args via RUN=...)
#   make web          build + run the embedded web UI on :8888
#   make test         go test ./... on a throwaway Postgres (scripts/test.sh)
#   make vet          go vet ./...
#   make architecture check package dependency boundaries
#   make verify       static, security, architecture, typecheck and UI unit tests
#   make e2e          Playwright suite (requires a running server on :8888)
#   make e2e-up       start the server in the background, then run e2e
#   make qa           preferred: throwaway DB + server + suite + teardown, one command
#   make clean        remove built binary + temporary server log
#   make tidy         go mod tidy
#
# Override binary path with BIN=/some/path, server address with ADDR=:9000.

GO          ?= go
NPM         ?= npm
BIN         ?= ./paratrack
ADDR        ?= 127.0.0.1:8888
SERVER_LOG  ?= /tmp/paratrack.log
STATICCHECK ?= honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOVULNCHECK ?= golang.org/x/vuln/cmd/govulncheck@v1.8.0
GO_PACKAGES = $(shell GO="$(GO)" scripts/go-packages.sh)

.PHONY: ui build install run web test cover cover-html vet architecture verify lint e2e e2e-up qa stop clean tidy

ui:
	cd web && $(NPM) ci
	cd web && $(NPM) run build
	python3 scripts/normalize-bundle.py internal/web/static/ui

# VERSION is stamped into the binary so the footer shows what is actually
# running. Override for a release:  make build VERSION=0.0.1
VERSION ?= 0.1.0
LDFLAGS := -X main.Version=$(VERSION)

build: ui
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/paratrack

install:
	$(GO) install ./cmd/paratrack

run: build
	$(BIN)

web: build
	$(BIN) web --addr $(ADDR)

test:
	@[ -s internal/web/static/ui/app.js ] || $(MAKE) ui
	scripts/test.sh
	node --test extension/

cover:
	scripts/test.sh -cover ./internal/db ./internal/web ./internal/timeparse

cover-html:
	scripts/test.sh -coverprofile=coverage.out $(GO_PACKAGES)
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "wrote coverage.html — open in a browser"

vet:
	$(GO) vet $(GO_PACKAGES)

architecture:
	scripts/check-architecture.sh

verify:
	@[ -s internal/web/static/ui/app.js ] || $(MAKE) ui
	$(GO) mod tidy -diff
	$(GO) vet $(GO_PACKAGES)
	$(GO) run $(STATICCHECK) $(GO_PACKAGES)
	$(GO) run $(GOVULNCHECK) $(GO_PACKAGES)
	$(GO) build $(GO_PACKAGES)
	scripts/check-architecture.sh
	cd web && $(NPM) run typecheck
	cd web && $(NPM) run test:unit

# `verify` runs staticcheck too; `lint` is the same command on its own for a
# quick loop while a build is running.
lint:
	$(GO) run $(STATICCHECK) $(GO_PACKAGES)

tidy:
	$(GO) mod tidy

e2e:
	@if [ ! -d .venv ]; then echo "no .venv — run scripts/setup_e2e.sh first"; exit 1; fi
	. .venv/bin/activate && python e2e/test_dashboard.py
	. .venv/bin/activate && python e2e/test_timer_dashboard.py
	. .venv/bin/activate && python e2e/test_clients.py
	. .venv/bin/activate && python e2e/test_client_billing_period.py
	. .venv/bin/activate && python e2e/test_tasks.py
	. .venv/bin/activate && python e2e/test_revoke.py
	. .venv/bin/activate && python e2e/test_invite_link_actions.py
	. .venv/bin/activate && python e2e/test_workspace_move.py
	. .venv/bin/activate && python e2e/qa_full.py
	. .venv/bin/activate && python e2e/test_invoice_form_submits.py
	. .venv/bin/activate && python e2e/test_invoice_unapproved_weeks.py
	. .venv/bin/activate && python e2e/test_invoice_payment_batch.py
	. .venv/bin/activate && python e2e/test_mobile_navigation.py
	. .venv/bin/activate && python e2e/test_screen_regressions.py
	. .venv/bin/activate && python e2e/test_react_navigation.py
	. .venv/bin/activate && python e2e/test_click_budget.py
	. .venv/bin/activate && python e2e/test_reflow.py
	. .venv/bin/activate && python e2e/test_keyboard_focus.py
	. .venv/bin/activate && python e2e/test_a11y_tree.py
	. .venv/bin/activate && python e2e/a11y_check.py

e2e-up: build
	@pgrep -f "paratrack web --addr $(ADDR)" >/dev/null && \
	  echo "server already running" || \
	  ( PARATRACK_REQUIRE_EMAIL_VERIFICATION=0 $(BIN) web --addr $(ADDR) > $(SERVER_LOG) 2>&1 & echo $$! > /tmp/paratrack.pid )
	@for i in 1 2 3 4 5; do \
	  curl -sf http://$(ADDR)/ >/dev/null && break; \
	  sleep 0.5; \
	done
	@echo "server up at http://$(ADDR)/  (pid $$(cat /tmp/paratrack.pid 2>/dev/null || echo unknown))"
	@echo "run 'make e2e' to execute the suite, or 'make stop' to tear down"

stop:
	@if [ -f /tmp/paratrack.pid ]; then \
	  kill $$(cat /tmp/paratrack.pid) 2>/dev/null && rm /tmp/paratrack.pid; \
	else \
	  pkill -f "paratrack web --addr $(ADDR)"; \
	fi

# One command, nothing left behind: a throwaway Postgres, a server built from
# the working tree, the Playwright suite, then a teardown that happens whether
# the run passed, failed or was interrupted. Use this rather than e2e-up,
# which needs a server and a database prepared by hand.
qa:
	@scripts/qa-env.sh cycle

clean:
	rm -f $(BIN) $(SERVER_LOG) /tmp/paratrack.pid
