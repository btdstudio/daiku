import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const invoke = vi.fn();
const listen = vi.fn<(event: string, cb: () => void) => Promise<() => void>>(() =>
  Promise.resolve(() => {}),
);
const register = vi.fn<(family: string) => Promise<string | null>>();
const unregister = vi.fn();
vi.mock("@tauri-apps/api/core", () => ({ invoke: (...a: unknown[]) => invoke(...a) }));
vi.mock("@tauri-apps/api/event", () => ({ listen: (e: string, cb: () => void) => listen(e, cb) }));
vi.mock("./fontLoader", () => ({
  registerFont: (f: string) => register(f),
  unregisterFonts: () => unregister(),
}));

import { currentSettings, fontReady, fontStack, loadSettings, resetSettingsForTests } from "./settings";

const loaded = (over: Record<string, unknown> = {}) => ({
  theme: "daiku",
  fontFamily: null,
  fontSize: 12,
  warnings: [],
  ...over,
});

beforeEach(() => {
  (window as unknown as Record<string, unknown>).__TAURI_INTERNALS__ = {};
  resetSettingsForTests();
  invoke.mockReset();
  listen.mockClear();
  register.mockReset().mockResolvedValue(null);
  unregister.mockReset();
});

afterEach(() => {
  delete (window as unknown as Record<string, unknown>).__TAURI_INTERNALS__;
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("loadSettings", () => {
  it("gives defaults and no warning outside Tauri", async () => {
    delete (window as unknown as Record<string, unknown>).__TAURI_INTERNALS__;
    const s = await loadSettings();
    expect(invoke).not.toHaveBeenCalled();
    expect(s.theme).toBe("daiku");
    expect(s.warnings).toEqual([]);
    expect(document.documentElement.hasAttribute("data-theme")).toBe(false);
  });

  it.each(["tokyo-night", "catppuccin-mocha", "catppuccin-macchiato", "catppuccin-frappe"])(
    "sets data-theme for %s",
    async (theme) => {
      invoke.mockResolvedValue(loaded({ theme }));
      const s = await loadSettings();
      expect(s.theme).toBe(theme);
      expect(document.documentElement.getAttribute("data-theme")).toBe(theme);
    },
  );

  it("removes the attribute for daiku", async () => {
    invoke.mockResolvedValue(loaded({ theme: "tokyo-night" }));
    await loadSettings();
    invoke.mockResolvedValue(loaded());
    await loadSettings();
    expect(document.documentElement.hasAttribute("data-theme")).toBe(false);
  });

  it("uses defaults and a warning when the command fails", async () => {
    invoke.mockRejectedValue("boom");
    const s = await loadSettings();
    expect(s.theme).toBe("daiku");
    expect(s.terminal).toEqual({ fontFamily: null, fontSize: 12 });
    expect(s.warnings).toHaveLength(1);
    expect(s.warnings[0]).toContain("boom");
  });

  it("gives up after 300 ms", async () => {
    vi.useFakeTimers();
    invoke.mockReturnValue(new Promise(() => {}));
    const p = loadSettings();
    await vi.advanceTimersByTimeAsync(299);
    let done = false;
    void p.then(() => (done = true));
    await vi.advanceTimersByTimeAsync(0);
    expect(done).toBe(false);
    await vi.advanceTimersByTimeAsync(2);
    const s = await p;
    expect(s.theme).toBe("daiku");
    expect(s.warnings).toHaveLength(1);
  });

  it("publishes theme and size at once and the font after it registers", async () => {
    let done!: (w: string | null) => void;
    register.mockReturnValue(new Promise((r) => (done = r)));
    invoke.mockResolvedValue(loaded({ theme: "tokyo-night", fontFamily: "Meslo", fontSize: 14, warnings: ["w1"] }));
    const s = await loadSettings();
    expect(register).toHaveBeenCalledWith("Meslo");
    expect(s.theme).toBe("tokyo-night");
    expect(s.terminal).toEqual({ fontFamily: null, fontSize: 14 });
    done(null);
    await fontReady();
    expect(currentSettings().terminal).toEqual({ fontFamily: "Meslo", fontSize: 14 });
    expect(currentSettings().warnings).toEqual(["w1"]);
  });

  it("drops a font that fails to register and shows the warning", async () => {
    register.mockResolvedValue("Terminal font not found: Ghost Mono. Using the bundled font.");
    invoke.mockResolvedValue(loaded({ fontFamily: "Ghost Mono", warnings: ["w1"] }));
    await loadSettings();
    await fontReady();
    expect(currentSettings().terminal.fontFamily).toBeNull();
    expect(currentSettings().warnings).toEqual([
      "w1",
      "Terminal font not found: Ghost Mono. Using the bundled font.",
    ]);
  });

  it("registers a family once, however often the file reloads", async () => {
    invoke.mockResolvedValue(loaded({ fontFamily: "Meslo" }));
    await loadSettings();
    await fontReady();
    await loadSettings();
    await loadSettings();
    expect(register).toHaveBeenCalledTimes(1);
    expect(currentSettings().terminal.fontFamily).toBe("Meslo");
  });

  it("retries a failed family on reload, and clears the warning when it works", async () => {
    register.mockResolvedValueOnce("nope");
    invoke.mockResolvedValue(loaded({ fontFamily: "Ghost" }));
    await loadSettings();
    await fontReady();
    expect(currentSettings().warnings).toEqual(["nope"]);
    expect(currentSettings().terminal.fontFamily).toBeNull();
    // The font is installed now.
    register.mockResolvedValueOnce(null);
    await loadSettings();
    await fontReady();
    expect(register).toHaveBeenCalledTimes(2);
    expect(currentSettings().terminal.fontFamily).toBe("Ghost");
    expect(currentSettings().warnings).toEqual([]);
  });

  it("does not retry while an attempt is still running", async () => {
    register.mockReturnValue(new Promise(() => {}));
    invoke.mockResolvedValue(loaded({ fontFamily: "Slow" }));
    await loadSettings();
    await loadSettings();
    expect(register).toHaveBeenCalledTimes(1);
  });

  it("registers again when the family changes, and unregisters when it goes", async () => {
    invoke.mockResolvedValue(loaded({ fontFamily: "A" }));
    await loadSettings();
    await fontReady();
    invoke.mockResolvedValue(loaded({ fontFamily: "B" }));
    await loadSettings();
    await fontReady();
    expect(register.mock.calls.map((c) => c[0])).toEqual(["A", "B"]);
    expect(currentSettings().terminal.fontFamily).toBe("B");
    invoke.mockResolvedValue(loaded());
    await loadSettings();
    expect(unregister).toHaveBeenCalledTimes(1);
    expect(currentSettings().terminal.fontFamily).toBeNull();
  });

  it("does not hold the first publish for the font", async () => {
    register.mockReturnValue(new Promise(() => {}));
    invoke.mockResolvedValue(loaded({ theme: "tokyo-night", fontFamily: "Slow" }));
    const s = await loadSettings();
    expect(s.theme).toBe("tokyo-night");
  });

  it("clears warnings on the next good load", async () => {
    invoke.mockResolvedValueOnce(loaded({ warnings: ["bad"] }));
    await loadSettings();
    expect(currentSettings().warnings).toEqual(["bad"]);
    invoke.mockResolvedValueOnce(loaded());
    await loadSettings();
    expect(currentSettings().warnings).toEqual([]);
  });

  it("bumps themeKey one frame after the theme changes, not otherwise", async () => {
    const frames: (() => void)[] = [];
    vi.stubGlobal("requestAnimationFrame", (cb: () => void) => frames.push(cb));
    invoke.mockResolvedValue(loaded({ theme: "tokyo-night" }));
    await loadSettings();
    expect(currentSettings().themeKey).toBe(0);
    frames.splice(0).forEach((f) => f());
    expect(currentSettings().themeKey).toBe(1);
    await loadSettings();
    expect(frames).toHaveLength(0);
    expect(currentSettings().themeKey).toBe(1);
  });

  it("listens for settings-changed and reloads", async () => {
    invoke.mockResolvedValue(loaded());
    await loadSettings();
    expect(listen).toHaveBeenCalledWith("settings-changed", expect.any(Function));
    const cb = listen.mock.calls[0][1];
    invoke.mockResolvedValue(loaded({ fontSize: 20 }));
    cb();
    await vi.waitFor(() => expect(currentSettings().terminal.fontSize).toBe(20));
  });
});

describe("fontStack", () => {
  const bundled = '"JetBrains Mono", "Symbols Nerd Font Mono", ui-monospace, monospace';

  it("is the bundled stack with no family", () => {
    expect(fontStack(null)).toBe(bundled);
  });

  it("quotes the family and puts it first", () => {
    expect(fontStack("MesloLGL Nerd Font Mono")).toBe(`"MesloLGL Nerd Font Mono", ${bundled}`);
  });
});
