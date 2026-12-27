# <project> (daiku workspace)

Layer 1 root map (Interpretable Context Methodology). Every agent reads this
file first, then navigates by the routing below. `CLAUDE.md` imports this
file; it is harness-agnostic and the single source of truth.

Edits inside daiku's `##` sections are overwritten by `daiku update`. Keep your own
notes in `## Tech stack & standards`, `## Model routing`, or in sections of your own.

## How to start

This workspace has a room for each kind of work. A room appears the first time
it's used, and its sections are added to this file then, so a room you haven't
used yet has no sections here.

- **Think an idea through**: `daiku idea new "Title"`, then work it with the
  facilitator (`ideas/personas/facilitator.md`). When it's ready,
  `daiku idea promote <id> --title "Title" --repo <name>` turns it into a plan
  change, with the idea's summary as its intake.
- **Estimate how long something takes**: `daiku estimate new "Title"` creates the
  `estimates/` room and a first estimate. Work it with the estimator
  (`estimates/personas/estimator.md`): a few questions, a range daiku calculates
  and a one-page document. `daiku estimate give <id>` locks it once the person
  hands it over. `daiku estimate revise <id> --reason <r>` starts a new version.
- **Plan an initiative**: `daiku change new "Title"` (add `--repo <name>` for
  each repo in scope) creates the `plan/` room and a plan change: research,
  spec, architecture and tickets, ending in tickets published to a PM tool.
- **Build a ticket**: `daiku build new <ticket-id>` builds one ticket in one
  repo, in the `build/` room: requirements, design, tasks, code, review and a
  pull request. The ticket can be planned, created here, or pulled from a PM tool.

## Routing

| Task / Intent | Directory | Persona | Model | Read | Skip |
|---|---|---|---|---|---|
| Work an idea | `ideas/` | facilitator | `deep` | `ideas/context.md`, `ideas/<n>-<slug>/*`, `references/index.md` | `plan/specs/*`, the repos |

Each room adds its own routing below once it exists.

## Version control

`vcs` in `.daiku/settings.json` says whether this workspace lives in git: `git`
(the default) or `none`. Under `vcs: git`, daiku commits workspace state as
described below. Under `vcs: none` the workspace is plain local files: daiku
writes the same files but never runs git. It keeps `.gitignore`, so
`.daiku/active` and `.daiku/paths.json` stay out of any enclosing or later git
repo, but writes no `.gitattributes` or `.gitkeep`.

## Workflow rules

- `daiku` is a plain CLI; run it like `git` or `gh`. `daiku help` lists every
  command, and `daiku <command> [<verb>] --help` prints one with its notes.
  `status`, `switch`, `gate`, `reopen`, `change close` and `env` act on the
  active change, whichever room it's in. Prefer `daiku <command>` over
  hand-editing `STATE.json` or `plan/00_intake/`.
- Each phase in order: a phase can't be gated until the earlier ones are approved,
  skipped or complete.
- Each phase stops at a gate for human approval. Never proceed past a gate on
  your own. Record transitions with `daiku gate <phase> <status>`. `--force`
  overrides the order check and is logged; only use it when a human says so.
- Run each task on its routing row's model tier, mapped in `## Model routing`.
  For a `fast` or `standard` task, when the session isn't on that tier's model,
  hand the task's work to a subagent on that model, and give it the row's
  persona and its `Read` and `Skip` lists. The subagent does the work and
  returns; a question it can't settle, or a step that needs the human's
  approval, comes back to the session, which asks the human. A subagent never
  runs `daiku gate`, `daiku reopen`, `daiku switch`, `daiku change close`,
  `daiku commit` or `daiku pr`: it proposes, and the session runs them once the
  human approves. Except some build reviews, a `deep` task runs in the session: if
  the session isn't on the `deep` model, say so before starting. If a tier has no
  model mapped, or the harness can't set a subagent's model, do the work in the
  session and say so.
- A session the person opens to review a build does it itself. Otherwise, if the
  session or its subagents wrote any of the build's design, tasks or code, or it
  can't tell, the `review` phase goes to a new subagent that hasn't seen the
  conversation. Use the `deep` model, else the session's, and say so. Give it the
  row's persona, `Read` and `Skip`, and where the diff is, not your view of the
  change. It never hands the review on. The session answers under each finding, and
  never removes or re-grades one. If it can't start a subagent, it asks the person:
  a new session, or here, marked not independent. This overrides `## Model routing`.
- Read only the files the routing names for your task; skip the rest. Any
  phase may also open a file listed in `references/index.md`: reference material such
  as notes, designs and exported chats. `references/context.md` has the index format.
- Skip a phase with `daiku gate <phase> skipped --reason <r>`. Use `daiku reopen
  <phase> --reason <r>` to go back: it clears the approvals after that phase,
  because they no longer hold.
- `gate`, `reopen` and `change close` write `STATE.json` and `LOG.md`. Under
  `vcs: git` they also commit them for you, leaving anything else you have staged
  alone, and `gate` commits the change's folders, so write the artifact before
  you gate it. They don't push.
- Cite `file:line` when grounding design or findings in a real codebase.

## Tech stack & standards

- <FILL IN: the target systems' stacks, or "greenfield, to be decided in architecture">

## Model routing

Each routing row names a model tier. Map each tier to a model your harness
offers; this section is yours, and `daiku update` keeps it. The workflow rules
hand `fast` and `standard` tasks to a subagent on their tier's model, and run
`deep` tasks in the session, except some build reviews. So put the session on the
`standard` model, and switch it to the `deep` one for `deep` tasks. Reading this
file doesn't switch the current session's model.

| Tier | Use for | Model |
|---|---|---|
| `deep` | judgment: ideas, synthesis, specs, architecture, breakdown, design, review, security | <FILL IN> |
| `standard` | most work: research, exploring repos, settling tickets, requirements, code | <FILL IN> |
| `fast` | mechanical steps: intake, publishing, running tests, shipping | <FILL IN> |

For example, in Claude Code: `opus`, `sonnet`, `haiku`.

## Directory map

```
├── CLAUDE.md
├── AGENTS.md
├── README.md
├── sync.md               # how an agent talks to your PM tool: publish and fetch
├── sync-examples/        # starters for sync.md
├── .gitignore            # keeps .daiku/active and paths.json out of git
├── .gitattributes        # vcs: git only
├── STATE.json            # every change's loop, phase, gates, sources (committed under vcs: git)
├── LOG.md                # gate history (committed under vcs: git)
├── REPOS.json            # logical repos and remotes (committed under vcs: git)
├── .daiku/               # settings + manifest (committed under vcs: git), active change + repo paths (local)
├── references/           # reference files + your own index.md (daiku never edits it)
├── ideas/                # ideas, one <n>-<slug>/ folder each (summary.md, log.md)
├── estimates/            # the estimates room, once `daiku estimate new` has run
├── plan/                 # the plan room, once `daiku change new` has run
└── build/                # the build room, once `daiku build new` has run
```

## Plan loop

A plan change is an initiative, often across many repos, and ends in tickets. It
flows through eight phases, each owned by a persona. Research, explore and
synthesis are skippable, with a reason. `daiku change new` skips explore when
there's no repo, and synthesis when there are fewer than two. `daiku status`
warns if a repo's explore is skipped. `daiku status <plan-change>` lists the
plan's tickets and how far each one's build has got, as the overview's Builds
section does.

`intake → [research] → [explore] → [synthesis] → spec → architecture → breakdown → publish`

- **intake**: the goal, constraints, stakeholders and repos in scope, as a prose
  issue/idea, or a pointer to an existing codebase.
- **research** (researcher): external investigation of docs, vendors, prior art,
  subject-matter experts.
- **explore** (explorer): one findings report per repo (system map, entry points,
  module responsibilities, data flow, cited `file:line`, debt/risk observations).
  Observation only; no prescription.
- **synthesis** (architect): what the findings add up to across repos, covering
  common patterns, divergences, constraints.
- **spec** (analyst): unambiguous, verifiable system-level requirements with
  Given/When/Then acceptance criteria.
- **architecture** (architect): the smallest solution, covering decisions with
  rationale and rejected alternatives, component map, interfaces, data flow. Record
  durable decisions as ADRs under `plan/04_architecture/adr/`.
- **breakdown** (architect): stories and tasks as ticket files, each one repo's work
  in one reviewable PR; features and epics only where grouping helps.
- **publish** (publisher): sync tickets to a PM tool, then freeze them. A run phase.

Each phase writes its artifact and stops at a gate for human approval.

To start one:

1. **Create a change**: `daiku change new "Title"` (add `--repo <name>` for
   each registered repo, or `--repo <path>` for a single unregistered one). This
   writes the intake (`plan/00_intake/<id>.md`), makes a `plan/specs/<n>-<slug>/`
   folder, seeds `STATE.json`, and switches to it.
2. **Kick off** with a prompt like: *"Start the loop on `plan/00_intake/1.md`."*

Under `vcs: git`, a plan gate also commits the change's folders under
`plan/01_research/` and `plan/02_explore/`. Commit ADRs yourself; they aren't per
change.

## Plan routing

| Task / Intent | Directory | Persona | Model | Read | Skip |
|---|---|---|---|---|---|
| Define the base source | `plan/00_intake/` | none | `fast` | `plan/00_intake/context.md`, `references/index.md` | `plan/specs/*` |
| External research | `plan/01_research/` | researcher | `standard` | `plan/01_research/context.md`, `plan/00_intake/<id>.md`, `references/index.md` | `plan/specs/*`, the repos |
| Explore the repos | `plan/02_explore/` | explorer | `standard` | `plan/02_explore/context.md`, the repos (`daiku repo list`), `references/index.md` | `plan/specs/*` |
| Synthesize findings | `plan/02_explore/` | architect | `deep` | `plan/02_explore/context.md`, `plan/02_explore/<n>-<slug>/*`, `references/index.md` | `plan/specs/*` |
| Write the spec | `plan/03_spec/` | analyst | `deep` | `plan/03_spec/context.md`, `plan/00_intake/*`, `plan/01_research/<n>-<slug>/*`, `plan/02_explore/<n>-<slug>/*`, `references/index.md` | the repos |
| Design the architecture | `plan/04_architecture/` | architect | `deep` | `plan/04_architecture/context.md`, `plan/specs/<n>-<slug>/functional-spec.md`, `plan/02_explore/<n>-<slug>/*`, `references/index.md` | the repos |
| Break down into tickets | `plan/05_breakdown/` | architect | `deep` | `plan/05_breakdown/context.md`, `plan/specs/<n>-<slug>/functional-spec.md`, `plan/specs/<n>-<slug>/architecture.md`, `references/index.md` | the repos |
| Publish tickets | `plan/06_publish/` | publisher | `fast` | `plan/06_publish/context.md`, `sync.md`, `plan/specs/<n>-<slug>/tickets/*`, `references/index.md` | the repos, `plan/01_research/*`, `plan/02_explore/*` |

## Plan naming

- Specs: `plan/specs/<n>-<slug>/functional-spec.md|architecture.md`
- Tickets: `plan/specs/<n>-<slug>/tickets/<ID>.md`, with ids like `S-0014` from one
  workspace-wide sequence
- Intake: `plan/00_intake/<id>.md`
- Ideas: `ideas/<n>-<slug>/summary.md|log.md`
- Research: `plan/01_research/<n>-<slug>/<topic>.md`
- Findings: `plan/02_explore/<n>-<slug>/<repo>.md`, `plan/02_explore/<n>-<slug>/synthesis.md`
- ADRs: `plan/04_architecture/adr/NNNN-<slug>.md`
- Sync instructions: `sync.md` at the workspace root, with starters in `sync-examples/`
- Personas: `plan/<stage>/personas/<name>.md`
- Templates: `plan/<stage>/templates/<artifact>.md`

## Plan directory map

```
plan/
├── 00_intake/            # the base source (<id>.md)
├── 01_research/          # researcher (skippable)
├── 02_explore/           # explorer + synthesis (skippable)
├── 03_spec/              # analyst
├── 04_architecture/      # architect + adr/
├── 05_breakdown/         # architect
├── 06_publish/           # publisher
└── specs/                # per-change artifacts and tickets (<n>-<slug>/)
```

## Plan handoff

Tickets are the only interface out of the plan room. They're local markdown until
published; then the PM tool owns them, and the file is a frozen snapshot. A coding
agent picks one up from there, in the build room or any other harness.

## Build loop

A build change takes one ticket into one repo and ends in a pull request. It's
named by the ticket's id, and flows through nine phases, each owned by a persona.
Implement and ship are run phases (`in-progress`, then `complete`); the rest are
gated, and security can be skipped with a reason.

`ticket → requirements → design → tasks → implement → test → review → security → ship`

- **ticket** (analyst): settle what the ticket asks and why. For a planned or
  pulled ticket with `external`, read the live item through `sync.md` (**fetch**).
- **requirements** (analyst): turn the ticket into an unambiguous spec.
- **design** (architect): the smallest solution that satisfies the requirements.
- **tasks** (architect): break the design into dependency-ordered tasks.
- **implement** (coder): execute tasks, one at a time, with tests.
- **test** (qa): report pass/fail per acceptance criterion.
- **review** (reviewer): correctness, scope and test adequacy. Read-only.
- **security** (security): vulnerabilities and security debt. Read-only. Skippable,
  with a reason.
- **ship**: a branch named as `daiku status` suggests, micro-commits, and a pull
  request whose body starts from the PR template (lookup order in
  `build/05_ship/context.md`) and links the ticket, its external ids, and its spec
  and ADRs.

A test failure, or a critical or high finding, loops back with
`daiku reopen implement --reason <r>`. That clears test and review, which then run
again against the fixed code.

**One build per repo in implement.** Gating a build into implement fails while
another open build on the same repo is in implement, test, review, security or
ship. Closing that build, finishing its ship, or reopening it to tasks frees the
repo; `--force` overrides and is logged. Bare `daiku status` names each repo's
holder.

## Build routing

| Task / Intent | Directory | Persona | Model | Read | Skip |
|---|---|---|---|---|---|
| Settle the ticket | `build/01_design/` | analyst | `standard` | the build's ticket (`daiku status`), `sync.md` for a ticket with `external` | the repo, `build/02_implementation/*` |
| Write requirements | `build/01_design/` | analyst | `standard` | `build/01_design/context.md`, the build's ticket | the repo, `build/03_testing/*` |
| Design solution | `build/01_design/` | architect | `deep` | `build/01_design/context.md`, `build/<repo>/changes/<ticket-id>/requirements.md` | none |
| Break down into tasks | `build/01_design/` | architect | `deep` | `build/<repo>/changes/<ticket-id>/design.md` | none |
| Implement code | `build/02_implementation/` | coder | `standard` | `build/02_implementation/context.md`, `build/<repo>/changes/<ticket-id>/*`, the repo (`daiku repo list`) and its `AGENTS.md` | `build/04_refactoring/*` |
| Test | `build/03_testing/` | qa | `fast` | `build/03_testing/context.md`, the repo and its `AGENTS.md`, `build/<repo>/changes/<ticket-id>/requirements.md` | `build/tickets/*` |
| Review | `build/04_refactoring/` | reviewer | `deep` | `build/04_refactoring/context.md`, the repo and its `AGENTS.md`, `build/<repo>/changes/<ticket-id>/*` | `build/tickets/*` |
| Security pass | `build/04_refactoring/` | security | `deep` | `build/04_refactoring/context.md`, the repo and its `AGENTS.md` | `build/tickets/*` |
| Ship | `build/05_ship/` | none | `fast` | `build/05_ship/context.md`, `build/<repo>/changes/<ticket-id>/tasks.json`, `test-results.md`, `code-review.md` and `security-review.md`, the build's ticket | `build/02_implementation/*` |

## Build naming

- Build changes: `build/<repo>/changes/<ticket-id>/requirements.md|design.md|tasks.json|test-results.md|code-review.md|security-review.md`
- The inbox: `build/tickets/<ID>.md`, named `N-0001` when created here and
  `X-<pm-id>` when pulled from a PM tool. Planned tickets stay in
  `plan/specs/<n>-<slug>/tickets/` and are read in place.
- Personas: `build/<stage>/personas/<name>.md`
- Templates: `build/01_design/templates/<artifact>.md`, `build/05_ship/templates/pull-request.md`

## Build directory map

```
build/
├── tickets/              # the inbox: N- and X- tickets
├── 01_design/            # analyst + architect
├── 02_implementation/    # coder
├── 03_testing/           # qa
├── 04_refactoring/       # reviewer + security
├── 05_ship/              # ship: the PR template
└── <repo>/changes/       # one folder per build, named by its ticket id
```
