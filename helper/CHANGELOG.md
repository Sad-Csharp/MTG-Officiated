# Phylactory Helper changelog

The helper is the local AI for MTG Officiated's Ask tab (the app was called The Phylactory). It runs on your Windows PC and is versioned on its own.

## v0.8.0 · 2026-12-16
### Added
- The Judge can take the deck you have open in the app as background (its name, commander and card list), for questions like "can anything in my deck answer this?". The list isn't searched for sources, so it doesn't slow the answer down with card text the question doesn't need; cards the question names are still looked up.

## v0.7.1 · 2026-12-16
### Fixed
- Opening the game-table port reads the PC's Tailscale name more safely (a differently written address could have stopped it).

## v0.7.0 · 2026-12-15
### Added
- Shared game tables for the app's life counter, on their own local port (8791). When you turn sharing on from the app, the helper opens Tailscale Funnel on port 10000 to that port only, so other phones can join over the internet while the Judge, backups and alerts stay private to your Tailscale devices. Turning sharing off closes it; the setting survives restarts. Tables live in memory and end after 12 idle hours.
- Phone alerts (Web Push): the helper keeps its own signing keys, remembers the phones that turned alerts on and their topics, and checks the app's published data every three hours. It alerts on ban list and Game Changers changes, new Secret Lair drops and their release day, new set release days and new Comprehensive Rules. Nothing that already existed when alerts were first set up is announced. Phones that turned alerts off are dropped.

## v0.6.0 · 2026-12-15
### Added
- Keeps backups of the MTG Officiated app's saved data (settings, decks, games, Judge history), sent by the app after changes: the newest in data/backup/backup.json plus one copy per hour for the last 24 hours. The app offers them back after a reinstall. Updating the helper keeps them; uninstalling asks before deleting them.

## v0.5.2 · 2026-12-15
### Changed
- Follows the repo's new name, MTG-Officiated: updates come from Sad-Csharp/MTG-Officiated and the rules and card data from sad-csharp.github.io/MTG-Officiated (the old address is only a fallback now).

## v0.5.1 · 2026-12-15
### Fixed
- When the phone stops waiting (closed app, lost signal, or the app gives up), the AI stops writing at once instead of finishing the answer for no one, so the next question isn't told the helper is busy.
### Added
- A keep-alive every 10 seconds while an answer is being prepared (model loading, thinking), so the app can tell a slow answer from a PC that went to sleep.

## v0.5.0 · 2026-12-14
### Added
- Deck import from TappedOut, Deckstats, MTGGoldfish and Scryfall text exports, alongside Archidekt. Sites that answer with a browser check get a clear message to copy and paste instead.
- The tray menu shows the speed boost: downloading (with percent and speed), ready, on, or off and why.
### Changed
- Update checks run a minute after the helper starts and then every 30 minutes (was 2 minutes, then hourly). Updates still install only after 3 minutes without a question.
- When the speed boost finishes downloading, the AI reloads with it right away if no question is being answered.

## v0.4.0 · 2026-12-14
### Added
- Speed boost (speculative decoding): Gemma 4 E2B (3.3 GB, same family and tokenizer) drafts up to 8 words ahead and Gemma 4 12B checks them in one pass, so answers come faster and are unchanged. It downloads by itself in the background once the main AI is installed (checksum-pinned, resumable, 8 connections).
- If the AI can't load with the speed boost (for example, not enough graphics memory while another program uses the card), it loads without it for the rest of the session.
- `/api/status` reports the speed boost and the last answer's words per second.

## v0.3.0 · 2026-12-14
### Added
- Deck import: `GET /api/deck?url=<Archidekt link>` returns the deck's name and main-deck cards (commanders marked), leaving out Maybeboard, Sideboard and other categories that aren't in the deck.
- Rule-number self-check: after an answer, any rule number that doesn't exist in the Comprehensive Rules triggers one quick rewrite that cites only real rules; the app replaces the answer with the rewrite.
### Changed
- Steadier, more literal answers: temperature 0.3 (was 0.7), top-p 0.9, top-k 40.

## v0.2.2 · 2026-12-14
### Fixed
- Automatic updates stopped working in v0.2.0 and v0.2.1: they looked for new versions in a repo named MTG-Officiated, which doesn't exist (the repo keeps its old name, The-Phylactory). PCs on v0.2.0 or v0.2.1 need this version installed once by hand; after that, updates are automatic again.
### Changed
- Rules and cards come from sad-csharp.github.io/The-Phylactory first, with MTG-Officiated as the fallback.

## v0.2.1 · 2026-12-14
### Fixed
- Questions about cards found no cards: the helper looked for the card data at the app's new address before that address was live. It now falls back to the old address (sad-csharp.github.io/The-Phylactory) until the new one works.
- An answer with no cards sent `null` instead of an empty list, which the app couldn't read.

## v0.2.0 · 2026-12-14
### Added
- Fast answers by default: the AI answers straight away without a reasoning pass, from a tighter set of rules. The app's Think it through switch turns the reasoning pass back on for tricky stacks.
- `POST /api/warm`: the app calls it when it opens, so the AI is already loaded when you ask.
### Changed
- The AI stays loaded for 30 idle minutes (was 15).
- The app is now MTG Officiated at https://sad-csharp.github.io/MTG-Officiated/; the helper's links, tray menu and updates point there. The helper keeps its name and install folder, so nothing moves on your PC.
### Fixed
- A question that arrived while the AI was still loading could start a second copy of it.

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
