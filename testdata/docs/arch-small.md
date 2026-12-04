Call finder: syntactic

### Architecture

| Node | Role | Source |
|---|---|---|
| cmd/app | user | `cmd/app` |
| store | compute | `store` |
| svc | compute | `svc` |
| util | compute | `util/contract.sdd.md` |

**Imports from cmd/app**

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
