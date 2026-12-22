# estimates: estimates room

Where a project gets an estimate: a range daiku calculates, and a short document
for the person who asked. A first estimate can be refined later, such as from a
plan's tickets. An estimate has no gates and no phases, and nothing about it
goes in `STATE.json`.

## Layout

One folder per estimate, `estimates/<n>-<slug>/`.

- `estimate.json`: daiku's record of the answers, the ranges and the lock. Don't
  edit it. Its `comparison` is what happened against each given version. A
  version's `correction` is what past comparisons did to its range.
- `v1.md`: the document. Each later version adds `v2.md`, `v3.md` and so on, and
  leaves the earlier ones as they were.

In `vN.md`, daiku owns the blocks between its hidden comment lines: the answer,
the timeline and, in a version made from a plan, the road map. You and the person
own all other text, and daiku never rewrites it. Keep the comment lines as they
are.

The finished document goes beside them, as `output.md` says.
`vN-final.html` there is the page `export` writes.

## Making an estimate

Open `personas/estimator.md` and follow its steps. It also says how to refine
one, and how to compare one with what happened.

- `output.md` says where the finished document goes. It is yours to edit.
- `output-examples/` holds starters for it.

## Commands

- `daiku estimate new <title> [--idea <id>]` starts an estimate.
- `daiku estimate set <id>` saves the answers, calculates the range and rewrites
  the blocks. Size is `--pieces` (a count or a range such as `5-10`) or
  `--days`. A later `set` replaces only what it names.
- `daiku estimate revise <id> --reason <r> [--plan <change>]` starts a new
  version. With `--plan`, the plan's tickets set the size, and `set` takes
  `--piece "<name>=<ticket>,<ticket>"` once for each piece of the road map.
  Without it, the estimate must have been given.
- `daiku estimate export <id> [--out <path>]` writes the document as a printable
  page, by default `vN-final.html`. Use it when the person wants a printable
  page or a PDF and you have no document tool for it. It refuses markdown the
  page can't show, such as italics, nested lists, code or images, and names each
  line. On a draft it also refuses what `give` refuses. It won't replace a page
  someone has edited.
- `daiku estimate give <id>` locks the document once it's handed over. It refuses
  unfilled `[FILL IN: ...]` slots, ticket ids and the word daiku.
- `daiku estimate compare <id> [--days <n>] [--plan <change>]` compares each
  given version with the plan, once all its tickets have shipped. `--days` is
  the work it took. `--plan` names the plan when daiku doesn't know it.
- `daiku estimate list` and `daiku estimate show <id>` read estimates.
- `daiku estimate history` shows the past work there is to go on.

A given version is locked: `set` and a second `give` refuse it. `revise` starts
the next one.

Under `vcs: git`, daiku neither logs nor commits estimates, so commit them
yourself.

## What later estimates learn from

The first given version of each compared estimate, one for each basis (past work
or judgment). The measure is the days of work given to `compare`, or else the
active days in `LOG.md`. A new range is corrected only by comparisons on the same
basis. A range the person gave teaches judgment only, and is never scaled.
`set` and `show` tell the person when past estimates ran high or low.

## Templates

`daiku estimate new` and `revise` use built-in copies of `templates/first.md`
and `templates/refined.md`, so an edit to either file here has no effect.
