import "@xterm/xterm/css/xterm.css";
import { invoke } from "@tauri-apps/api/core";
import { useEffect, useRef } from "react";
import type { WorkspaceRef } from "@/frame/viewState";
import { type Controller, createController } from "./controller";
import { isFocusToggle } from "./shortcuts";

interface Props {
  /** Every open workspace: each keeps its terminal for as long as it is open. */
  open: WorkspaceRef[];
  selected: string | null;
  /** Whether the terminal column is on screen (the layout shows it). */
  visible: boolean;
}

/** The live controllers by root, for the focus key. */
const controllers = new Map<string, Controller>();

/** The terminal column (SPIKE): one xterm per open workspace, all mounted, only the
 *  selected one shown. Sessions start when a terminal is first shown. */
export function TerminalHost({ open, selected, visible }: Props) {
  const rootsKey = JSON.stringify(open.map((w) => w.root));
  useEffect(() => {
    invoke("sync_sessions", { roots: JSON.parse(rootsKey) as string[] }).catch((e) =>
      console.error("sync_sessions failed", e),
    );
  }, [rootsKey]);

  // Cmd+Escape: leave the terminal, or come back to the selected one.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!isFocusToggle(e)) return;
      e.preventDefault();
      const current = selected ? controllers.get(selected) : undefined;
      if (current?.hasFocus()) {
        current.blur();
        (document.activeElement as HTMLElement | null)?.blur?.();
      } else {
        current?.focus();
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [selected]);

  return (
    <div
      className="min-h-0 min-w-0 bg-surface-terminal"
      style={{ display: visible ? "block" : "none" }}
      data-testid="terminal-column"
    >
      {open.map((w) => (
        <TerminalPane key={w.root} root={w.root} active={visible && w.root === selected} />
      ))}
    </div>
  );
}

function TerminalPane({ root, active }: { root: string; active: boolean }) {
  const host = useRef<HTMLDivElement>(null);
  const ctl = useRef<Controller | null>(null);

  useEffect(() => {
    const el = host.current;
    if (!el) return;
    const c = createController(root, el);
    ctl.current = c;
    controllers.set(root, c);
    return () => {
      c.dispose();
      if (controllers.get(root) === c) controllers.delete(root);
      ctl.current = null;
    };
  }, [root]);

  useEffect(() => {
    ctl.current?.setActive(active);
  }, [active]);

  return (
    <div
      className="h-full w-full p-2"
      style={{ display: active ? "block" : "none" }}
      aria-hidden={!active}
    >
      <div ref={host} className="h-full w-full overflow-hidden" />
    </div>
  );
}
