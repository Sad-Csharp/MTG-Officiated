# MTG Officiated™

Formerly The Phylactory™. Live at https://sad-csharp.github.io/The-Phylactory/ (the repo keeps its old name for now).

A phone-first Magic: The Gathering rules companion: the Comprehensive Rules, every keyword, card rulings, a stack guide and Commander brackets in one installable web app.

## Data sources
- **Comprehensive Rules**: the official text from [magic.wizards.com/en/rules](https://magic.wizards.com/en/rules).
- **Cards, Oracle text, rulings and images**: [Scryfall](https://scryfall.com/docs/api) bulk data and image CDN. Not produced by or endorsed by Scryfall.
- **Secret Lair drops and new sets**: Scryfall's card search and set list (`tools/upcoming.py`), with drop names from `tools/secretlair.json`.
- **Two-card combos** (deck check): [Commander Spellbook](https://commanderspellbook.com)'s combo export, via `tools/combos.py`.
- **Commander brackets and Game Changers**: Wizards of the Coast announcements, kept by hand in `data/brackets.json`.

The deploy workflow refreshes the rules and card data every Monday. When Wizards updates the brackets or the Game Changer list, update `data/brackets.json`.

## Ask tab and Phylactory Helper
The Ask tab sends rules questions to **Phylactory Helper** (it keeps the app's old name), a small Windows tray app in `helper/` that runs a local AI
(Google Gemma 4 12B through llama.cpp) on your own graphics card. For each question it looks up the cards and the
Comprehensive Rules that apply and answers only from them, citing rule numbers. Your phone reaches it through
Tailscale at `https://<your-pc>.<tailnet>.ts.net:8443`. Install it from the latest `helper-v*` release;
it updates itself. See `helper/CHANGELOG.md`.

## Layout
- `index.html` the app · `sw.js` offline cache · `manifest.webmanifest` and `icons/` for installing
- `data/` generated rules, card index, search pictures (`thumbs.json`), Secret Lair and sets (`upcoming.json`) and card shards (`data/c/*.json`)
- `tools/refresh.py` downloads the sources and runs `tools/build.py`
- `.github/workflows/deploy.yml` refreshes data on a schedule and deploys to GitHub Pages
- `helper/` Phylactory Helper (Go): `cmd/helper` tray app, `cmd/setup` installer, `internal/helper` rules lookup and local AI
- `.github/workflows/helper-release.yml` builds the helper installer when `helper/version.txt` changes

Magic: The Gathering is © Wizards of the Coast. This is an unofficial personal fan project.
