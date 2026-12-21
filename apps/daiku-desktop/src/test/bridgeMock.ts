import { vi } from "vitest";

type Bridge = typeof import("@/lib/bridge");

/**
 * Fresh vi.fn() set standing in for `@/lib/bridge`, typed against the real
 * exports so a drift fails tsc.
 *
 * Use, in a test file:
 *
 *   vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());
 *   import { invoke } from "@/lib/bridge";
 *   vi.mocked(invoke).mockResolvedValue(...);
 */
export function bridgeMock(): Bridge {
  class Channel<T = ArrayBuffer> {
    onmessage: (msg: T) => void = () => {};
  }
  return {
    invoke: vi.fn(async () => undefined) as Bridge["invoke"],
    listen: vi.fn(async () => () => {}) as Bridge["listen"],
    Channel,
    available: vi.fn(() => false),
    openFolder: vi.fn(async () => null),
    readText: vi.fn(async () => ""),
    writeText: vi.fn(async () => undefined),
    openUrl: vi.fn(async () => undefined),
    __resetTerminalForTests: vi.fn(),
  };
}
