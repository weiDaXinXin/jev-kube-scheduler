# Jev Kube Scheduler

[![Go version](https://img.shields.io/github/go-mod/go-version/weiDaXinXin/jev-kube-scheduler)](go.mod)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-326CE5?logo=kubernetes&logoColor=white)](https://kubernetes.io/)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Status: Experimental](https://img.shields.io/badge/Status-Experimental-orange)](#project-status)

**A Kubernetes scheduler exploring lightweight AI-driven scheduling for GPU workloads.**

Jev Kube Scheduler is an experimental scheduler built on [Volcano](https://github.com/volcano-sh/volcano).
It replaces traditional scheduling policy plugins with a single decision interface
designed for [Jev](https://docs.typesafe.ai/), a lightweight decision model from TypeSafe AI.

[Quick Start](#quick-start) · [Architecture](#architecture) · [Contributing](#contributing) · [License](#license)

## Why Jev Kube Scheduler?

Kubernetes schedulers typically combine several plugins to filter and score
candidate nodes. Changing how those plugins interact can require tuning weights,
adjusting configuration, or writing custom logic.

Jev Kube Scheduler gives the model one decision per pending Pod. Given the Pod's
resource requests and a snapshot of available resources on every node, the
model can select a node or return `unschedulable`. Volcano retains responsibility
for resource accounting and binding.

## Features

- **Model-driven scheduling** — A node selection interface designed for the [Jev Choice API](https://docs.typesafe.ai/primitives/choice).
- **GPU-aware placement** — Each decision includes CPU cores, memory in GiB, and NVIDIA GPU counts.
- **Plugin-free scheduling** — The allocation path runs without traditional filtering and scoring plugins.
- **Kubernetes integration** — The scheduler reuses Volcano's cache, sessions, and resource accounting.
- **Decision validation** — The allocator checks node readiness, schedulability, capacity, and node selectors before allocation.
- **Offline simulation** — Replay placement choices without a Kubernetes cluster, physical GPUs, or API credentials.

## Architecture

```mermaid
flowchart TB
    A[Kubernetes API Server] --> B[Scheduler Cache]
    B --> C[Scheduling Session]
    C --> D[Allocate Action]
    D --> E[Pod Requirements]
    D --> F[Node Resources]
    E --> G[Decision Engine]
    F --> G
    G <--> H[Selected Provider]
    G -->|Node| I{Placement Validation}
    G -->|Decline| K[Pending]
    I -->|Valid| J[Resource Allocation]
    I -->|Invalid| K
    J --> L[Pod Binding]
    L --> B
```

### Core Components

| Component | Responsibility |
| --- | --- |
| [Scheduler Cache](pkg/scheduler/cache) | Tracks cluster resources and workload state. |
| [Session](pkg/scheduler/framework) | Provides a snapshot for each scheduling cycle. |
| [Allocate Action](pkg/scheduler/actions/allocate/allocate.go) | Processes pending Pods in FIFO order. |
| [Decision Engine](pkg/scheduler/actions/allocate/client.go) | Requests a placement decision for each Pod. |
| Validator | Checks whether the selected node can accept the Pod. |
| Binder | Submits validated placements to Kubernetes. |

### Scheduling Interface

The allocator passes a fresh resource snapshot to the chooser for each Pod.

```go
type Chooser interface {
    Choose(State) (string, error)
}
```

The [scheduler](cmd/scheduler) accepts local model providers only. The
[simulator](cmd/simulator) supports the same providers, offline replay, and
optional hosted Jev calls with synthetic data. All simulator bindings are fake.

If a choice fails validation, the Pod stays pending. The scheduler does not
silently choose a different node. A chooser error or timeout stops the current
scheduling cycle.

## Quick Start

### Prerequisites

- [Go](https://go.dev/dl/) 1.26.11 or later
- [Git](https://git-scm.com/)

### Installation

```sh
git clone https://github.com/weiDaXinXin/jev-kube-scheduler.git
cd jev-kube-scheduler
```

### Run the Simulator

```sh
go run ./cmd/simulator
```

The simulator prints a JSON report to stdout and logs to stderr. Inspect
`steps` for the resources available before each decision, `fakeBindings` for
successful placements, and `remaining` for the final capacity of each node.

### Choose a provider

| `-provider` | Source | Simulator | Scheduler |
| --- | --- | --- | --- |
| `replay` | Built-in choices or `-choices` | Default | Disabled |
| `kev` | Local llama.cpp System One server | Yes | Default |
| `openjev` | Local Open Jev Workbench server | Yes | Yes |
| `jev` | TypeSafe hosted Choice API | Opt-in | Disabled |

Both local providers use `http://127.0.0.1:<port>/v1/systemone` and default to
port 19931. Start the corresponding server separately. For example, with a
System One compatible llama.cpp build and [Kev weights](https://huggingface.co/ggml-org/Kev-9B-GGUF):

```sh
llama-server -m Kev-9B-Q4_K_M.gguf --alias Kev-9B-Q4_K_M --host 127.0.0.1 --port 19931 --offline
```

Run the simulator in a second terminal. Use the second command if you run
[Open Jev Workbench](https://huggingface.co/spaces/zefancai/open-jev-workbench)
locally on port 7860.

```sh
go run ./cmd/simulator -provider kev -model Kev-9B-Q4_K_M
go run ./cmd/simulator -provider openjev -local-port 7860
```

Kev and hosted Jev receive structured state. Open Jev Workbench requires a
string, so its adapter serializes the same state as JSON text. All three
receive the same question and candidate descriptions. Each run starts from
the same synthetic workload. Later snapshots depend on earlier placements.
The report records the provider in `source` and decision time in `steps[].elapsedMs`.

**Hosted Jev incurs API charges.** Set `TYPESAFE_API_KEY` in your environment
and run `go run ./cmd/simulator -provider jev` to send up to five synthetic
requests to TypeSafe. Use `-model` to override `jev-latest`. Never commit the
key. Local providers do not read it, and failures never trigger a cloud fallback.

To add a provider, implement [Chooser](pkg/scheduler/actions/allocate/allocate.go)
and wire it into the [simulator provider selection](cmd/simulator/provider.go).
Keep placement validation and binding in the allocator.

### Build

```sh
go build ./cmd/...
```

## Project Structure

```text
jev-kube-scheduler/
├── cmd/
│   ├── scheduler/          # Scheduler entry point
│   └── simulator/          # Offline scheduling simulator
├── pkg/
│   └── scheduler/
│       ├── actions/        # Scheduling actions and node selection
│       ├── api/            # Resource abstractions
│       ├── cache/          # Cluster state management
│       ├── framework/      # Scheduling framework
│       └── metrics/        # Scheduler metrics
├── docs/
└── go.mod
```

## Project Status

> [!NOTE]
> Jev Kube Scheduler is under active development. The simulator defaults
> to offline replay. Hosted Jev has not yet been validated end to end. The scheduler implements a subset of Kubernetes
> placement constraints and is unsuitable for production use.

## Contributing

Issues and pull requests are welcome. For scheduling bugs, please include a
synthetic workload, the chooser response, and the expected placement.
Keep credentials and real cluster data out of reports.

Run the tests before submitting a pull request.

```sh
go test ./...
```

## Acknowledgements

- [Kubernetes](https://github.com/kubernetes/kubernetes) — Container orchestration platform.
- [Volcano](https://github.com/volcano-sh/volcano) — Cloud-native batch scheduling system.
- [Jev](https://docs.typesafe.ai/) — Lightweight decision model by TypeSafe AI.

## License

Licensed under the [Apache License 2.0](LICENSE). This project is derived from
[Volcano at ad94316](https://github.com/volcano-sh/volcano/tree/ad94316f0c420614c3e0108453148d271d79407e)
and retains the upstream Go module path.
