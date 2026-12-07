import { cssVar } from "@/terminal/theme";

/** Mermaid's `themeVariables`, every colour read from the design tokens through `read`. */
export function mermaidTheme(read: (name: string) => string = cssVar): Record<string, string> {
  const window = read("--surface-window");
  const raised = read("--surface-raised");
  const selected = read("--surface-selected");
  const chrome = read("--surface-chrome");
  const ink = read("--ink");
  const muted = read("--ink-muted");
  const accent = read("--prompt");
  return {
    background: window,
    edgeLabelBackground: window,
    primaryColor: raised,
    mainBkg: raised,
    actorBkg: raised,
    noteBkgColor: raised,
    secondaryColor: selected,
    tertiaryColor: chrome,
    clusterBkg: chrome,
    primaryTextColor: ink,
    textColor: ink,
    actorTextColor: ink,
    signalTextColor: ink,
    noteTextColor: ink,
    lineColor: muted,
    signalColor: muted,
    actorBorder: muted,
    nodeBorder: accent,
    primaryBorderColor: accent,
    clusterBorder: accent,
  };
}
