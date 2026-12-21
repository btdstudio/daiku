import "@xterm/xterm/css/xterm.css";
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import type { WorkspaceRef } from "@/frame/viewState";
import { fontStack } from "@/settings/settings";
import {
  type Controller,
  createController as realCreateController,
  defaultDeps,
  type TerminalDeps,
} from "./controller";
import { isFocusToggle } from "./keys";
import { terminalTheme } from "./theme";

type Register = (el: HTMLElement | null) => void;

const SlotContext = createContext<Register>(() => {});

/** Called by `TerminalSlot`: the host moves its node in while a slot is mounted. */
export function useRegisterSlot(): Register {
  return useContext(SlotContext);
}

interface Props {
  /** Every open workspace: each keeps its terminal for as long as it is open. */
  open: WorkspaceRef[];
  selected: string | null;
  /** Undefined means the real ones (inert outside the app); null means inert. */
  deps?: TerminalDeps | null;
  /** For tests: stands in for `createController`. */
  create?: typeof realCreateController;
  /** Cmd+` with no terminal on screen: the app opens one (Board's strip). Omitted means
   *  the key does nothing then. */
  onReveal?: () => void;
  /** Counts up when the theme changed; every controller then takes the new colours. */
  themeKey?: number;
  /** The person's terminal font and size (N-0047); a change reaches every controller. */
  terminal?: { fontFamily: string | null; fontSize: number };
  children: ReactNode;
}

/**
 * Owns one stable DOM node holding every open root's terminal. A mounted
 * `TerminalSlot` adopts it; with no slot it rests in a hidden holder. A root is
 * active when a slot is set and it is the selected root (design D2).
 */
export function TerminalHost({
  open,
  selected,
  deps,
  create,
  onReveal,
  themeKey = 0,
  terminal,
  children,
}: Props) {
  const resolved = useMemo(() => (deps === undefined ? defaultDeps() : deps), [deps]);
  const make = create ?? realCreateController;
  const [node] = useState(() => {
    const el = document.createElement("div");
    el.className = "h-full w-full";
    return el;
  });
  const holder = useRef<HTMLDivElement>(null);
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  const slotRef = useRef<HTMLElement | null>(null);
  const [controllers] = useState(() => new Map<string, Controller>());
  const revealRef = useRef(onReveal);
  useLayoutEffect(() => {
    revealRef.current = onReveal;
  }, [onReveal]);
  // The root Cmd+` asked to reveal: its slot takes focus when it mounts. Any later click or
  // key, or another root, drops it, so a slot that never came can't take focus later.
  const pendingFocus = useRef<string | null>(null);
  const dropPending = useRef<(() => void) | null>(null);
  const clearPending = useCallback(() => {
    pendingFocus.current = null;
    dropPending.current?.();
    dropPending.current = null;
  }, []);
  useEffect(() => clearPending, [clearPending]);

  const register = useCallback<Register>((el) => {
    slotRef.current = el;
    setSlot(el);
  }, []);

  useLayoutEffect(() => {
    const parent = slot ?? holder.current;
    if (parent && node.parentElement !== parent) parent.appendChild(node);
  }, [slot, node]);

  useLayoutEffect(() => {
    const root = pendingFocus.current;
    if (root === null) return;
    if (root !== selected) {
      clearPending();
      return;
    }
    if (!slot) return;
    clearPending();
    controllers.get(root)?.focus();
  }, [slot, selected, controllers, clearPending]);

  // A new theme or font goes to every controller, hidden ones too. The first run is skipped:
  // controllers read the settings themselves when they are created.
  const seenTheme = useRef(themeKey);
  useEffect(() => {
    if (seenTheme.current === themeKey) return;
    seenTheme.current = themeKey;
    const theme = terminalTheme();
    for (const c of controllers.values()) c.setTheme(theme);
  }, [themeKey, controllers]);

  const family = terminal?.fontFamily ?? null;
  const size = terminal?.fontSize;
  const seenFont = useRef({ family, size });
  useEffect(() => {
    if (size === undefined) return;
    if (seenFont.current.family === family && seenFont.current.size === size) return;
    seenFont.current = { family, size };
    for (const c of controllers.values()) c.setOptions({ fontFamily: fontStack(family), fontSize: size });
  }, [family, size, controllers]);

  const rootsKey = JSON.stringify(open.map((w) => w.root));
  useEffect(() => {
    if (!resolved) return;
    Promise.resolve(resolved.invoke("sync_sessions", { open: JSON.parse(rootsKey) })).catch(
      (e) => console.error("sync_sessions failed", e),
    );
  }, [resolved, rootsKey]);

  // The window came back (Dock reopen): the backend hid the sessions on close.
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState !== "visible" || !selected) return;
      controllers.get(selected)?.resync();
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, [selected, controllers]);

  // Cmd+` (D7): out of the terminal to the viewer, the list or the board; or back in. With
  // no terminal on screen, ask the app to reveal one and focus it once it shows.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!isFocusToggle(e)) return;
      const current = selected ? controllers.get(selected) : undefined;
      if (current?.hasFocus()) {
        const target =
          document.querySelector<HTMLElement>('[data-pane="viewer"]') ??
          document.querySelector<HTMLElement>('[data-pane="list"]') ??
          document.querySelector<HTMLElement>('[data-pane="board"]');
        // Both panes collapsed: stay in the terminal.
        if (!target) return;
        current.blur();
        target.focus();
      } else if (current && slotRef.current) {
        current.focus();
      } else if (current && selected && revealRef.current) {
        clearPending();
        pendingFocus.current = selected;
        // Added after this event's dispatch, so only a later input drops it.
        const drop = () => clearPending();
        setTimeout(() => {
          if (pendingFocus.current !== selected) return;
          document.addEventListener("pointerdown", drop, true);
          document.addEventListener("keydown", drop, true);
          dropPending.current = () => {
            document.removeEventListener("pointerdown", drop, true);
            document.removeEventListener("keydown", drop, true);
          };
        }, 0);
        revealRef.current();
      } else {
        return;
      }
      e.preventDefault();
      e.stopPropagation();
    };
    document.addEventListener("keydown", onKey, true);
    return () => document.removeEventListener("keydown", onKey, true);
  }, [selected, controllers, clearPending]);

  return (
    <SlotContext.Provider value={register}>
      {children}
      <div ref={holder} hidden />
      {createPortal(
        open.map((w) => (
          <RootTerminal
            key={w.root}
            root={w.root}
            active={slot !== null && w.root === selected}
            deps={resolved}
            make={make}
            controllers={controllers}
          />
        )),
        node,
      )}
    </SlotContext.Provider>
  );
}

interface RootProps {
  root: string;
  active: boolean;
  deps: TerminalDeps | null;
  make: typeof realCreateController;
  controllers: Map<string, Controller>;
}

/** One root's container: its controller lives as long as this is mounted. */
function RootTerminal({ root, active, deps, make, controllers }: RootProps) {
  const host = useRef<HTMLDivElement>(null);
  const ctl = useRef<Controller | null>(null);

  useEffect(() => {
    const el = host.current;
    if (!el) return;
    const c = make(root, el, deps);
    ctl.current = c;
    controllers.set(root, c);
    return () => {
      c.dispose();
      if (controllers.get(root) === c) controllers.delete(root);
      ctl.current = null;
    };
  }, [root, deps, make, controllers]);

  useEffect(() => {
    ctl.current?.setActive(active);
  }, [active, deps, make]);

  return (
    <div
      className="h-full w-full p-2"
      style={{ display: active ? "block" : "none" }}
      aria-hidden={!active}
      data-root-terminal=""
    >
      <div ref={host} className="h-full w-full overflow-hidden" />
    </div>
  );
}
