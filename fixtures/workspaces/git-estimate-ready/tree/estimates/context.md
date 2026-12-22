# estimates: estimates room

Where a project gets a first estimate: a range daiku calculates, and a one-page
document for the person who asked. An estimate has no gates and no phases, and
nothing about it goes in `STATE.json`.

## Layout

One folder per estimate, `estimates/<n>-<slug>/`. daiku writes two files in it.

- `estimate.json`: daiku's record of the answers, the ranges and the lock. Don't
  edit it.
- `v1.md`: the document. daiku owns the two blocks between its hidden comment
  lines, the answer and the timeline. You and the person own all other text, and
  daiku never rewrites it. Keep the comment lines as they are.

The finished document goes beside them, as `output.md` says.
`vN-final.html` there is the page `export` writes.

## Making an estimate

Open `personas/estimator.md` and follow its steps.

- `output.md` says where the finished document goes. It is yours to edit.
- `output-examples/` holds starters for it.

## Commands

- `daiku estimate new <title> [--idea <id>]` starts an estimate.
- `daiku estimate set <id>` saves the answers, calculates the range and rewrites
  the two blocks. Size is `--pieces` (a count or a range such as `5-10`) or
  `--days`. A later `set` replaces only what it names.
- `daiku estimate export <id> [--out <path>]` writes the document as a printable
  page, by default `vN-final.html`. Use it when the person wants a printable
  page or a PDF and you have no document tool for it. It refuses markdown the
  page can't show, such as italics, nested lists, code or images, and names each
  line. On a draft it also refuses what `give` refuses. It won't replace a page
  someone has edited.
- `daiku estimate give <id>` locks the document once it's handed over. It refuses
  unfilled `[FILL IN: ...]` slots, ticket ids and the word daiku.
- `daiku estimate list` and `daiku estimate show <id>` read estimates.
- `daiku estimate history` shows the past work there is to go on.

A given version is locked: `set` and a second `give` refuse it.

Under `vcs: git`, daiku neither logs nor commits estimates, so commit them
yourself.

## Templates

`daiku estimate new` uses a built-in copy of `templates/first.md`, so an edit to
the file here has no effect on new estimates.
