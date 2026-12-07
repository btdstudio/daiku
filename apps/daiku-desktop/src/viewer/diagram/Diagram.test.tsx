import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Settings } from "@/settings/settings";

const settings = vi.hoisted(() => ({ themeKey: 0 }));
vi.mock("@/settings/settings", () => ({
  useSettings: () => ({ themeKey: settings.themeKey }) as Settings,
}));

const renderDiagram = vi.hoisted(() => vi.fn());
vi.mock("./render", async (orig) => ({
  ...(await orig<typeof import("./render")>()),
  renderDiagram,
}));

import { Diagram } from "./Diagram";

const image = { kind: "image", url: "data:image/svg+xml;charset=utf-8,x", width: 200, height: 100 };

beforeEach(() => {
  settings.themeKey = 0;
  renderDiagram.mockReset();
  renderDiagram.mockResolvedValue(image);
});
afterEach(cleanup);

async function ready() {
  const view = render(<Diagram source="graph TD" index={2} />);
  const button = await screen.findByRole("button", { name: "Diagram 3, open larger" });
  return { ...view, button };
}

describe("Diagram", () => {
  it("is a focusable button around the image, so Enter and Space open it (AC6)", async () => {
    const { button } = await ready();
    expect(button.tagName).toBe("BUTTON");
    expect(button.getAttribute("type")).toBe("button");
    expect(button.tabIndex).toBe(0);
    expect(button.querySelector("img")?.getAttribute("alt")).toBe("");
  });

  it("opens a named dialog on click (AC6)", async () => {
    const { button } = await ready();
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(button);
    const dialog = await screen.findByRole("dialog", { name: "Diagram 3" });
    expect(dialog.getAttribute("aria-describedby")).not.toBeNull();
    expect(dialog.textContent).toContain("Press Escape to close");
    const img = dialog.querySelector("img") as HTMLImageElement;
    expect(img.getAttribute("src")).toBe(image.url);
    expect(img.style.aspectRatio.replace(/\s/g, "")).toBe("200/100");
    // happy-dom drops min()/calc() widths, so the width formula is checked by hand.
  });

  it("closes on Escape and returns focus to the button (AC7)", async () => {
    const { button } = await ready();
    button.focus();
    fireEvent.click(button);
    const dialog = await screen.findByRole("dialog");
    fireEvent.keyDown(dialog, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(document.activeElement).toBe(button);
  });

  it("closes with the close button and returns focus (AC7)", async () => {
    const { button } = await ready();
    button.focus();
    fireEvent.click(button);
    fireEvent.click(await screen.findByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(document.activeElement).toBe(button);
  });

  it("closes on a click on the backdrop (AC7)", async () => {
    const { button } = await ready();
    fireEvent.click(button);
    await screen.findByRole("dialog");
    const overlay = document.querySelector('[data-slot="dialog-overlay"]') as HTMLElement;
    expect(overlay).not.toBeNull();
    fireEvent.pointerDown(overlay);
    fireEvent.pointerUp(overlay);
    fireEvent.click(overlay);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("keeps focus inside the open dialog (AC8)", async () => {
    const { button } = await ready();
    fireEvent.click(button);
    const dialog = await screen.findByRole("dialog");
    await waitFor(() => expect(dialog.contains(document.activeElement)).toBe(true));
    const close = screen.getByRole("button", { name: "Close" });
    close.focus();
    fireEvent.keyDown(close, { key: "Tab" });
    // Radix guards the ends of the content with focus sentinels: the outside stays unreachable.
    expect(document.querySelectorAll("[data-radix-focus-guard]").length).toBeGreaterThan(0);
    expect(dialog.getAttribute("aria-modal") ?? "true").toBe("true");
    expect(button.closest("[aria-hidden='true'], [data-aria-hidden='true']")).not.toBeNull();
  });

  it("asks again with the new key when the theme changes (AC10)", async () => {
    const { rerender } = await ready();
    expect(renderDiagram).toHaveBeenLastCalledWith("graph TD", 0);
    settings.themeKey = 1;
    await act(async () => {
      rerender(<Diagram source="graph TD" index={2} />);
    });
    expect(renderDiagram).toHaveBeenLastCalledWith("graph TD", 1);
    expect(renderDiagram).toHaveBeenCalledTimes(2);
  });
});
