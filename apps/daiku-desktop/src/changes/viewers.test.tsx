import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { JsonView, NoPreview, TextView, viewerFor } from "./viewers";

afterEach(cleanup);

// A backslash, so the escapes below are built here and never written as live characters.
const BS = String.fromCharCode(92);

describe("viewerFor", () => {
  it.each([
    ["a.md", "markdown"],
    ["A.MD", "markdown"],
    ["x.markdown", "markdown"],
    ["t.json", "json"],
    ["T.JSON", "json"],
    ["a.jsonl", "text"],
    ["Makefile", "text"],
    [".env", "text"],
    ["dir.d/file", "text"],
    ["a.b.json", "json"],
  ])("%s is %s", (path, kind) => {
    expect(viewerFor(path)).toBe(kind);
  });
});

describe("JsonView", () => {
  it("pretty-prints with two spaces", () => {
    const { container } = render(<JsonView text={'{"a":[1,2]}'} />);
    expect(container.querySelector("pre")?.textContent).toBe('{\n  "a": [\n    1,\n    2\n  ]\n}');
  });

  it("shows invalid input as it is", () => {
    const { container } = render(<JsonView text={"{not json"} />);
    expect(container.querySelector("pre")?.textContent).toBe("{not json");
  });

  it("shows deeply nested input raw without pretty-printing it", () => {
    const spy = vi.spyOn(JSON, "stringify");
    const text = "[".repeat(5000) + "]".repeat(5000);
    const { container } = render(<JsonView text={text} />);
    expect(container.querySelector("pre")?.textContent).toBe(text);
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it("shows many sibling nests raw", () => {
    const nest = "[".repeat(500) + "]".repeat(500);
    const text = "[" + Array(200).fill(nest).join(",") + "]";
    const { container } = render(<JsonView text={text} />);
    expect(container.querySelector("pre")?.textContent).toBe(text);
  });

  it("ignores brackets and escaped quotes inside strings", () => {
    const text = '{"a": "[[[' + BS + '"]]]", "b": {"c": [1, 2]}}';
    const { container } = render(<JsonView text={text} />);
    expect(container.querySelector("pre")?.textContent).toBe(JSON.stringify(JSON.parse(text), null, 2));
  });

  const HIDDEN_CASES: [string, number, string][] = [
    ["U+202E", 0x202e, BS+"u202e"],
    ["U+200B", 0x200b, BS+"u200b"],
    ["tag U+E0041", 0xe0041, BS+"udb40"+BS+"udc41"],
    ["C1 U+0085", 0x85, BS+"u0085"],
    ["DEL U+007F", 0x7f, BS+"u007f"],
  ];

  it.each(HIDDEN_CASES)("shows %s as a JSON escape, not the live character (live in the text)", (_n, cp, esc) => {
    const ch = String.fromCodePoint(cp);
    const { container } = render(<JsonView text={`{"a":"x${ch}y"}`} />);
    const shown = container.querySelector("pre")?.textContent ?? "";
    expect(shown).toContain(`"x${esc}y"`);
    expect(shown).not.toContain(ch);
    expect(JSON.parse(shown).a).toBe(`x${ch}y`);
  });

  it.each(HIDDEN_CASES)("shows %s as a JSON escape, not the live character (escaped in the text)", (_n, cp, esc) => {
    const ch = String.fromCodePoint(cp);
    const hex = cp > 0xffff ? esc : BS + "u" + cp.toString(16).padStart(4, "0");
    const { container } = render(<JsonView text={`{"a":"x${hex}y"}`} />);
    const shown = container.querySelector("pre")?.textContent ?? "";
    expect(shown).toContain(`"x${esc}y"`);
    expect(shown).not.toContain(ch);
  });

  it("shows nothing for empty input and does not throw", () => {
    const { container } = render(<JsonView text="" />);
    expect(container.querySelector("pre")?.textContent).toBe("");
  });
});

describe("TextView", () => {
  it("shows markup as literal text", () => {
    const { container } = render(<TextView text="<b>x</b>" />);
    expect(container.querySelector("b")).toBeNull();
    expect(container.querySelector("pre")?.textContent).toBe("<b>x</b>");
  });

  it("shows an escaped control character as written", () => {
    const { container } = render(<TextView text={"x\\x1b[31m"} />);
    expect(container.querySelector("pre")?.textContent).toBe("x\\x1b[31m");
  });
});

describe("NoPreview", () => {
  it("shows the path as literal text", () => {
    const { container } = render(<NoPreview path="<i>a</i>.bin" />);
    expect(container.querySelector("i")).toBeNull();
    expect(screen.getByText("No preview")).toBeTruthy();
    expect(screen.getByText("<i>a</i>.bin")).toBeTruthy();
  });

  it("shows the size in MiB to one decimal", () => {
    render(<NoPreview path="a.bin" bytes={1048577} />);
    expect(screen.getByText("1.0 MiB")).toBeTruthy();
  });

  it("shows no size without bytes", () => {
    render(<NoPreview path="a.bin" />);
    expect(screen.queryByText(/MiB/)).toBeNull();
  });
});
