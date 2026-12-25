# 1-auth-flow

<!-- daiku:narrative -->
<!-- About 250 words: the problem, the shape of the solution, who's affected, and what's out of scope. -->
<!-- /daiku:narrative -->

<!-- daiku:generated — do not edit; run `daiku overview` -->

## Status

| Phase | Status | Note |
|---|---|---|
| intake | approved |  |
| research | skipped | known domain |
| explore | skipped | no repo in the intake |
| synthesis | skipped | fewer than two repos in scope |
| spec | — |  |
| architecture | — |  |
| breakdown | — |  |
| publish | — |  |

## Diagrams

### Context

```mermaid
flowchart LR
  user --> app
```

### Layers

```mermaid
flowchart TB
  cli --> core
```

### Flow: sign in

```mermaid
sequenceDiagram
  user->>app: sign in
```

From [architecture.md](architecture.md).

## Work map

- [**T-0001**](tickets/T-0001.md) Sign out · `api` · draft

## Dependencies

### No epic

```mermaid
flowchart LR
  T_0001["T-0001 · Sign out"]
```

## Repos

| Repo | draft | ready | published | Tickets |
|---|---|---|---|---|
| `api` | 1 | 0 | 0 | [T-0001](tickets/T-0001.md) |

## Builds

| Ticket | Repo | Build |
|---|---|---|
| [T-0001](tickets/T-0001.md) | `api` | not started |

## Decisions

_None yet._

## Traceability

From [functional-spec.md](functional-spec.md).

| Req | Priority | Covered by |
|---|---|---|
| R1 | must | **uncovered** |

## Problems

- ! R1: must requirement in 1-auth-flow isn't cited by any ticket

<!-- /daiku:generated -->
