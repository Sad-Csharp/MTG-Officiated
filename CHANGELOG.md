# Changelog

All notable changes to MTG Officiated (formerly The Phylactory) are listed here. Versions follow semantic versioning.

## v1.9.2 · 2026-12-19
### Changed
- Secret Lair and New and upcoming sets are smaller overall: less padding, smaller calendar dates and set tiles (34 px), smaller card fans, slightly smaller text and section titles, and each row's description stops at two lines.

## v1.9.1 · 2026-12-19
### Changed
- Secret Lair and New and upcoming sets on the Search tab have color. Each row has its own color pair: the calendar dates get a colored month band, set symbols are white on a colored tile, and drops and sets that are still coming glow in their color. Secret Lair drops show a fan of up to three of their cards (hidden on phones narrower than 340 px). Both section titles have a small colored icon.

## v1.9.0 · 2026-12-17
### Added
- Sort by in a deck's Cards tab: Type (the default, as before), Mana value, Color, Rarity, Price or Name. Commanders stay on top. Price shows each card's price in place of its mana cost, most expensive first.
- Pictures use the same groups and order as the list, with a 2× badge on extra copies. They load only when Pictures is showing.
- The sort choice is remembered.
- A close button (×) next to the full-screen life counter's menu button. One tap leaves the life counter and goes back to the page you came from; the game is kept and opens full screen again next time.
### Fixed
- A Scryfall request that never answered left the deck on "Loading the mana curve…" with no end. It now gives up after 20 seconds and says it couldn't reach Scryfall.

## v1.8.0 · 2026-12-16
### Added
- The counts in a deck's Bracket tab (cards read, Game Changers, fast-mana GCs, two-card combos, banned) open a page of those cards as pictures. Tap a card for its rulings; back returns to the list. Two-card combos show as pairs with what each does and a link to how it works. A count of 0 isn't tappable, so nothing opens empty.
### Fixed
- Card picture grids (tokens, banned list, Game Changers, sets, deck pictures) lined each picture up with the middle of its row, so cards with longer names below them sat lower than their neighbours. Every picture now starts at the top of its row, at the same card shape.

## v1.7.0 · 2026-12-16
### Changed
- Decks is rebuilt around a list of decks and a page for each one.
  - The list shows your decks as tiles, with a New deck button at the top. With no decks, it shows Paste a list and Import a link.
  - Adding a deck happens in a sheet: a name, then a pasted list or a link. The decklist text box no longer sits on the page, and opening a deck no longer fills it.
  - A deck's page has its commander art, bracket, whether it's legal, card count and price, then tabs: Cards (the default), Stats, Bracket, Rules, Play test and Tokens.
  - The ⋯ button holds Edit list as text, Copy list, Share, Ask the Judge, History, Rename and Delete.
  - Decks save as you change them. Changes made within 15 minutes of each other show as one line in History.
  - The app reopens the deck you were in. Tapping Decks in the tab bar goes back to the list.
  - A new deck without a name is named after its commanders, like "Tymna + Kraum".
- Prices moved into Stats.
- Help text around the app is shorter and plainer.
### Removed
- The Check deck and Save buttons (decks check and save on their own).

## v1.6.0 · 2026-12-16
### Added
- Nerd stats: the mana curve is stacked by card color (each color, gold for multicolored, gray for colorless) with a legend. Tapping a curve bar, a stat row (roles, mana symbols, creature types, keywords, rarity, price ranges, formats, mana value by type) or a box (land kinds, staples, deep cuts, X spells, Reserved List) lists the cards it counts; tap again to close.
- The Judge: a Deck button sends the deck open in Decks (name, commanders, card list) as background with the question. The commanders' Oracle text is looked up; the rest of the list isn't searched, so answers don't slow down. Needs helper 0.8.0, which updates itself.
- "Ask the Judge" under a deck's result, and in the ⋯ menu of each card in the deck editor (it adds the card and turns Deck on).
- With Deck on, adding a card to a question lists the deck's cards first.
- Asking the same question again, with the same cards, deck, board and Think setting and outside a conversation, shows the earlier answer at once from the phone (up to 30 days old), with Ask again to get a fresh one from the PC.
### Changed
- The Judge wakes the AI on the PC when you open the Judge or start typing (at most once a minute), not only when the app opens, so a question rarely waits for the model to load.
- The Judge's tool buttons scroll sideways on small phones, with Scan and Card shown as icons below 400 px, and the send button always stays visible.
- The deck's name is remembered with the open list.
### Fixed
- Fetch lands (and other lands that search the library) were counted as tutors in Nerd stats.

## v1.5.0 · 2026-12-16
### Added
- Decks tab, in the middle of the tab bar (Search · Rules · Decks · Brackets · The Judge). Everything for decks lives there: the saved-deck library, the editor, every result tab, and the alerts when a weekly update changes a saved deck (the dot moved to the Decks tab). Old #deck links open it, and Settings → Home can open the app on it.
- Nerd stats tab (it replaces Curve & colors and keeps the curve, colors and card types at the top):
  - Average, median and total mana value, lands, words of rules text, average card price.
  - Average mana value for each card type, spread, X spells, free spells, the biggest spell.
  - What the cards do, read roughly from their text: ramp, card draw, removal, board wipes, counterspells, tutors, recursion, protection, token makers.
  - Mana symbols in costs next to the number of cards that make each color; share of colored mana; mono-colored, multicolored and colorless spells; hybrid and Phyrexian symbols.
  - Basics, nonbasics, tapped lands, fetches; expected lands in the opening 7; the exact chance of making every land drop through turns 1–6, on the play and on the draw.
  - Creatures: total and average power and toughness, the biggest one, creature types that appear more than once.
  - Keywords, rarity (with Reserved List cards), price spread with the median card, EDHREC popularity (staples and deep cuts), how many cards are legal in Standard, Pioneer, Modern, Legacy, Vintage and Pauper, words per card, reading time, artists, and commander tax.
### Changed
- Brackets now has Overview, Game Changers and Banned.
- Card pictures: a card's sheet shows the small picture at once (usually already saved from lists) and swaps in the sharp one when it arrives, with a soft shimmer while nothing has loaded yet. The drawn card with its text only shows when pictures can't load (offline). Its Oracle text shows right away.
- Touching a card starts loading its data and picture before the tap finishes, and two requests for the same card data share one download. The app connects to Scryfall early.
- The deck library is hidden until a deck is saved; the Card types row says "Sorceries".
### Removed
- Print proxies.

## v1.4.1 · 2026-12-16
### Fixed
- Split cards written with both halves (for example "Fire // Ice") weren't found on Scryfall, which looks them up by the first half only, so they were left out of the curve, pictures, prices, play test and rules check. Lists that write a card as "Fire/Ice" are matched too.
- Without a connection to Scryfall the rules check listed every card as not recognized; it now says it couldn't check, and the editor shows one plain list.
- Checking a deck again before the last check finished could let the older check fill the pictures and prices with the old list.
- Deck editor: long names wrap to two lines instead of being cut off; double-faced and adventure cards show their front name and front mana cost; controls are a little smaller on phones 370 px wide or less.
- Deck tiles sit two to a row on small phones.
- The "Delete?" confirmation on a deck tile was squeezed into the round button.
- Enter in "Add a card" adds the top match.
- Print proxies is hidden in copies of the app that can't load card pictures.

## v1.4.0 · 2026-12-16
### Added
- Deck library: saved decks are tiles with the commander's art, color identity, lowest bracket, card count and price, and the deck that's open is outlined. A New deck tile clears the editor; decks sort by recent or A–Z.
- Rules check (Deck check → Rules check): exactly 100 cards counting the commander(s); singleton, except basic lands and cards that say a deck can have any number or up to N; every card inside the commanders' color identity; banned and not-legal cards; whether the commander can lead (a legendary creature, a legendary Vehicle or Spacecraft with a power/toughness box, or a card that says it can be your commander); and whether two commanders can lead together (Partner, Partner with, Friends forever, Choose a Background, Doctor's companion). A chip on the result shows the count and opens the tab.
- Card list editor (Cards tab): cards grouped by type and sorted by mana value, with a picture, mana cost and −/+ buttons; add a card by name; ⋯ to make a card the commander, remove it or see its rulings; a List/Pictures switch. Edits rewrite the list in Commander/Deck form and check it again after a short pause.
- Tokens tab: the tokens and emblems the deck's cards make (from Scryfall), each with the cards that make it.
- Copy list, Share and Print proxies under the result. Proxies print at real card size (63 × 88 mm), 9 to a letter page, with options for the commander, the other cards (basics left out), tokens, back faces and cut lines.
- Deck history: each save records what was added and cut since the last save (last 30 saves), shown from History.
### Changed
- Checking a deck again stays on the result tab you had open.

## v1.3.1 · 2026-12-16
### Fixed
- Life counter Undo reverses only the change it belongs to (the difference before and after it), instead of putting back the whole earlier game. In a shared game, an Undo no longer wipes out what other phones changed in the meantime; undoing a change of player count still goes back to that game.
- Commander damage mode turns itself off if its attacking player no longer exists (fewer players, or a shared game changed the count).
- Play test: commanders under a "Commander" heading are found even without a number in front of them; the section ends at a blank line or the next section name (Deck, Sideboard, Creatures…).
- Backups leave out what belongs to one phone only: the alert sign-up, the shared-game code and seat, and the phone's id for shared games (restoring them on another phone made two phones look like one in a shared game). Changing these no longer starts a backup.

## v1.3.0 · 2026-12-15
### Added
- Commander damage mode (life counter menu): tap the attacking player, choose which commander for partners and backgrounds, then tap + or − on each player it hit. Each panel shows the damage from that commander, and life goes down with it; holding adds 10. Done ends the mode.
- Group life (menu): set an amount, then Everyone loses, Everyone gains, or pick a player to drain each opponent (they gain the total). One Undo reverts the whole thing.
- Shared games (menu → Share game): your PC's helper hosts the game; other phones join with a link, the QR code or the 6-letter code. Every phone sees the same life totals, counters, names, turns and monarch live. Taps on two phones at once both count (changes are sent as "add" steps, not overwrites), and phones reconnect on their own. Each phone can mark which player it is and show all numbers upright. Starting a game asks your PC (over your own Tailscale link) to open Tailscale Funnel on port 10000, which leads only to the game tables; turning it on the first time may need Funnel allowed in Tailscale.
- Play test (Deck check → Play test): opening hands from your list with the commander(s) set aside; mulligans follow multiplayer Commander rules (first one free, then London: draw 7, put one on the bottom per extra mulligan); goldfish with Draw and Next turn, tap cards to play them. Odds of drawing at least 1, 2 or 3 of the chosen cards (lands, mana rocks and ramp, card draw, tutors, or cards you pick) in the opening hand and by each turn, the chance of each number of lands in the opening 7, and mana sources: each color's share of the colored symbols in your costs against the share of your mana cards that make it, flagging colors that are short.
- Alerts (Settings → Alerts): with the app on the Home Screen, turn on alerts and pick topics: Commander ban list changes, Game Changers changes, Secret Lair drops (announced and release day), new sets (release day) and new Comprehensive Rules. The helper on your PC checks every three hours and sends them; Send a test checks the setup.
### Changed
- The life counter menu adds Commander damage, Group life and Share game; the middle button glows green while a shared game is connected.

## v1.2.1 · 2026-12-15
### Fixed
- Life counter with one player: the counter badges overlapped the menu button at the bottom; they now sit above it.
### Changed
- Life counter icons are drawn icons instead of emoji: poison, energy, experience, rad, commander tax and commander damage badges; monarch and initiative tags; the Winner bar; the player sheet's counters; every menu button.
- Counter badges are bigger (larger again with one or two players).

## v1.2.0 · 2026-12-15
### Added
- Speed sliders (Settings → Animations & speed): overall speed (0.25× to 3×) plus separate speeds for the app name shine, the color stripe, the tab bar shine, switching tabs and the life counter's effects (ripples, number bounce, low-life pulse, turn glow, confetti, the Who starts? spin, dice). They replace Slow / Normal / Fast, which carries over.
- Life counter: Undo (menu) steps back one change at a time, including counters and commander damage. Partner or background: a second commander in a player's ⋯ sheet splits the panel art between both, and the other players count commander damage from each commander separately. Dice show spinning numbers before they land. "New game at 20 / 30 / 40" in the menu.
### Changed
- Settings is a list of topics, each on its own page with a back arrow: Theme & colors, Text, Animations & speed, Home & search, Life counter, The Judge, Cards & prices, Backup & offline, About. Each topic shows its current choice. Rows wrap instead of squeezing on small phones.
- Life counter panels are laid out for the player who sits there: name, monarch / initiative and ⋯ along their top edge, − and + on their left and right, counters along their bottom edge. Life numbers are sized from each panel, so they never spill out. The turn bar with End turn sits on the active player's panel (instead of a pill in the middle), and the winner gets a bar with the game time and New game. Day / night shows as a sun or moon on the middle button.
- The life counter menu is a grid of buttons (Undo, Who starts?, Dice & coin, Track turns, Day / night, History, Full tracker, Exit full screen, Settings); choosing players, turns or day / night keeps it open.
### Fixed
- The single-player life number could sit off center and run past the edge of the screen.

## v1.1.0 · 2026-12-15
### Added
- Life counter:
  - Commander art: type your commander's name in a player's ⋯ sheet and its art fills the panel, tinted with the player's color. Without art, panels get a richer gradient, a faint mana symbol and a slow moving shine (each can be turned off).
  - Tap effects: a ripple where you touch, the life number bounces and flashes green or red, and the change shows in a colored bubble.
  - Low life: the panel glows red at a quarter of starting life (5 at 20, 10 at 40). At 0 life, 10 poison or 21 commander damage the panel turns gray with a Defeated stamp. When one player is left, their panel gets a gold Winner banner and confetti.
  - Counters: energy, experience, rad and commander casts (showing the tax) beside poison and commander damage, with badges on the panel.
  - Monarch and initiative tags on the holder's panel; a day / night chip.
  - Turns (menu → Track turns): the active player's panel glows; a pill under the menu button shows the turn number, whose turn it is and the turn clock; tap it to pass the turn clockwise, skipping defeated players. Who starts? gives the winner turn 1.
  - History (menu): a chart of every player's life over the game and a list of changes with times; quick taps count as one change.
  - More panel colors (gold, colorless, teal, pink, steel).
  - Settings: Life panels Rich / Flat, Tap effects, Moving shine, Low life warning.
- Themes (Settings → Theme): Classic, Midnight, Phyrexian, Gilded, Grove, Arcane, Ember and Frost presets; Boxes (solid, glass, outline); Background pattern (vignette, mana glow, ripples, dots); Corners (sharp to rounder); Text font (Inter, iPhone, Rounded, Serif). "My color" for the background and highlight, with a color picker. Changing any part makes the theme Custom; Reset also resets these.
- Backups (Settings → Backup): everything the app saves (settings, decks, life counter, game tracker, Judge questions and card board, quiz level, deck check text) is copied to your PC through the helper a few seconds after each change, when you leave the app, and at least daily. A new install finds that backup and offers it back before anything can replace it. Also Back up now, Restore from your PC, and Save / Load a backup file. The app asks the phone to keep its storage.
- The Judge's card board is saved between visits.
### Changed
- Corner rounding and the body font now come from the theme settings.
### Fixed
- The v1.0.1 entry appeared twice in the in-app changelog and here; the duplicate was removed.

## v1.0.1 · 2026-12-15
### Fixed
- The repo was renamed to MTG-Officiated, so the app now lives at sad-csharp.github.io/MTG-Officiated/ and the old /The-Phylactory/ address shows GitHub's 404. The art-versions fallback link, the Judge's "use the GitHub version" message, the README and the data tools' contact address now use the new name.

## v1.0.0 · 2026-12-15
First full release. No feature changes from v0.19.0: this marks the app as complete and tested end to end (every tab at four phone widths, offline start, the Judge against ten kinds of helper replies, the card scanner on real card photos, and speed on a slowed processor).

## v0.19.0 · 2026-12-15
### Added
- Settings → Animations: Full / Calm / Off (Calm now stops only the effects that keep moving, Off stops everything, as Calm used to); Speed (slow, normal, fast) for the stripe, name shine, tab shine and tab switching; Switching tabs (instant, fade, slide); App name (moving colors, still colors, gold, white); Color stripe (five colors, section color, gold, off; replaces the on/off switch); Tab bar shine on/off. Reset in Colors & brightness also resets these.
- Settings → Layout: Open the app on (Search, Rules, Brackets, The Judge, Game, or where you left off); keyword tiles on Search (none, 4, 6, 8); show Secret Lair drops and new sets on Search; card pictures in search results; card picture size (S, M, L) for picture grids.
### Changed
- Banned tab: one row per group with a fan of three cards; tapping a row opens the group as a grid of card pictures, and each picture opens its card (like Secret Lair drops).
- Game Changers tab: the same rows and picture grids for each category, with a "new" count on categories that gained cards, and an Added / Removed section for the latest change (date from the data, no longer written into the page).
- The Judge: the answer redraws at most once per frame while it streams; if the PC goes quiet for 45 s mid-answer, the app stops waiting, keeps what arrived and says the PC may have gone to sleep (works with the helper's new keep-alive).
- Card scanner: name matching uses a letter-triple index (about 6 MB instead of 38 MB, about 7× faster per frame); the reading engine is released a minute after the scanner closes.
### Fixed
- Scanner: a name that is also the start of another card's name ("Lightning" vs "Lightning Bolt") now prefers the full name.
- Full screen life counter: the title bar, tab bar and page behind it are no longer drawn or animated while it's open.
### Removed
- Unused code: the old Brackets sources list builder and an unused address helper.

## v0.18.0 · 2026-12-15
### Added
- Settings → Colors & brightness:
  - Background: Card brown (original), Deep brown, Black, Night blue, Forest, Plum. Applied before the page draws, so there's no flash of the old colors; the phone's status bar color follows it.
  - Highlight color: Each section (original) or one color for everything (White, Blue, Black, Red, Green, Gold), including the tab bar.
  - Brightness (70–130%) and Color strength (40–170%) sliders, live while dragging.
  - Text size S / M / L / XL (90–125%) for pages and sheets.
  - Heading font: Fantasy (Cinzel, original), Book (Georgia), Plain (Inter). The app name keeps its own font.
  - High contrast text: lighter small text and outlined boxes.
  - Reset puts every look setting back to the original.
- The existing Animations, Neon stripe and Rotate name options stay under Look and feel.

## v0.17.0 · 2026-12-15
### Added
- Banned tab in Brackets: all cards banned in Commander, built from Scryfall's legalities every week (data/banned.json, tools/banned.py). The 40 cards banned by name come first; Conspiracy cards, ante cards and the cards Wizards removed in 2020 are folded groups below; Lutri, the Spellchaser is listed as banned as a companion only. Every card opens its card page. Saved with Offline mode.
### Changed
- Brackets overview: "At a glance" limits table first, then the five brackets. Row names in the table are tappable and explain the limit. About brackets and the limit definitions moved into one sheet, opened from a link at the bottom (and from each explanation).
- Brackets sub-tabs: Overview, Game Changers, Banned, Decks (was Deck check). The Game Changer count moved into the tab's intro.
- Life counter is full screen: the panels fill the whole screen (over the title and tab bar) with a round menu button in the middle (at the bottom for one player) for players, Who starts?, Dice & coin, New game, Full tracker and Exit full screen. A Full screen button brings it back; Settings → Life counter full screen turns it off.
- Brighter tabs: the tab bar's selected tab has a stronger color, glow and outline and a lighter label; selected sub-tabs, switches and player chips are filled with the section color and white text; unselected sub-tabs are a little lighter.
### Removed
- The line of bracket names at the bottom of the overview, and the two About / What the limits mean panels (now in the About brackets sheet).

## v0.16.0 · 2026-12-15
### Added
- Card scanner: a camera button in the Search bar and a Scan button in the Judge. Hold the card so its name sits in the box; it reads the name on the phone (Tesseract) every second, matches it against every card name even with small reading mistakes, and offers Open card or Ask the Judge (Add to the Judge from the Judge), plus close alternatives. Photo reads a picture of a whole card instead. The reading engine downloads once (about 3 MB) and is then kept for offline use.
- Prices: card sheets show the price of the shown printing and of the cheapest printing (Scryfall; USD from TCGplayer or EUR from Cardmarket, chosen in Settings). Deck check gets a Prices tab: deck total, how many cards were priced, and the most valuable cards (basic lands left out).
- Offline mode (Settings): one button saves all rules, cards, rulings and lists to the phone (about 40 MB) so everything works with no signal; Update and Remove; "Keep it up to date" refreshes it weekly.
- Life counter: ⋯ on each panel opens name, color, poison counters and commander damage from each opponent (commander damage also takes life). Panels show ☠ and ⚔ badges and "OUT" with the reason at 10 poison or 21 commander damage. Who starts? picks a player with a short animation; Dice & coin rolls d4–d20 or flips a coin with a history. New game keeps names and colors.

## v0.15.0 · 2026-12-14
### Added
- Life counter rebuilt in the style of Lotus: 1–4 players as full colored panels; tap the right half to gain 1 and the left half to lose 1, hold for ±10 and keep holding for another 10 every 0.6 s; a running +/− change shows above the number; panels face their players (across: upside down, beside: sideways), and gain/lose sides follow each player's point of view; a player at 0 or less is dimmed. Single player is the default.
- Settings: Life counter players (1–4). An untouched counter follows the new default at once.
### Changed
- Life counter: player count chips and New game above the panels replace the two "New game" buttons.

## v0.14.0 · 2026-12-14
### Added
- Settings sheet (gear, top right; also the link at the bottom of Search): animations Full/Calm, neon stripe, rotating name, keyword explanations, life counter starting life (20/30/40, also the full tracker's default), keep screen on, the Judge's Think default and a connection test, clear past questions / saved decks / offline cache (tap twice to confirm), all data sources, About and the changelog.
- Keyword explanations: keyword abilities and keyword actions in the quiz, stack lessons and examples, Judge answers, card rulings and Oracle text, and bracket definitions get a dotted underline; tapping shows a short summary and a link to the full rule. Well-known keywords match in any case; keywords that are everyday words match only when capitalized; plain verbs (Destroy, Exile…) are skipped.
### Removed
- The Sources section in Brackets and the source link in Rules (now in Settings).

## v0.13.0 · 2026-12-14
### Added
- Deck import from TappedOut, Deckstats, MTGGoldfish and Scryfall links as well as Archidekt (through the helper; sites behind a browser check get copy-and-paste instructions). Moxfield links explain how to export and paste.
- The Judge finds card names typed in the question (multi-word names, and capitalized one-word names that aren't keywords) and shows them as dashed chips that can be tagged or removed.
### Changed
- Deck check reorganized: saved decks with a bracket badge; one deck card with an editable name, Paste list / Import link switch, and Check / Save; results as the verdict plus tabs for Bracket details, Curve & colors, and Cards. Smaller stat tiles.

## v0.12.0 · 2026-12-14
### Changed
- The Judge redesigned as one composer: question box that grows as you type, card chips, Card / Stack / Think pill buttons and a round Ask button; the card picker opens on demand; past questions fold into a collapsible list; New topic sits on the conversation header.
- The status card shows the speed boost state (downloading, ready, on, or off and why) and the last answer's speed.

## v0.11.0 · 2026-12-14
### Added
- Deck import from an Archidekt link, through the helper's new `/api/deck` (Archidekt doesn't allow browsers on other sites to read decks). Moxfield links explain how to export and paste instead, since Moxfield doesn't allow other apps to read decks.
- Deck stats after a check, from Scryfall's card collection API: mana curve with average mana value, color balance by mana symbols, card type counts, and a picture grid of the deck by type and mana value.
- Stack quiz: 26 questions (18 new) in three levels, a random six each time with shuffled answers, a score line and New questions. Every cited rule number is checked against the Comprehensive Rules.
- The Judge shows up to four related rules found on the phone while the PC works on the answer, and handles the helper's new `replace` event.

## v0.10.0 · 2026-12-14
### Added
- The Judge reads the board: each card chip has a tag (In play? / You / Opponent); tagged cards are written out as the battlefield ahead of the question.
- Answer check: a ✓ line when every cited rule number exists (and how many card rulings were cited); a warning when an answer cites no rules.
- Saved decks in Deck check (stored on the phone), with alerts: after the weekly data update, a saved deck whose cards became banned, gained or lost Game Changer status, or changed bracket gets a note on Brackets and a gold dot on its tab.
- Card filters on Search: colors (has / exactly / fits commander identity), type, mana value, keyword and Commander-legal, searched live on Scryfall with card pictures and Show more.

## v0.9.7 · 2026-12-14
### Fixed
- The title looked blurry: removed its soft glow layer so the letters are sharp, with stronger shimmer colors instead.

## v0.9.6 · 2026-12-14
### Fixed
- Going to Brackets or The Judge made the tab bar jump on iPhone: pages too short to scroll let iOS bounce the whole screen. Added `overscroll-behavior: none` and a full-height page minimum; the tab bar is centered with margins instead of a transform; the chosen icon's hop and the sliding pill no longer move outside their space.

## v0.9.5 · 2026-12-14
### Changed
- Faster start: brackets, rules and cards download in parallel and are parsed natively (about half the start-up time in a throttled test).
- Service worker: data files open from the phone's cache at once and refresh in the background (per-release data cache); the app shell is network-first with a 3-second fallback to the cache; Google Fonts are cached.
- Smoother animations: the neon stripe and its glow move with transforms (GPU) instead of repainting; the title glow is a still layer behind the shimmering text.
- Smoother scrolling: the tab bar is nearly opaque instead of using a live backdrop blur.
- Long rule pages lay out only what's on screen (`content-visibility`); chapter 702 opens about 2.5× faster.
- Links point to sad-csharp.github.io/The-Phylactory again, since the repo keeps that name.
### Fixed
- The Judge waited forever when the PC was unreachable; it gives up after 20 seconds with a clear message.

## v0.9.4 · 2026-12-14
### Fixed
- Rule numbers overlapped the rule text, and linked rule numbers showed as big empty bubbles: the new sub-tab style (`.sub`) also matched rule lines (`.rule.sub`). Renamed it `.subtabs`.
- A mana symbol in a keyword tile, like Affinity's {1}, stretched into a long bar.

## v0.9.3 · 2026-12-14
### Fixed
- The Judge failed with "null is not an object (evaluating 'ev.cards.length')" when the helper found no cards for a question.

## v0.9.2 · 2026-12-14
### Changed
- The title is bigger and brighter with a neon glow; the color stripe is thinner with a softer glow.
### Fixed
- The ↗ arrows showed as blue emoji boxes on iPhone (now forced to text style).
- Content no longer shows hard edges around and below the floating tab bar (it fades out under it).
- Removed the dark halo around the top-right buttons and the double outline on the chosen tab.

## v0.9.1 · 2026-12-14
### Changed
- Neon title bar: the five-color stripe is brighter, glows and slowly flows along, and the name shimmers in brighter colors with a soft glow.

## v0.9.0 · 2026-12-14
### Changed
- The Judge connects to the PC's helper by itself (mancave-pc on Tailscale); the address box is gone and the question box comes first.
- Stack is split into Learn, Examples, Tracker and Quiz; the six steps open one at a time, and the side lists are folded.
- Brackets is split into Overview, Game Changers and Deck check; the overview and definitions are folded. Old #deck links open Deck check.
- Most looked up rules are compact tiles; keyword summaries stay at two lines; shorter notes throughout.
- The five-color stripe sits under the title bar instead of under the iPhone status bar, and the top bar is solid so nothing shows through under the status bar.
- The app remembers which part of Stack and Brackets you used last.

## v0.8.3 · 2026-12-14
### Fixed
- Tapping quickly, like on the life counter, zoomed the screen in. Double-tap zoom is off (`touch-action: manipulation`); pinch to zoom still works.

## v0.8.2 · 2026-12-14
### Changed
- A soft shine sweeps across the chosen tab in the tab bar: right after you pick it, then every few seconds.

## v0.8.1 · 2026-12-14
### Changed
- The Ask tab is now The Judge, with a gavel icon (links to #ask still work).
- The MTG Officiated name is bigger; longer names it rotates to shrink just enough to fit.
- The tab bar's colored pill glides to the chosen tab, and the chosen icon gives a small hop.

## v0.8.0 · 2026-12-14
### Added
- Secret Lair on the Search tab: recent and coming drops with dates and cards (Scryfall), named when announced (`tools/secretlair.json`). Tap a drop to see its cards.
- New and upcoming sets on the Search tab; tap one to see its cards.
- Small card pictures next to card results in search (`data/thumbs.json`, loaded after the index).
- Basic two-player life counter in Game, with the full tracker one tap away.
- Ask: a Think it through switch (off answers fastest), and the app wakes the AI on your PC when it opens.
### Changed
- Renamed to MTG Officiated™; the site is now sad-csharp.github.io/MTG-Officiated. The name shimmers and now and then shows one of its other names.
- Calmer layout modeled on iOS: large page titles, grouped lists, fewer borders and glows.
- One search bar, on the Search tab. Floating tab bar with Search, Rules, Brackets and Ask; Stack is part of Rules; Game and About open from the top-right buttons.
- Keywords to know shows four random keywords from a pool of 47 on each visit, with Shuffle.
- Jump to a rule is now Most looked up, in Rules. The version number moved to the bottom of Search and to About.
### Fixed
- Offline, a Scryfall lookup could show the saved answer to a different lookup.

## v0.7.0 · 2026-12-14
### Added
- Game tab: a table-side tracker for 2–6 players with life, poison, commander damage (partners counted separately; it also takes away life), monarch, initiative, whose turn it is and undo. Losses are flagged with their rule. Saved on the phone; the screen stays on while it's open.
### Changed
- One search bar: the Keywords and Game Changers filter boxes are gone, and top-bar search lists up to 40 keywords.
- Keywords moved into the Rules tab as a second panel; the Keywords tab is now Game. Old #keywords links open it there.
### Fixed
- The search bar showed two clear (×) buttons.

## v0.6.1 · 2026-12-14
### Fixed
- Keyword tile summaries no longer spill out of their boxes.
- The Keywords label fits the tab bar on small phones.
- Stack example tabs wrap instead of running off the screen.

## v0.6.0 · 2026-12-14
### Added
- Deck check finds two-card combos (Commander Spellbook's list, refreshed weekly), shows what each does with a link to how it works, and counts them toward the bracket.
### Fixed
- Page titles sat right against the five-color bar; every tab now has proper space below it.

## v0.5.1 · 2026-12-14
### Changed
- The Ask tab shows the AI download speed.

## v0.5.0 · 2026-12-14
### Added
- Ask tab: rules questions answered by your own AI on your PC (Phylactory Helper), citing rule numbers you can tap.
- Ask about this card, from any card, and Ask about this stack, from the stack tracker.
### Changed
- Deck check moved into the Brackets tab; the Deck tab is now Ask. Old #deck links open it there.

## v0.4.0 · 2026-12-14
### Added
- All art versions on every card: browse each unique artwork from Scryfall with its set, year and artist, and tap one to show it. Viewed art versions stay available offline.
### Changed
- Warm brown background so the five colors stand out.

## v0.3.1 · 2026-12-14
### Changed
- Removed the extra space between the title and the ™ mark.

## v0.3.0 · 2026-12-14
### Added
- Real card images from Scryfall when hosted on GitHub Pages.
- Installable app: add it to your home screen, with its own icon.
- Works offline after the first visit and keeps recently viewed card images.
- Weekly automatic refresh of the Comprehensive Rules and Scryfall card data, with a warning when the Game Changer list drifts.

## v0.2.3 · 2026-12-14
### Changed
- Common keywords and jump links are tidy tiles with a short rule summary.
- Rules sections fold open one at a time.
- Rule numbers show as colored tags.

## v0.2.2 · 2026-12-14
### Changed
- More space between the title and the ™ mark.

## v0.2.1 · 2026-12-14
### Changed
- Renamed the app to The Phylactory™.

## v0.2.0 · 2026-12-14
### Added
- Card view with a drawn card frame in the card's colors.
- Real card images wherever the page is allowed to load them.
### Changed
- Five-color look: Search white, Keywords blue, Rules black, Stack red, Brackets green, Deck gold.

## v0.1.0 · 2026-12-14
### Added
- Search across the Comprehensive Rules, keywords, glossary and card names.
- Keyword ability, keyword action and ability word lists.
- Rules browser by section with linked rule references.
- Card lookup with Oracle text, official rulings, Commander legality and Game Changer status.
- Commander bracket limits grid, bracket expectations, definitions and the Game Changers list by category.
- Decklist checker for bracket card limits.
- Stack guide with step-through examples, a six-step method, a table-side stack tracker and practice questions.
