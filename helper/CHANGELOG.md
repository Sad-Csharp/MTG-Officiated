# Phylactory Helper changelog

The helper is the local AI for The Phylactory's Ask tab. It runs on your Windows PC and is versioned on its own.

## v0.1.0 · 2026-12-14
### Added
- Tray app that answers rules questions for The Phylactory's Ask tab, using a local AI (Google Gemma 4 12B through llama.cpp) on your graphics card.
- Answers come only from the Comprehensive Rules, Oracle text and card rulings it looks up for each question, with rule numbers cited.
- One-time download of the AI (about 7.7 GB) from the tray or the app, resumable and checked against pinned checksums.
- The AI loads when you ask and closes after 15 idle minutes to free the graphics card.
- Phone access through Tailscale on https://<your-pc>.<tailnet>.ts.net:8443, separate from WorkMation's address.
- Installer with no questions that updates in place and removes old files, plus automatic updates from GitHub releases.
