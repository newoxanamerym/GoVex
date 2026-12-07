# GoVex

![License: MIT](https://img.shields.io/badge/license-MIT-blue)
![Go 1.22+](https://img.shields.io/badge/go-1.22%2B-00ADD8)
![Status: experimental](https://img.shields.io/badge/status-experimental-orange)

GoVex is an experimental, Go-first full-stack web UI framework powered by **Vex**, a custom `.gox` (_Go XML / Go Markup eXtension_) to `.go` compiler. It compiles single-file Go components into a standalone native binary with **zero Node.js**, **zero external runtime dependencies**, and **zero bundler**.

[![GoVex dev demo: TaskFlow served with hot reload, then add, complete, delete and dark mode](docs/media/demo.gif)](docs/media/demo.mp4)

_`govex dev` compiling and serving TaskFlow, a CRUD demo app (click for the 36 s video)._

> Want to try it right now? Run the minimal example in this repo ([`examples/hello`](examples/hello)), or explore the full CRUD app in **[GoXDemo](https://github.com/newoxanamerym/GoXDemo)**.

---

## Why GoVex

- **Single-file `.gox` components compiled to Go**: `.gox` (_Go Markup eXtension_) templates compile via Vex into plain Go functions writing directly to `io.Writer`.
- **Zero boilerplate**: No `main.go`, `package.json`, or Vite/Webpack pipeline required. `govex build` embeds the server, runtime, and UI into one standalone binary.
- **Zero external runtime dependencies**: The CLI, Vex compiler, RFC 6455 WebSocket server, `govex/styles` engine, and LSP server use only the Go standard library.
- **Three explicit `@` boundaries**:
  - `@go(...)`: Native Go control flow (`for`, `if`, `switch`) embedded directly in HTML markup.
  - `@js(...)` / `@js[T](...)`: Explicit browser interop with mandatory `$var` Go-to-JS injection (preventing accidental server data leaks).
  - `@style(...)` / `from "css" use "..."`: Scoped or global native CSS injected automatically.
- **Responsive by Design (`govex/styles`)**: Flutter-inspired typed Go structs supporting `Sm`, `Md`, `Lg`, `Xl` breakpoints, `Hover`, `Focus`, `Active`, `Dark`, `@container` queries, and layout helpers (`AutoGrid`, `Stack`, `Fluid`), compiled into deduplicated native CSS with **zero JavaScript overhead**.
- **Built-in IDE & Dev Tooling**: Hot-reload proxy (`govex dev`) with a browser error overlay, plus a built-in LSP backed by `gopls` and a VS Code extension (`govex_ext.vsix`).

### Why not `templ` + `htmx`?

`templ` and `htmx` are mature, production-proven, and the right choice today if you want stateless HTTP endpoints and battle-tested stability. GoVex explores a different point in the design space: a **stateful, LiveView-style component model** in Go:

- **No endpoint & selector plumbing**: Components own local `state`, `derived` values, and Go event closures (`onClick={() => filter = cat}`) directly, without writing custom HTTP routes, request parsing glue, or coordinating `hx-target` / `hx-swap-oob` selectors when one state change updates multiple parts of the UI.
- **Automatic DOM morphing & child reconciliation**: State changes re-render and morph the DOM in place while preserving input focus and reusing unchanged child component instances.
- **Explicit, typed Go ↔ Browser interop**: Go handlers can invoke browser APIs and await typed return values (`title := @js[string](window.prompt("Rename:", $current))`) with mandatory `$var` whitelisting, while pure UI actions (`onClick={@js(...)}`) run strictly in the browser with zero server round-trip.
- **Single zero-dependency toolchain**: The compiler, typed responsive CSS (`govex/styles`), WebSocket runtime, hot-reload dev proxy (`govex dev`), and LSP ship in one pure-Go stdlib binary with no Node.js or CSS bundler.

### How reactivity works (and tradeoffs)

- **Server-driven handlers (`/_gox/ws`)**: Regular Go handlers (`onClick={...}`, `onSubmit={...}`) run on the Go server over a persistent WebSocket. Each tab gets a serialized, bounded event queue (preventing state races), updates `state` / `derived`, prunes stale handlers and child instances on render, and pushes a patch morphed into the DOM by the ~3 KB `client.js`.
- **Client-side fast paths**: `bind={...}` inputs buffer locally in the browser (zero WebSocket round-trip per keystroke; flushed on the next event), and `onClick={@js(...)}` executes 100% client-side with zero network latency.
- **Latency**: Server-handled events cost `1×` network RTT (typically ~20–60 ms on regional servers). That works well for CRUD apps, dashboards, and internal tools, and is not intended for offline-first apps or 60 fps canvas/drag interactions (which belong in `@js(...)`).
- **Per-user state & current tradeoffs**: Each open tab holds one lightweight session in server RAM (reaped automatically via 25 s heartbeat pings, 60 s read timeouts, and 10 s write deadlines). On a WebSocket reconnect in production, in-DOM `bind=` form inputs are resynchronized in memory (with zero browser storage or page reload), while non-bound transient `state` resets on restart, so durable data should live in a database/store and horizontal scaling requires sticky sessions. Patches currently send the root component's rendered HTML to be morphed on the client (static/dynamic template diffing is planned).

---

## Quick Example

```go
mod app

import (
    "strconv"
    "govex/styles"
)

export component App() {
    state count = 0

    cardStyle := styles.Style{
        MaxWidth: "460px",
        Margin:   "40px auto",
        Padding:  styles.Px(20),
        Radius:   styles.Px(12),
        Border:   styles.Border(1, styles.Colors.Gray200),
        Bg:       styles.Colors.White,
        Md:       &styles.Style{Padding: styles.Px(32)},
        Dark:     &styles.Style{Bg: styles.Colors.Gray900, Color: styles.Colors.White},
    }

    btnStyle := styles.Style{
        Padding: styles.EdgeXY(styles.Px(10), styles.Px(16)),
        Radius:  styles.Px(8),
        Border:  "0",
        Bg:      styles.Colors.Blue600,
        Color:   styles.Colors.White,
        Cursor:  "pointer",
        Hover:   &styles.Style{Bg: styles.Colors.Blue500},
    }

    onIncrement := func() {
        count++
    }

    return (
        <main style={cardStyle}>
            <h1>GoVex Counter</h1>
            <p>Current value: {strconv.Itoa(count)}</p>
            <button style={btnStyle} type="button" onClick={onIncrement}>Increment</button>
        </main>
    )
}
```

---

## Quick Start

### 1. Install GoVex CLI

Download a prebuilt standalone binary for Linux, macOS, or Windows from Releases, or build directly from source (Go 1.22+):

```bash
git clone https://github.com/newoxanamerym/GoVex.git
cd GoVex
go build -o govex ./cmd/govex
```

### 2. Run the Example App

```bash
go run ./cmd/govex dev examples/hello --port 6543
```

Build a production standalone binary:

```bash
go run ./cmd/govex build examples/hello -o dist/hello
./dist/hello
```

---

## Examples

| Example                                                        | What it shows                                                                                                                                                 |
| -------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`examples/hello`](examples/hello)                             | Minimal app in this repository. Start here.                                                                                                                   |
| [`examples/landing`](examples/landing)                         | A mini showcase site: sticky navigation, filterable project grid, contact form, responsive layout and dark mode.                                              |
| [GoXDemo — TaskFlow](https://github.com/newoxanamerym/GoXDemo) | A complete CRUD app: modal forms with `bind=`, `state` and `derived`, a Go service layer, multi-file components, dark mode, and a delete confirmation dialog. |

### Anatomy of a multi-file app

```text
my-app/
├── _mod.gox            # module map (root, ui, services)
├── go.mod
└── core/
    ├── App.gox         # root component  (mod app)
    ├── components/     # shared components (mod ui)
    └── services/       # plain Go packages, e.g. store.go
```

```text
// _mod.gox
map {
    root     -> "./core/App.gox"
    ui       -> "./core/components/"
    services -> "./core/services/"
}
```

```go
// core/App.gox
mod app

from "ui" use { TopBar, PageFooter }

import "myapp/core/services"
```

Components are exported with `export component`, imported with `from "<module>" use { ... }`, and plain Go packages are imported with the usual `import`.

---

## Documentation

| Document                                                        | Topic                                                                           |
| --------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| [Getting Started](docs/getting-started.md)                      | Installation, CLI commands, project layout, and VS Code setup                   |
| [Syntax and Imports](docs/syntax-and-imports.md)                | `.gox` structure, `_mod.gox`, `@go`/`@js`/`@style`, reactivity, diagnostics     |
| [Styling and Responsive Design](docs/styling-and-responsive.md) | `govex/styles`, breakpoints, states, container queries, zero-JS CSS pipeline    |
| [Architecture](docs/architecture.md)                            | Compiler pipeline, embedded SDK, runtime reconciliation, WebSocket & LSP design |

---

## Project Status & Contributing

GoVex is **early-stage and experimental**. APIs and syntax may evolve based on real-world usage and contributor feedback.

### What works today

- Single-file `.gox` components compiled to Go, with a standalone binary from `govex build`
- `govex dev`: hot reload and a browser error overlay
- Reactivity with `state` and `derived`, and two-way form binding with `bind=`
- `@go`, `@js` and `@style` boundaries
- `govex/styles`: typed styles with breakpoints, `Hover`/`Focus`/`Dark` states and layout helpers
- Multi-file apps through `_mod.gox`, with ordinary Go packages as services
- Compiler diagnostics, for example a warning when a style reads reactive state only at mount time (use `derived` instead)
- [In-memory component tests](docs/testing-components.md) for rendered HTML, styles, bound inputs, and handlers
- LSP and a VS Code extension

### Not covered yet (help wanted)

- Routing and multi-page navigation
- Data loading and asynchronous work from components
- Persistence patterns beyond in-memory services
- Deployment guides for the standalone binary
- Editor support beyond VS Code

### How to contribute

Thanks for considering contributing to GoVex.

- Read [CONTRIBUTING.md](CONTRIBUTING.md) for the codebase map, testing instructions (`go test -count=1 -race ./...`), and open improvement areas.
- Looking for a first task? See the issues labelled [`good first issue`](https://github.com/newoxanamerym/GoVex/labels/good%20first%20issue) and [`help wanted`](https://github.com/newoxanamerym/GoVex/labels/help%20wanted).
- New examples, documentation fixes and bug reports are all welcome.
- Licensed under the [MIT License](LICENSE).
