# Credits

Third-party files shipped inside Athanor's interface.

| Files | Project | Version | Licence | Source |
|---|---|---|---|---|
| `app/static/xterm/xterm.js`, `app/static/xterm/xterm.css` | xterm.js | 6.0.0 (xterm.css: scrollbar fade shortened to 300 ms) | MIT (`app/static/xterm/LICENSE`) | npm `@xterm/xterm`, https://github.com/xtermjs/xterm.js |
| `app/static/xterm/addon-fit.js` | xterm.js fit add-on | 0.11.0 | MIT (same authors, same licence) | npm `@xterm/addon-fit` |
| `app/static/jsqr/jsQR.js` | jsQR | 1.4.0 | Apache 2.0 (`app/static/jsqr/LICENSE`) | npm `jsqr`, https://github.com/cozmo/jsQR |

The files are copied as published, without their source maps, and never load from the network: xterm.js only on a server's terminal page, jsQR only when My Athanors scans a QR code on a browser that cannot read one by itself (Safari).

## Terminal colour themes

The terminal's Solarized, Nord, Dracula, Gruvbox and One Dark themes (`PALETTES_TERMINAL` in `app/static/app.js`) are written by hand after the colours each project publishes (Solarized by Ethan Schoonover, Nord by Arctic Ice Studio, Dracula by Zeno Rocha, Gruvbox by Pavel Pertsev, One Dark by the Atom team, all under the MIT licence). A few colours are lightened so that every one reads at 4.5:1 at least on its background (`TestPalettesTerminal`). The names are the projects' own; Athanor is not affiliated with them.
