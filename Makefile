.PHONY: all build clean proto proto-tools test test-integration lint test-e2e test-e2e-service test-e2e-scenario test-e2e-security test-e2e-coverage e2e-cleanup \
	test-coverage-check setup-hooks \
	run-environment run-task run-audit run-plugin run-gateway run-saas-server build-saas-server test-saas db-migrate db-migrate-docker db-reset-docker \
	iam-migrate \
	help ui-install ui-dev ui-dev-saas dev-saas ui-build ui-preview ui-lint ui-test ui-e2e \
	docker-up docker-down docker-build-up docker-build-push docker-configs \
	k8s-build k8s-up k8s-down k8s-clean k8s-status k8s-logs k8s-apply-deps k8s-wait-deps k8s-apply-services \
	ui-api-client ui-api-client-clean \
	build-tools-image ensure-build-tools-image \
	cli-apiclient cli-build cli-build-all cli-install cli-clean

# 项目信息
PROJECT_NAME := bk-env-governance

# 版本信息：优先使用 git tag，否则使用 hash-时间戳
GIT_TAG := $(shell git describe --tags --exact-match 2>/dev/null)
GIT_HASH := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME := $(shell date -u '+%Y%m%d_%H%M%S')
GO_VERSION := $(shell go version | awk '{print $$3}')

# 版本号：优先使用环境变量 VERSION（可 make VERSION=x.y.z 或 export VERSION=x.y.z），否则 git tag，否则 时间戳-hash
ifndef VERSION
ifdef GIT_TAG
    VERSION := $(GIT_TAG)
else
    VERSION := $(BUILD_TIME)-$(GIT_HASH)
endif
endif

# Go 相关
GOPATH := $(shell go env GOPATH)
GOBIN := $(GOPATH)/bin
GO := go
GOFMT := gofmt
GOLINT := golangci-lint
GOLINT_VERSION ?= v2.11.4
GOLINT_BIN := $(GOBIN)/$(GOLINT)

# 用户输入仅通过调用方导出的环境传递给 recipe，避免 Make 展开后被 shell 二次解释。
export DOCKER_HOST

# 生成的 CLI API client 为自动产物，在质量门禁入口统一过滤
GENERATED_CLI_CLIENT_EXCLUDE_REGEX := /internal/apiclient

# 测试包列表（排除 e2e 与生成的 CLI API client，且只保留有测试文件的包）
TEST_PKG_EXCLUDE_REGEX := /tests/e2e|/tests/integration|$(GENERATED_CLI_CLIENT_EXCLUDE_REGEX)
TEST_PKGS := $(shell $(GO) list -f '{{if .TestGoFiles}}{{.ImportPath}}{{end}}' ./... | grep -Ev '$(TEST_PKG_EXCLUDE_REGEX)')

# lint 目录列表（golangci-lint 的 exclude-dirs 不会阻止整模块 typecheck，需在入口层过滤）
LINT_DIRS := $(shell $(GO) list -f '{{.Dir}}' ./... | grep -Ev '$(GENERATED_CLI_CLIENT_EXCLUDE_REGEX)')
# 严格规范检查已经扩展到全仓；保留单独变量是为了后续便于按需收窄或放宽范围。
STRICT_LINT_TARGETS := ./...

# 构建目录（版本化）
BUILD_DIR := ./build/$(VERSION)
CMD_DIR := ./cmd

# Docker BuildKit 控制
# DOCKER_BUILDKIT_CACHE=1 时使用 Dockerfile.buildkit（含 --mount=type=cache，需 Docker 18.09+ 且支持 BuildKit）
# 默认使用 Dockerfile（无缓存挂载，兼容旧版 Docker/CI 环境）
DOCKER_BUILDKIT_CACHE ?= 0
ifeq ($(DOCKER_BUILDKIT_CACHE),1)
export DOCKER_BUILDKIT := 1
export COMPOSE_DOCKER_CLI_BUILD := 1
DOCKERFILE_SUFFIX := .buildkit
else
DOCKERFILE_SUFFIX :=
endif

# Docker 相关目录
DOCKER_DIR := ./deploy/docker
DOCKER_CONFIGS_DIR := $(DOCKER_DIR)/configs
# docker-compose 所需的服务配置文件
DOCKER_CONFIG_FILES := gateway.yaml environment-server.yaml task-server.yaml audit-server.yaml plugin-server.yaml platform-plugin.yaml

# 服务列表
SERVICES := environment-server task-server audit-server plugin-server gateway platform-plugin

# UI 镜像
UI_IMAGE := ui

# 默认目标
all: proto build

#
# ==================== 构建相关 ====================
#

## build: 构建所有服务
build: $(SERVICES)
	@echo "==> Build complete: $(BUILD_DIR)"

$(SERVICES):
	@echo "==> Building $@..."
	@mkdir -p $(BUILD_DIR)
	./scripts/go-cgo-env.sh $(GO) build -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitHash=$(GIT_HASH)" \
		-o $(BUILD_DIR)/$@ $(CMD_DIR)/$@/.

## build-platform-plugin: 构建 Platform 插件
build-platform-plugin:
	@echo "==> Building platform-plugin..."
	@mkdir -p $(BUILD_DIR)
	./scripts/go-cgo-env.sh $(GO) build -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitHash=$(GIT_HASH)" \
		-o $(BUILD_DIR)/platform-plugin $(CMD_DIR)/platform-plugin

## build-saas-server: 构建 UI 专属后端（saas-server）
build-saas-server:
	@echo "==> Building saas-server..."
	@mkdir -p $(BUILD_DIR)
	./scripts/go-cgo-env.sh $(GO) build -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitHash=$(GIT_HASH)" \
		-o $(BUILD_DIR)/saas-server $(CMD_DIR)/saas-server/.

## test-saas: 运行 UI 专属后端（saas-server）单元测试
test-saas:
	@echo "==> Running saas-server tests..."
	$(GO) test -v -race -cover ./internal/saas/...

## build-plugins: 构建所有插件
build-plugins: $(PLUGINS)
	@echo "==> Plugins build complete: $(BUILD_DIR)"

$(PLUGINS):
	@echo "==> Building plugin $@..."
	@mkdir -p $(BUILD_DIR)
	./scripts/go-cgo-env.sh $(GO) build -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitHash=$(GIT_HASH)" \
		-o $(BUILD_DIR)/$@ $(CMD_DIR)/$@/main.go

## test-platform-plugin: 运行 Platform 插件测试
test-platform-plugin:
	@echo "==> Running platform-plugin tests..."
	$(GO) test -v -gcflags=all=-l -race -cover ./internal/platformplugin/...

## build-linux: 交叉编译为 Linux 平台
build-linux:
	@echo "==> Building for Linux..."
	@mkdir -p $(BUILD_DIR)/linux
	@for svc in $(SERVICES); do \
		echo "Building $$svc for linux/amd64..."; \
		GOOS=linux GOARCH=amd64 ./scripts/go-cgo-env.sh $(GO) build \
			-ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitHash=$(GIT_HASH)" \
			-o $(BUILD_DIR)/linux/$$svc $(CMD_DIR)/$$svc/.; \
	done
	@echo "==> Build complete: $(BUILD_DIR)/linux"

## clean: 清理构建产物
clean:
	@echo "==> Cleaning..."
	@rm -rf ./build

## clean-version: 清理当前版本的构建产物
clean-version:
	@echo "==> Cleaning $(BUILD_DIR)..."
	@rm -rf $(BUILD_DIR)

## version: 显示当前版本信息
version:
	@echo "Version:    $(VERSION)"
	@echo "Git Hash:   $(GIT_HASH)"
	@echo "Git Tag:    $(GIT_TAG)"
	@echo "Build Time: $(BUILD_TIME)"
	@echo "Go Version: $(GO_VERSION)"
	@echo "Build Dir:  $(BUILD_DIR)"

#
# ==================== Proto 相关 ====================
#

## ensure-build-tools-image: 确保构建工具 Docker 镜像存在，不存在则自动构建
ensure-build-tools-image:
	@if ! docker image inspect $(BUILD_TOOLS_IMAGE) > /dev/null 2>&1; then \
		echo "==> 构建工具镜像 $(BUILD_TOOLS_IMAGE) 不存在，正在构建..."; \
		$(MAKE) build-tools-image; \
	fi

# gen-all: 生成所有代码（通过 Docker 容器执行）
gen-all: ensure-build-tools-image proto openapi ui-api-client
	@echo "==> All code generated"

# gen-clean: 清理所有生成代码
gen-clean: proto-clean openapi-clean ui-api-client-clean cli-clean
	@echo "==> All generated code cleaned"

## proto-tools: 安装 proto 相关工具（本地安装，一般不需要，推荐使用 Docker 镜像）
proto-tools:
	@echo "==> Installing proto tools..."
	$(GO) install google.golang.org/protobuf/cmd/protoc-gen-go@v1.26.0
	$(GO) install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.0
	$(GO) install go-micro.dev/v5/cmd/protoc-gen-micro@v5.12.0
	$(GO) install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@v2.27.5
	@echo "==> Proto tools installed"

## proto: 生成 proto 代码（Go 后端，通过 Docker 容器执行）
proto: ensure-build-tools-image
	@echo "==> Generating proto code..."
	@./scripts/gen-proto.sh

## proto-clean: 清理生成的 proto 代码
proto-clean:
	@echo "==> Cleaning proto generated files..."
	@rm -f api/proto/*/*.pb.go api/proto/*/*_grpc.pb.go api/proto/*/*.pb.micro.go api/proto/*/*.pb.gw.go

## ui-api-client: 生成前端 API 客户端代码（通过 Docker 容器执行）
ui-api-client: ensure-build-tools-image
	@echo "==> Generating frontend API client code..."
	@./scripts/gen-api-client.sh

## ui-api-client-clean: 清理生成的前端 API 客户端代码
ui-api-client-clean:
	@echo "==> Cleaning frontend API client code..."
	@rm -rf frontend/src/api/*/

## openapi-tools: 安装 OpenAPI 生成工具（本地安装，一般不需要，推荐使用 Docker 镜像）
openapi-tools:
	@echo "==> Installing OpenAPI tools..."
	$(GO) install github.com/google/gnostic/cmd/protoc-gen-openapi@latest
	@echo "==> OpenAPI tools installed (Google gnostic protoc-gen-openapi)"
	
## openapi: 从 proto 生成 OpenAPI 3.0.1 规范（通过 Docker 容器执行）
openapi: ensure-build-tools-image
	@echo "==> Generating OpenAPI specification..."
	@./scripts/gen-openapi.sh

## openapi-clean: 清理生成的 OpenAPI 文件
openapi-clean:
	@echo "==> Cleaning OpenAPI generated files..."
	@rm -f api/proto/*/openapi.yaml

#
# ==================== 开发相关 ====================
#

## tidy: 整理依赖
tidy:
	@echo "==> Tidying modules..."
	$(GO) mod tidy

## fmt: 格式化代码
fmt:
	@echo "==> Formatting code..."
	$(GOFMT) -s -w .

## lint: 代码检查
lint:
	@echo "==> Running linter..."
	@if ! command -v $(GOLINT) > /dev/null 2>&1; then \
		echo "==> Installing $(GOLINT) $(GOLINT_VERSION)..."; \
		curl -sSfL https://golangci-lint.run/install.sh | sh -s -- -b $(GOBIN) $(GOLINT_VERSION); \
	fi
	@./scripts/go-cgo-env.sh $(GOLINT_BIN) run $(LINT_DIRS)
	@./scripts/go-cgo-env.sh $(GOLINT_BIN) run -c .golangci-strict.yml --enable-only revive,lll --tests=false $(STRICT_LINT_TARGETS)

## test: 运行测试
test:
	@echo "==> Running tests..."
	@mkdir -p build
	@GOTESTSUM_BIN="$$(command -v gotestsum 2>/dev/null || true)"; \
	if [ -n "$$GOTESTSUM_BIN" ]; then \
		./scripts/go-cgo-env.sh "$$GOTESTSUM_BIN" --format short --junitfile build/test-report.xml \
			-- -race -cover $(TEST_PKGS); \
	else \
		echo "==> gotestsum not found, attempting install..."; \
		if ./scripts/go-cgo-env.sh $(GO) install gotest.tools/gotestsum@latest; then \
			GOTESTSUM_BIN="$(GOBIN)/gotestsum"; \
			./scripts/go-cgo-env.sh "$$GOTESTSUM_BIN" --format short --junitfile build/test-report.xml \
				-- -race -cover $(TEST_PKGS); \
		else \
			echo "==> gotestsum unavailable, falling back to go test"; \
			for pkg in $(TEST_PKGS); do \
				echo "==> testing $$pkg"; \
				./scripts/go-cgo-env.sh $(GO) test -race -cover $$pkg || exit $$?; \
			done; \
		fi; \
	fi

## test-integration: 运行需要 Docker 的真实 MySQL 集成测试
test-integration: docker-host-detect
	@set --; \
	if [ -n "$$INTEGRATION_RUN" ]; then set -- -run "$$INTEGRATION_RUN"; fi; \
	DOCKER_HOST="$$DOCKER_HOST" TESTCONTAINERS_RYUK_DISABLED=true \
		./scripts/go-cgo-env.sh $(GO) test -tags=integration ./tests/integration/... "$$@"

## test-coverage: 生成测试覆盖率报告（不含 -race，覆盖率与竞态检测分开运行）
test-coverage:
	@echo "==> Running tests with coverage..."
	@mkdir -p $(BUILD_DIR)
	@if ! command -v gotestsum > /dev/null; then \
		echo "==> Installing gotestsum..."; \
		$(GO) install gotest.tools/gotestsum@latest; \
	fi
	@gotestsum --format testdox --junitfile $(BUILD_DIR)/test-report.xml \
		-- -gcflags=all=-l -coverprofile=$(BUILD_DIR)/coverage.out $(TEST_PKGS)
	$(GO) tool cover -html=$(BUILD_DIR)/coverage.out -o $(BUILD_DIR)/coverage.html
	@echo "Coverage report: $(BUILD_DIR)/coverage.html"

## test-coverage-check: 检查核心服务覆盖率是否达标（internal/ ≥80%）
test-coverage-check: test-coverage
	@echo "==> Checking coverage threshold (internal/ packages)..."
	@TOTAL=$$($(GO) tool cover -func=$(BUILD_DIR)/coverage.out | grep total | awk '{print $$3}' | tr -d '%'); \
	echo "Total coverage (all packages): $${TOTAL}%"; \
	CORE=$$($(GO) tool cover -func=$(BUILD_DIR)/coverage.out \
		| grep '^github.com/Tencent/bk-env-governance/internal/' \
		| awk '{sum+=$$3; n++} END {if(n>0) printf "%.1f", sum/n; else print "0"}'); \
	echo "Core services coverage (internal/): $${CORE}%"; \
	if [ $$(echo "$${CORE} < 80.0" | bc -l) -eq 1 ]; then \
		echo "FAIL: Core coverage $${CORE}% is below 80% threshold"; \
		exit 1; \
	else \
		echo "PASS: Core coverage $${CORE}% meets 80% threshold"; \
	fi

## setup-hooks: 安装 Git hooks（兼容 worktree）
setup-hooks:
	@echo "==> Installing Git hooks..."
	@chmod +x scripts/pre-push 2>/dev/null || true
	@HOOKS_DIR=$$(git rev-parse --git-common-dir)/hooks; \
	mkdir -p "$$HOOKS_DIR"; \
	SCRIPT_ABS=$$(cd "$$PWD" && realpath scripts/pre-push); \
	rm -f "$$HOOKS_DIR/pre-commit"; \
	ln -sf "$$SCRIPT_ABS" "$$HOOKS_DIR/pre-push"; \
	echo "==> Git hooks installed → $$HOOKS_DIR/pre-push"

# 自动检测 Docker host
docker-host-detect:
ifndef DOCKER_HOST
	$(eval DOCKER_HOST := $(shell docker context inspect --format '{{.Endpoints.docker.Host}}' 2>/dev/null || echo ""))
endif
ifeq ($(DOCKER_HOST),)
	$(eval DOCKER_HOST := $(shell \
		if [ -S /var/run/docker.sock ]; then echo "unix:///var/run/docker.sock"; \
		elif [ -S $(HOME)/.colima/default/docker.sock ]; then echo "unix://$(HOME)/.colima/default/docker.sock"; \
		elif [ -S $(HOME)/.docker/run/docker.sock ]; then echo "unix://$(HOME)/.docker/run/docker.sock"; \
		fi))
endif
	@if [ -z "$(DOCKER_HOST)" ]; then echo "Error: Docker host not found. Is Docker running?" && exit 1; fi
	@echo "==> Using Docker host: $(DOCKER_HOST)"

# E2E_LABEL_FILTER: 必填，传给 ginkgo --label-filter，例如 E2E_LABEL_FILTER='service:space && !type:dbm'
E2E_LABEL_FILTER ?=
E2E_SUPPORT_PKGS := ./tests/e2e ./tests/e2e/setup ./tests/e2e/fixtures ./tests/e2e/support/...
E2E_SPECS_DIR := ./tests/e2e/specs
E2E_REPORT_PROFILE ?= $(SERVICE)
E2E_REPORT_DIR := ./build/e2e/$(E2E_REPORT_PROFILE)

# profile|精确 label|reportcheck 阈值。profile 只选择报告目录和门禁，不代替 label。
# component-hooks|service:component && story:136765505-cli-hooks|--exact-registered 10 --exact-executed 10 --exact-passed 10 --max-failed 0 --max-skipped 0
# environment-hooks|service:environment && story:136765505-existing-hooks|--exact-registered 16 --exact-executed 16 --exact-passed 16 --max-failed 0 --max-skipped 0
# production-readonly|service:component && story:136765505-production-readonly|--exact-registered 6 --exact-executed 6 --exact-passed 6 --max-failed 0 --max-skipped 0
# old-stack-readonly|service:component && story:136765505-production-readonly|--exact-registered 6 --exact-executed 6 --exact-passed 6 --max-failed 0 --max-skipped 0
# shadow-write|service:component && story:136765505-shadow-write|--exact-registered 12 --exact-executed 12 --exact-passed 12 --max-failed 0 --max-skipped 0

## test-e2e: 运行后端 E2E 测试（可选 E2E_LABEL_FILTER=表达式 只跑匹配 label）
test-e2e: e2e-cleanup docker-host-detect
	@echo "==> Running E2E tests...$(if $(strip $(E2E_LABEL_FILTER)), (labels=$(E2E_LABEL_FILTER)),)"
	DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) test -v $(E2E_SUPPORT_PKGS); \
	EXIT_CODE=$$?; \
	if [ $$EXIT_CODE -eq 0 ]; then \
		if [ -n "$(E2E_LABEL_FILTER)" ]; then \
			DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) run github.com/onsi/ginkgo/v2/ginkgo -v --procs=1 --timeout=30m --label-filter="$(E2E_LABEL_FILTER)" $(E2E_SPECS_DIR); \
		else \
			DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) run github.com/onsi/ginkgo/v2/ginkgo -v --procs=1 --timeout=30m $(E2E_SPECS_DIR); \
		fi; \
		EXIT_CODE=$$?; \
	fi; \
	docker rm -f e2e-mysql e2e-etcd 2>/dev/null || true; \
	exit $$EXIT_CODE

## test-e2e-service: 运行指定服务的 E2E 测试（必须显式传 E2E_LABEL_FILTER）
test-e2e-service: e2e-cleanup docker-host-detect
	@echo "==> Running E2E tests for service: $(SERVICE)"
	@if [ -z "$(SERVICE)" ]; then echo "Error: SERVICE is required" && exit 1; fi
	@if [ -z "$(E2E_LABEL_FILTER)" ]; then echo "Error: E2E_LABEL_FILTER is required" && exit 1; fi
	@PROFILE_LABEL=""; REPORT_ARGS=""; \
	case "$(E2E_REPORT_PROFILE)" in \
		component-hooks) \
			PROFILE_LABEL='service:component && story:136765505-cli-hooks'; \
			REPORT_ARGS='--exact-registered 10 --exact-executed 10 --exact-passed 10 --max-failed 0 --max-skipped 0' ;; \
		environment-hooks) \
			PROFILE_LABEL='service:environment && story:136765505-existing-hooks'; \
			REPORT_ARGS='--exact-registered 16 --exact-executed 16 --exact-passed 16 --max-failed 0 --max-skipped 0' ;; \
		production-readonly) \
			PROFILE_LABEL='service:component && story:136765505-production-readonly'; \
			REPORT_ARGS='--exact-registered 6 --exact-executed 6 --exact-passed 6 --max-failed 0 --max-skipped 0' ;; \
		old-stack-readonly) \
			PROFILE_LABEL='service:component && story:136765505-production-readonly'; \
			REPORT_ARGS='--exact-registered 6 --exact-executed 6 --exact-passed 6 --max-failed 0 --max-skipped 0' ;; \
		shadow-write) \
			PROFILE_LABEL='service:component && story:136765505-shadow-write'; \
			REPORT_ARGS='--exact-registered 12 --exact-executed 12 --exact-passed 12 --max-failed 0 --max-skipped 0' ;; \
	esac; \
	if [ -n "$$PROFILE_LABEL" ] && [ "$(E2E_LABEL_FILTER)" != "$$PROFILE_LABEL" ]; then \
		echo "Error: profile $(E2E_REPORT_PROFILE) requires exact label '$$PROFILE_LABEL'" >&2; \
		exit 2; \
	fi; \
	DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) test -v $(E2E_SUPPORT_PKGS); \
	SUPPORT_EXIT=$$?; \
	if [ $$SUPPORT_EXIT -ne 0 ]; then \
		docker rm -f e2e-mysql e2e-etcd 2>/dev/null || true; \
		exit $$SUPPORT_EXIT; \
	fi; \
	mkdir -p "$(E2E_REPORT_DIR)"; \
	DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true \
		./scripts/go-cgo-env.sh $(GO) run github.com/onsi/ginkgo/v2/ginkgo -v --procs=1 --timeout=30m \
		--label-filter="$(E2E_LABEL_FILTER)" --output-dir=$(E2E_REPORT_DIR) \
		--json-report=report.json --junit-report=report.xml $(E2E_SPECS_DIR); \
	GINKGO_EXIT=$$?; \
	./scripts/go-cgo-env.sh $(GO) run ./tests/e2e/support/reportcheck \
		--json "$(E2E_REPORT_DIR)/report.json" --junit "$(E2E_REPORT_DIR)/report.xml" $$REPORT_ARGS; \
	REPORT_EXIT=$$?; \
	docker rm -f e2e-mysql e2e-etcd 2>/dev/null || true; \
	if [ $$GINKGO_EXIT -ne 0 ]; then exit $$GINKGO_EXIT; fi; \
	exit $$REPORT_EXIT

## test-e2e-scenario: 运行场景 E2E 测试
test-e2e-scenario: e2e-cleanup docker-host-detect
	@echo "==> Running scenario E2E tests..."
	DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) test -v $(E2E_SUPPORT_PKGS); \
	EXIT_CODE=$$?; \
	if [ $$EXIT_CODE -eq 0 ]; then \
		DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) run github.com/onsi/ginkgo/v2/ginkgo -v --procs=1 --timeout=30m --label-filter="type:scenario" $(E2E_SPECS_DIR); \
		EXIT_CODE=$$?; \
	fi; \
	docker rm -f e2e-mysql e2e-etcd 2>/dev/null || true; \
	exit $$EXIT_CODE

## test-e2e-security: 运行安全 E2E 测试
test-e2e-security: e2e-cleanup docker-host-detect
	@echo "==> Running security E2E tests..."
	DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) test -v $(E2E_SUPPORT_PKGS); \
	EXIT_CODE=$$?; \
	if [ $$EXIT_CODE -eq 0 ]; then \
		DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) run github.com/onsi/ginkgo/v2/ginkgo -v --procs=1 --timeout=30m --label-filter="type:security" $(E2E_SPECS_DIR); \
		EXIT_CODE=$$?; \
	fi; \
	docker rm -f e2e-mysql e2e-etcd 2>/dev/null || true; \
	exit $$EXIT_CODE

## test-e2e-coverage: 生成 E2E 覆盖率报告
test-e2e-coverage: docker-host-detect
	@echo "==> Running E2E tests with coverage..."
	@mkdir -p $(BUILD_DIR)
	DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) test -coverprofile=$(BUILD_DIR)/coverage-e2e.out $(E2E_SUPPORT_PKGS); \
	EXIT_CODE=$$?; \
	if [ $$EXIT_CODE -eq 0 ]; then \
		DOCKER_HOST=$(DOCKER_HOST) E2E_BASE_URL=$(E2E_BASE_URL) TESTCONTAINERS_RYUK_DISABLED=true ./scripts/go-cgo-env.sh $(GO) run github.com/onsi/ginkgo/v2/ginkgo -v --procs=1 --timeout=30m --cover --coverprofile=$(BUILD_DIR)/coverage-e2e-specs.out $(E2E_SPECS_DIR); \
		EXIT_CODE=$$?; \
	fi; \
	if [ -f $(BUILD_DIR)/coverage-e2e.out ]; then \
		$(GO) tool cover -html=$(BUILD_DIR)/coverage-e2e.out -o $(BUILD_DIR)/coverage-e2e.html; \
	fi; \
	docker rm -f e2e-mysql e2e-etcd 2>/dev/null || true; \
	exit $$EXIT_CODE

## e2e-cleanup: 清理 E2E 测试容器
e2e-cleanup:
	@echo "==> Cleaning up E2E test containers..."
	@docker rm -f e2e-mysql e2e-etcd 2>/dev/null || true
	@echo "==> E2E containers cleaned up"

#
# ==================== 运行服务 ====================
#

## run-environment: 运行 environment-server
run-environment:
	@echo "==> Running environment-server..."
	./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/environment-server/main.go

## run-task: 运行 task-server
run-task:
	@echo "==> Running task-server..."
	./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/task-server/main.go

## run-audit: 运行 audit-server
run-audit:
	@echo "==> Running audit-server..."
	./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/audit-server/main.go

## run-plugin: 运行 plugin-server
run-plugin:
	@echo "==> Running plugin-server..."
	./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/plugin-server/main.go

## run-gateway: 运行 gateway
run-gateway:
	@echo "==> Running gateway..."
	./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/gateway/.

## run-saas-server: 运行 UI 专属后端（saas-server）
run-saas-server:
	@echo "==> Running saas-server (-> $(SAAS_BKENV_ENDPOINT))..."
	SAAS_BKENV_ENDPOINT="$(SAAS_BKENV_ENDPOINT)" ./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/saas-server/. -config configs/saas-server.yaml

## db-migrate: 数据库迁移（初始化所有表结构，包括 FastFlow）
db-migrate:
	@echo "==> Running database migration..."
	./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/migrate -config configs/environment-server.yaml

## iam-migrate: 将本平台 IAM 系统模型迁移到权限中心（provider_host 来自配置；版本记在 iam_schema_migrations）
iam-migrate:
	@echo "==> Migrating IAM system..."
	./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/iam-migrate -config configs/environment-server.yaml

## db-migrate-docker: 在 Docker 中执行数据库迁移
db-migrate-docker:
	@echo "==> Running database migration in Docker..."
	cd $(DOCKER_DIR) && docker compose exec environment-server \
		/app/migrate -config /app/configs/environment-server.yaml

## db-reset-docker: 重置 Docker 数据库（DROP + CREATE + migrate），用于 E2E 测试前清空数据
db-reset-docker:
	@echo "==> Resetting database in Docker..."
	cd $(DOCKER_DIR) && docker compose exec -T mysql \
		mysql -u root -pbk_env_governance -e \
		"DROP DATABASE IF EXISTS bk_env_governance; CREATE DATABASE bk_env_governance CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
	@echo "==> Running database migration..."
	cd $(DOCKER_DIR) && docker compose exec -T environment-server \
		/app/migrate -config /app/configs/environment-server.yaml
	@echo "==> Database reset complete!"

#
# ==================== 前端相关 ====================
#

FRONTEND_DIR := ./frontend
LOCAL_SAAS_BKENV_ENDPOINT := $(shell if [ -f .env.local ]; then sed -n 's/^SAAS_BKENV_ENDPOINT=//p' .env.local | tail -n 1; fi)
SAAS_DEV_PORT ?= 3001
SAAS_BKENV_ENDPOINT ?= $(if $(LOCAL_SAAS_BKENV_ENDPOINT),$(LOCAL_SAAS_BKENV_ENDPOINT),http://127.0.0.1:8080)

## ui-install: 安装前端依赖
ui-install:
	@echo "==> Installing frontend dependencies..."
	cd $(FRONTEND_DIR) && pnpm install

## ui-dev: 运行前端开发服务器（默认直连配置中的 bkenv 网关）
ui-dev:
	@echo "==> Starting frontend dev server..."
	cd $(FRONTEND_DIR) && pnpm run dev

## ui-dev-saas: 运行前端开发服务器并将 /api 与 /saas-api 全部代理至本地 saas-server
ui-dev-saas:
	@echo "==> Starting frontend dev server via saas-server (http://127.0.0.1:$(SAAS_DEV_PORT))..."
	cd $(FRONTEND_DIR) && \
		VITE_API_TARGET="http://127.0.0.1:$(SAAS_DEV_PORT)" \
		VITE_SAAS_API_TARGET="http://127.0.0.1:$(SAAS_DEV_PORT)" \
		pnpm run dev

## dev-saas: 一键启动本地 SaaS 联调（saas-server + Vite，Ctrl+C 自动同时退出）
dev-saas:
	@echo "==> Building saas-server for local dev..."
	@mkdir -p ./build/dev
	@./scripts/go-cgo-env.sh $(GO) build -o ./build/dev/saas-server $(CMD_DIR)/saas-server/.
	@echo "==> Starting saas-server (port $(SAAS_DEV_PORT) -> $(SAAS_BKENV_ENDPOINT)) + Vite..."
	@set -e; \
		PORT="$(SAAS_DEV_PORT)" \
		SAAS_BKENV_ENDPOINT="$(SAAS_BKENV_ENDPOINT)" \
		SAAS_LOG_FORMAT="$${SAAS_LOG_FORMAT:-console}" \
		./build/dev/saas-server -config configs/saas-server.yaml & \
		SAAS_PID=$$!; \
		trap 'kill $$SAAS_PID 2>/dev/null || true; wait $$SAAS_PID 2>/dev/null || true' EXIT INT TERM; \
		for i in $$(seq 1 30); do \
			if curl -sf "http://127.0.0.1:$(SAAS_DEV_PORT)/healthz" >/dev/null 2>&1; then \
				break; \
			fi; \
			if ! kill -0 $$SAAS_PID 2>/dev/null; then \
				echo "Error: saas-server exited unexpectedly"; \
				exit 1; \
			fi; \
			sleep 0.2; \
		done; \
		cd $(FRONTEND_DIR) && \
			VITE_API_TARGET="http://127.0.0.1:$(SAAS_DEV_PORT)" \
			VITE_SAAS_API_TARGET="http://127.0.0.1:$(SAAS_DEV_PORT)" \
			pnpm run dev

## ui-build: 编译前端生产版本
ui-build:
	@echo "==> Building frontend for production..."
	cd $(FRONTEND_DIR) && pnpm run build

## ui-preview: 预览前端生产版本
ui-preview:
	@echo "==> Previewing frontend production build..."
	cd $(FRONTEND_DIR) && pnpm run preview

## ui-lint: 前端代码检查
ui-lint:
	@echo "==> Running frontend linter..."
	cd $(FRONTEND_DIR) && pnpm run lint

## ui-test: 运行前端测试
ui-test:
	@echo "==> Running frontend tests..."
	cd $(FRONTEND_DIR) && pnpm run test

## ui-e2e: 构建启动后端 + 重置数据库 + 运行前端 E2E BDD 测试
ui-e2e: docker-build-up db-reset-docker db-migrate-docker
	@echo "==> Running frontend E2E BDD tests..."
	cd $(FRONTEND_DIR) && pnpm run e2e

#
# ==================== CLI 工具 ====================
#

# Pin oapi-codegen to keep generated client headers/diffs stable across machines.
OAPI_CODEGEN_VERSION ?= v2.6.0

# 默认可生成的全部服务；可通过 SERVICES=... 按需指定（空格分隔）
CLI_APICLIENT_ALL_SERVICES := space environment component member variable credential task plugin audit dependency
SERVICES ?= $(CLI_APICLIENT_ALL_SERVICES)

## cli-apiclient: 从 OpenAPI spec 生成 CLI HTTP 客户端代码
##   全量: make cli-apiclient
##   按服务: make cli-apiclient SERVICES=component
##   多服务: make cli-apiclient SERVICES="component dependency"
cli-apiclient:
	@echo "==> Generating CLI API client from OpenAPI specs (oapi-codegen $(OAPI_CODEGEN_VERSION))..."
	@command -v oapi-codegen >/dev/null 2>&1 || { \
		echo "Error: oapi-codegen not found in PATH. Install with:"; \
		echo "  go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(OAPI_CODEGEN_VERSION)"; \
		exit 1; \
	}
	@ver=$$(oapi-codegen --version 2>/dev/null | awk 'NF{print $$NF}' | tail -n1); \
	if [ "$$ver" != "$(OAPI_CODEGEN_VERSION)" ]; then \
		echo "Error: oapi-codegen version is '$$ver', expected $(OAPI_CODEGEN_VERSION)."; \
		echo "  Install with: go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(OAPI_CODEGEN_VERSION)"; \
		exit 1; \
	fi
	@set -e; \
	svcs="$(SERVICES)"; \
	if [ -z "$$svcs" ]; then \
		echo "Error: SERVICES is empty. Allowed: $(CLI_APICLIENT_ALL_SERVICES)"; \
		exit 1; \
	fi; \
	echo "==> Services: $$svcs"; \
	for svc in $$svcs; do \
		case " $(CLI_APICLIENT_ALL_SERVICES) " in \
			*" $$svc "*) ;; \
			*) \
				echo "Error: unknown service '$$svc'. Allowed: $(CLI_APICLIENT_ALL_SERVICES)"; \
				exit 1; \
				;; \
		esac; \
		if [ ! -f api/proto/$$svc/openapi.yaml ]; then \
			echo "Error: missing OpenAPI spec: api/proto/$$svc/openapi.yaml"; \
			exit 1; \
		fi; \
		mkdir -p internal/apiclient/$$svc; \
		oapi-codegen -generate types,client \
			-package $$svc \
			-o internal/apiclient/$$svc/$${svc}_client.go \
			api/proto/$$svc/openapi.yaml; \
		echo "  ✓ $$svc"; \
	done
	@echo "==> CLI API client generated"

## cli-build: 构建当前平台的 bkenv CLI 工具
cli-build:
	@echo "==> Building bkenv CLI..."
	@mkdir -p $(BUILD_DIR)
	$(GO) build -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitHash=$(GIT_HASH)" \
		-o $(BUILD_DIR)/bkenv $(CMD_DIR)/bkenv/.
	@echo "==> bkenv built: $(BUILD_DIR)/bkenv"

# 多平台 CLI 目标：产物命名 bkenv-<os>-<arch>，与 bkrepo 发布路径约定一致
CLI_PLATFORMS ?= darwin/amd64 darwin/arm64 linux/amd64 linux/arm64

## cli-build-all: 交叉编译多平台 bkenv（darwin/linux × amd64/arm64）
##   产物: build/$(VERSION)/bkenv-<os>-<arch>
cli-build-all:
	@echo "==> Building bkenv CLI for platforms: $(CLI_PLATFORMS)"
	@mkdir -p $(BUILD_DIR)
	@set -e; \
	for pair in $(CLI_PLATFORMS); do \
		os=$${pair%/*}; \
		arch=$${pair#*/}; \
		out="$(BUILD_DIR)/bkenv-$${os}-$${arch}"; \
		echo "  -> $${out}"; \
		CGO_ENABLED=0 GOOS=$${os} GOARCH=$${arch} $(GO) build \
			-ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitHash=$(GIT_HASH)" \
			-o $${out} $(CMD_DIR)/bkenv/.; \
	done
	@echo "==> Multi-platform bkenv built: $(BUILD_DIR)/bkenv-*"
	@ls -lh $(BUILD_DIR)/bkenv-*

## cli-install: 安装 bkenv 到 GOBIN
cli-install:
	@echo "==> Installing bkenv..."
	$(GO) install -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.GitHash=$(GIT_HASH)" \
		$(CMD_DIR)/bkenv/.
	@echo "==> bkenv installed to $(GOBIN)/bkenv"

## cli-clean: 清理生成的 CLI API 客户端代码
cli-clean:
	@echo "==> Cleaning generated CLI API client code..."
	@rm -rf internal/apiclient/*/

#
# ==================== Docker 相关 ====================
#

# Docker 镜像仓库
DOCKER_REGISTRY ?= 
DOCKER_IMAGE_PREFIX ?= bkenv

# 构建工具镜像
BUILD_TOOLS_IMAGE ?= $(DOCKER_IMAGE_PREFIX)/build-tools:latest

## docker-build: 构建所有 Docker 镜像
docker-build:
	@echo "==> Building Docker images with tag: $(VERSION)..."
	@echo "==> Dockerfile mode: $(if $(filter 1,$(DOCKER_BUILDKIT_CACHE)),BuildKit cache (Dockerfile.buildkit),standard (Dockerfile))"
	@for svc in $(SERVICES); do \
		echo "Building docker image for $$svc..."; \
		docker build -t $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$$svc:$(VERSION) \
			-f $(DOCKER_DIR)/$$svc/Dockerfile$(DOCKERFILE_SUFFIX) .; \
	done
	@echo "Building docker image for $(UI_IMAGE)..."
	@docker build -t $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$(UI_IMAGE):$(VERSION) \
		-f $(DOCKER_DIR)/$(UI_IMAGE)/Dockerfile .
	@echo "==> Docker images built with tag: $(VERSION)"

## docker-build-%: 构建单个服务的 Docker 镜像
docker-build-%:
	@echo "==> Building Docker image for $* with tag: $(VERSION)..."
	@docker build -t $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$*:$(VERSION) \
		-f $(DOCKER_DIR)/$*/Dockerfile$(DOCKERFILE_SUFFIX) .

## docker-tag-latest: 将当前版本标记为 latest
docker-tag-latest:
	@echo "==> Tagging images as latest..."
	@for svc in $(SERVICES); do \
		docker tag $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$$svc:$(VERSION) $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$$svc:latest; \
	done
	@docker tag $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$(UI_IMAGE):$(VERSION) $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$(UI_IMAGE):latest

## docker-build-push: 构建并推送所有 Docker 镜像（一步完成）
docker-build-push: docker-build docker-push
	@echo "==> All Docker images built and pushed to $(DOCKER_REGISTRY) with tag: $(VERSION)"

## docker-push: 推送所有 Docker 镜像
docker-push:
	@if [ -z "$(DOCKER_REGISTRY)" ]; then \
		echo "Error: DOCKER_REGISTRY is not set"; \
		exit 1; \
	fi
	@echo "==> Pushing Docker images to $(DOCKER_REGISTRY) with tag: $(VERSION)..."
	@for svc in $(SERVICES); do \
		echo "Pushing $$svc..."; \
		docker push $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$$svc:$(VERSION); \
	done
	@echo "Pushing $(UI_IMAGE)..."
	@docker push $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$(UI_IMAGE):$(VERSION)

## docker-push-%: 推送单个服务的 Docker 镜像
docker-push-%:
	@if [ -z "$(DOCKER_REGISTRY)" ]; then \
		echo "Error: DOCKER_REGISTRY is not set"; \
		exit 1; \
	fi
	@echo "==> Pushing Docker image for $* to $(DOCKER_REGISTRY) with tag: $(VERSION)..."
	docker push $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$*:$(VERSION)

## docker-clean: 清理本地 Docker 镜像
docker-clean:
	@echo "==> Cleaning Docker images with tag: $(VERSION)..."
	@for svc in $(SERVICES); do \
		docker rmi $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$$svc:$(VERSION) 2>/dev/null || true; \
	done
	@docker rmi $(DOCKER_REGISTRY)/$(DOCKER_IMAGE_PREFIX)-$(UI_IMAGE):$(VERSION) 2>/dev/null || true;

## docker-list: 列出所有本地构建的镜像
docker-list:
	@echo "==> Listing Docker images for $(PROJECT_NAME)..."
	@docker images | grep $(DOCKER_IMAGE_PREFIX)- || echo "No images found"

## docker-configs: 若 deploy/docker/configs 缺少服务配置，则从 configs/ 拷贝
docker-configs:
	@mkdir -p $(DOCKER_CONFIGS_DIR)
	@for cfg in $(DOCKER_CONFIG_FILES); do \
		dst="$(DOCKER_CONFIGS_DIR)/$$cfg"; \
		src="configs/$$cfg"; \
		if [ ! -f "$$dst" ] && [ -f "$$src" ]; then \
			echo "==> 拷贝 $$cfg 到 deploy/docker/configs"; \
			cp "$$src" "$$dst"; \
		fi; \
	done
	@echo "==> 配置文件检查完成"

## docker-up: 使用 docker-compose 启动所有服务
docker-up: docker-configs
	@echo "==> Starting docker-compose stack..."
	cd $(DOCKER_DIR) && docker compose up -d

## docker-down: 停止 docker-compose 服务
docker-down:
	@echo "==> Stopping docker-compose stack..."
	cd $(DOCKER_DIR) && docker compose down

## docker-build-up: 构建并启动 docker-compose 服务（并行，需要较多内存）
docker-build-up: docker-configs
	@echo "==> Building and starting docker-compose stack..."
	cd $(DOCKER_DIR) && docker compose up -d --build

#
# ==================== 构建工具镜像 ====================
#

## build-tools-image: 构建开发工具 Docker 镜像（含 protoc v33.5、Go 插件、Node.js 等）
build-tools-image:
	@echo "==> Building build-tools image: $(BUILD_TOOLS_IMAGE)..."
	docker build -t $(BUILD_TOOLS_IMAGE) -f $(DOCKER_DIR)/build-tools/Dockerfile .

#
# ==================== Kubernetes 相关 ====================
#

# K8s 相关目录和配置
K8S_DIR := ./deploy/k8s
K8S_NAMESPACE := bk-env-governance

## k8s-build: 构建所有服务的 Docker 镜像（用于 K8s 部署）
k8s-build:
	@echo "==> Building Docker images for K8s deployment..."
	@for svc in $(SERVICES); do \
		echo "Building docker image for $$svc..."; \
		docker build -t $(DOCKER_IMAGE_PREFIX)/$$svc:latest \
			-f $(DOCKER_DIR)/$$svc/Dockerfile$(DOCKERFILE_SUFFIX) .; \
	done
	@echo "==> Docker images built with tag: latest"

## k8s-apply-deps: 部署 namespace + configmap + mysql + etcd
k8s-apply-deps:
	@echo "==> Applying K8s dependencies..."
	kubectl apply -f $(K8S_DIR)/namespace.yaml
	kubectl apply -f $(K8S_DIR)/configmap.yaml
	kubectl apply -f $(K8S_DIR)/mysql/pvc.yaml
	kubectl apply -f $(K8S_DIR)/mysql/service.yaml
	kubectl apply -f $(K8S_DIR)/mysql/statefulset.yaml
	kubectl apply -f $(K8S_DIR)/etcd/pvc.yaml
	kubectl apply -f $(K8S_DIR)/etcd/service.yaml
	kubectl apply -f $(K8S_DIR)/etcd/statefulset.yaml
	@echo "==> Dependencies applied"

## k8s-wait-deps: 等待 MySQL 和 etcd 就绪
k8s-wait-deps:
	@echo "==> Waiting for MySQL to be ready..."
	kubectl wait --for=condition=ready pod -l app.kubernetes.io/name=mysql -n $(K8S_NAMESPACE) --timeout=300s
	@echo "==> Waiting for etcd to be ready..."
	kubectl wait --for=condition=ready pod -l app.kubernetes.io/name=etcd -n $(K8S_NAMESPACE) --timeout=300s
	@echo "==> Dependencies are ready"

## k8s-apply-services: 部署所有微服务
k8s-apply-services:
	@echo "==> Applying K8s services..."
	@for svc in $(SERVICES); do \
		echo "Applying $$svc..."; \
		kubectl apply -f $(K8S_DIR)/$$svc/service.yaml; \
		kubectl apply -f $(K8S_DIR)/$$svc/deployment.yaml; \
	done
	@echo "==> Services applied"

## k8s-up: 一键构建并部署所有服务到 K8s
k8s-up: k8s-build k8s-apply-deps k8s-wait-deps k8s-apply-services
	@echo "==> All services deployed to K8s!"
	@echo "==> Gateway accessible at: http://localhost:30080"
	@echo "==> Run 'make k8s-status' to check service status"

## k8s-down: 删除所有 K8s 资源（保留 PVC）
k8s-down:
	@echo "==> Removing K8s resources (keeping PVC)..."
	@for svc in $(SERVICES); do \
		kubectl delete -f $(K8S_DIR)/$$svc/deployment.yaml --ignore-not-found=true; \
		kubectl delete -f $(K8S_DIR)/$$svc/service.yaml --ignore-not-found=true; \
	done
	kubectl delete -f $(K8S_DIR)/etcd/statefulset.yaml --ignore-not-found=true
	kubectl delete -f $(K8S_DIR)/etcd/service.yaml --ignore-not-found=true
	kubectl delete -f $(K8S_DIR)/mysql/statefulset.yaml --ignore-not-found=true
	kubectl delete -f $(K8S_DIR)/mysql/service.yaml --ignore-not-found=true
	kubectl delete -f $(K8S_DIR)/configmap.yaml --ignore-not-found=true
	@echo "==> K8s resources removed (PVC preserved)"

## k8s-clean: 删除所有 K8s 资源（包括 PVC 和 namespace）
k8s-clean: k8s-down
	@echo "==> Removing PVC and namespace..."
	kubectl delete -f $(K8S_DIR)/etcd/pvc.yaml --ignore-not-found=true
	kubectl delete -f $(K8S_DIR)/mysql/pvc.yaml --ignore-not-found=true
	kubectl delete -f $(K8S_DIR)/namespace.yaml --ignore-not-found=true
	@echo "==> All K8s resources cleaned up"

## k8s-status: 显示所有服务的运行状态
k8s-status:
	@echo "==> K8s Namespace: $(K8S_NAMESPACE)"
	@echo ""
	@echo "==> Pods:"
	@kubectl get pods -n $(K8S_NAMESPACE) -o wide 2>/dev/null || echo "Namespace not found"
	@echo ""
	@echo "==> Services:"
	@kubectl get services -n $(K8S_NAMESPACE) 2>/dev/null || echo "Namespace not found"
	@echo ""
	@echo "==> PVC:"
	@kubectl get pvc -n $(K8S_NAMESPACE) 2>/dev/null || echo "Namespace not found"

## k8s-logs: 查看指定服务的日志（SERVICE=gateway）
k8s-logs:
ifndef SERVICE
	@echo "Error: SERVICE is not set. Usage: make k8s-logs SERVICE=gateway"
	@exit 1
endif
	@echo "==> Logs for $(SERVICE)..."
	kubectl logs -f -n $(K8S_NAMESPACE) -l app.kubernetes.io/name=$(SERVICE) --tail=100

## k8s-rebuild-%: 重建并部署单个服务
k8s-rebuild-%:
	@echo "==> Rebuilding $*..."
	docker build -t $(DOCKER_IMAGE_PREFIX)/$*:latest -f $(DOCKER_DIR)/$*/Dockerfile$(DOCKERFILE_SUFFIX) .
	kubectl rollout restart deployment/$* -n $(K8S_NAMESPACE)
	@echo "==> $* rebuilt and restarted"

#
# ==================== 帮助信息 ====================
#

## help: 显示帮助信息
help:
	@echo ""
	@echo "$(PROJECT_NAME) Makefile"
	@echo ""
	@echo "当前版本: $(VERSION)"
	@echo "构建目录: $(BUILD_DIR)"
	@echo ""
	@echo "Usage: make [target]"
	@echo ""
	@echo "构建目标:"
	@echo "  all              构建 proto 和所有服务 (默认)"
	@echo "  build            构建所有服务到 build/$(VERSION)/"
	@echo "  build-linux      交叉编译为 Linux 平台"
	@echo "  clean            清理所有构建产物"
	@echo "  clean-version    清理当前版本的构建产物"
	@echo "  version          显示当前版本信息"
	@echo ""
	@echo "Proto 目标:"
	@echo "  proto            生成 proto 代码（Go 后端）"
	@echo "  proto-tools      安装 proto 相关工具"
	@echo "  proto-clean      清理生成的 proto 代码"
	@echo "  ui-api-client       生成前端 API 客户端代码"
	@echo "  ui-api-client-clean 清理生成的前端 API 客户端代码"
	@echo "  openapi          从 proto 生成 OpenAPI 3.0.1 规范（Google gnostic）"
	@echo "  openapi-tools    安装 OpenAPI 生成工具"
	@echo "  openapi-clean    清理生成的 OpenAPI 文件"
	@echo "  gen-all          生成所有代码（proto + openapi + ui-api-client）"
	@echo "  gen-clean        清理所有生成的代码"
	@echo ""
	@echo "开发目标:"
	@echo "  tidy             整理依赖"
	@echo "  fmt              格式化代码"
	@echo "  lint             代码检查"
	@echo "  test                 运行测试"
	@echo "  test-coverage        生成测试覆盖率报告"
	@echo "  test-coverage-check  检查测试覆盖率是否达标（≥80%）"
	@echo "  setup-hooks          安装 Git hooks"
	@echo "  test-e2e             运行后端 E2E 测试 (可选 E2E_LABEL_FILTER='service:space')"
	@echo "  test-e2e-service 运行指定服务的 E2E 测试 (SERVICE=space, 可选 E2E_LABEL_FILTER=覆盖)"
	@echo "  test-e2e-scenario 运行场景 E2E 测试"
	@echo "  test-e2e-security 运行安全 E2E 测试"
	@echo "  test-e2e-coverage 生成 E2E 覆盖率报告"
	@echo ""
	@echo "运行目标:"
	@echo "  run-environment  运行 environment-server (端口 9001)"
	@echo "  run-task         运行 task-server (端口 9002)"
	@echo "  run-audit        运行 audit-server (端口 9003)"
	@echo "  run-plugin       运行 plugin-server (端口 9004)"
	@echo "  run-gateway      运行 gateway (端口 8080)"
	@echo "  db-migrate       数据库迁移（初始化表结构）"
	@echo "  db-migrate-docker 在 Docker 中执行数据库迁移"
	@echo "  db-reset-docker  重置 Docker 数据库（DROP+CREATE+migrate）"
	@echo "  iam-migrate      迁移本平台 IAM 系统模型（provider_host 来自配置，版本记在 iam_schema_migrations）"
	@echo ""
	@echo "前端目标:"
	@echo "  ui-install       安装前端依赖"
	@echo "  ui-dev           运行前端开发服务器 (端口 3000)"
	@echo "  ui-build         编译前端生产版本"
	@echo "  ui-preview       预览前端生产版本"
	@echo "  ui-lint          前端代码检查"
	@echo "  ui-test          运行前端测试"
	@echo "  ui-e2e           运行前端 E2E BDD 测试（含后端启动+数据重置）"
	@echo ""
	@echo "CLI 工具目标:"
	@echo "  cli-apiclient     从 OpenAPI 生成 CLI HTTP 客户端（可选 SERVICES=component）"
	@echo "  cli-build         构建当前平台的 bkenv CLI 工具"
	@echo "  cli-build-all     交叉编译多平台 bkenv（darwin/linux × amd64/arm64）"
	@echo "  cli-install       安装 bkenv 到 GOBIN"
	@echo "  cli-clean         清理生成的 CLI API 客户端代码"
	@echo ""
	@echo "构建工具目标:"
	@echo "  build-tools-image         构建开发工具 Docker 镜像（含 protoc v33.5、Go 插件、Node.js）"
	@echo "  ensure-build-tools-image  确保工具镜像存在（不存在则自动构建）"
	@echo ""
	@echo "Docker 目标:"
	@echo "  docker-build              构建所有 Docker 镜像 (tag: $(VERSION))"
	@echo "  docker-build-<service>    构建单个服务的 Docker 镜像"
	@echo "  docker-build-ui           构建 UI Docker 镜像"
	@echo "  docker-tag-latest         将当前版本标记为 latest"
	@echo "  docker-build-push         构建并推送所有 Docker 镜像（一步完成）"
	@echo "  docker-push               推送所有 Docker 镜像"
	@echo "  docker-push-<service>     推送单个服务的 Docker 镜像"
	@echo "  docker-clean              清理本地 Docker 镜像"
	@echo "  docker-list               列出所有本地构建的镜像"
	@echo "  docker-up                 启动 docker-compose 服务"
	@echo "  docker-down               停止 docker-compose 服务"
	@echo "  docker-build-up           构建并启动 docker-compose 服务"
	@echo "  docker-configs            若 deploy/docker/configs 缺少配置则从 configs/ 拷贝"
	@echo ""
	@echo "  [BuildKit 缓存模式] 设置 DOCKER_BUILDKIT_CACHE=1 启用 --mount=type=cache（需 Docker 18.09+）"
	@echo "  示例: DOCKER_BUILDKIT_CACHE=1 make docker-build"
	@echo ""
	@echo "Kubernetes 目标:"
	@echo "  k8s-up                    一键构建并部署所有服务到 K8s"
	@echo "  k8s-down                  删除所有 K8s 资源（保留 PVC）"
	@echo "  k8s-clean                 删除所有 K8s 资源（包括 PVC）"
	@echo "  k8s-status                显示所有服务的运行状态"
	@echo "  k8s-logs SERVICE=<name>   查看指定服务的日志"
	@echo "  k8s-build                 构建所有 Docker 镜像"
	@echo "  k8s-rebuild-<service>     重建并部署单个服务"
	@echo ""
	@echo "版本信息:"
	@echo "  Git Tag:    $(GIT_TAG)"
	@echo "  Git Hash:   $(GIT_HASH)"
	@echo "  Build Time: $(BUILD_TIME)"
	@echo ""
	@echo "示例:"
	@echo "  make version                        # 显示版本信息"
	@echo "  make build                          # 构建所有服务"
	@echo "  make docker-build                   # 构建 Docker 镜像 (tag: $(VERSION))"
	@echo "  make docker-build-gateway           # 构建 gateway Docker 镜像"
	@echo "  DOCKER_REGISTRY=registry.example.com make docker-push  # 推送镜像"
	@echo ""
