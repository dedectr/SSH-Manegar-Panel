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
GOBIN_DIR := $(shell go env GOBIN)
ifeq ($(GOBIN_DIR),)
GOBIN_DIR := $(shell go env GOPATH)/bin
endif

.DEFAULT_GOAL := help

.PHONY: help build run dev install fmt vet test tidy check certs trust clean version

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

install: ## Instala o binário em $(GOBIN_DIR) como panelssh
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
