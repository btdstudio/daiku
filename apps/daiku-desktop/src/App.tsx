import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { QueryClientProvider } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { queryClient } from "@/data/queryClient";
import { Frame } from "@/frame/Frame";
import { openRoot } from "@/frame/openWorkspace";
import { useViewState } from "@/frame/viewState";
import { signalReady } from "@/measure";

export default function App() {
  // A measure build names its workspace; any other build returns null (design D7).
  // `undefined` while asking.
  const [measureRoot, setMeasureRoot] = useState<string | null | undefined>(undefined);
  useEffect(() => {
    invoke<string | null>("measure_root")
      .then(setMeasureRoot)
      .catch(() => setMeasureRoot(null));
  }, []);
  if (measureRoot === undefined) return null;
  return <Window measureRoot={measureRoot} />;
}

/** The frame on view state. In a measure build the one workspace is opened without
 *  reading or saving view state (D16). */
function Window({ measureRoot }: { measureRoot: string | null }) {
  const { state, dispatch, ready } = useViewState(measureRoot === null);
  const selected = state.view.selected;
  const shown = selected !== null && state.refs[selected] !== undefined;

  useEffect(() => {
    if (measureRoot) void openRoot(measureRoot, dispatch);
  }, [measureRoot, dispatch]);

  // In measure mode, report once the frame has rendered with the workspace.
  useEffect(() => {
    if (!measureRoot || !shown) return;
    return signalReady(invoke, requestAnimationFrame, cancelAnimationFrame);
  }, [measureRoot, shown]);

  // Frame-time probe: a measure build made with VITE_DAIKU_MEASURE=1 only. Vite
  // inlines the constant, so a default build drops the import and its chunk.
  useEffect(() => {
    if (!measureRoot) return;
    if (import.meta.env.VITE_DAIKU_MEASURE === "1") {
      let off: (() => void) | undefined;
      let gone = false;
      void import("./measureProbe").then((m) =>
        m.installProbe(listen, invoke).then((u) => {
          if (gone) u();
          else off = u;
        }),
      );
      return () => {
        gone = true;
        off?.();
      };
    }
  }, [measureRoot]);

  if (!ready) return null;
  return (
    <QueryClientProvider client={queryClient}>
      <Frame state={state} dispatch={dispatch} />
    </QueryClientProvider>
  );
}
