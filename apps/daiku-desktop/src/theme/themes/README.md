# Themes

Each theme is one CSS file of token values under `:root[data-theme="<name>"]`
(ADR-0015). `daiku` is `tokens.css` with no attribute. `themes.json` lists the names.

| Theme | Upstream | Commit | Licence |
|---|---|---|---|
| `tokyo-night` (Night) | https://github.com/folke/tokyonight.nvim | `d8e9ca64c0b8e574051f14bf1486ecd12b81de89` | Apache-2.0, `LICENSE-tokyonight.txt` |
| `catppuccin-mocha` | https://github.com/catppuccin/palette | `07d02aa110ef9eb7e7427afca5c73ba9cf7f8ebd` | MIT, `LICENSE-catppuccin.txt` |
| `catppuccin-macchiato` | https://github.com/catppuccin/palette | `07d02aa110ef9eb7e7427afca5c73ba9cf7f8ebd` | MIT, `LICENSE-catppuccin.txt` |
| `catppuccin-frappe` | https://github.com/catppuccin/palette | `07d02aa110ef9eb7e7427afca5c73ba9cf7f8ebd` | MIT, `LICENSE-catppuccin.txt` |

Catppuccin terminal source: https://github.com/catppuccin/ghostty at
`92b40c1137b647bdc21f999c098d19d3f59a0227` (MIT, same licence file), for the terminal
surface, cursor and selection.

## Changes from upstream

Apache-2.0 asks for a notice of changes. For every theme:

- The colour values were taken from upstream and remapped to daiku's tokens
  (surfaces, lines, inks, status, prompt and the 16 ANSI colours).
- Surfaces and ANSI colours are upstream's values.
- The terminal surface, cursor and selection follow each theme's upstream terminal
  port (Ghostty), not the palette's darkest shade.
- Inks, `--status-*` and `--attention-ink` may be nudged in lightness to pass the
  contrast tests. Each nudge is recorded at the end of the theme file, with the
  upstream value, the new value and the ratios.

Tokyo Night's `extras/*` files say "MIT", but the repository's `LICENSE` is Apache-2.0,
so that is what is recorded.
