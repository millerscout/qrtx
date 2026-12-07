Call finder: syntactic

### Architecture

| Node | Role | Source |
|---|---|---|
| cmd/app | user | `cmd/app` |
| store | compute | `store` |
| svc | compute | `svc` |
| util | compute | `util/contract.sdd.md` |

#### Imports from cmd/app

1. cmd/app → svc: imports
2. svc → store: imports
3. store → util: imports

![Imports from cmd/app](assets/generated/arch__cmd_app.svg)

```mermaid
flowchart LR
  cmd_app["cmd/app"]
  store["store"]
  svc["svc"]
  util["util"]
  cmd_app -->|1 imports| svc
  svc -->|2 imports| store
  store -->|3 imports| util
```

[Edit in draw.io](assets/generated/arch.drawio)


**Opens**

- cmd/app opens [Code: cmd/app](generated/architecture.md#code-cmdapp)
- store opens [Code: store](generated/architecture.md#code-store)
- svc opens [Code: svc](generated/architecture.md#code-svc)
- util opens [Code: util](generated/architecture.md#code-util)

### Code: cmd/app

| Node | Role | Source |
|---|---|---|
| (0) main.go | compute | `cmd/app/main.go` |

![Code: cmd/app](assets/generated/code_cmd_app.svg)

### Code: store

| Node | Role | Source |
|---|---|---|
| (0) store.go | compute | `store/store.go` |

![Code: store](assets/generated/code_store.svg)

### Code: svc

| Node | Role | Source |
|---|---|---|
| (0) svc.go | compute | `svc/svc.go` |

![Code: svc](assets/generated/code_svc.svg)

### Code: util

| Node | Role | Source |
|---|---|---|
| (0) util.go | compute | `util/util.go` |

![Code: util](assets/generated/code_util.svg)
