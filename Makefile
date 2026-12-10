# PanelSSH — automação de build local
# Uso: make            (lista os alvos)
#      make build      (compila em bin/panelssh)
#      make run        (executa sem gerar binário)

CONFIG_DIR ?= $(shell printf '%s' "$${PANELSSH_HOME:-$${XDG_CONFIG_HOME:-$$HOME/.config}/panelssh}")
APP      := panelssh
MODULE   := github.com/dedectr/SSH-Manegar-Panel
BIN_DIR  := bin
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -s -w -X main.version=$(VERSION)
GO       := go
GOFLAGS  := -trimpath
PORT     ?= 9071
LOG_FILE := $(CONFIG_DIR)/panel.log
GOBIN_DIR := $(shell go env GOBIN)
ifeq ($(GOBIN_DIR),)
GOBIN_DIR := $(shell go env GOPATH)/bin
endif

.DEFAULT_GOAL := help

.PHONY: help build run dev install start stop restart status logs fmt vet test tidy check certs trust clean version

help: ## Exibe esta ajuda
	@printf '\nPanelSSH — alvos disponíveis:\n\n'
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'
	@printf '\n'

build: ## Compila o binário em bin/panelssh
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(APP) .

run: ## Executa a aplicação com go run
	$(GO) run $(GOFLAGS) -ldflags "$(LDFLAGS)" .

dev: run ## Alias para run

start: build ## Sobe o painel em background (PORT=9071)
	@mkdir -p "$(CONFIG_DIR)"
	@if pgrep -x $(APP) >/dev/null; then \
		echo "PanelSSH já está rodando (pid $$(pgrep -x $(APP) | head -1))"; \
	else \
		setsid nohup ./$(BIN_DIR)/$(APP) -port $(PORT) >>"$(LOG_FILE)" 2>&1 </dev/null & \
		sleep 1; \
		pid=$$(pgrep -x $(APP) | head -1); \
		if [ -n "$$pid" ]; then \
			echo "PanelSSH iniciado (pid $$pid) em https://localhost:$(PORT)/"; \
			echo "log: $(LOG_FILE)"; \
		else \
			echo "Falha ao iniciar. Últimas linhas do log:"; \
			tail -n 5 "$(LOG_FILE)" 2>/dev/null; \
			exit 1; \
		fi; \
	fi

stop: ## Para o painel em background
	@if pgrep -x $(APP) >/dev/null; then \
		pkill -x $(APP); \
		i=0; \
		while pgrep -x $(APP) >/dev/null && [ $$i -lt 25 ]; do sleep 0.2; i=$$((i + 1)); done; \
		if pgrep -x $(APP) >/dev/null; then pkill -9 -x $(APP); fi; \
		echo "PanelSSH parado"; \
	else \
		echo "PanelSSH não está rodando"; \
	fi

restart: stop start ## Reinicia o painel (stop + start)

status: ## Mostra PID, versão, porta e resposta HTTP
	@pid=$$(pgrep -x $(APP) | head -1); \
	if [ -z "$$pid" ]; then \
		echo "PanelSSH: parado"; \
	else \
		echo "PanelSSH: rodando (pid $$pid)"; \
		[ -x ./$(BIN_DIR)/$(APP) ] && ./$(BIN_DIR)/$(APP) -version; \
		ss -lntp 2>/dev/null | grep ":$(PORT) " || true; \
		if [ -f "$(CONFIG_DIR)/cert.pem" ]; then \
			curl -s --cacert "$(CONFIG_DIR)/cert.pem" -o /dev/null \
				-w "HTTP %{http_code}\n" "https://localhost:$(PORT)/" || true; \
		fi; \
	fi

logs: ## Acompanha o log do painel em background
	@[ -f "$(LOG_FILE)" ] || { echo "sem log em $(LOG_FILE)"; exit 1; }
	@tail -n 30 -f "$(LOG_FILE)"

install: ## Instala o binário no GOBIN como panelssh
	@mkdir -p $(GOBIN_DIR)
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(GOBIN_DIR)/$(APP) .
	@echo "Instalado em $(GOBIN_DIR)/$(APP)"

fmt: ## Formata todo o código Go
	gofmt -l -w .

vet: ## Executa o go vet
	$(GO) vet ./...

test: ## Executa os testes
	$(GO) test ./...

tidy: ## Sincroniza go.mod e go.sum
	$(GO) mod tidy

check: fmt vet test ## Roda fmt, vet e test em sequência

certs: ## Remove o certificado local (é regenerado no próximo start)
	rm -f "$(CONFIG_DIR)/cert.pem" "$(CONFIG_DIR)/key.pem"
	@echo "certificados removidos de $(CONFIG_DIR)"

trust: ## Mostra como confiar no certificado local
	@echo "Rode: sudo ./$(BIN_DIR)/$(APP) -trust"

clean: ## Remove os artefatos de build
	rm -rf $(BIN_DIR)

version: ## Mostra a versão que será injetada no binário
	@echo $(VERSION)
