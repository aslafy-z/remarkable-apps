---
title: "UX guidelines for apps on the reMarkable 2 (from alex's feedback)"
category: concepts
tags:
  - topic/remarkable
  - topic/ux
  - topic/qml
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T03:07:07Z
updated: 2026-12-02T03:07:07Z
summary: >-
  What alex asked for while using the Hacker News app on the tablet: one-handed use, buttons bottom right, swipes for pages and closing, tap-to-collapse, speed, images, no manual steps. Apply to future tablet apps.
provenance:
  extracted: 0.75
  inferred: 0.25
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: derived_from
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: related_to
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# UX guidelines for apps on the reMarkable 2

A checklist of what makes an app pleasant on the tablet described in
[[entities/remarkable-2-tablet]], drawn from alex's reactions while using
the Hacker News reader of [[skills/remarkable-appload-backend-app]] on
2026-12-02. Each rule quotes the feedback that produced it. Start a new
tablet app from this list instead of rediscovering it one remark at a time.

## The rules

### 1. One hand, no travel

> "il faut que les boutons ne soient pas trop éloignés pour réduire les
> mouvements nécessaires à une main sans dénaturer l'interface"
> "le bouton back à droite, éviter les mouvements des doigts entre l'extrême
> droite et le bouton droite, ceux inutiles en tout cas"

- The tablet is held in one hand and driven with that hand's thumb. Assume
  the right hand. ^[inferred]
- Every button goes in the **bottom right corner**, in one row, with **Back
  at the very edge**. Reader bar of the Hacker News app, left to right:
  page number, then `Comments`, `Previous`, `Next`, `Back`.
- The top bar is for information (title, source) and rare actions (feed
  tabs, Refresh, Close). When it holds buttons, they are on the right side.
- Two buttons that work as a pair are adjacent. Previous at one end of a
  bar and Next at the other is 12 cm of thumb travel. Centring the pair was
  tried and was still too far: the corner is the place.
- Do not put a destructive action where a frequent one just was. Close is
  not at the spot of Back, or a double tap on Back would leave the app.
  ^[inferred]

### 2. Gestures work, and do the frequent things

> "et que les gestures fonctionnent"
> "fermer l'appli avec un gesture de tout en bas en haut"

- **Turn pages by swiping anywhere** on the content: left or up for the
  next page, right or down for the previous one. Buttons stay as a
  duplicate, not as the only way.
- **Swipe right on the first page** goes back one level.
- **Swipe from the bottom bar upwards** closes the app. The same movement
  started in the content is a page turn.
- A swipe that starts on a tappable element must not trigger it. A plain
  `MouseArea.clicked` does, so use an area that measures the travel between
  press and release (under about 8 mm it is a tap).
- The gestures of the AppLoad window (swipe from the top edge, four-finger
  tap, see [[skills/remarkable-appload-apps-in-sidebar]]) must keep working
  over the app. Watch touches with passive pointer handlers, never with a
  full-screen area that swallows them.

### 3. Do what other apps do

> Asked which hand holds the tablet: "comment font les autres apps"

When a layout question comes up, the answer is the convention of reading
apps (the stock reader, KOReader, Kindle), not a new invention and not a
setting. Their convention: the whole page is the control, the bars are
secondary. Do not answer a UX question with a configuration option.
^[inferred]

### 4. The biggest target wins

> "Quand j'appuie sur le titre, il faut que ça réduise sur le titre, mais
> même sur le commentaire en fait. Il faut que ça réduise le commentaire
> directement."

- The element the eye is on is the tap target. To collapse a comment, a tap
  anywhere on it works, header or text. A 52 px header line alone is not a
  target for a finger.
- When a tap changes what is on screen, keep the reader oriented: after
  collapsing, show the page that holds the collapsed header.

### 5. Collapsible hierarchies

> "j'aimerais bien pouvoir ouvrir et fermer des threads de commentaires,
> comme sur Reddit. Quand on a fini un commentaire, et sa chaîne, on le
> réduit, comme ça on peut voir ceux d'en dessous qui sont au même niveau."

Anything nested (comment threads, trees, sections) collapses on tap, and the
collapsed line says what it hides (`[+] user · 3h · 12 replies`). The point
is to reach the next sibling without paging through a finished branch.

### 6. Fast first screen

> "pour réduire la durée de chargement des commentaires, peut-être utiliser
> le truc d'Algolia"

- Perceived speed is the time to the first readable page. Show it, then
  load the rest behind it.
- Measure before optimising: the network path was already a single request
  taking 2 s; the wait came from laying out a thousand text items at once.
- The user will suggest a cause. Check it, and say plainly when the cause
  is elsewhere.

### 7. Show the pictures

> "dans les articles, est-ce qu'il y a moyen d'avoir aussi les images? Je
> vois qu'elles n'y sont pas là. Ça pourrait être bien."

"Text version" does not mean text only. Articles keep their images, in
grayscale, at the width of the text. Reserve their space first so that
nothing moves when they arrive.

### 8. Nothing left behind, nothing to do by hand

> "y'a un truc qui reste comme ça c'est moche"
> "il faut que tu lances le go manuellement ? Pas moyen de le lancer builtin
> à l'App ?"

- After the app closes, the stock screen must be exactly as it was. A
  leftover window, even one caused by another component, is the app's
  problem in the user's eyes: find the cause and remove the step that
  triggers it (here, a Reload button in the install instructions).
- The user only ever taps the app's icon. Helper processes start on their
  own. If diagnostics are run by hand during development, say that they are
  diagnostics, or they look like a required step.
- Installing must not need a manual step on the tablet either.

### 9. E-ink basics

Already agreed and still valid: no scrolling and no animation, pages
instead; black on white; large targets; words on buttons, since the fonts
have no symbols (see [[skills/remarkable-appload-qml-app]]).

## How alex gives feedback

- Short messages, one or two wishes each, while holding the tablet. A photo
  when words would take longer. Act on each message and redeploy; do not
  batch them into a redesign.
- A wish is stated once. It then applies to every later app.
- "Without distorting the interface": rearrange what exists rather than add
  controls, modes or settings.
- Build first, test on the tablet when the user says the tablet is free.
- Lessons go to these docs at the end of the session.

## Checklist for the next tablet app

- [ ] Usable with the right thumb only, from the bottom right corner
- [ ] Back at the far right of the bottom bar
- [ ] Swipe left/up and right/down turn pages everywhere
- [ ] Swipe up from the bottom bar closes
- [ ] Top-edge swipe and four-finger tap still work
- [ ] Largest sensible tap targets; a swipe never triggers a tap
- [ ] Nested content collapses and says what it hides
- [ ] First page on screen before the rest is loaded
- [ ] Images kept, space reserved in advance
- [ ] Starts from its icon alone, leaves nothing on screen when closed

## Related

- [[skills/remarkable-app-ux-preferences]] (the same preferences as recorded from another app's session)
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-apps-in-sidebar]]
- [[entities/remarkable-2-tablet]]
- [[synthesis/remarkable-hardware-constraints-x-appload-ux]] — hardware physics → UX conventions synthesis
- [[skills/remarkable-immich-photos-client]] — offline albums: dimmed "pas en cache" rows, destructive answer in a different rail slot

## Seeing the screen from the computer

`tools/rm-screenshot` captures the screen and `rm-tap` sends taps and swipes over SSH; every app is checked this way after a deploy. See [[skills/remarkable-screenshot-and-tap-over-ssh]].
