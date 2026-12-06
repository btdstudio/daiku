// Contrast helpers shared by the theme tests. Pure: the tests read tokens.css with fs.

/** Every `--name: value;` in a stylesheet, by name. */
export function parseTokens(css: string): Record<string, string> {
  const tokens: Record<string, string> = {};
  for (const m of css.matchAll(/--([\w-]+):\s*([^;]+);/g)) tokens[m[1]] = m[2].trim();
  return tokens;
}

/** `base` tokens with a theme file's values laid over them, as `:root[data-theme]` does. */
export function themeTokens(base: Record<string, string>, themeCss: string): Record<string, string> {
  return { ...base, ...parseTokens(themeCss) };
}

/** Resolve var(--x) one level deep. */
export function resolve(tokens: Record<string, string>, name: string): string {
  const v = tokens[name];
  const ref = v.match(/^var\(--([\w-]+)\)$/);
  return ref ? tokens[ref[1]] : v;
}

export function luminance(hex: string): number {
  const h = hex.replace("#", "");
  const lin = [0, 2, 4].map((i) => {
    const c = parseInt(h.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * lin[0] + 0.7152 * lin[1] + 0.0722 * lin[2];
}

export function ratio(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}
