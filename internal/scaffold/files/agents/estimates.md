## Estimates

An estimate answers "how long will this take?", before the work is planned or
after. daiku calculates the range, you write the rest of a short document, and
`daiku estimate give <id>` locks it once the person hands it over. Start one with
`daiku estimate new "Title"`. Refine one, such as from a plan's tickets, with
`daiku estimate revise <id> --reason <r>`. Read `estimates/context.md`.

## Estimates routing

| Task / Intent | Directory | Persona | Model | Read | Skip |
|---|---|---|---|---|---|
| Make a first estimate | `estimates/` | estimator | `standard` | `estimates/context.md`, `estimates/output.md`, `estimates/<n>-<slug>/*`, `references/index.md` | `plan/specs/*`, the repos |
| Refine an estimate from a plan | `estimates/` | estimator | `standard` | `estimates/context.md`, `estimates/output.md`, `estimates/<n>-<slug>/*`, `plan/specs/<n>-<slug>/tickets/*`, `references/index.md` | the repos |
| Compare an estimate with what happened | `estimates/` | estimator | `standard` | `estimates/context.md`, `estimates/<n>-<slug>/*`, `references/index.md` | `plan/specs/*`, the repos |
