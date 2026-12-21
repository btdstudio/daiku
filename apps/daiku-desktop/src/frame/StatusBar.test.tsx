import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, renderHook, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import { makeView, row, ticket } from "@/board/fixtures";
import { FailureError } from "@/data/envelope";
import { makeQueryClient } from "@/data/queryClient";
import type { View } from "@/generated/View";
import { StatusBar } from "./StatusBar";
import { useNudge } from "./useNudge";

afterEach(cleanup);

describe("StatusBar", () => {
  it("shows the active change and its phase beside the workspace and tab", () => {
    const { container } = render(
      <StatusBar
        fold="wide"
        name="ws"
        tab="build"
        active={{ name: "S-0023", phase: "implement" }}
        nudge={null}
      />,
    );
    expect(container.textContent).toBe("ws · Build · S-0023 implement");
  });

  it("keeps the name-only tab rule below wide, and shows the active change", () => {
    const { container } = render(
      <StatusBar fold="folded" name="ws" tab="plan" active={{ name: "4-x", phase: "spec" }} nudge={null} />,
    );
    expect(container.textContent).toBe("ws · 4-x spec");
  });

  it("shows nothing extra without an active change", () => {
    const { container } = render(<StatusBar fold="wide" name="ws" tab="plan" nudge={null} />);
    expect(container.textContent).toBe("ws · Plan");
    expect(container.querySelector('[data-slot="active"]')).toBeNull();
  });

  it("renders the nudge as an amber button with its text as the title", () => {
    const onNudge = vi.fn();
    render(<StatusBar fold="wide" name="ws" tab="build" nudge="Next: N-1 is a draft." onNudge={onNudge} />);
    const b = screen.getByRole("button", { name: "Next: N-1 is a draft." });
    expect(b.getAttribute("title")).toBe("Next: N-1 is a draft.");
    expect(b.className).toContain("text-attention-ink");
    expect(b.className).toContain("truncate");
    fireEvent.click(b);
    expect(onNudge).toHaveBeenCalledOnce();
  });

  it("shows text without a button when it is not clickable, and nothing for null", () => {
    const { rerender } = render(
      <StatusBar fold="wide" name="ws" tab="build" nudge="Nothing is waiting on you" />,
    );
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("Nothing is waiting on you")).toBeTruthy();
    rerender(<StatusBar fold="wide" name="ws" tab="build" nudge={null} />);
    expect(screen.queryByRole("button")).toBeNull();
    expect(document.querySelector('[data-slot="nudge"]')).toBeNull();
  });

  it("renders a control-character id as text, with no HTML", () => {
    const text = "Next: <img src=x onerror=1> \\x1b[0m";
    const { container } = render(
      <StatusBar fold="wide" name="ws" tab="build" nudge={text} onNudge={() => {}} />,
    );
    expect(container.querySelector("img")).toBeNull();
    expect(screen.getByRole("button").textContent).toBe(text);
  });

  it("shows the warnings on one line, beside the active change and the nudge", () => {
    const { container } = render(
      <StatusBar
        fold="wide"
        name="ws"
        tab="build"
        active={{ name: "S-0019", phase: "implement" }}
        warnings={["status warning", "next warning"]}
        nudge="Next: N-1 is a draft."
        onNudge={() => {}}
      />,
    );
    const feedback = container.querySelector('[data-slot="feedback"]') as HTMLElement;
    expect(feedback.textContent).toBe("status warning · next warning");
    expect(feedback.className).toContain("truncate");
    expect(container.querySelectorAll("p")).toHaveLength(0);
    expect(screen.queryByRole("alert")).toBeNull();
    const bar = container.querySelector("footer") as HTMLElement;
    expect(bar.className).toContain("h-[30px]");
    expect(bar.textContent).toContain("ws · Build · S-0019 implement");
    expect(screen.getByRole("button", { name: "Next: N-1 is a draft." })).toBeTruthy();
  });

  it("shows a next failure beside the kept nudge, with the kind visible before long warnings", () => {
    const onNudge = vi.fn();
    const { container } = render(
      <StatusBar
        fold="wide"
        name="ws"
        tab="build"
        warnings={["a long warning that should truncate before it hides the failure"]}
        error={new FailureError({ schema: 1, error: { kind: "Io", message: "disk went away" } })}
        nudge="Next: N-1 is a draft."
        onNudge={onNudge}
      />,
    );
    const feedback = container.querySelector('[data-slot="feedback"]') as HTMLElement;
    expect(feedback.textContent).toBe(
      "Io: disk went away · a long warning that should truncate before it hides the failure",
    );
    expect(feedback.className).toContain("truncate");
    expect((container.querySelector("footer") as HTMLElement).className).toContain("h-[30px]");
    fireEvent.click(screen.getByRole("button", { name: "Next: N-1 is a draft." }));
    expect(onNudge).toHaveBeenCalledOnce();
  });

  it("puts the nudge after the location, with a separator and a capped location", () => {
    const { container } = render(
      <StatusBar
        fold="wide"
        name="ws"
        tab="build"
        active={{ name: "S-0024", phase: "ship" }}
        nudge="Next: start publish for 1-x"
        onNudge={() => {}}
      />,
    );
    expect(container.textContent).toBe("ws · Build · S-0024 ship·Next: start publish for 1-x");
    const location = (container.querySelector("footer") as HTMLElement).firstElementChild as HTMLElement;
    expect(location.className).toContain("max-w-1/2");
    expect(location.className).toContain("truncate");
    const button = screen.getByRole("button", { name: "Next: start publish for 1-x" });
    expect(button.className).toContain("text-left");
    expect(button.className).toContain("focus-visible:ring-inset");
  });

  it("puts the nudge before the warnings, and only the warnings give up width", () => {
    const { container } = render(
      <StatusBar
        fold="wide"
        name="ws"
        tab="build"
        warnings={["a long warning"]}
        nudge="Next: N-1 is a draft."
        onNudge={() => {}}
      />,
    );
    const button = screen.getByRole("button", { name: "Next: N-1 is a draft." });
    const feedback = container.querySelector('[data-slot="feedback"]') as HTMLElement;
    expect(button.compareDocumentPosition(feedback) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(button.className).toContain("shrink-0");
    expect(button.className).toContain("max-w-full");
    expect(feedback.className).not.toContain("shrink-0");
  });

  it("has no separator without a workspace name", () => {
    const { container } = render(
      <StatusBar fold="wide" name={null} tab="build" nudge="Nothing is waiting on you" />,
    );
    expect(container.querySelector('[data-slot="separator"]')).toBeNull();
    expect(container.textContent).toBe("Nothing is waiting on you");
  });

  it("adds nothing for no warnings, keeping the 30px bar and its left text", () => {
    const { container } = render(<StatusBar fold="folded" name="ws" tab="plan" nudge={null} />);
    expect(container.querySelector('[data-slot="feedback"]')).toBeNull();
    expect((container.querySelector("footer") as HTMLElement).className).toContain("h-[30px]");
    expect(container.textContent).toBe("ws");
  });
});

const N20 = ticket("N-0020", { status: "draft", change: "", inbox: true, path: "build/tickets/N-0020.md" });
const LONG = "Next: N-0020 is a draft. Start its build when you're ready.";

/** The `view` data with N-0020 marked next, or with nothing waiting. */
const waiting = (on: boolean) =>
  makeView(
    on
      ? {
          columns: { draft: [row(N20, "draft")] },
          ticket: N20.path,
          nudge: { long: LONG, short: "Next: N-0020 · draft", target: { kind: "ticket", path: N20.path } },
        }
      : {},
  );

type ViewReply =
  | { ok: true; data: View; warnings?: string[] }
  | { ok: false; error: { kind: string; message: string } };

/** Core's replies: `view` as the test asks (data, warnings or a failure). */
function serve(v: ViewReply) {
  const replies: Record<string, unknown> = {
    view: v.ok
      ? { schema: 1, data: v.data, warnings: v.warnings ?? [] }
      : { schema: 1, error: v.error },
  };
  vi.mocked(invoke).mockImplementation(async (cmd: string) =>
    cmd in replies ? replies[cmd] : { schema: 1, data: null, warnings: [] },
  );
}

function nudged() {
  const client = makeQueryClient();
  const Wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  return renderHook(() => useNudge("/w", "wide"), { wrapper: Wrapper });
}

describe("useNudge warnings and errors", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());

  it("exposes the view's warnings, leaving the text, marks and target alone", async () => {
    serve({ ok: true, data: waiting(true), warnings: ["view warning"] });
    const { result } = nudged();

    await waitFor(() =>
      expect(result.current.text).toBe(LONG),
    );
    expect(result.current.warnings).toEqual(["view warning"]);
    expect(result.current.error).toBeNull();
    expect(result.current.nextTicket).toBe(N20.path);
    expect(result.current.buildGroup).toBe("draft");
    expect(result.current.target()).toEqual({
      tab: "build",
      sel: { kind: "ticket", key: N20.path },
    });
  });

  it("has no warnings when the view carries none", async () => {
    serve({ ok: true, data: waiting(false) });
    const { result } = nudged();

    await waitFor(() => expect(result.current.text).toBe("Nothing is waiting on you"));
    expect(result.current.warnings).toEqual([]);
    expect(result.current.error).toBeNull();
    expect(result.current.target()).toBeNull();
  });

  it("keeps the last nudge when a later view read fails (AC1)", async () => {
    serve({ ok: true, data: waiting(true) });
    const client = makeQueryClient();
    const Wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useNudge("/w", "wide"), { wrapper: Wrapper });
    await waitFor(() => expect(result.current.nextTicket).toBe(N20.path));

    serve({ ok: false, error: { kind: "Io", message: "disk went away" } });
    await client.invalidateQueries({ queryKey: ["/w", "view"] });
    await waitFor(() => expect(result.current.error).toBeTruthy());
    expect(result.current.text).toBe(LONG);
    expect(result.current.nextTicket).toBe(N20.path);
  });

  it("shows a failure when view has never loaded (AC2)", async () => {
    serve({ ok: false, error: { kind: "Io", message: "disk went away" } });
    const { result } = nudged();
    await waitFor(() => expect(result.current.error).toBeTruthy());
    expect(result.current.text).toBeNull();
    expect(result.current.target()).toBeNull();
  });

  it("clears the failure when view succeeds again (AC3)", async () => {
    serve({ ok: false, error: { kind: "Io", message: "disk went away" } });
    const client = makeQueryClient();
    const Wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useNudge("/w", "wide"), { wrapper: Wrapper });
    await waitFor(() => expect(result.current.error).toBeTruthy());

    serve({ ok: true, data: waiting(true) });
    await client.invalidateQueries({ queryKey: ["/w", "view"] });
    await waitFor(() => expect(result.current.error).toBeNull());
    expect(result.current.text).toBe(LONG);
  });

  describe("through the status bar", () => {
    const FAILED = "Io: disk went away";

    function Harness() {
      const nudge = useNudge("/w", "wide");
      return (
        <StatusBar
          fold="wide"
          name="ws"
          tab="build"
          error={nudge.error}
          warnings={nudge.warnings}
          nudge={nudge.text}
          onNudge={() => {}}
        />
      );
    }

    function renderBar() {
      const client = makeQueryClient();
      const view = render(
        <QueryClientProvider client={client}>
          <Harness />
        </QueryClientProvider>,
      );
      return { client, ...view };
    }

    const feedback = (c: HTMLElement) => c.querySelector('[data-slot="feedback"]') as HTMLElement | null;

    it("keeps the nudge and shows the failure text when a later view read fails", async () => {
      serve({ ok: true, data: waiting(true) });
      const { client, container } = renderBar();
      const nudgeName = LONG;
      await screen.findByRole("button", { name: nudgeName });

      serve({ ok: false, error: { kind: "Io", message: "disk went away" } });
      await client.invalidateQueries({ queryKey: ["/w", "view"] });
      await waitFor(() => expect(feedback(container)?.textContent).toBe(FAILED));
      expect(screen.getByRole("button", { name: nudgeName })).toBeTruthy();
    });

    it("shows the failure text and no nudge when view never loaded", async () => {
      serve({ ok: false, error: { kind: "Io", message: "disk went away" } });
      const { container } = renderBar();
      await waitFor(() => expect(feedback(container)?.textContent).toBe(FAILED));
      expect(screen.queryByRole("button")).toBeNull();
    });
  });
});
