.PHONY: help build web test tests test.integration test.live harness-e2e lint lint.paths lint.fix fmt fmt.check generate generate.check web.gen.check all verify verify-offline ci long-fuzz race stress arch ratchet.record semgrep secrets mutation mutation.critical mutation.nightly tools tools.buf workflow.check

.DEFAULT_GOAL := help

# Go and golangci-lint versions are pinned in mise.toml (golangci-lint 2.12.2 is
# the floor for the `modernize` linter in .golangci.yml).
GO_ARCH_LINT_VERSION ?= v1.18.0
DEADCODE_VERSION ?= v0.52.0
GREMLINS_VERSION ?= v0.6.0
GOPLS_VERSION ?= v0.20.0
ACTIONLINT_VERSION ?= v1.7.12
SEMGREP_VERSION ?= 1.168.0
GITLEAKS_VERSION ?= v8.30.1
BUF_VERSION ?= v1.75.0

GOLANGCI_RUN = golangci-lint run ./...
SEMGREP_ENV = uv tool run --offline --from semgrep==$(SEMGREP_VERSION)
SEMGREP ?= $(SEMGREP_ENV) semgrep
MODULE_PATH := github.com/pilat/coagent

# CI owns these lifecycle, migration, protocol, manager, and process suites.
# Use exact -run selections locally; test.integration runs them all.
CI_ONLY_TEST_PACKAGES := $(addprefix $(MODULE_PATH)/,\
	cmd/coagent \
	internal/daemon \
	internal/git \
	internal/hooks \
	internal/lsp \
	internal/managers/telegram \
	internal/mcpstore \
	internal/migrate \
	internal/schedule \
	internal/session \
	internal/sessionstore)

define require_ci
@if [ "$${CI:-}" != "true" ]; then \
	echo "✋ '$@' is intentionally CI-only because it is slow."; \
	echo "   It runs during CI/CD. Use focused tests and lint during local agent work."; \
	exit 1; \
fi
endef

# The binary version is stamped from git. The fallback is "dev", not a
# plausible-looking number: a build without tags must be obvious in a version-skew
# report, not silently claim to be a release.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
VERSION_PKG := github.com/pilat/coagent/internal/version
GO_LDFLAGS := -X $(VERSION_PKG).Version=$(VERSION)

# Service installation is `coagent install`, not a target here: it runs on
# the target machine and has to pick the unit scope and copy the binary itself.

help:
	@echo "Everyday gate:"
	@echo "  all / verify     format check + build + lint + architecture + semgrep + fast tests"
	@echo "  verify-offline   verify with Go/uv network resolution disabled"
	@echo ""
	@echo "Pieces:"
	@echo "  fmt              apply the formatters"
	@echo "  fmt.check        report formatting drift without modifying files"
	@echo "  generate         regenerate the local API protobuf bindings"
	@echo "  generate.check   check protobuf schema and generated bindings"
	@echo "  web.gen.check    check the web client's generated code (node, pnpm, buf; not in all)"
	@echo "  build            compile the binary"
	@echo "  web              build the embedded web client (node and pnpm from mise)"
	@echo "  test / tests     fast package suites; CI-owned packages excluded"
	@echo "  lint             golangci-lint over the whole module"
	@echo "  lint.paths       scoped lint (LINT_PATHS=./internal/session/...)"
	@echo "  lint.fix         apply every golangci-lint autofix"
	@echo "  arch             architecture boundaries, documentation and ADR contract, rot ratchet and production reachability"
	@echo "  ratchet.record   rewrite scripts/ratchet.values from the current tree"
	@echo "  semgrep          project invariants"
	@echo "  workflow.check   validate GitHub Actions workflows with actionlint"
	@echo "  tools            online bootstrap for modules and pinned dev tools"
	@echo ""
	@echo "Manual only:"
	@echo "  test.live        credentialed network smoke tests (never automated)"
	@echo ""
	@echo "CI-only (slow):"
	@echo "  ci               static gates + full ordinary and integration tests"
	@echo "  secrets          Git history and working tree credential scan"
	@echo "  test.integration full ordinary + integration suites (harness excluded)"
	@echo ""
	@echo "Scheduled/manual CI amplifiers:"
	@echo "  harness-e2e      compiled daemon + socket + fake LLM process tests"
	@echo "  long-fuzz        model-based protocol fuzzing (CI_FUZZ_TIME=5m)"
	@echo "  race             full default suite under Go's race detector"
	@echo "  stress           repeat/shuffle critical protocol tests"
	@echo ""
	@echo "CI-only mutation diagnostics:"
	@echo "  mutation MUTATION_PATH=./internal/session"
	@echo "  mutation.critical  curated critical-file diagnostic"
	@echo "  mutation.nightly   scheduled workflow shard; do not run as a handoff gate"

# The bounded local handoff gate. Secret scanning, full lifecycle, integration,
# E2E, fuzz, race, stress, and mutation belong to CI/CD.
all verify: fmt.check build lint arch semgrep generate.check tests

# Prove the warmed checkout does not need module or Python-package resolution.
# Missing modules or uv tool state fail closed; only `tools` may populate them.
verify-offline:
	GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local UV_OFFLINE=1 $(MAKE) verify

# Reproducible PR/release gate. It names the local checks directly instead of
# invoking `all`: test.integration already includes the ordinary Go suites.
ci:
	$(require_ci)
	$(MAKE) fmt.check build lint arch semgrep generate.check secrets test.integration

build:
	go build -ldflags "$(GO_LDFLAGS)" -o coagent ./cmd/coagent

# The embedded web client; build stays Go-only so every gate runs without node.
web:
	pnpm --dir web install --frozen-lockfile --ignore-scripts
	pnpm --dir web run build

test tests:
	@set -eu; \
		all_packages="$$(go list ./...)"; \
		local_packages=; \
		for package in $$all_packages; do \
			case " $(CI_ONLY_TEST_PACKAGES) " in *" $$package "*) continue ;; esac; \
			local_packages="$$local_packages $$package"; \
		done; \
		[ -n "$$local_packages" ] || { echo "no local test packages found"; exit 1; }; \
		go test $$local_packages

# Integration tests are behind //go:build integration: they drive real local
# programs such as gopls and git, so they stay out of the default run. Git tests
# clone only temporary local repositories; no mutable network repository is a
# test dependency. The repeated harness target owns its scenarios, avoiding a
# redundant run here. `lint` still checks tagged files via .golangci.yml.
test.integration:
	$(require_ci)
	go test -tags=integration -count=1 -timeout=20m -skip '^TestHarnessE2E_' ./...

# Credentialed provider checks are intentionally outside every quality gate.
# They require network access and explicit provider environment variables; the
# `live` tag keeps them out of otherwise hermetic test discovery.
test.live:
	go test -tags=live -count=1 -v ./internal/llm

CI_E2E_COUNT ?= 3

harness-e2e:
	$(require_ci)
	go test -tags=integration -count=$(CI_E2E_COUNT) -timeout=20m ./cmd/coagent -run '^TestHarnessE2E_'

CI_FUZZ_TIME ?= 5m

# The cached corpus replays as fuzz baseline before a single new input runs.
# Each protocol exec drives two full SQLite suites (~0.4s), so an accumulated
# cache starves generation of the whole budget. Clearing it per run keeps the
# baseline at the checked-in seeds; regression corpus lives in testdata/fuzz.
long-fuzz:
	$(require_ci)
	go clean -fuzzcache
	go test ./internal/sessionstore -run '^$$' -fuzz '^FuzzHarnessProtocol$$' -fuzztime=$(CI_FUZZ_TIME)
	go test ./internal/sessionstore -run '^$$' -fuzz '^FuzzManagerOutputProtocol$$' -fuzztime=$(CI_FUZZ_TIME)

race:
	$(require_ci)
	go test -race -count=1 -timeout=20m ./...

CI_STRESS_COUNT ?= 25
CI_STRESS_TIMEOUT ?= 15m
CI_STRESS_PACKAGES := ./internal/session ./internal/sessionstore ./internal/daemon ./internal/schedule ./internal/managerdelivery ./internal/managers/telegram ./internal/migrate
CI_STRESS_RUN := Test(Harness|Worker|OutputTransport|ExecuteToolCalls_RejectsSleepAlongside|Integration_(StressBlockingNoDeadlock|BackgroundTaskRejectsCompetingSleepProtocol|ScatterGatherBlockingTasks|FreshScheduleDuplicateDoesNotResetOrRunTwice)|Executor_CronAckRetryKeepsCanonicalIdentityAndPayload|SendMessage_DoesNotDuplicateOnRateLimitOrAmbiguousTransportFailure|FollowUpAcceptedBeforeTerminalBoundaryStaysInSameActivation|Stop(ParksWholeTreeAndExplicitFollowUpResumesOnlyChild|DirectChildParksItsOwnLinkWithoutStoppingParent)|StartFinishesInterruptedStopBeforeRecoverySweep|OpenDB_ExplicitTransactionsReserveWriterAtBegin|BudgetStore_ArmFireAndReplayAreAtomic)

stress:
	$(require_ci)
	go test -shuffle=on -count=$(CI_STRESS_COUNT) -timeout=$(CI_STRESS_TIMEOUT) -run '$(CI_STRESS_RUN)' $(CI_STRESS_PACKAGES)

# The only online bootstrap target. Go and uv themselves come from mise; all Go
# helpers are pinned here, and the online Semgrep invocation warms uv's tool cache.
tools: tools.buf
	go mod download
	go install google.golang.org/protobuf/cmd/protoc-gen-go connectrpc.com/connect/v2/cmd/protoc-gen-connect-go
	golangci-lint version
	go install golang.org/x/tools/gopls@$(GOPLS_VERSION)
	go install github.com/fe3dback/go-arch-lint@$(GO_ARCH_LINT_VERSION)
	go install golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION)
	go install github.com/go-gremlins/gremlins/cmd/gremlins@$(GREMLINS_VERSION)
	go install github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)
	go install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)
	@command -v uv >/dev/null 2>&1 || { echo "✋ uv missing (semgrep runs through it): curl -LsSf https://astral.sh/uv/install.sh | sh"; exit 1; }
	uv tool run --from semgrep==$(SEMGREP_VERSION) semgrep --version

# Part of tools; CI's web job needs only buf.
tools.buf:
	go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)

# Architecture boundary and documentation-contract checks. Gates never install.
arch:
	@go-arch-lint version 2>/dev/null | grep -q "$(GO_ARCH_LINT_VERSION)" || { echo "✋ go-arch-lint $(GO_ARCH_LINT_VERSION) required; run make tools"; exit 1; }
	@deadcode_bin="$$(command -v deadcode)"; \
		go version -m "$$deadcode_bin" 2>/dev/null | awk '$$1 == "mod" && $$2 == "golang.org/x/tools" && $$3 == "$(DEADCODE_VERSION)" { found = 1 } END { exit !found }' || { echo "✋ deadcode $(DEADCODE_VERSION) required; run make tools"; exit 1; }
	@go-arch-lint self-inspect --json >/dev/null
	go-arch-lint check
	./scripts/check-architecture.sh
	./scripts/ratchet.sh
	@echo "deadcode ./cmd/coagent ./cmd/releasebuilder ./cmd/pathcalls"
	@output="$$(GOOS=linux deadcode ./cmd/coagent ./cmd/releasebuilder ./cmd/pathcalls)" || exit $$?; \
		if [ -n "$$output" ]; then \
			printf '%s\n' "$$output"; \
			echo "Delete unreachable code or move test-only helpers into _test.go (see docs/testing.md)."; \
			exit 1; \
		fi

# Only for the PR that deliberately moves a value; the gate itself never writes the file.
ratchet.record:
	./scripts/ratchet.sh record

# Project invariants no Go linter expresses (.semgrep/), at zero violations: a hard gate.
# Scan "." only: outside a git checkout, rule paths anchor to the target. The version check would hit the network.
semgrep:
	@command -v uv >/dev/null 2>&1 || { echo "✋ uv missing (semgrep runs through it): curl -LsSf https://astral.sh/uv/install.sh | sh"; exit 1; }
	@uv_error="$$($(SEMGREP_ENV) python -V 2>&1 >/dev/null)" || { printf '%s\n' "$$uv_error"; echo "✋ semgrep $(SEMGREP_VERSION) is not runnable through uv; a cold cache needs make tools"; exit 1; }
	$(SEMGREP) scan --config .semgrep/ --error --metrics=off --disable-version-check --quiet .

secrets:
	$(require_ci)
	@command -v gitleaks >/dev/null 2>&1 || { echo "✋ gitleaks missing; run make tools"; exit 1; }
	@gitleaks_bin="$$(command -v gitleaks)"; \
		go version -m "$$gitleaks_bin" | awk '$$1 == "mod" && $$2 == "github.com/zricethezav/gitleaks/v8" && $$3 == "$(GITLEAKS_VERSION)" { found = 1 } END { exit !found }' || { echo "✋ gitleaks $(GITLEAKS_VERSION) required; run make tools"; exit 1; }
	gitleaks git --redact=100 .
	gitleaks dir --redact=100 .

workflow.check:
	@actionlint -version 2>/dev/null | grep -q "$(patsubst v%,%,$(ACTIONLINT_VERSION))" || { echo "✋ actionlint $(ACTIONLINT_VERSION) required; run make tools"; exit 1; }
	actionlint

lint:
	golangci-lint config verify
	$(GOLANGCI_RUN)

lint.paths:
	@if [ -z "$(strip $(LINT_PATHS))" ]; then echo "✋ LINT_PATHS is required; for example ./internal/session/..."; exit 1; fi
	golangci-lint config verify
	golangci-lint run $(LINT_PATHS)

# Apply every autofix golangci-lint offers, then report what still needs a human.
lint.fix:
	golangci-lint cache clean
	$(GOLANGCI_RUN) --fix

generate:
	buf generate

generate.check:
	@test "$$(buf --version)" = "$(patsubst v%,%,$(BUF_VERSION))" || { echo "✋ buf $(BUF_VERSION) required; run make tools"; exit 1; }
	@set -eu; \
		for pair in 'protoc-gen-go google.golang.org/protobuf' 'protoc-gen-connect-go connectrpc.com/connect/v2'; do \
			set -- $$pair; plugin="$$1"; module="$$2"; \
			version="$$(go list -m -f '{{.Version}}' "$$module")"; \
			go version -m "$$(command -v "$$plugin")" | awk -v module="$$module" -v version="$$version" '$$1 == "mod" && $$2 == module && $$3 == version { found = 1 } END { exit !found }' || { echo "✋ $$plugin must match go.mod; run make tools"; exit 1; }; \
		done
	buf lint
	@set -eu; base="$$(git merge-base HEAD origin/main)" || { \
		fetch="git fetch origin main:refs/remotes/origin/main"; \
		[ "$$(git rev-parse --is-shallow-repository)" = false ] || fetch="git fetch --unshallow origin main:refs/remotes/origin/main"; \
		echo "✋ buf breaking needs the merge base with origin/main; run $$fetch"; exit 1; }; \
		buf breaking --against ".git#ref=$$base"
	@set -eu; out="$$(mktemp -d)"; trap 'rm -rf "$$out"' EXIT HUP INT TERM; \
		buf generate --output "$$out"; \
		diff -r -x '*.proto' api "$$out/api" || { echo "✋ generated code is stale; run make generate"; exit 1; }

# Runs the client's own gen script; needs node, so all never runs it. Install web/ first.
web.gen.check:
	@test "$$(buf --version)" = "$(patsubst v%,%,$(BUF_VERSION))" || { echo "✋ buf $(BUF_VERSION) required; run make tools.buf"; exit 1; }
	@set -eu; out="$$(mktemp -d)"; trap 'rm -rf "$$out"' EXIT HUP INT TERM; \
		pnpm --dir web run gen --output "$$out"; \
		diff -r web/src/gen "$$out/src/gen" || { echo "✋ web/src/gen is stale; run pnpm --dir web gen"; exit 1; }

fmt:
	golangci-lint fmt

fmt.check:
	@output="$$(mktemp)"; trap 'rm -f "$$output"' EXIT HUP INT TERM; \
		if ! golangci-lint fmt --diff >"$$output"; then cat "$$output"; exit 1; fi; \
		if [ -s "$$output" ]; then cat "$$output"; exit 1; fi

# Mutation testing (.gremlins.yaml) is CI-only diagnostic work, never a commit,
# PR, pre-merge, or handoff gate. Do not add any mutation target to all or ci.
# The generic target also requires an explicit filesystem scope.
MUTATION_WORKERS ?= 4
MUTATION_EFFICACY ?= 0
MUTATION_COVERAGE ?= 0
# A surviving mutant runs the whole suite; killed ones exit early. Too tight a
# coefficient turns survivors into TIMED OUT and silently hides the real debt.
MUTATION_TIMEOUT_COEFFICIENT ?= 30

# This CI-only diagnostic keeps a curated scope for targeted test audits. It is
# deliberately not a prerequisite of any verification target.
CRITICAL_MUTATION_DIR := internal/session
CRITICAL_MUTATION_FILES := step_tools.go step_model.go step_boundary.go transcript.go
# Gremlins patterns are unanchored regexps, so a bare basename like "store.go"
# would also match every *_store.go — anchor each exclude to the basename.
CRITICAL_MUTATION_EXCLUDES = $(foreach file,$(filter-out $(CRITICAL_MUTATION_FILES),$(filter-out %_test.go,$(notdir $(wildcard $(CRITICAL_MUTATION_DIR)/*.go)))),--exclude-files '(^|/)$(file)$$')
CRITICAL_SCHEDULE_MUTATION_FILES := executor.go service.go store.go
CRITICAL_SCHEDULE_MUTATION_EXCLUDES = $(foreach file,$(filter-out $(CRITICAL_SCHEDULE_MUTATION_FILES),$(filter-out %_test.go,$(notdir $(wildcard internal/schedule/*.go)))),--exclude-files '(^|/)$(file)$$')
CRITICAL_STORE_MUTATION_FILES := enqueue.go chat_store.go chat_sessions_store.go output_lifecycle_store.go output_message_store.go budget_state_store.go budget_output_store.go direct_output_store.go progress_store.go
CRITICAL_STORE_MUTATION_EXCLUDES = $(foreach file,$(filter-out $(CRITICAL_STORE_MUTATION_FILES),$(filter-out %_test.go,$(notdir $(wildcard internal/sessionstore/*.go)))),--exclude-files '(^|/)$(file)$$')
CRITICAL_TELEGRAM_MUTATION_FILES := delivery.go delivery_errors.go
CRITICAL_TELEGRAM_MUTATION_EXCLUDES = $(foreach file,$(filter-out $(CRITICAL_TELEGRAM_MUTATION_FILES),$(filter-out %_test.go,$(notdir $(wildcard internal/managers/telegram/*.go)))),--exclude-files '(^|/)$(file)$$')
CRITICAL_DAEMON_MUTATION_FILES := budget.go progress.go publish.go
CRITICAL_DAEMON_MUTATION_EXCLUDES = $(foreach file,$(filter-out $(CRITICAL_DAEMON_MUTATION_FILES),$(filter-out %_test.go,$(notdir $(wildcard internal/daemon/*.go)))),--exclude-files '(^|/)$(file)$$')

mutation.critical:
	$(require_ci)
	@go version -m "$$(command -v gremlins)" 2>/dev/null | grep -q "github.com/go-gremlins/gremlins[[:space:]]*$(GREMLINS_VERSION)" || { echo "✋ gremlins $(GREMLINS_VERSION) required; run make tools"; exit 1; }
	gremlins unleash ./$(CRITICAL_MUTATION_DIR) \
		--workers $(MUTATION_WORKERS) \
		--timeout-coefficient $(MUTATION_TIMEOUT_COEFFICIENT) \
		--threshold-efficacy $(MUTATION_EFFICACY) \
		--threshold-mcover $(MUTATION_COVERAGE) \
		$(CRITICAL_MUTATION_EXCLUDES)
	gremlins unleash ./internal/schedule \
		--workers $(MUTATION_WORKERS) \
		--timeout-coefficient $(MUTATION_TIMEOUT_COEFFICIENT) \
		--threshold-efficacy $(MUTATION_EFFICACY) \
		--threshold-mcover $(MUTATION_COVERAGE) \
		$(CRITICAL_SCHEDULE_MUTATION_EXCLUDES)
	gremlins unleash ./internal/sessionstore \
		--workers $(MUTATION_WORKERS) \
		--timeout-coefficient $(MUTATION_TIMEOUT_COEFFICIENT) \
		--threshold-efficacy $(MUTATION_EFFICACY) \
		--threshold-mcover $(MUTATION_COVERAGE) \
		$(CRITICAL_STORE_MUTATION_EXCLUDES)
	gremlins unleash ./internal/managers/telegram \
		--workers $(MUTATION_WORKERS) \
		--timeout-coefficient $(MUTATION_TIMEOUT_COEFFICIENT) \
		--threshold-efficacy $(MUTATION_EFFICACY) \
		--threshold-mcover $(MUTATION_COVERAGE) \
		$(CRITICAL_TELEGRAM_MUTATION_EXCLUDES)
	gremlins unleash ./internal/budget \
		--workers $(MUTATION_WORKERS) \
		--timeout-coefficient $(MUTATION_TIMEOUT_COEFFICIENT) \
		--threshold-efficacy $(MUTATION_EFFICACY) \
		--threshold-mcover $(MUTATION_COVERAGE)
	gremlins unleash ./internal/daemon \
		--workers $(MUTATION_WORKERS) \
		--timeout-coefficient $(MUTATION_TIMEOUT_COEFFICIENT) \
		--threshold-efficacy $(MUTATION_EFFICACY) \
		--threshold-mcover $(MUTATION_COVERAGE) \
		$(CRITICAL_DAEMON_MUTATION_EXCLUDES)

# NIGHTLY DIAGNOSTIC ONLY. These shards cover the production Go module while
# keeping the slow daemon package below the hosted-runner job limit. Survivors
# are report data (thresholds stay zero); execution and tooling errors still
# fail the shard. Never add this target to all, ci, or branch protection.
NIGHTLY_MUTATION_SHARDS := commands runtime persistence async managers models tooling config support daemon-lifecycle daemon-subagents daemon-ops daemon-output
NIGHTLY_MUTATION_PATHS_commands := ./cmd/coagent ./cmd/releasebuilder ./cmd/pathcalls
NIGHTLY_MUTATION_PATHS_runtime := ./internal/session
NIGHTLY_MUTATION_PATHS_persistence := ./internal/sessionstore
NIGHTLY_MUTATION_PATHS_async := ./internal/budget ./internal/migrate ./internal/progress ./internal/progressruntime ./internal/schedule ./internal/sessionbus ./internal/sessionevent ./internal/subagent
NIGHTLY_MUTATION_PATHS_managers := ./internal/controllerapi ./internal/managercontrol ./internal/managerdelivery ./internal/managerdiscovery ./internal/managers ./internal/managers/telegram
NIGHTLY_MUTATION_PATHS_models := ./internal/catalog ./internal/llm ./internal/llmwire ./internal/registry
NIGHTLY_MUTATION_PATHS_tooling := ./internal/bashsandbox ./internal/lsp ./internal/mcp ./internal/mcpstore ./internal/shellenv ./internal/tool ./internal/tool/builtin
NIGHTLY_MUTATION_PATHS_config := ./internal/config ./internal/configapply ./internal/configops ./internal/loader ./internal/marketplace ./internal/memory
NIGHTLY_MUTATION_PATHS_support := ./internal/coagenthome ./internal/git ./internal/humanize ./internal/id ./internal/install ./internal/logger ./internal/projectpath ./internal/todo ./internal/transcript ./internal/version
NIGHTLY_MUTATION_PATHS_daemon-lifecycle := ./internal/daemon
NIGHTLY_MUTATION_FILES_daemon-lifecycle := runners.go runner_queries.go run.go run_errors.go trees.go tree_clear.go kill.go tree_ending.go agents.go agent_launch.go agent_stale.go tool_retirement.go agent_loss.go agent_idle.go boot.go wake.go
NIGHTLY_MUTATION_PATHS_daemon-subagents := ./internal/daemon
NIGHTLY_MUTATION_FILES_daemon-subagents := subagents.go followup.go terminal_delivery.go completion_record.go open.go
NIGHTLY_MUTATION_PATHS_daemon-ops := ./internal/daemon
NIGHTLY_MUTATION_FILES_daemon-ops := commands.go budget.go
NIGHTLY_MUTATION_PATHS_daemon-output := ./internal/daemon
NIGHTLY_MUTATION_FILES_daemon-output := publish.go progress.go

NIGHTLY_MUTATION_PATHS = $(NIGHTLY_MUTATION_PATHS_$(NIGHTLY_MUTATION_SHARD))
NIGHTLY_MUTATION_FILES = $(NIGHTLY_MUTATION_FILES_$(NIGHTLY_MUTATION_SHARD))
NIGHTLY_MUTATION_REPORT_DIR ?= mutation-reports/$(NIGHTLY_MUTATION_SHARD)
NIGHTLY_MUTATION_WORKERS ?= 4
# Each shard baseline includes its slowest selected package, so a small
# coefficient gives each mutant several package-suite runtimes without turning
# one survivor into a multi-hour timeout.
NIGHTLY_MUTATION_TIMEOUT_COEFFICIENT ?= 3
# Per-process data limit in KiB: a mutant that allocates without bound fails
# its own test run instead of taking the hosted runner down with it.
NIGHTLY_MUTATION_DATA_LIMIT_KB ?= 4194304
NIGHTLY_MUTATION_FLAGS ?=

mutation.nightly:
	$(require_ci)
	@if [ -z "$(NIGHTLY_MUTATION_SHARD)" ] || [ -z "$(filter $(NIGHTLY_MUTATION_SHARD),$(NIGHTLY_MUTATION_SHARDS))" ]; then \
		echo "✋ NIGHTLY_MUTATION_SHARD must name one declared nightly shard."; \
		echo "   Valid shards: $(NIGHTLY_MUTATION_SHARDS)"; \
		exit 1; \
	fi
	@go version -m "$$(command -v gremlins)" 2>/dev/null | grep -q "github.com/go-gremlins/gremlins[[:space:]]*$(GREMLINS_VERSION)" || { echo "✋ gremlins $(GREMLINS_VERSION) required; run make tools"; exit 1; }
	@mkdir -p "$(NIGHTLY_MUTATION_REPORT_DIR)"
	@set -eu; \
	ulimit -d $(NIGHTLY_MUTATION_DATA_LIMIT_KB); \
	for mutation_path in $(NIGHTLY_MUTATION_PATHS); do \
		set --; \
		if [ -n "$(strip $(NIGHTLY_MUTATION_FILES))" ]; then \
			for source_file in "$$mutation_path"/*.go; do \
				[ -f "$$source_file" ] || continue; \
				source_name=$${source_file##*/}; \
				case "$$source_name" in *_test.go) continue ;; esac; \
				keep=false; \
				for mutation_file in $(NIGHTLY_MUTATION_FILES); do \
					if [ "$$source_name" = "$$mutation_file" ]; then keep=true; break; fi; \
				done; \
				if [ "$$keep" = false ]; then \
					set -- "$$@" --exclude-files "(^|/)$$source_name$$"; \
				fi; \
			done; \
		fi; \
		report_name=$$(echo "$$mutation_path" | sed -e 's#^\./##' -e 's#[/.]#-#g'); \
		gremlins unleash \
			--workers $(NIGHTLY_MUTATION_WORKERS) \
			--timeout-coefficient $(NIGHTLY_MUTATION_TIMEOUT_COEFFICIENT) \
			--threshold-efficacy 0 \
			--threshold-mcover 0 \
			--output "$(NIGHTLY_MUTATION_REPORT_DIR)/$$report_name.json" \
			$(NIGHTLY_MUTATION_FLAGS) "$$@" "$$mutation_path"; \
	done

mutation:
	$(require_ci)
	@if [ -z "$(MUTATION_PATH)" ]; then \
		echo "✋ MUTATION_PATH is required — each mutant reruns the whole suite for that path."; \
		echo "   Scope it:      make mutation MUTATION_PATH=./internal/session"; \
		echo "   Whole module runs only in the Nightly Mutation workflow."; \
		exit 1; \
	fi
	@go version -m "$$(command -v gremlins)" 2>/dev/null | grep -q "github.com/go-gremlins/gremlins[[:space:]]*$(GREMLINS_VERSION)" || { echo "✋ gremlins $(GREMLINS_VERSION) required; run make tools"; exit 1; }
	gremlins unleash \
		--workers $(MUTATION_WORKERS) \
		--timeout-coefficient $(MUTATION_TIMEOUT_COEFFICIENT) \
		--threshold-efficacy $(MUTATION_EFFICACY) \
		--threshold-mcover $(MUTATION_COVERAGE) \
		$(MUTATION_FLAGS) $(MUTATION_PATH)
