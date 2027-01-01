.DEFAULT_GOAL := help
SHELL = /bin/bash -o pipefail

.PHONY: build test lint clean install verify-examples verify-testdata all format format-check help venv hooks install-hooks uninstall-hooks clean-venv demo

venv ?= .venv
pip := $(venv)/bin/pip

$(pip): ## create venv using system python even when another venv is active
	@PATH=$${PATH#$${VIRTUAL_ENV}/bin:} python3 -m venv --clear $(venv)
	@$(pip) install --upgrade pip

$(venv): $(pip)
	@$(pip) install pre-commit~=4.0
	@touch $(venv)

help: ## display help message
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target> ...\033[0m\n\nTargets:\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## build fyaml binary
	go build -o fyaml ./cmd/fyaml
	@echo "Built fyaml"

test: ## run all tests
	go test -v ./...

test-coverage: ## run tests with coverage report
	go test -coverprofile=coverage.txt ./...
	go tool cover -html=coverage.txt -o coverage.html

lint: ## run golangci-lint
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	else \
		echo "golangci-lint not installed, skipping. Install with: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"; \
	fi

clean: ## clean build artifacts
	rm -f fyaml fyaml.exe coverage.txt coverage.html
	rm -rf dist/ build/

clean-venv: ## delete the pre-commit venv
	rm -rf $(venv)

install: ## install fyaml via go install
	go install ./cmd/fyaml

verify-examples: build ## verify example directories
	@echo "Verifying examples..."
	@./fyaml examples/basic > /dev/null && echo "✓ examples/basic" || (echo "✗ examples/basic failed" && exit 1)
	@out=$$(./fyaml examples/github-actions/workflow --chroot examples/github-actions --enable-anchors --mode preserve) && \
		printf '%s\n' "$$out" | head -n 1 | grep -qx 'name: CI' && \
		printf '%s\n' "$$out" | grep -q 'permissions: \*default_permissions' && \
		printf '%s\n' "$$out" | grep -q 'uses: actions/checkout@v4' && \
		! printf '%s\n' "$$out" | grep -q '!include' && \
		echo "✓ examples/github-actions" || (echo "✗ examples/github-actions failed" && exit 1)
	@out=$$(./fyaml examples/alert-rules/rules --chroot examples/alert-rules --mode preserve) && \
		printf '%s\n' "$$out" | head -n 1 | grep -q 'Prometheus' && \
		printf '%s\n' "$$out" | grep -q '^groups:' && \
		printf '%s\n' "$$out" | grep -q '^  - name: payments' && \
		printf '%s\n' "$$out" | grep -q 'severity: warning' && \
		! printf '%s\n' "$$out" | grep -q '!include' && \
		echo "✓ examples/alert-rules (preserve)" || (echo "✗ examples/alert-rules (preserve) failed" && exit 1)
	@out=$$(./fyaml examples/alert-rules/rules --chroot examples/alert-rules --mode canonical) && \
		printf '%s\n' "$$out" | head -n 1 | grep -qx 'groups:' && \
		printf '%s\n' "$$out" | grep -q '^  - interval: 30s' && \
		echo "✓ examples/alert-rules (canonical)" || (echo "✗ examples/alert-rules (canonical) failed" && exit 1)
	@out=$$(./fyaml examples/with-custom-tags) && \
		printf '%s\n' "$$out" | grep -q 'BucketName: !Ref BucketParam' && \
		printf '%s\n' "$$out" | grep -q 'Value: !GetAtt Bucket.Arn' && \
		echo "✓ examples/with-custom-tags" || (echo "✗ examples/with-custom-tags failed" && exit 1)
	@./fyaml examples/with-at-files > /dev/null && echo "✓ examples/with-at-files" || (echo "✗ examples/with-at-files failed" && exit 1)
	@./fyaml examples/with-includes > /dev/null && echo "✓ examples/with-includes" || (echo "✗ examples/with-includes failed" && exit 1)
	@./fyaml examples/with-shared-includes/config1 --chroot examples/with-shared-includes > /dev/null && echo "✓ examples/with-shared-includes" || (echo "✗ examples/with-shared-includes failed" && exit 1)
	@./fyaml examples/with-merge-strategies --merge shallow > /dev/null && echo "✓ examples/with-merge-strategies (shallow)" || (echo "✗ examples/with-merge-strategies (shallow) failed" && exit 1)
	@./fyaml examples/with-merge-strategies --merge deep > /dev/null && echo "✓ examples/with-merge-strategies (deep)" || (echo "✗ examples/with-merge-strategies (deep) failed" && exit 1)
	@out=$$(./fyaml examples/with-booleans) && \
		printf '%s\n' "$$out" | grep -q 'enabled: true' && \
		printf '%s\n' "$$out" | grep -q 'enabled: on' && \
		echo "✓ examples/with-booleans" || (echo "✗ examples/with-booleans failed" && exit 1)

verify-testdata: verify-testdata-canonical verify-testdata-preserve ## verify testdata matches expected output for both modes

verify-testdata-canonical: build ## verify canonical mode testdata matches expected output
	@echo "Verifying canonical mode testdata..."
	@./fyaml testdata/simple/input --mode canonical -o testdata/simple/expected-canonical.yml --check && echo "✓ testdata/simple (canonical)" || (echo "✗ testdata/simple (canonical) failed" && exit 2)
	@./fyaml testdata/nested/input --mode canonical -o testdata/nested/expected-canonical.yml --check && echo "✓ testdata/nested (canonical)" || (echo "✗ testdata/nested (canonical) failed" && exit 2)
	@./fyaml testdata/at-root/input --mode canonical -o testdata/at-root/expected-canonical.yml --check && echo "✓ testdata/at-root (canonical)" || (echo "✗ testdata/at-root (canonical) failed" && exit 2)
	@./fyaml testdata/at-files/input --mode canonical -o testdata/at-files/expected-canonical.yml --check && echo "✓ testdata/at-files (canonical)" || (echo "✗ testdata/at-files (canonical) failed" && exit 2)
	@./fyaml testdata/ordering/input --mode canonical -o testdata/ordering/expected-canonical.yml --check && echo "✓ testdata/ordering (canonical)" || (echo "✗ testdata/ordering (canonical) failed" && exit 2)
	@./fyaml testdata/anchors/input --mode canonical -o testdata/anchors/expected-canonical.yml --check && echo "✓ testdata/anchors (canonical)" || (echo "✗ testdata/anchors (canonical) failed" && exit 2)
	@./fyaml testdata/includes/input --mode canonical -o testdata/includes/expected-canonical.yml --check && echo "✓ testdata/includes (canonical)" || (echo "✗ testdata/includes (canonical) failed" && exit 2)
	@./fyaml testdata/at-directories/input --mode canonical -o testdata/at-directories/expected-canonical.yml --check && echo "✓ testdata/at-directories (canonical)" || (echo "✗ testdata/at-directories (canonical) failed" && exit 2)
	@./fyaml testdata/binary/input --mode canonical -o testdata/binary/expected-canonical.yml --check && echo "✓ testdata/binary (canonical)" || (echo "✗ testdata/binary (canonical) failed" && exit 2)
	@./fyaml testdata/custom-tags/input --mode canonical -o testdata/custom-tags/expected-canonical.yml --check && echo "✓ testdata/custom-tags (canonical)" || (echo "✗ testdata/custom-tags (canonical) failed" && exit 2)
	@./fyaml testdata/values/input --mode canonical -o testdata/values/expected-canonical.yml --check && echo "✓ testdata/values (canonical)" || (echo "✗ testdata/values (canonical) failed" && exit 2)
	@./fyaml testdata/values/input --normalize-values -o testdata/values/expected-normalized.yml --check && echo "✓ testdata/values (normalized)" || (echo "✗ testdata/values (normalized) failed" && exit 2)

verify-testdata-preserve: build ## verify preserve mode testdata matches expected output
	@echo "Verifying preserve mode testdata..."
	@./fyaml testdata/simple/input --mode preserve -o testdata/simple/expected-preserve.yml --check && echo "✓ testdata/simple (preserve)" || (echo "✗ testdata/simple (preserve) failed" && exit 2)
	@./fyaml testdata/nested/input --mode preserve -o testdata/nested/expected-preserve.yml --check && echo "✓ testdata/nested (preserve)" || (echo "✗ testdata/nested (preserve) failed" && exit 2)
	@./fyaml testdata/at-root/input --mode preserve -o testdata/at-root/expected-preserve.yml --check && echo "✓ testdata/at-root (preserve)" || (echo "✗ testdata/at-root (preserve) failed" && exit 2)
	@./fyaml testdata/at-files/input --mode preserve -o testdata/at-files/expected-preserve.yml --check && echo "✓ testdata/at-files (preserve)" || (echo "✗ testdata/at-files (preserve) failed" && exit 2)
	@./fyaml testdata/ordering/input --mode preserve -o testdata/ordering/expected-preserve.yml --check && echo "✓ testdata/ordering (preserve)" || (echo "✗ testdata/ordering (preserve) failed" && exit 2)
	@./fyaml testdata/anchors/input --mode preserve -o testdata/anchors/expected-preserve.yml --check && echo "✓ testdata/anchors (preserve)" || (echo "✗ testdata/anchors (preserve) failed" && exit 2)
	@./fyaml testdata/includes/input --mode preserve -o testdata/includes/expected-preserve.yml --check && echo "✓ testdata/includes (preserve)" || (echo "✗ testdata/includes (preserve) failed" && exit 2)
	@./fyaml testdata/at-directories/input --mode preserve -o testdata/at-directories/expected-preserve.yml --check && echo "✓ testdata/at-directories (preserve)" || (echo "✗ testdata/at-directories (preserve) failed" && exit 2)
	@./fyaml testdata/binary/input --mode preserve -o testdata/binary/expected-preserve.yml --check && echo "✓ testdata/binary (preserve)" || (echo "✗ testdata/binary (preserve) failed" && exit 2)
	@./fyaml testdata/custom-tags/input --mode preserve -o testdata/custom-tags/expected-preserve.yml --check && echo "✓ testdata/custom-tags (preserve)" || (echo "✗ testdata/custom-tags (preserve) failed" && exit 2)
	@./fyaml testdata/values/input --mode preserve -o testdata/values/expected-preserve.yml --check && echo "✓ testdata/values (preserve)" || (echo "✗ testdata/values (preserve) failed" && exit 2)

format: ## format Markdown, YAML, JSON, and Dockerfiles with dprint
	@if command -v dprint >/dev/null 2>&1; then \
		dprint fmt; \
	else \
		echo "dprint not installed. Install with: curl -fsSL https://dprint.dev/install.sh | sh"; \
	fi

format-check: ## check formatting without modifying files
	@if command -v dprint >/dev/null 2>&1; then \
		dprint check; \
	else \
		echo "dprint not installed. Install with: curl -fsSL https://dprint.dev/install.sh | sh"; \
	fi

all: clean build test lint ## clean, build, test, and lint

hooks: $(venv) ## run pre-commit git hooks on all files
	@$(venv)/bin/pre-commit run --show-diff-on-failure --all-files

install-hooks: $(venv) ## install pre-commit git hooks for repo
	@$(venv)/bin/pre-commit install -f --install-hooks
	@$(venv)/bin/pre-commit autoupdate

uninstall-hooks: $(venv) ## uninstall pre-commit git hooks for repo
	@$(venv)/bin/pre-commit clean
	@$(venv)/bin/pre-commit uninstall

demo: ## regenerate demo GIFs (requires vhs, tree, git)
	@if command -v vhs >/dev/null 2>&1; then \
		echo "Generating docs/demo/demo.gif..."; \
		vhs docs/demo/demo.tape; \
		echo "Generating docs/demo/includes.gif..."; \
		vhs docs/demo/includes.tape; \
		echo "Generating docs/demo/diff.gif..."; \
		vhs docs/demo/diff.tape; \
		echo "✓ docs/demo/demo.gif"; \
		echo "✓ docs/demo/includes.gif"; \
		echo "✓ docs/demo/diff.gif"; \
	else \
		echo "vhs not installed. Install with: go install github.com/charmbracelet/vhs@latest"; \
		exit 1; \
	fi
