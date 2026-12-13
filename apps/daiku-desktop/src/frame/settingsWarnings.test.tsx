import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { useReducer, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@tauri-apps/api/core", () => ({ invoke: vi.fn() }));
vi.mock("@tauri-apps/plugin-opener", () => ({ openUrl: vi.fn() }));

const store = vi.hoisted(() => ({ warnings: [] as string[] }));
vi.mock("@/settings/settings", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/settings/settings")>()),
  useSettings: () => ({
    theme: "daiku",
    terminal: { fontFamily: null, fontSize: 12 },
    warnings: store.warnings,
    themeKey: 0,
  }),
}));

import { invoke } from "@tauri-apps/api/core";
import { makeView, ok, status } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import { Frame } from "./Frame";
import { type FrameState, defaultView, reducer } from "./viewState";

const ROOT = "/w";

function Host({ open }: { open: boolean }) {
  const init: FrameState = {
    view: { ...defaultView, open: open ? [ROOT] : [], selected: open ? ROOT : null },
    refs: open ? { [ROOT]: { root: ROOT, name: "ws", shown: "/w", isWorkspace: true } } : {},
    notWorkspace: null,
    changes: 0,
  };
  const [state, dispatch] = useReducer(reducer, init);
  const [client] = useState(makeQueryClient);
  return (
    <QueryClientProvider client={client}>
      <Frame state={state} dispatch={dispatch} />
    </QueryClientProvider>
  );
}

beforeEach(() => {
  vi.mocked(invoke).mockReset();
  vi.mocked(invoke).mockImplementation(async (cmd: string) => {
    if (cmd === "status") return ok(status([]));
    if (cmd === "view") return ok(makeView());
    if (cmd === "tickets_list") return ok({ tickets: [], unreadable: [] });
    return ok(null);
  });
  Object.defineProperty(window, "innerWidth", { value: 1500, configurable: true, writable: true });
});
afterEach(() => {
  cleanup();
  store.warnings = [];
});

describe("settings warnings (N-0047)", () => {
  it("show in the status bar with a workspace open", async () => {
    store.warnings = ["Unknown theme nope. Using daiku."];
    render(<Host open />);
    const bar = await screen.findByText(/Unknown theme nope/);
    expect(bar.closest('[data-slot="feedback"]')).not.toBeNull();
  });

  it("show once in the status bar with no workspace open, not above the launch screen", async () => {
    store.warnings = ["Unknown theme nope. Using daiku."];
    render(<Host open={false} />);
    await screen.findByText(/Unknown theme nope/);
    expect(screen.getAllByText(/Unknown theme nope/)).toHaveLength(1);
    expect(document.querySelector('[data-slot="warnings"]')).toBeNull();
  });

  it("render markup as literal text", async () => {
    store.warnings = ["<b>x</b>"];
    render(<Host open={false} />);
    expect((await screen.findByText("<b>x</b>")).tagName).toBe("SPAN");
    expect(document.querySelector("b")).toBeNull();
  });

  it("render no feedback when there are none", () => {
    render(<Host open={false} />);
    expect(document.querySelector('[data-slot="warnings"]')).toBeNull();
    expect(document.querySelector('[data-slot="feedback"]')).toBeNull();
  });
});
