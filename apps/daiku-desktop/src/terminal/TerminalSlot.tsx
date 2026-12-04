import { useEffect, useRef } from "react";
import { useRegisterSlot } from "./TerminalHost";

/** Where the terminal shows: a full-size box the host moves its node into. Being
 *  mounted is what makes the terminal visible. */
export function TerminalSlot() {
  const ref = useRef<HTMLDivElement>(null);
  const register = useRegisterSlot();
  useEffect(() => {
    register(ref.current);
    return () => register(null);
  }, [register]);
  return <div ref={ref} className="min-h-0 flex-1" data-testid="terminal-slot" />;
}
