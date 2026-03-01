# 🤖 Guided Project

**AI-powered CLI + Web tool that guides you through defining AWS architecture and generating project boilerplate + Terraform infrastructure.**

The assistant conducts a structured discovery flow — capturing business context, evaluating non-functional requirements, and defining architecture while enforcing organizational guardrails — then generates a ready-to-deploy project with infrastructure as code.

---

## ✨ Features

- 🧠 **AI-Driven Architecture** — Multi-stage conversational flow with streaming LLM responses
- 🌐 **Web UI & CLI** — Browser interface with Markdown rendering or traditional terminal mode
- 🏗️ **Boilerplate Generation** — Pre-built templates for Go, Python, Java (Lambda / ECS / DynamoDB / DocumentDB)
- ☁️ **Terraform Automation** — Auto-generates infrastructure modules from AI-defined architecture
- 🔒 **Guardrails Enforcement** — Administrators define allowed services, languages, and patterns
- 🔁 **Session Resume** — Interrupted? Pick up exactly where you left off
- 🌍 **Bilingual** — Portuguese (pt-BR) and English (en)
- 🔐 **Secure** — API keys encrypted at rest with AES-256-GCM
- 📦 **Zero Dependencies Runtime** — Single binary, no containers or interpreters needed

---

## 🚀 Quick Start

### 1. Install

```bash
# Build from source
git clone https://github.com/apavanello/guided-project.git
cd guided-project
go build -ldflags "-X main.version=v0.4.1" -o bin/guided-project ./cmd/guided-project
```

### 2. Configure

```bash
# Set your OpenRouter API key (stored encrypted)
guided-project config set llm.api-key sk-or-v1-your-key-here

# Point to your template and flow repos
guided-project config set repo.templates https://github.com/your-org/gp-templates
guided-project config set repo.flow https://github.com/your-org/gp-flow

# View current config
guided-project config list
```

### 3. Run (Terminal)

```bash
guided-project init
```

### 3b. Run (Web UI)

```bash
guided-project serve               # → http://localhost:8080
guided-project serve -p 3000        # custom port
guided-project serve --debug        # terminal debug logs
```

Both modes will:
1. Sync templates and flow from Git (shows version on startup)
2. Ask for project name, language, and description
3. Run the AI flow (3 stages with streaming responses)
4. Select and generate boilerplate
5. Generate Terraform infrastructure

---

## 📋 Commands

| Command | Description |
|---|---|
| `guided-project init` | Start the interactive project creation flow (terminal) |
| `guided-project init -o ./output` | Specify output directory |
| `guided-project serve` | Start the web UI (http://localhost:8080) |
| `guided-project serve -p 3000` | Web UI on custom port |
| `guided-project serve --debug` | Web UI with terminal debug logs |
| `guided-project config set <key> <value>` | Set a configuration value |
| `guided-project config get <key>` | Get a configuration value |
| `guided-project config list` | List all configuration values |
| `guided-project version` | Show version information |
| `guided-project --lang pt-BR` | Force Portuguese language |
| `guided-project --verbose` | Enable debug logging |

### Configuration Keys

| Key | Description | Default |
|---|---|---|
| `llm.provider` | LLM provider | `openrouter` |
| `llm.api-key` | API key (auto-encrypted) | — |
| `llm.model` | Model to use | `anthropic/claude-sonnet-4` |
| `repo.templates` | Git URL for templates repo | — |
| `repo.flow` | Git URL for flow repo | — |
| `telemetry.enabled` | Enable telemetry | `false` |

---

## 🏛️ Architecture

### Three-Repository Model

```
┌─────────────────────┐     ┌─────────────────────┐     ┌─────────────────────┐
│   guided-project    │     │    gp-templates      │     │      gp-flow        │
│   (Go CLI binary)   │     │  (boilerplate code)  │     │  (AI prompts/rules) │
│                     │────▶│                      │     │                     │
│   go build → binary │     │  Go, Python, Java    │◀────│  flow.yaml          │
│                     │────▶│  Terraform modules   │     │  stages/*.md        │
│                     │     │  index.yaml manifests │     │  policies/*.md      │
└─────────────────────┘     └─────────────────────┘     └─────────────────────┘
         CLI                    Updated without              Updated without
    (compiled once)             recompiling CLI              recompiling CLI
```

### Pipeline Flow (10 Steps)

```
Config → Git Sync → User Input → Resume? → Flow Config → LLM Setup
  → AI Flow (3 stages) → Boilerplate Selection → Copy + Replace → Terraform
```

### AI Flow Stages

| # | Stage | What it does |
|---|---|---|
| 1 | **Capture Context** | Understands business problem, users, integrations |
| 2 | **Evaluate Requirements** | Assesses scale, availability, security, budget |
| 3 | **Define Architecture** | Selects AWS services respecting guardrails |

The AI uses the `[ADVANCE]` keyword to signal when it has enough information to move to the next stage. Progress is saved after each stage, enabling resume on interruption.

---

## 📁 Project Structure

```
guided-project/
├── cmd/guided-project/          # Entrypoint (main.go)
├── internal/
│   ├── cli/                     # Cobra commands (root, init, config, serve, version)
│   ├── config/                  # Viper config + auto-encrypt API key
│   ├── crypto/                  # AES-256-GCM encryption (PBKDF2 key derivation)
│   ├── flow/                    # Flow engine (parser, detector, orchestrator)
│   ├── git/                     # go-git clone/pull with offline fallback
│   ├── i18n/                    # Embedded pt-BR/en translations
│   ├── llm/                     # LLM client interface + OpenRouter (SSE streaming)
│   ├── log/                     # Zerolog with header sanitization
│   ├── state/                   # JSON session persistence (resume support)
│   ├── template/                # Index/manifest parser, copier, variable replacer
│   ├── terraform/               # Terraform generator (infra JSON → .tf files)
│   ├── ui/                      # ASCII banner, ANSI colors, spinners, streaming
│   └── web/                     # Web UI server (Go + embedded HTML/HTMX)
│       └── static/index.html    # Dark-themed SPA with Markdown rendering
├── examples/
│   ├── gp-flow/                 # Example flow repo (ready to use)
│   └── gp-templates/            # Example templates repo (16 boilerplates + 8 TF modules)
├── docs/                        # Architecture docs, features, plans
├── fluxo/                       # Original flow files
├── Makefile                     # Build targets
└── go.mod / go.sum
```

---

## 📦 Examples

The `examples/` directory contains ready-to-use repos that simulate `gp-flow` and `gp-templates`:

### `examples/gp-flow/`

Complete flow configuration (versioned `flow.yaml` v1.0.0) with 3 stages and organizational policies.

### `examples/gp-templates/`

**16 boilerplates** (4 languages × 4 compute/db combinations):

| Language | Lambda | ECS | Lambda + DynamoDB | Lambda + DocumentDB |
|---|---|---|---|---|
| Go | ✅ API GW handler | ✅ HTTP server | ✅ AWS SDK v2 client | ✅ mongo-driver + TLS |
| Python | ✅ Lambda handler | ✅ Flask + Gunicorn | ✅ boto3 client | ✅ pymongo client |
| Java 11 | ✅ Maven + shade | ✅ Maven + shade | ✅ DynamoDB SDK v2 | ✅ mongodb-driver-sync |
| Java 21 | ✅ Maven + shade | ✅ Maven + shade | ✅ DynamoDB SDK v2 | ✅ mongodb-driver-sync |

DynamoDB/DocumentDB boilerplates include complete DB client modules with CRUD operations pre-configured.

**8 Terraform modules**: Lambda, DynamoDB, SQS (with DLQ), S3, API Gateway v2, ECS Fargate, Aurora PostgreSQL Serverless v2, DocumentDB.

All templates use `{{variable}}` placeholders that are automatically replaced by the CLI.

Templates are versioned (`index.yaml` v1.1.0) — version is displayed on startup to confirm you're using the latest.

---

## 🔧 Development

### Prerequisites

- Go 1.22+
- Git

### Build

```bash
# Build for current OS
make build

# Cross-compile for all platforms
make build-all

# Run tests
make test

# Lint
make lint
```

### Test

```bash
go test ./... -v -cover
```

Currently **13 tests** across 3 packages:
- `internal/crypto` — Encrypt/decrypt, key masking
- `internal/flow` — Advance keyword detection
- `internal/template` — Copy, variable replacement, binary detection

---

## 🔐 Security

- **API keys** are encrypted at rest using AES-256-GCM with PBKDF2-derived keys
- **Key derivation** uses machine hostname + username as seed (portable, no external deps)
- **Log sanitization** — `Authorization` headers and API keys are automatically redacted
- **Encrypted config** stored at `~/.guided-project/config.yaml`

---

## 🌐 Internationalization

The CLI auto-detects system locale and supports:
- 🇺🇸 English (`en`) — default
- 🇧🇷 Portuguese (`pt-BR`)

Force a language with `--lang`:
```bash
guided-project --lang pt-BR init
```

---

## 📊 How Guardrails Work

Administrators define two policy files in the `gp-flow` repo:

| File | Purpose | Enforcement |
|---|---|---|
| `aws-guardrails.md` | Hard limits (blocked services, languages) | **Mandatory** — AI cannot override |
| `aws-enterprise-standards.md` | Preferred patterns (EKS, Aurora, EventBridge) | **Soft** — AI can deviate with justification |

Example: If a user requests Oracle DB, the AI will refuse (guardrail) and propose Aurora PostgreSQL. If a user requests Lambda instead of EKS, the AI will allow it if it makes technical sense (standard override).

---

## 📄 License

MIT

---

## 🤝 Contributing

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request
