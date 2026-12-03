# Symbols Nerd Font Mono

- `SymbolsNerdFontMono-Regular.woff2`: the Nerd Fonts icon glyphs, as a woff2 (1229492 bytes).
- Release: `v3.5.1` of `ryanoasis/nerd-fonts`.
- Asset: https://github.com/ryanoasis/nerd-fonts/releases/download/v3.5.1/NerdFontsSymbolsOnly.zip
- Zip SHA-256: `fdca3682534f6f65e1ccb2345b0362ccf67d9b8eca7c8025330946e93e2473bc`, as in the release's `SHA-256.txt`.
- Source file in the zip: `SymbolsNerdFontMono-Regular.ttf`.
- TTF SHA-256: `fe471e538392f51910faab985fa8e192a39dd3426125edd15b71b3680df0e749`
- Licence: MIT for Nerd Fonts' own work, in `LICENSE-SymbolsNerdFont.txt` (the zip's `LICENSE`, unchanged). The glyphs come from other icon sets under their own licences: see below.

Conversion (fontTools 4.69.1 with brotli 1.2.1, run outside the repo):

```
python -I -c 'from fontTools.ttLib import TTFont; f=TTFont(TTF); f.flavor="woff2"; f.save(OUT)'
```

The `@font-face` is in `src/theme/fonts.css`.

## Glyph sources

Audit: https://github.com/ryanoasis/nerd-fonts/blob/v3.5.1/license-audit.md

| Set | Licence | Upstream | Text in this folder |
|---|---|---|---|
| Font Awesome | CC BY 4.0 | https://fontawesome.com | attribution only (below) |
| Codicons | CC BY 4.0 | https://github.com/microsoft/vscode-codicons | attribution only (below) |
| Material Design Icons | Apache 2.0 | https://github.com/Templarian/MaterialDesign-Font | `LICENSE-MaterialDesignIcons-Apache-2.0.txt` |
| Pomicons | SIL OFL 1.1 | https://github.com/gabrielelana/pomicons | `LICENSE-Pomicons-OFL.txt` |
| Weather Icons | SIL OFL 1.1 | https://github.com/erikflowers/weather-icons | `LICENSE-WeatherIcons-OFL.txt` |
| Devicons, Octicons, Font Awesome Extension, Seti-UI (Original Source), Powerline Extra, IEC Power Symbols | MIT | see the audit | `LICENSE-SymbolsNerdFont.txt` covers Nerd Fonts' own work only |
| Powerline Symbols | "Free License" | see the audit | audited upstream |
| Font Logos | "Unlicensed" | see the audit | audited upstream |

Attribution (CC BY 4.0, https://creativecommons.org/licenses/by/4.0/):

- Font Awesome icons, (c) Fonticons, Inc., https://fontawesome.com
- Codicons, (c) Microsoft Corporation, https://github.com/microsoft/vscode-codicons

The OFL and Apache texts are copied from the nerd-fonts repo at `v3.5.1`
(`src/glyphs/pomicons/LICENSE`, `src/glyphs/weather-icons/OFL.txt`,
`src/glyphs/materialdesign/LICENSE`). The Apache file also holds the full Apache
2.0 text from https://www.apache.org/licenses/LICENSE-2.0.txt. The Weather Icons
OFL file is shipped as nerd-fonts has it (its copyright header is the OFL
template).
