# The Phylactory™

A phone-first Magic: The Gathering rules companion: the Comprehensive Rules, every keyword, card rulings, a stack guide and Commander brackets in one installable web app.

## Data sources
- **Comprehensive Rules**: the official text from [magic.wizards.com/en/rules](https://magic.wizards.com/en/rules).
- **Cards, Oracle text, rulings and images**: [Scryfall](https://scryfall.com/docs/api) bulk data and image CDN. Not produced by or endorsed by Scryfall.
- **Commander brackets and Game Changers**: Wizards of the Coast announcements, kept by hand in `data/brackets.json`.

The deploy workflow refreshes the rules and card data every Monday. When Wizards updates the brackets or the Game Changer list, update `data/brackets.json`.

## Layout
- `index.html` the app · `sw.js` offline cache · `manifest.webmanifest` and `icons/` for installing
- `data/` generated rules, card index and card shards (`data/c/*.json`)
- `tools/refresh.py` downloads the sources and runs `tools/build.py`
- `.github/workflows/deploy.yml` refreshes data on a schedule and deploys to GitHub Pages

Magic: The Gathering is © Wizards of the Coast. This is an unofficial personal fan project.
