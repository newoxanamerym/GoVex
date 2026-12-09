# Getting Started

This guide covers installing the **GoVex** CLI (`govex`), running a `.gox` application in development or production mode, and setting up the VS Code IDE integration.

---

## Prerequisites

- **Go 1.22+** (required to compile projects using `govex dev` and `govex build`).
- **Optional (IDE integration)**:
  - `gopls` (`go install golang.org/x/tools/gopls@latest`)
  - Official VS Code Go extension (`golang.go`)
  - GoVex VS Code extension (`govex_ext.vsix`)

---

## Installation

### Option A: Prebuilt Standalone Binaries

Standalone CLI binaries bundle the GoVex runtime and server SDK (`//go:embed`), so projects do not require a local clone of this repository.

1. Download the binary for your OS from Releases (`govex-linux-amd64`, `govex-linux-arm64`, `govex-darwin-amd64`, `govex-darwin-arm64`, or `govex-windows-amd64.exe`).
2. Make it executable (Linux/macOS) and place it on your `PATH`:

```bash
chmod +x govex-linux-amd64
sudo mv govex-linux-amd64 /usr/local/bin/govex
```

### Option B: Build from Source

```bash
git clone https://github.com/newoxanamerym/GoVex.git
cd GoVex
go build -trimpath -ldflags="-s -w" -o govex ./cmd/govex
```

To build cross-platform release artifacts + `govex_ext.vsix` into `dist/release/`:

```bash
bash scripts/release.sh
```

---

## Project Layout

A typical GoVex project needs no manual `main.go` entrypoint:

```text
my-app/
├── _mod.gox                  # Optional path aliases (`ui`, `css`, `root`, ...)
├── go.mod                    # Optional Go module for local Go packages & dependencies
└── core/
    ├── App.gox               # Default root entrypoint (`export component App()`)
    ├── components/           # Reusable `.gox` UI components
    ├── services/             # Standard `.go` backend packages
    └── styles/               # Plain `.css` stylesheets
```

### Root Entrypoint Discovery

When `govex dev` or `govex build` runs without a custom `main.go`, Vex resolves the root component strictly in order:

1. The `root` alias declared in `_mod.gox` / `_mods.gox` (must point to an `App.gox` file or directory containing `App.gox`).
2. `core/App.gox`
3. `src/App.gox`
4. `App.gox`

The entrypoint file must be named `App.gox` and must declare `export component App()` taking zero parameters.

---

## CLI Commands

| Command | Description |
| --- | --- |
| `govex check [dir]` | Checks the project's Vex sources, aliases and entrypoint without writing generated files or running the Go toolchain. Defaults to the current directory. Warnings are reported; errors give a non-zero exit status. |
| `govex dev [dir] [--port \| -p 3000]` | Starts the hot-reload dev proxy and watches `.gox`, `.go`, `.css`, and `_mod.gox` files. |
| `govex build [dir] [-o \| --out <binary>]` | Compiles all `.gox` files via Vex and produces a stripped native production binary. |
| `govex lsp` | Starts the GoVex Language Server over stdio (used by editor extensions). |
| `govex parse <file.gox> [--json]` | Parses a `.gox` file and prints its AST and resolved imports. |
| `govex compile <file.gox> [--out <dir>] [--stdout]` | Compiles a `.gox` file to Go source. |

---

## IDE Setup (VS Code)

For syntax highlighting (Go/HTML/CSS/JS inside `.gox`), autocomplete, hover documentation, go-to-definition (`Ctrl+Click`), and live compiler diagnostics:

```bash
code --install-extension golang.go
go install golang.org/x/tools/gopls@latest
code --install-extension pkg/extensions/vscode/govex_ext.vsix --force
```

Reload VS Code (`Developer: Reload Window`). Optionally switch your icon theme (`Preferences: File Icon Theme` -> **GoVex File Icons**) to show custom icons for `.gox` and `_mod.gox`.

---

## Demo Repository

A ready-to-run showcase project is maintained separately at **[github.com/newoxanamerym/GoXDemo](https://github.com/newoxanamerym/GoXDemo)**.
