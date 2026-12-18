# DP Thumbnail Server — Changelog

## 1.2.0 — 2026-12-18
- **Installer and tray app:** new per-user Windows installer (`DP-Thumbnail-Server-1.2.0-Setup.exe`, no admin rights). The server runs in the notification area instead of a console window: left-click opens the web interface, right-click shows the menu (Open web interface, status with port and vMix connection, Restart server, Start with Windows, Show log, Quit).
- **Start with Windows:** per-user autostart, off by default. Switch it in the tray menu or tick the box at the end of the installer. Started with Windows, the server does not open the browser.
- **Single instance:** starting the app a second time just opens the web interface.
- **Log file:** `%LOCALAPPDATA%\DP Thumbnail Server\dp-thumbnail-server.log` (tray mode).
- **Portable / console mode stays:** `start.bat` (or `dp-thumbnail-server.exe --console`) runs it in a console window exactly as before, Ctrl+C quits. Started from cmd or PowerShell it uses that console too. Optional arguments as before: `[port] [vmixHost] [vmixPort]`.
- No console windows pop up for ffmpeg / ffprobe calls.
- The exe, the installer and the uninstaller are code-signed (Adelvo, Microsoft Trusted Signing). Windows on ARM: separate arm64 installer and portable exe.
- Unchanged: port 8098, all URLs and endpoints, the web UI, the `thumbnails` folder next to the exe. Directors Plan needs no changes.
- Download stays `dp-thumbnail-server.zip`; it now also contains the installer.

## 1.1.0 — 2026-10-08
- **Video List items without touching vMix:** `GET /key/{key}/items.json` (path, name, selected, duration via ffprobe) and `GET /key/{key}/item/{n}.jpg` (frame read from the file with ffmpeg). vMix lists the file paths in its XML; the server reads them directly on the vMix machine — no SelectIndex, no Preview, safe during a live show. Reported by MaxSpecs in the vMix forum (list thumbnail stayed on the first item).
- Web UI: list inputs get an "items ▾" link with all entries, thumbnails and durations.
- ffmpeg / ffprobe are also found next to the .exe (Go no longer searches the current directory).
- First start: the web UI opened before the automatic generation had finished and stayed empty until a reload or Generate All. The browser now opens only after the startup run has finished. If vMix is not running yet, it opens right away, refreshes itself until the count is stable, and the startup run waits for vMix.
- vMix XML for the list routes is cached for 3 s (one fetch per expand instead of one per item).

## 1.0.0 — 2026-04-08
- Key-based URLs, web UI, auto-refresh, single .exe.
