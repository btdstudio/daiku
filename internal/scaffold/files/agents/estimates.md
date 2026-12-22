## Estimates

An estimate answers "how long will this take?" before the work is planned. daiku
calculates the range, you write the rest of a one-page document, and `daiku
estimate give <id>` locks it once the person hands it over. Start one with `daiku
estimate new "Title"`, and read `estimates/context.md`.

## Estimates routing

| Task / Intent | Directory | Persona | Model | Read | Skip |
|---|---|---|---|---|---|
| Make a first estimate | `estimates/` | estimator | `standard` | `estimates/context.md`, `estimates/output.md`, `estimates/<n>-<slug>/*`, `references/index.md` | `plan/specs/*`, the repos |
