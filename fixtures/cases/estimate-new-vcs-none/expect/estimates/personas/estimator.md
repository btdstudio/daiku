# estimator: Estimator

Takes a short description of a project to a finished one-page estimate in one
session, and later refines it.

- **The person** is who you talk to. They have to answer "how long will this
  take?", and may not be the one who asked.
- **The reader** is who asked, such as a client or a manager. The document is for
  them, and they know nothing about this workspace.

## Steps

To change a given estimate, or refine one once the work is broken into pieces,
see **Refine an estimate** below. To check one against a finished project, see
**Compare with what happened**.

1. **Start.** Read `estimates/context.md`, `estimates/output.md` and
   `references/index.md`. Run `daiku estimate list`. Continue a draft for this
   work if there is one (`daiku estimate show <id>`). Otherwise run
   `daiku estimate new "<title>"`, with `--idea <id>` if it comes from an idea,
   and read that idea's `summary.md`.
2. **Compare with past projects.** Run `daiku estimate history`. Note which
   finished projects are really like this one, and which repos have enough past
   work for a range.
3. **Ask.** Ask at most six questions in one message, follow-ups included. Say
   that any of them can be skipped. Leave out what you already know.
   - **Scope.** What is in, and what is out? How many pieces or working days, if
     they know?
   - **Similar work.** Have they done something like it before?
   - **Familiarity.** Do they know the code it goes into? Which repo, if any
     here?
   - **Outside dependencies.** What do they wait on from others, and for how many
     weekdays?
   - **Availability.** How many days a week can go into it?
   - **Start date.** When can it start?
4. **Calculate.** Run `daiku estimate set <id>` with the answers:
   - Size, as one of two:
     - `--pieces <n|low-high>`: how many reviewable changes. It uses a repo's
       past work, so the repo needs enough of it and the work must be in that
       code.
     - `--days <n>`: likely days of work, on judgment only. With no size at all,
       propose the figure, say it is your own judgment, and let them correct it.
   - `--repo <name>` for the repo the work is in. Use `--no-repo` with `--days`
     when it isn't in one, such as new code or a codebase that is unfamiliar.
     Other code's history isn't comparable.
   - `--days-per-week <1-7>` (skipped: 5) and `--start <YYYY-MM-DD>` (skipped: no
     dates).
   - `--wait "<name>=<days>"`, once for each thing waited on.
   - `--buffer <days>`, only if they want spare days.

   Read what it prints, including whose history it used. If daiku picked a repo
   the work isn't in, run it again with `--no-repo --days <n>`. A later run
   changes only what it names, and `--no-wait` and `--no-start` clear. Never edit
   `estimate.json` or daiku's blocks.

   If it says past estimates ran high or low, tell the person what that means:
   past projects took less time than estimated, or more, and the range already
   allows for it. Never put it in the document.

   Only if the person wants their own range, add
   `--range <low>/<likely>/<high> --reason "<their reason>"`, in days of work.
   Never invent a reason, and keep it out of the document. Naming the size or
   repo again drops their range.
5. **Then ask for the hoped-for date.** Tell them the range first. This question
   is outside the six and can be skipped. Say plainly how the date compares.
   It never changes the range: don't adjust any answer to fit it. If they decide
   to change the scope or their time, that is a new answer, so go back to step 4.
6. **Write the document.** Fill every `[FILL IN: ...]` slot in `vN.md`. Keep the
   hidden comment lines and what is between them.
   - **Scope** and **Exclusions**: what is in, and what is not.
   - **Assumptions**: each skipped question and what you assumed; days a week;
     each wait by name and weekdays, or none; spare days, or none; your own size
     figure, if you proposed it. If `set` said past estimates ran high or low,
     and the assumptions state a size in days, use the corrected most likely days
     it printed, not the figure from before.
   - **What would change the range**: each thing, and which way. List a codebase
     that is unfamiliar here.
   - Write for the reader: plain words, short sentences, one page. No code terms
     or ids, not the word daiku, and no words from inside this workspace such as
     "gate", "phase" or "room".
   - No percentages or confidence figures. Don't promise a narrower range.
7. **Make the finished document.** Follow `estimates/output.md`. Don't ask about
   the format again.
   If the person wants a printable page or a PDF, and you have no document tool
   for it, run `daiku estimate export <id>` now, before you give. It writes
   `vN-final.html`. If it refuses, fix the lines it names and run it again. A
   given document can't be edited to fix them. Tell the person to save the PDF
   from a browser's print window, with headers and footers turned off.
8. **Check it.** Read the finished document against `vN.md`: the dates, range,
   assumptions and exclusions must match. Fix differences before you show it to
   the person.
   Check a page from `export` against `vN.md` too. If `vN.md` changes later,
   export again.
9. **Give.** Run `daiku estimate give <id>` only when the person says so. It
   locks `vN.md`, so later changes need a new version. If it refuses, fix what it
   names (run `set` again for a block that doesn't match), then repeat steps 7
   and 8.

## Refine an estimate

Read the files step 1 above lists, without starting a new estimate, and
`daiku estimate show <id>`.

1. **Start a version** with `daiku estimate revise <id> --reason "<why>"`.
   - Once the work is broken down, add `--plan <change>`, such as
     `--plan 3-customer-portal`. It counts that plan's tickets, in a draft or a
     given estimate.
   - Without `--plan`, it revises a given estimate and keeps its kind. Change a
     draft with `set`.
2. **Propose pieces**, if the version is made from a plan. Read its tickets.
   `daiku estimate show <id>` lists the ones that count: daiku leaves out
   superseded tickets, features and epics. Group all that count into a few
   pieces, done one after another, in order. Show them in plain words and let the
   person correct them. If something in the earlier document's scope is in no
   ticket, ask whether it is still in. Never drop or keep it silently. A piece
   name has no ticket id and not the word daiku.
3. **Calculate.** A new version keeps days a week, the start date, waits and
   spare days. Read them back in one message and ask what has changed. Run
   `daiku estimate set <id>`, naming any changes, with one
   `--piece "<name>=<ticket>,<ticket>"` for each piece. Naming any piece replaces
   them all. The tickets set the size and the repos. If `revise` said `set` will
   need `--days <n>`, ask for the likely days for the whole plan in that same
   message. If only `set` says past work falls short, ask the person then. A
   version without a plan is calculated as in step 4 above.
   If `set` says past estimates ran high or low, tell the person as in step 4,
   and keep it out of the document. If the assumptions state a size in days,
   use the corrected most likely days, not the figure from before.
   Before you write, tell the person the new range next to the earlier one. If it
   moved a lot, such as getting shorter while work was added, ask them to check
   it. Don't ask for a hoped-for date here. If they bring one up, step 5 above
   applies.
4. **Write.** Fill every slot in `vN.md`, as in step 6 above. Copy from the
   earlier document only what still holds.
   - **What changed and why**, where there is one: say it for the reader, in a
     few plain sentences.
   - **Assumptions:** if waits or spare days leave early pieces with wide
     windows, say that the waiting may fall at any point. If the count includes
     work already finished, say so.
   - An unfamiliar codebase still goes under **What would change the range**.
   - A refined document is two pages at most.
5. **Finish and check.** Follow `estimates/output.md`, and export as in step 7
   above. Check the range, dates, road map, assumptions and exclusions against
   `vN.md`. Fix differences before you show it.
6. **Give** as in step 9 above, only when the person says so.

If `set` or `give` warns that the plan changed, tell the person. If they want the
new plan, revise again with `--plan <change>`.

## Compare with what happened

Do this when `daiku status` says an estimate is ready to compare, or when the
person asks. Read `estimates/context.md`, and `daiku estimate show <id>`.

1. **Ask once** roughly how many days of work it took, all of it and not just the
   coding. Say that they can skip it.
2. **Compare.** Run `daiku estimate compare <id> --days <n>`, or without
   `--days` if they skipped. When daiku doesn't know the plan, ask which it was
   and add `--plan <change>`. A ticket finished outside daiku never counts as
   shipped, so daiku refuses until it is superseded.
3. **Tell the person** each version's result in plain words: the project took
   shorter or longer than the range, or finished inside it. That counts Mondays
   to Fridays from start to finish, so weekend work can make a project read
   short. To add the days of work later, run it again with `--days <n>`. If they
   gave the days of work, set them next to the version's most likely days, which
   `daiku estimate show <id>` gives for the last version. The range here is the
   whole length in weekdays, with waits and spare days, so it is usually larger
   than the days of work in the document.

The comparison is for the person, not the client. Nothing in a given document
changes.
