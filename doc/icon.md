# HabitReserve icon assets

HabitReserve uses one source mark: a clock split into work blue and play orange,
on the near-black surface defined by `doc/DESIGN.txt`. The source SVGs are
kept with the service that serves them so the public and private admin
boundaries remain independent.

## Asset locations

| Consumer | File | Purpose |
| --- | --- | --- |
| Public web | `web/static/icons/habitreserve.svg` | Favicon and scalable browser icon |
| Public web | `web/static/icons/habitreserve-192.png`, `habitreserve-512.png` | Apple touch icon and installable web-app manifest |
| Admin web | `web/admin/static/icons/habitreserve.svg` | Admin favicon through `/admin-static/` |
| Windows desktop | `desktop/assets/icons/habitreserve.svg` | Qt window, overlay, and tray icon at runtime |
| Windows desktop | `desktop/assets/icons/habitreserve.ico` | PyInstaller executable and Windows shortcut metadata |

The public server injects the favicon, Apple touch icon, and manifest links
into every public page, including the dynamically rendered Register page. The
private admin server injects its own favicon and serves only its explicitly
allowed icon path. Neither service exposes the
other service's asset directory.

## Required sizes

The SVG is the source of truth and should remain square with a 256 view box.
The generated web PNGs are 192px and 512px. The Windows ICO contains 16, 24,
32, 48, 64, 128, and 256px images; this lets Windows choose a sharp image for
taskbars, Explorer, shortcuts, high-DPI displays, and different shell scale
factors. One ICO is preferred over separate per-resolution ICO files because
Windows selects the best embedded image for the current context.

Do not enlarge a small raster icon, edit the ICO by hand, or use the SVG as a
replacement for the Windows executable icon. Keeping the vector source and
the generated derivatives together prevents blurry high-DPI fallbacks.

## Regeneration workflow

From the repository root, after changing either source SVG, run:

```text
desktop\.venv\Scripts\python.exe desktop\scripts\generate_icons.py
```

The generator writes the two public PNGs and the multi-image Windows ICO.
Review the resulting files, run the desktop tests, and build the PyInstaller
executable before releasing. The desktop build then consumes the ICO through
`HabitReserve.spec`; runtime Qt windows and the system-tray entry consume
the SVG through the bundled assets directory.

## Placement checklist

- Public pages show the icon in browser tabs and expose the web manifest.
- Admin pages use `/admin-static/icons/habitreserve.svg`, not `/static/`.
- The desktop main window, always-on-top timer, and tray menu use the same
  mark instead of a generic system icon.
- The Windows executable and installer shortcut use the multi-resolution ICO.
- Asset changes require regenerating derivatives and checking them into the
  same change; no remote icon CDN is required.
