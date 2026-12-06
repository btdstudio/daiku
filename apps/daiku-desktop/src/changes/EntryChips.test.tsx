import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { type Choice, resolveChoice } from "./choice";
import { EntryChips } from "./EntryChips";
import { FileList } from "./FileList";
import { phaseStrip } from "@/plan/phaseStrip";
import { build } from "@/board/fixtures";
import type { ArtifactList } from "@/generated/ArtifactList";

const BUILD_PHASES = [
  "ticket",
  "requirements",
  "design",
  "tasks",
  "implement",
  "test",
  "review",
  "security",
  "ship",
];

const LIST: ArtifactList = {
  change: build("N-1", { phase: "design", gates: { ticket: "approved", requirements: "approved" } }),
  phases: BUILD_PHASES,
  artifacts: [
    { phase: "requirements", path: "build/daiku/changes/N-1/requirements.md" },
    { phase: "design", path: "build/daiku/changes/N-1/design.md" },
  ],
  other: ["build/daiku/changes/N-1/notes.md"],
};

/** Stands in for N-0042: a "Ticket" lead entry, chosen by default, reset by `k`. */
function Host({ k, list = LIST }: { k: string; list?: ArtifactList }) {
  const start: { key: string; choice: Choice } = { key: k, choice: { entry: { kind: "lead" }, file: null } };
  const [pick, setPick] = useState(start);
  if (pick.key !== k) setPick(start);
  const choice = pick.key === k ? pick.choice : start.choice;
  const strip = phaseStrip(list);
  const r = resolveChoice(strip, list.other, choice);
  if (!r) return null;
  return (
    <div>
      <EntryChips
        strip={strip}
        hasOther={list.other.length > 0}
        lead={{ label: "Ticket" }}
        entry={r.entry}
        onChoose={(entry) => setPick({ key: k, choice: { entry, file: null } })}
      />
      {r.entry.kind === "lead" ? (
        <p>ticket content</p>
      ) : (
        <FileList
          files={r.files}
          file={r.file}
          onPick={(file) => setPick({ key: k, choice: { entry: r.entry, file } })}
        />
      )}
    </div>
  );
}

const chip = (name: string) => screen.getByRole("button", { name: new RegExp(`^${name}`) });
const pressed = () =>
  screen
    .getAllByRole("button")
    .filter((b) => b.getAttribute("aria-pressed") === "true")
    .map((b) => b.querySelector("span")?.textContent);

describe("EntryChips", () => {
  afterEach(cleanup);

  it("draws a lead chip first and Other last, with no status, icon or current mark", () => {
    render(<Host k="a" />);
    const chips = [...screen.getByRole("group", { name: "Phases" }).querySelectorAll("button")];
    expect(chips).toHaveLength(11);
    for (const b of [chips[0], chips[10]]) {
      expect(b.querySelector("svg")).toBeNull();
      expect(b.querySelectorAll("span")).toHaveLength(1);
      expect(b.getAttribute("aria-current")).toBeNull();
      expect(b.getAttribute("title")).toBeNull();
      expect(b.className).not.toContain("line-through");
    }
    expect(chips[0].textContent).toBe("Ticket");
    expect(chips[10].textContent).toBe("Other");
    expect(chips[1].textContent).toBe("ticketapproved");
  });

  it("omits Other when there are no other files", () => {
    render(<Host k="a" list={{ ...LIST, other: [] }} />);
    expect(screen.queryByRole("button", { name: "Other" })).toBeNull();
  });

  it("presses the lead and no phase by default, and shows the host's content", () => {
    render(<Host k="a" />);
    expect(pressed()).toEqual(["Ticket"]);
    expect(screen.getByText("ticket content")).toBeTruthy();
    expect(screen.queryByRole("list", { name: "Files" })).toBeNull();
  });

  it("shows a phase's files on a phase click, and the lead again on the lead", () => {
    render(<Host k="a" />);
    fireEvent.click(chip("design"));
    expect(pressed()).toEqual(["design"]);
    expect(screen.getByRole("button", { name: "Ticket" }).getAttribute("aria-pressed")).toBe("false");
    expect(screen.queryByText("ticket content")).toBeNull();
    const files = screen.getByRole("list", { name: "Files" }).querySelectorAll("button");
    expect([...files].map((b) => b.textContent)).toEqual(["build/daiku/changes/N-1/design.md"]);
    fireEvent.click(screen.getByRole("button", { name: "Ticket" }));
    expect(pressed()).toEqual(["Ticket"]);
    expect(screen.getByText("ticket content")).toBeTruthy();
  });

  it("presses Other alone and lists the other files", () => {
    render(<Host k="a" />);
    fireEvent.click(screen.getByRole("button", { name: "Other" }));
    expect(pressed()).toEqual(["Other"]);
    expect(screen.getByRole("button", { name: "build/daiku/changes/N-1/notes.md" })).toBeTruthy();
  });

  it("returns to the lead when the host's key changes", () => {
    const { rerender } = render(<Host k="a" />);
    fireEvent.click(chip("design"));
    expect(pressed()).toEqual(["design"]);
    rerender(<Host k="b" />);
    expect(pressed()).toEqual(["Ticket"]);
  });
});

describe("FileList", () => {
  afterEach(cleanup);
  const files = (n: number) => Array.from({ length: n }, (_, i) => `f/${i}.md`);

  it("bounds its height above 8 files, not at 8 or fewer", () => {
    const { rerender } = render(<FileList files={files(9)} file={null} onPick={() => {}} />);
    const cls = () => screen.getByRole("list", { name: "Files" }).className;
    expect(cls()).toContain("max-h-48");
    expect(cls()).toContain("overflow-y-auto");
    rerender(<FileList files={files(8)} file={null} onPick={() => {}} />);
    expect(cls()).not.toContain("max-h-48");
    rerender(<FileList files={files(3)} file={null} onPick={() => {}} />);
    expect(cls()).not.toContain("overflow-y-auto");
  });

  it("marks the shown file and reports a pick", () => {
    const picks: string[] = [];
    render(<FileList files={files(2)} file="f/1.md" onPick={(f) => picks.push(f)} />);
    expect(screen.getByRole("button", { name: "f/1.md" }).getAttribute("aria-current")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "f/0.md" }));
    expect(picks).toEqual(["f/0.md"]);
  });

  it("renders markup in a file name as literal text", () => {
    const { container } = render(<FileList files={["x/<b>x</b>.md"]} file={null} onPick={() => {}} />);
    expect(screen.getByText("x/<b>x</b>.md")).toBeTruthy();
    expect(container.querySelector("b")).toBeNull();
  });
});
