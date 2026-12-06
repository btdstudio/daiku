import { act, cleanup, fireEvent, render } from "@testing-library/react";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkspaceRef } from "@/frame/viewState";
import type { Controller, TerminalDeps } from "./controller";
import { TerminalHost } from "./TerminalHost";
import { TerminalPane } from "./TerminalPane";

afterEach(cleanup);

const ref = (name: string): WorkspaceRef => ({
  root: `/w/${name}`,
  name,
  shown: `/w/${name}`,
  isWorkspace: true,
});

interface Fake extends Controller {
  root: string;
  host: HTMLElement;
  active: boolean[];
  disposed: boolean;
  focused: boolean;
}

function fakes() {
  const made: Fake[] = [];
  const create = (root: string, host: HTMLElement): Controller => {
    const f: Fake = {
      root,
      host,
      active: [],
      disposed: false,
      focused: false,
      setActive: (b) => f.active.push(b),
      resync: vi.fn(),
      focus: () => {
        f.focused = true;
      },
      blur: () => {
        f.focused = false;
      },
      hasFocus: () => f.focused,
      setTheme: vi.fn(),
      setOptions: vi.fn(),
      dispose: () => {
        f.disposed = true;
      },
    };
    made.push(f);
    return f;
  };
  const invoke = vi.fn(async () => undefined);
  const deps = { invoke } as unknown as TerminalDeps;
  return { made, create, invoke, deps };
}

interface Props {
  open?: WorkspaceRef[];
  selected?: string | null;
  showSlot?: boolean;
  themeKey?: number;
  terminal?: { fontFamily: string | null; fontSize: number };
  children?: ReactNode;
}

function setup(initial: Props = {}) {
  const f = fakes();
  const state = { open: [ref("a"), ref("b")], selected: "/w/a", showSlot: true, ...initial };
  const Harness = (p: Props) => {
    const s = { ...state, ...p };
    return (
      <TerminalHost
        open={s.open}
        selected={s.selected}
        deps={f.deps}
        create={f.create}
        themeKey={s.themeKey}
        terminal={s.terminal}
      >
        {s.showSlot && <TerminalPane focused={false} onFill={() => {}} />}
        <div data-pane="viewer" tabIndex={-1} />
        {p.children}
      </TerminalHost>
    );
  };
  const r = render(<Harness />);
  return { ...f, r, Harness, rerender: (p: Props) => r.rerender(<Harness {...p} />) };
}

describe("TerminalHost settings (N-0047)", () => {
  it("pushes a new theme to every controller, hidden ones too", () => {
    document.documentElement.style.setProperty("--surface-terminal", "#010203");
    const s = setup({ themeKey: 0 });
    const [a, b] = s.made;
    expect(a.setTheme).not.toHaveBeenCalled();
    s.rerender({ themeKey: 1 });
    for (const c of [a, b]) {
      expect(c.setTheme).toHaveBeenCalledTimes(1);
      expect(vi.mocked(c.setTheme).mock.calls[0][0].background).toBe("#010203");
    }
    s.rerender({ themeKey: 1 });
    expect(a.setTheme).toHaveBeenCalledTimes(1);
    document.documentElement.style.removeProperty("--surface-terminal");
  });

  it("pushes a font change to every controller, and none on the first render", () => {
    const s = setup({ terminal: { fontFamily: null, fontSize: 12 } });
    const [a, b] = s.made;
    expect(a.setOptions).not.toHaveBeenCalled();
    s.rerender({ terminal: { fontFamily: "Meslo", fontSize: 12 } });
    for (const c of [a, b]) {
      expect(c.setOptions).toHaveBeenCalledWith({
        fontFamily: '"Meslo", "JetBrains Mono", "Symbols Nerd Font Mono", ui-monospace, monospace',
        fontSize: 12,
      });
    }
    s.rerender({ terminal: { fontFamily: "Meslo", fontSize: 14 } });
    expect(a.setOptions).toHaveBeenCalledTimes(2);
    // Same values in a new object: nothing.
    s.rerender({ terminal: { fontFamily: "Meslo", fontSize: 14 } });
    expect(a.setOptions).toHaveBeenCalledTimes(2);
  });
});

describe("TerminalHost", () => {
  it("moves the stable node into the slot and back to the holder", () => {
    const s = setup();
    const node = s.made[0].host.parentElement?.parentElement as HTMLElement;
    const slot = s.r.getByTestId("terminal-slot");
    expect(node.parentElement).toBe(slot);
    s.rerender({ showSlot: false });
    expect(node.parentElement?.hasAttribute("hidden")).toBe(true);
    s.rerender({ showSlot: true });
    expect(node.parentElement).toBe(s.r.getByTestId("terminal-slot"));
  });

  it("creates one controller per root, once across slot remounts", () => {
    const s = setup();
    expect(s.made.map((m) => m.root)).toEqual(["/w/a", "/w/b"]);
    s.rerender({ showSlot: false });
    s.rerender({ showSlot: true });
    s.rerender({ showSlot: false });
    expect(s.made).toHaveLength(2);
    expect(s.made.some((m) => m.disposed)).toBe(false);
  });

  it("is active only with a slot and the selected root", () => {
    const s = setup();
    const [a, b] = s.made;
    expect(a.active.at(-1)).toBe(true);
    expect(b.active.at(-1)).toBe(false);
    s.rerender({ selected: "/w/b" });
    expect(a.active.at(-1)).toBe(false);
    expect(b.active.at(-1)).toBe(true);
    s.rerender({ selected: "/w/b", showSlot: false });
    expect(b.active.at(-1)).toBe(false);
    s.rerender({ selected: "/w/b", showSlot: true });
    expect(b.active.at(-1)).toBe(true);
  });

  it("goes inactive when the slot unmounts with the host staying", () => {
    const s = setup();
    const a = s.made[0];
    s.rerender({ showSlot: false });
    expect(a.active.slice(-2)).toEqual([true, false]);
    expect(a.disposed).toBe(false);
  });

  it("disposes a controller when its root closes", () => {
    const s = setup();
    s.rerender({ open: [ref("a")] });
    expect(s.made[1].disposed).toBe(true);
    expect(s.made[0].disposed).toBe(false);
  });

  it("disposes everything on unmount", () => {
    const s = setup();
    s.r.unmount();
    expect(s.made.every((m) => m.disposed)).toBe(true);
  });

  it("syncs sessions when the open set changes", () => {
    const s = setup();
    expect(s.invoke).toHaveBeenLastCalledWith("sync_sessions", { open: ["/w/a", "/w/b"] });
    const calls = s.invoke.mock.calls.length;
    s.rerender({ selected: "/w/b" });
    expect(s.invoke.mock.calls.length).toBe(calls);
    s.rerender({ open: [ref("a")] });
    expect(s.invoke).toHaveBeenLastCalledWith("sync_sessions", { open: ["/w/a"] });
  });

  it("resyncs the selected controller when the page becomes visible", () => {
    const s = setup();
    Object.defineProperty(document, "visibilityState", { value: "hidden", configurable: true });
    fireEvent(document, new Event("visibilitychange"));
    expect(s.made[0].resync).not.toHaveBeenCalled();
    Object.defineProperty(document, "visibilityState", { value: "visible", configurable: true });
    fireEvent(document, new Event("visibilitychange"));
    expect(s.made[0].resync).toHaveBeenCalledTimes(1);
    expect(s.made[1].resync).not.toHaveBeenCalled();
  });

  it("is inert with null deps", () => {
    const Harness = () => {
      const [open] = useState([ref("a")]);
      return (
        <TerminalHost open={open} selected="/w/a" deps={null}>
          <TerminalPane focused={false} onFill={() => {}} />
        </TerminalHost>
      );
    };
    expect(() => render(<Harness />)).not.toThrow();
  });
});

describe("Cmd+`", () => {
  const press = (target: Element | Document, init: KeyboardEventInit = {}) => {
    const e = new KeyboardEvent("keydown", {
      key: "`",
      metaKey: true,
      bubbles: true,
      cancelable: true,
      ...init,
    });
    act(() => void target.dispatchEvent(e));
    return e;
  };

  it("from the terminal blurs it and focuses the viewer", () => {
    const s = setup();
    s.made[0].focused = true;
    const e = press(document.body);
    expect(s.made[0].focused).toBe(false);
    expect(document.activeElement).toBe(s.r.container.querySelector('[data-pane="viewer"]'));
    expect(e.defaultPrevented).toBe(true);
  });

  it("falls back to the list when there is no viewer", () => {
    const f = fakes();
    const r = render(
      <TerminalHost open={[ref("a")]} selected="/w/a" deps={f.deps} create={f.create}>
        <TerminalPane focused={false} onFill={() => {}} />
        <div data-pane="list" tabIndex={-1} />
      </TerminalHost>,
    );
    f.made[0].focused = true;
    press(document.body);
    expect(document.activeElement).toBe(r.container.querySelector('[data-pane="list"]'));
  });

  it("stays in the terminal when neither pane is on screen", () => {
    const f = fakes();
    render(
      <TerminalHost open={[ref("a")]} selected="/w/a" deps={f.deps} create={f.create}>
        <TerminalPane focused={false} onFill={() => {}} />
      </TerminalHost>,
    );
    f.made[0].focused = true;
    const e = press(document.body);
    expect(f.made[0].focused).toBe(true);
    expect(e.defaultPrevented).toBe(false);
  });

  it("from elsewhere focuses the selected terminal when shown", () => {
    const s = setup();
    const e = press(s.r.container.querySelector('[data-pane="viewer"]') as Element);
    expect(s.made[0].focused).toBe(true);
    expect(s.made[1].focused).toBe(false);
    expect(e.defaultPrevented).toBe(true);
  });

  it("from elsewhere does nothing when no slot is shown", () => {
    const s = setup({ showSlot: false });
    const e = press(document.body);
    expect(s.made[0].focused).toBe(false);
    expect(e.defaultPrevented).toBe(false);
  });

  it("with no slot, reveals through onReveal and focuses once a slot shows", () => {
    const f = fakes();
    const onReveal = vi.fn();
    const ui = (slot: boolean) => (
      <TerminalHost open={[ref("a")]} selected="/w/a" deps={f.deps} create={f.create} onReveal={onReveal}>
        {slot && <TerminalPane focused={false} onFill={() => {}} />}
        <div data-pane="board" tabIndex={-1} />
      </TerminalHost>
    );
    const r = render(ui(false));
    const e = press(document.body);
    expect(onReveal).toHaveBeenCalledTimes(1);
    expect(e.defaultPrevented).toBe(true);
    expect(f.made[0].focused).toBe(false);
    r.rerender(ui(true));
    expect(f.made[0].focused).toBe(true);
    // A later slot does not steal focus again.
    f.made[0].focused = false;
    r.rerender(ui(false));
    r.rerender(ui(true));
    expect(f.made[0].focused).toBe(false);
  });

  it("drops a reveal that never showed once the person clicks, or another root is selected", () => {
    vi.useFakeTimers();
    try {
      const f = fakes();
      const ui = (slot: boolean, selected = "/w/a") => (
        <TerminalHost
          open={[ref("a"), ref("b")]}
          selected={selected}
          deps={f.deps}
          create={f.create}
          onReveal={() => {}}
        >
          {slot && <TerminalPane focused={false} onFill={() => {}} />}
        </TerminalHost>
      );
      const r = render(ui(false));
      press(document.body);
      act(() => void vi.runAllTimers());
      act(() => void document.body.dispatchEvent(new MouseEvent("pointerdown", { bubbles: true })));
      r.rerender(ui(true));
      expect(f.made.some((c) => c.focused)).toBe(false);

      r.rerender(ui(false));
      press(document.body);
      r.rerender(ui(false, "/w/b"));
      r.rerender(ui(true, "/w/b"));
      expect(f.made.some((c) => c.focused)).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it("with no slot and no onReveal it stays a no-op", () => {
    const s = setup({ showSlot: false });
    const e = press(document.body);
    expect(s.made[0].focused).toBe(false);
    expect(e.defaultPrevented).toBe(false);
  });

  it("out of the terminal goes to the board when it is the only pane, leaving the strip open", () => {
    const f = fakes();
    const onReveal = vi.fn();
    const r = render(
      <TerminalHost open={[ref("a")]} selected="/w/a" deps={f.deps} create={f.create} onReveal={onReveal}>
        <TerminalPane focused={false} onFill={() => {}} />
        <div data-pane="board" tabIndex={-1} />
      </TerminalHost>,
    );
    f.made[0].focused = true;
    press(document.body);
    expect(f.made[0].focused).toBe(false);
    expect(document.activeElement).toBe(r.container.querySelector('[data-pane="board"]'));
    expect(onReveal).not.toHaveBeenCalled();
    expect(r.getByTestId("terminal-slot")).toBeTruthy();
  });

  it("ignores other keys", () => {
    const s = setup();
    press(document.body, { metaKey: false });
    press(document.body, { key: "k" });
    expect(s.made[0].focused).toBe(false);
  });
});
