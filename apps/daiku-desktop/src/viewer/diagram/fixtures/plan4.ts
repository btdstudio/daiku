// The 11 mermaid blocks of plan 4's README.md and architecture.md, verbatim.
export const PLAN4: { file: string; source: string }[] = [
  {
    file: "README.md",
    source: `flowchart LR
    person([The person])
    agents([AI agents in terminals])
    cli[daiku CLI]
    app[daiku-app]
    ws[(daiku workspace files)]
    core[[daiku-core]]
    person -->|reads, approves gates| app
    person -->|runs| cli
    agents -->|run| cli
    agents -->|edit files| ws
    cli --> core
    app --> core
    core -->|reads, writes on CLI transitions| ws
    app -.->|watches, read-only| ws
`,
  },
  {
    file: "README.md",
    source: `flowchart TB
    subgraph daiku [btdstudio/daiku repo]
        subgraph rootws [root Cargo workspace]
            cli[crates/daiku-cli: daiku next, tickets list, artifacts]
            core[crates/daiku-core: next.rs, watch.rs, tickets_list, artifacts]
            fixtures[crates/daiku-fixtures + fixtures/]
        end
        schemas[docs/json-schema/*.json]
        subgraph appws [app/: its own Cargo workspace]
            tauri[app/src-tauri: daiku-app crate, commands.rs, watch.rs, env.rs, view_state.rs]
            ui[app/src: React + TypeScript, shadcn/ui, TanStack Query]
            types[app/src/generated: TS types]
        end
    end
    cli --> core
    fixtures -.->|runs| cli
    core -->|schema test writes| schemas
    tauri -->|path dependency| core
    ui -->|invoke, listen| tauri
    schemas -->|json-schema-to-typescript| types
    ui --> types
`,
  },
  {
    file: "README.md",
    source: `sequenceDiagram
    participant Agent
    participant FS as Workspace files
    participant W as app watch.rs (notify)
    participant Core as daiku-core
    participant Q as UI query cache
    Agent->>FS: daiku gate spec await-approval (STATE.json, LOG.md)
    FS-->>W: FSEvents
    W->>W: debounce 150 ms
    W->>Core: classify(rel) per path
    Core-->>W: State
    W-->>Q: workspace-changed {root, changed: [State], reloadAll: false}
    Q->>Core: invoke status, next, status_plan (blocking pool)
    alt read fails (half-written file)
        Core-->>Q: Failure {kind, message}
        Q->>Q: keep last data, show error
    else read succeeds
        Core-->>Q: Success envelope
        Q->>Q: replace data, clear error
    end
`,
  },
  {
    file: "README.md",
    source: `flowchart TB
    start([next]) --> load[load STATE.json, .daiku/active, REPOS.json, every ticket]
    load --> active{active change open?}
    active -->|yes| walkA[walk its machine]
    active -->|no| others
    walkA --> others[walk every other open change]
    others --> tickets[candidate tickets: no build, buildable, plan open, repo live]
    tickets --> deps{every depends_on done?}
    deps -->|yes| keep[keep, in tickets order]
    deps -->|no| drop[drop]
    keep --> sort[sort: active approve, active start, other approve, other start, tickets]
    sort --> out([NextList])
`,
  },
  {
    file: "README.md",
    source: `sequenceDiagram
    participant P as Person
    participant UI
    participant T as Tauri commands
    participant VS as view-state.json
    P->>UI: + in the rail
    UI->>T: dialog open (folder)
    T-->>UI: path
    UI->>T: probe_workspace(path)
    alt has .daiku/settings.json
        T->>VS: add to open and recent
        T->>T: start watcher
        T-->>UI: ok
        UI->>UI: add chip, select it
    else not a workspace
        T-->>UI: NotWorkspace
        UI->>P: "This folder isn't a daiku workspace" + daiku init
    end
`,
  },
  {
    file: "README.md",
    source: `flowchart LR
  S_0013["S-0013 · Add tickets_list and daiku tickets list"]
  S_0014["S-0014 · Add watch_paths and classify to daiku-c…"]
  S_0015["S-0015 · Add Workspace::next and daiku next"]
  S_0016["S-0016 · Add artifacts, read_text and daiku arti…"]
  S_0017["S-0017 · Scaffold daiku-app in app/ with CI and…"]
  S_0018["S-0018 · App frame, workspaces rail and view sta…"]
  S_0019["S-0019 · Live updates: watcher, invalidation and…"]
  S_0020["S-0020 · Read-only markdown viewer"]
  S_0021["S-0021 · Build tab: ticket list, board and ticke…"]
  S_0022["S-0022 · Plan tab: plans, ideas, ADRs, phase str…"]
  S_0023["S-0023 · The nudge: status bar and next marks"]
  S_0024["S-0024 · Update docs/app/design.md for phase one"]
  S_0013 --> S_0015
  S_0017 --> S_0018
  S_0014 --> S_0019
  S_0018 --> S_0019
  S_0016 --> S_0020
  S_0017 --> S_0020
  S_0013 --> S_0021
  S_0018 --> S_0021
  S_0020 --> S_0021
  S_0016 --> S_0022
  S_0018 --> S_0022
  S_0020 --> S_0022
  S_0015 --> S_0023
  S_0021 --> S_0023
  S_0022 --> S_0023
  S_0015 --> S_0024
  S_0016 --> S_0024
`,
  },
  {
    file: "architecture.md",
    source: `flowchart LR
    person([The person])
    agents([AI agents in terminals])
    cli[daiku CLI]
    app[daiku-app]
    ws[(daiku workspace files)]
    core[[daiku-core]]
    person -->|reads, approves gates| app
    person -->|runs| cli
    agents -->|run| cli
    agents -->|edit files| ws
    cli --> core
    app --> core
    core -->|reads, writes on CLI transitions| ws
    app -.->|watches, read-only| ws
`,
  },
  {
    file: "architecture.md",
    source: `flowchart TB
    subgraph daiku [btdstudio/daiku repo]
        subgraph rootws [root Cargo workspace]
            cli[crates/daiku-cli: daiku next, tickets list, artifacts]
            core[crates/daiku-core: next.rs, watch.rs, tickets_list, artifacts]
            fixtures[crates/daiku-fixtures + fixtures/]
        end
        schemas[docs/json-schema/*.json]
        subgraph appws [app/: its own Cargo workspace]
            tauri[app/src-tauri: daiku-app crate, commands.rs, watch.rs, env.rs, view_state.rs]
            ui[app/src: React + TypeScript, shadcn/ui, TanStack Query]
            types[app/src/generated: TS types]
        end
    end
    cli --> core
    fixtures -.->|runs| cli
    core -->|schema test writes| schemas
    tauri -->|path dependency| core
    ui -->|invoke, listen| tauri
    schemas -->|json-schema-to-typescript| types
    ui --> types
`,
  },
  {
    file: "architecture.md",
    source: `sequenceDiagram
    participant Agent
    participant FS as Workspace files
    participant W as app watch.rs (notify)
    participant Core as daiku-core
    participant Q as UI query cache
    Agent->>FS: daiku gate spec await-approval (STATE.json, LOG.md)
    FS-->>W: FSEvents
    W->>W: debounce 150 ms
    W->>Core: classify(rel) per path
    Core-->>W: State
    W-->>Q: workspace-changed {root, changed: [State], reloadAll: false}
    Q->>Core: invoke status, next, status_plan (blocking pool)
    alt read fails (half-written file)
        Core-->>Q: Failure {kind, message}
        Q->>Q: keep last data, show error
    else read succeeds
        Core-->>Q: Success envelope
        Q->>Q: replace data, clear error
    end
`,
  },
  {
    file: "architecture.md",
    source: `flowchart TB
    start([next]) --> load[load STATE.json, .daiku/active, REPOS.json, every ticket]
    load --> active{active change open?}
    active -->|yes| walkA[walk its machine]
    active -->|no| others
    walkA --> others[walk every other open change]
    others --> tickets[candidate tickets: no build, buildable, plan open, repo live]
    tickets --> deps{every depends_on done?}
    deps -->|yes| keep[keep, in tickets order]
    deps -->|no| drop[drop]
    keep --> sort[sort: active approve, active start, other approve, other start, tickets]
    sort --> out([NextList])
`,
  },
  {
    file: "architecture.md",
    source: `sequenceDiagram
    participant P as Person
    participant UI
    participant T as Tauri commands
    participant VS as view-state.json
    P->>UI: + in the rail
    UI->>T: dialog open (folder)
    T-->>UI: path
    UI->>T: probe_workspace(path)
    alt has .daiku/settings.json
        T->>VS: add to open and recent
        T->>T: start watcher
        T-->>UI: ok
        UI->>UI: add chip, select it
    else not a workspace
        T-->>UI: NotWorkspace
        UI->>P: "This folder isn't a daiku workspace" + daiku init
    end
`,
  },
];
