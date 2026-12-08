# UX for an e-ink tablet held in one hand

Each rule below was asked for by a real user after a version without it.
Apply them from the first build instead of waiting to be told.

## Layout

- **Controls in one vertical column on the right edge** (a "rail", 200 px
  wide at scale 1, buttons about 168 x 92 px, stacked from the bottom).
  The tablet is held in one hand; the thumb moves up and down along the
  edge more easily than across. Bottom rows and top-and-bottom bars were
  both rejected.
- The last rail buttons keep the same place in every view: page up, page
  down, Back, Close. View-specific buttons stack above them.
- A frequent action and a destructive one never share a slot across views
  (a double tap on Back must not hit Close).
- Pickers, confirmations and keyboards are full-screen overlays that reuse
  the rail for their own buttons.
- Titles and status go in a top bar; it carries information, not controls.
- When unsure, do what reading apps do (stock reader, KOReader): the page is
  the control, bars are secondary. Don't answer a UX question with a
  setting.

## Gestures (expected, not optional)

| Gesture | Effect |
|---|---|
| Swipe left / right anywhere | next / previous page |
| Swipe right on the first page | back one level |
| Swipe up from the very bottom edge | close the app |
| Long press on a row | its actions |
| Vertical swipe from the top edge | leave it alone: AppLoad uses it |

- Watch gestures with one `PointHandler { target: null }` above everything
  (passive grab), so buttons still get taps and AppLoad's own gestures
  (four-finger tap, top swipe) keep working. Never a full-screen
  `MouseArea` that swallows touches.
- A swipe that starts on a button must not trigger it.
  `MouseArea.clicked` fires whenever press and release are inside, however
  far the finger travelled: use a tap area that checks travel (under about
  40 px) and `!mouse.wasHeld`.
- Apply scrolling once, on release. Content following the finger leaves
  trails on e-ink.

## E-ink

- No animation, no fades, no smooth scrolling. Pages that flip.
- Black on white, a few grays. Selected or pressed = inverted (black fill,
  white text).
- Big targets (64 to 92 px at scale 1). The biggest sensible target wins:
  to collapse a comment, a tap anywhere on it works, not only its header.
- Words on buttons; the fonts have no symbol glyphs. Draw arrows and ticks
  with `Canvas` or `Rectangle`.
- Paged text: a clipped `Item` holding a `Column` at
  `y: -page * pageHeight`, all `Text` with `lineHeightMode: Text.FixedHeight`
  and page height rounded to whole lines, so no line is cut.
- Live views reload in place without clearing the screen first, so e-ink
  only repaints what changed.

## Behaviour

- Fast first screen: show the first page, load the rest behind it.
  Measure before optimising; the slow part is often QML layout.
- Work offline: cache the last good data under `/home/root/.config` or
  `.cache`, show it dimmed with its age when the network is gone.
- Nested content (threads, trees) collapses on tap and says what it hides.
- The user only taps the icon: no manual step on the tablet, nothing left
  on screen after closing.
- Keep keyboard use minimal: choices in full-screen pickers, text entry as
  a last resort on large on-screen keys.
- "Nicer" means visual hierarchy (large titles, status badges, pills with
  counts), not decoration.

## Process

- Show the layout (offscreen PNGs) before polishing: three rewrites of
  button placement each cost a full cycle that one early question ("where
  does your thumb rest?") would have saved.
- Assert layout rules in tests: rail buttons share one x, sit past 85 % of
  the width, follow each other within 150 px.
- Feedback arrives while holding the tablet, in short messages. Treat each
  as a rule for every later app.

## Checklist

- [ ] Usable with the right thumb only; rail on the right edge
- [ ] Back and Close in fixed rail slots; close gesture from the bottom
- [ ] Swipe turns pages everywhere; a swipe never triggers a tap
- [ ] AppLoad's top swipe and four-finger tap still work
- [ ] First page before the rest loads; works offline with cached data
- [ ] No animation; words not symbols; large targets
- [ ] Starts from its icon alone, leaves nothing behind when closed
