---
title: "reMarkable 2: Mots, a five-letter word game as a frontend-only AppLoad app"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/e-ink
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T15:40:00Z
updated: 2026-12-02T15:40:00Z
summary: >-
  Mots in apps/wordle: five-letter word guessing game (French and English, daily word and free play) as a QML-only AppLoad app; colourless tile marks for e-ink, word lists generated from Lexique 3.83 and English sources into one sorted string searched by bisection; deployed and checked on the tablet.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-minesweeper]]"
    type: extends
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: related_to
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Mots, a five-letter word game

Frontend-only AppLoad app on the tablet of [[entities/remarkable-2-tablet]],
built from the skeleton of [[skills/remarkable-appload-minesweeper]] (rail,
`RailButton`, `TapArea`, `EdgeClose`, build and test tasks). Sources
`apps/wordle/`, app id `mots` (the name avoids the Wordle
trademark), installed in `/home/root/xovi/exthome/appload/mots/`, state in
`/home/root/.config/mots.ini`. `mise run test|shots|deploy|logs|words`.

**State on 2026-12-02:** 17 QML tests pass (scoring, lists, daily word,
streaks, UI typing, restore, layout). Deployed with `rm-restart-ui --wait
--reboot` (the Croquis backend was running) and checked on the device with
`rm-tap`/`rm-screenshot` ([[skills/remarkable-screenshot-and-tap-over-ssh]]):
listed in AppLoad, opens, mode switch, typing RADIO, marks on tiles and
keys, "not in the list" message, `Effacer`, stats view, `Fermer` and the
bottom-edge swipe all work. Checked in free mode only, so the user's daily
word was not spoiled. Not checked on the device: a full win or loss, the
English keyboard, the Type Folio keys, the day change at midnight.

## Design

- **Marks without colour.** Correct: black tile, white letter. Present:
  white tile with a black ring around the letter. Absent: grey tile, faint
  letter. Same code on the keys (best mark per letter). A three-item legend
  sits under the grid. Readable on e-ink in the device screenshots.
- **Layout.** Grid 5x6 at about 168 px tiles, keyboard of three rows at the
  bottom, `Effacer` and `Entrée` at the bottom right next to the rail, rail
  (Langue, Mode, Stats, Autre mot, Fermer) on the right edge stacked from
  the bottom, per [[skills/remarkable-app-ux-preferences]].
- **Daily word.** Day number from 2026-01-01 in local time indexes the
  answer list, stored pre-shuffled with a fixed seed; a one-minute timer
  picks up the new day. Each language keeps its daily game, its free game
  and its statistics in one JSON string in `Qt.labs.settings`.
- **Scoring with repeated letters**: exact places first, then each
  remaining answer letter marks at most one other tile as present.

## Word lists

- `tools/make_words.py` writes `ui/Words.js` (about 120 KB): per language
  one string of sorted 5-letter guesses and one of shuffled answers. Lookup
  is a binary search on `substr`, no array of thousands of strings.
- French: Lexique 3.83 (lexique.org, CC BY-SA 4.0, 26 MB zip). All 5-letter
  spellings are accepted guesses (5037, accents folded); answers are the
  1500 most frequent rows whose spelling equals the lemma, nouns,
  adjectives, verbs and adverbs. That still let slurs, vulgar words,
  English loans and obscure entries through: `tools/blocklist.txt` removes
  about 90 by hand. ^[inferred] Expect more to surface in play.
- English: guesses from dwyl `words_alpha.txt` (15921); answers from the
  google-10000 list, kept only when the LibreOffice `en_US.dic` has them in
  lower case, which drops first names and places (737 answers).

## Gotchas met

- **A root property named `data` breaks the whole item.** `property var
  data` on the root `Rectangle` shadows `Item.data`, the default property:
  every child became an assignment to it, anchors to siblings read `null`
  and qmllint reported "Duplicate binding on property 'data'". Same trap as
  the delegate property noted in [[skills/remarkable-agenda-google-calendar]].
- **Hidden duplicates in a Repeater confuse `findChild`.** Keys created in
  every keyboard row but shown only in the last one made tests find an
  invisible `Entrée`; the objectName is set only where the key is visible.
- AppLoad logs `window.qml:537: TypeError: Cannot read property
  'unloading' of null` after `close()`, for Croquis too; the app saves on
  every guess, so nothing is lost.
- zsh does not split an unquoted `$xy`, so `rm-tap $xy` in a loop fails;
  pass two arguments.

## Related

- [[skills/remarkable-appload-minesweeper]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-app-ux-preferences]]
- [[entities/remarkable-2-tablet]]
