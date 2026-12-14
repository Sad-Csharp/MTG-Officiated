# Phylactory Helper changelog

The helper is the local AI for The Phylactory's Ask tab. It runs on your Windows PC and is versioned on its own.

## v0.1.1 · 2026-12-14
### Fixed
- The AI download was slow: it used one connection, which download servers cap well below a fast home connection. It now downloads in parts over 8 connections at once (about 6 times faster in testing).
### Changed
- A download already in progress keeps what it has and continues where it stopped after this update.
- Automatic updates wait until the AI download is finished.
- The tray menu and the Ask tab show the download speed.

## v0.1.0 · 2026-12-14
### Added
- Tray app that answers rules questions for The Phylactory's Ask tab, using a local AI (Google Gemma 4 12B through llama.cpp) on your graphics card.
- Answers come only from the Comprehensive Rules, Oracle text and card rulings it looks up for each question, with rule numbers cited.
- One-time download of the AI (about 7.7 GB) from the tray or the app, resumable and checked against pinned checksums.
- The AI loads when you ask and closes after 15 idle minutes to free the graphics card.
- Phone access through Tailscale on https://<your-pc>.<tailnet>.ts.net:8443, separate from WorkMation's address.
- Installer with no questions that updates in place and removes old files, plus automatic updates from GitHub releases.
