import { act, cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { loader, MAX_SOURCE, RENDER_MS, resetRenderForTests } from "./diagram/render";
import { FrontMatter } from "./FrontMatter";
import { Markdown } from "./Markdown";

const openUrl = vi.hoisted(() => vi.fn(() => Promise.resolve()));
vi.mock("@/lib/bridge", async () => ({
  ...(await import("@/test/bridgeMock")).bridgeMock(),
  openUrl,
}));

const mermaid = vi.hoisted(() => ({ initialize: vi.fn(), render: vi.fn() }));
vi.mock("mermaid", () => ({ default: mermaid }));

const SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><g><rect width="10" height="10"/></g></svg>';
const HOSTILE_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><script>alert(1)</script><a href="javascript:alert(1)"><text>x</text></a></svg>';

const block = (body: string) => "```mermaid\n" + body + "\n```\n";

afterEach(() => {
  cleanup();
  openUrl.mockClear();
  vi.useRealTimers();
  vi.restoreAllMocks();
  mermaid.initialize.mockReset();
  mermaid.render.mockReset();
  resetRenderForTests();
});

const GFM = "| a | b |\n|---|---|\n| 1 | 2 |\n\n- [x] done\n- [ ] todo\n\n```ts\nconst x = 1;\n```\n";

describe("Markdown", () => {
  it("renders a table, task list and unhighlighted code (AC1)", () => {
    const { container } = render(<Markdown source={GFM} />);
    expect(container.querySelector("table")).not.toBeNull();
    const boxes = container.querySelectorAll('input[type="checkbox"]');
    expect(boxes).toHaveLength(2);
    boxes.forEach((b) => expect((b as HTMLInputElement).disabled).toBe(true));
    const code = container.querySelector("pre > code");
    expect(code?.textContent).toContain("const x = 1;");
    expect(code?.className).toContain("font-mono");
    expect(code?.querySelector("span")).toBeNull();
  });

  it("drops raw HTML (AC2)", () => {
    const { container } = render(
      <Markdown source={"<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\ntext"} />,
    );
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("[onerror]")).toBeNull();
  });

  it("links only https (AC5)", () => {
    const source = [
      "[a](https://example.com/a)",
      "[b](http://example.com/b)",
      "[c](file:///etc/passwd)",
      "[d](javascript:alert(1))",
      "[e](./rel.md)",
      "[f](mailto:a@b)",
      "[g](data:text/html,x)",
    ].join("\n\n");
    const { container } = render(<Markdown source={source} />);
    const links = container.querySelectorAll("a");
    expect(links).toHaveLength(1);
    expect(links[0].getAttribute("href")).toBe("https://example.com/a");
    for (const t of ["b", "c", "d", "e", "f", "g"]) expect(container.textContent).toContain(t);
    const click = new MouseEvent("click", { bubbles: true, cancelable: true });
    links[0].dispatchEvent(click);
    expect(click.defaultPrevented).toBe(true);
    expect(openUrl).toHaveBeenCalledTimes(1);
    expect(openUrl).toHaveBeenCalledWith("https://example.com/a");
  });

  it("shows an image as its alt text and loads nothing (AC5)", () => {
    const { container } = render(<Markdown source="![alt text](https://x/y.png)" />);
    expect(container.querySelector("img")).toBeNull();
    expect(container.textContent).toContain("alt text");
  });

  it("holds all at once (AC10)", () => {
    const { container } = render(
      <Markdown source={`${GFM}\n<script>alert(1)</script>\n\nbell \\x1b[31m here\n`} />,
    );
    expect(container.querySelector("table")).not.toBeNull();
    expect(container.querySelector("pre > code")).not.toBeNull();
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
    expect(container.textContent).toContain("\\x1b[31m");
  });

  it("renders standalone, with the front-matter block (AC9)", () => {
    const { container } = render(
      <>
        <FrontMatter text={"title: x"} />
        <Markdown source="# Head" />
      </>,
    );
    expect(container.querySelector("pre")?.textContent).toBe("title: x");
    expect(container.querySelector("h1")?.textContent).toBe("Head");
  });

  it("an in-page link doesn't navigate", () => {
    const { container } = render(<Markdown source="[top](#top)" />);
    const a = container.querySelector("a") as HTMLAnchorElement;
    expect(fireEvent.click(a)).toBe(false);
    expect(openUrl).not.toHaveBeenCalled();
  });

  it("keeps a non-mermaid fenced block as code (AC15)", () => {
    mermaid.render.mockResolvedValue({ svg: SVG });
    const { container } = render(<Markdown source={"```ts\nconst a = 1;\n```\n"} />);
    expect(container.querySelector("pre > code")?.textContent).toContain("const a = 1;");
    expect(container.querySelector("button")).toBeNull();
    expect(mermaid.render).not.toHaveBeenCalled();
  });
});

describe("Markdown mermaid blocks", () => {
  it("renders a block as an image button, and the rest of the file too (AC1)", async () => {
    mermaid.render.mockResolvedValue({ svg: SVG });
    const { container } = render(<Markdown source={`# Head\n\n${block("flowchart LR\n a-->b")}\ntail`} />);
    await waitFor(() => expect(container.querySelector("button img")).not.toBeNull());
    const img = container.querySelector("button img") as HTMLImageElement;
    expect(img.getAttribute("src")?.startsWith("data:image/svg+xml")).toBe(true);
    expect(container.querySelector("button")?.getAttribute("aria-label")).toBe("Diagram 1, open larger");
    expect(container.querySelector("h1")?.textContent).toBe("Head");
    expect(container.textContent).toContain("tail");
    expect(mermaid.render.mock.calls[0][1]).toBe("flowchart LR\n a-->b");
  });

  it("shows the source while waiting", () => {
    mermaid.render.mockReturnValue(new Promise(() => {}));
    const { container } = render(<Markdown source={block("flowchart LR\n a-->b")} />);
    expect(container.querySelector("pre")?.textContent).toBe("flowchart LR\n a-->b");
  });

  it("numbers blocks in document order, nested in a list too", async () => {
    mermaid.render.mockResolvedValue({ svg: SVG });
    const source = `${block("graph TD\n a-->b")}\n- item\n\n  ${"```mermaid\n  graph TD\n  c-->d\n  ```"}\n`;
    const { container } = render(<Markdown source={source} />);
    await waitFor(() => expect(container.querySelectorAll("button")).toHaveLength(2));
    const labels = [...container.querySelectorAll("button")].map((b) => b.getAttribute("aria-label"));
    expect(labels).toEqual(["Diagram 1, open larger", "Diagram 2, open larger"]);
    expect(container.querySelector("li button")).not.toBeNull();
  });

  it("shows the first error line and the source on failure (AC3)", async () => {
    mermaid.render.mockRejectedValue(new Error("Parse error on line 2:\nsecret excerpt"));
    const { container } = render(<Markdown source={`${block("bad [")}\nafter`} />);
    await waitFor(() => expect(container.textContent).toContain("Diagram couldn't be rendered: Parse error on line 2:"));
    expect(container.textContent).not.toContain("secret excerpt");
    expect(container.querySelector("pre")?.textContent).toBe("bad [");
    expect(container.textContent).toContain("after");
  });

  it("puts only an inert image in the DOM, even for a hostile SVG (AC4)", async () => {
    mermaid.render.mockResolvedValue({ svg: HOSTILE_SVG });
    const { container } = render(<Markdown source={block("graph TD\n a-->b")} />);
    await waitFor(() => expect(container.querySelector("img")).not.toBeNull());
    expect(container.querySelector("svg")).toBeNull();
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("a")).toBeNull();
    expect(container.querySelector("img")?.getAttribute("src")?.startsWith("data:image/svg+xml")).toBe(true);
  });

  it("never loads Mermaid for a file without blocks (AC11)", async () => {
    const load = vi.spyOn(loader, "load");
    render(<Markdown source={GFM} />);
    await act(async () => {});
    expect(load).not.toHaveBeenCalled();
  });

  it("renders no more than 20 diagrams per file (AC13)", async () => {
    mermaid.render.mockResolvedValue({ svg: SVG });
    const source = Array.from({ length: 21 }, (_, i) => block(`graph TD\n a${i}-->b`)).join("\n");
    const { container } = render(<Markdown source={source} />);
    await waitFor(() => expect(container.querySelectorAll("button")).toHaveLength(20));
    expect(container.textContent).toContain("Diagram not rendered: this file has more than 20");
    expect(mermaid.render).toHaveBeenCalledTimes(20);
  });

  it("skips an oversize source without rendering it (AC13)", async () => {
    const { container } = render(<Markdown source={block("x".repeat(MAX_SOURCE + 1))} />);
    expect(container.textContent).toContain("Diagram not rendered: over 20,000 characters");
    expect(mermaid.render).not.toHaveBeenCalled();
  });

  it("gives up on a slow render and shows the source (AC13)", async () => {
    vi.useFakeTimers();
    mermaid.render.mockReturnValue(new Promise(() => {}));
    const { container } = render(<Markdown source={block("graph TD\n slow-->b")} />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(RENDER_MS + 1);
    });
    expect(container.textContent).toContain("Diagram not rendered: took too long");
    expect(container.querySelector("pre")?.textContent).toBe("graph TD\n slow-->b");
  });
});
