import { useEffect, useState } from "react";

/** How much of the frame fits: three columns, a folded list rail, or one pane (D9). */
export type Fold = "wide" | "folded" | "narrow";
/** `split` is the list view; `viewer` and `terminal` are fill states. There is no focus switch. */
export type Focus = "split" | "viewer" | "board" | "terminal";

export const WIDE_AT = 1440;
export const FOLDED_AT = 1000;

export function foldFor(width: number): Fold {
  if (width >= WIDE_AT) return "wide";
  if (width >= FOLDED_AT) return "folded";
  return "narrow";
}

/** The window's fold, kept current on resize. */
export function useFold(): Fold {
  const [fold, setFold] = useState<Fold>(() => foldFor(window.innerWidth));
  useEffect(() => {
    const onResize = () => setFold(foldFor(window.innerWidth));
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);
  return fold;
}
