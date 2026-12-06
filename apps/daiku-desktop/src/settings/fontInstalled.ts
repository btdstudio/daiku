/** The part of a canvas 2D context the check uses. */
export interface MeasureContext {
  font: string;
  measureText(text: string): { width: number };
}

const SAMPLE = "mmmmmmmmmmlliWi0Oo1|{}~ABCdefg";
const SIZE = "72px";

function defaultContext(): MeasureContext | null {
  if (typeof document === "undefined") return null;
  return document.createElement("canvas").getContext("2d");
}

/**
 * Whether an installed font answers to `name` (D9). The sample is measured with
 * `"name", <generic>` and with the generic alone, for two generics: a different width
 * against either means the font was used. `document.fonts.check` is no help, because
 * WebKit says true for a family it has nothing to load. A font metric-identical to both
 * generics reads as missing, which only costs a warning.
 */
export function fontInstalled(name: string, ctx: MeasureContext | null = defaultContext()): boolean {
  if (!ctx) return false;
  const width = (family: string) => {
    ctx.font = `${SIZE} ${family}`;
    return ctx.measureText(SAMPLE).width;
  };
  return ["monospace", "serif"].some((generic) => width(`"${name}", ${generic}`) !== width(generic));
}
