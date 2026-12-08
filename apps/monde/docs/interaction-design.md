# Monde: touch interaction design

Target: reMarkable 2, 1404 x 1872 portrait, grayscale e-ink, QML in AppLoad. All on-screen strings are French and listed verbatim. Numbers are starting values, each one a named constant so it can be tuned on the device.

## 1. Principles

- Finger navigates, pen writes. The two never share a meaning.
- Every gesture is evaluated on lift (or on a timer for the long press). Nothing follows the finger. The only live ink is the pen stroke.
- Free actions (cached, local) answer in one refresh. Paid actions (model call) always show a caption first, then stream, and can be cancelled.
- Position in the world changes only when a scene is complete and cached. A cancelled or failed generation leaves everything as it was.

## 2. Layout (scene screen)

Content column x 0..1204, rail x 1204..1404.

| Zone | y range | Content |
|---|---|---|
| Header | 0..120 | Place title (48 px bold), world name (26 px). No touch target (system swipe zone). |
| North band | 120..168 | `↑ Nord : <voisin>` centred |
| Scene | 168..1372 | Square 1204 x 1204, SVG viewBox scaled to fit, 2 px frame |
| South band | 1372..1420 | Three cells: `← Ouest : <voisin>`, `↓ Sud : <voisin>`, `Est : <voisin> →` |
| Caption panel | 1420..1700 | Name line (36 px bold) + description, up to 5 lines of 30 px |
| Status line | 1700..1752 | One line, 28 px |
| Bottom zone | 1752..1872 | Empty. Start zone of the close swipe. |

Exit label values: the neighbour name when visited, `inconnu` when the exit exists but the place is not drawn yet, `pas de passage` (gray) when there is no exit. Each scene edge also carries a tick at its middle (120 x 10 px): black for a visited neighbour, hollow for `inconnu`, none for no passage. West and east names sit in the south band because rotated text is hard to read; the ticks keep the spatial cue on the edges.

Caption panel default content (nothing selected): the short lore line of the current place. It is replaced by captions, messages and hints, and returns to the lore line at the next arrival.

Rail info block (x 1220..1388, y 136..420, not touchable), 26 px:

```
Jetons du jour
41 200 / 60 000
Dernière scène : 8 s
En ligne            (or: Hors ligne)
```

## 3. Rail

Buttons 168 x 92 px, 12 px gap, stacked from the bottom, first one ending 16 px above the screen bottom. Slot 1 is the lowest. Positions never change; an unavailable button is dimmed (gray border and text), never hidden.

World screens (scene, detail, map):

| Slot | Label | Action | Lit when |
|---|---|---|---|
| 6 | `Ajouter au monde` | Send pen strokes + scene to the model | Pen strokes pending, place scene, online, budget left |
| 5 | `Annuler` | Stop the running generation, or wipe pending pen strokes | Streaming, or strokes pending |
| 4 | `Indices` | Toggle outlines of labelled things | Scene or detail complete |
| 3 | `Carte` | Toggle the map (inverted while the map is shown) | Not streaming |
| 2 | `Retour` | Up one level: map to scene, detail to place, place to world list | Always in a world |
| 1 | `Fermer` | Close the app | Always |

List screens reuse the same slots:

| Slot | World list | Theme picker | Delete confirmation |
|---|---|---|---|
| 6 | dimmed, no label | dimmed | `Oui, supprimer` |
| 5 | `Supprimer` | dimmed | dimmed |
| 4 | `Nouveau monde` | dimmed | dimmed |
| 3 | `Ouvrir` | `Créer` | dimmed |
| 2 | `Retour` (dimmed) | `Retour` | `Retour` (cancels) |
| 1 | `Fermer` | `Fermer` | `Fermer` |

The confirmation sits in slot 6, not slot 5, so a double press on `Supprimer` cannot delete.

## 4. Finger gestures

Common rules:

- Tap: lift within 40 px of the landing point and within 600 ms.
- A touch that moves more than 40 px can never become a tap or a long press.
- A touch landing in y 0..120 is ignored by the app.
- A second finger landing cancels any pending tap, long press or swipe.
- Palm rejection: finger input on the scene is ignored while the pen is in proximity and for 500 ms after it leaves. The rail stays active.

| Gesture | Definition | Effect |
|---|---|---|
| Tap object | Tap inside an object hit box | Look closer (section 6) |
| Tap decor | Tap inside a decor region only | Same as long press (free) |
| Long press | Finger stays within 40 px for 600 ms; fires at 600 ms, the later lift does nothing | Describe (section 7) |
| Walk swipe | Lands inside the scene square, lifts at least 250 px away, main axis at least 2x the other axis | Walk one place in the direction the finger moved |
| Pinch in | Two fingers on the scene, distance shrinks by 150 px or more at lift | Open the map |
| Pinch out | On the map, distance grows by 150 px or more at lift | Leave the map |
| Close swipe | Lands at y >= 1752, travels up 374 px or more | Close the app |

Walk swipe decisions:

- Any straight swipe on the scene, not only from an edge. The right thumb cannot reach the left edge, and the pen owns drawing, so a finger swipe on the scene has no other meaning. The 250 px length and the 2:1 straightness rule are the guard against accidents.
- Direction is "point where you go": finger moves up = walk north, finger moves right = walk east. It matches the exit labels and the map. Nothing scrolls, so the drag-the-page habit does not apply. One constant inverts it.
- A swipe between 40 and 250 px does nothing. A swipe on the bands, caption or rail never walks.
- A walk swipe up cannot collide with the close swipe: the scene ends at y 1372, the close zone starts at y 1752.

Hit testing: the backend stores, per scene, one record per labelled SVG group (id, kind objet/decor, name, description, bounding box in screen px). Object boxes are inflated by 24 px. An object beats a decor region; among objects the smallest box wins.

## 5. Walking

1. Swipe toward a visited neighbour: the cached scene is shown at once, one full refresh, title and exit labels updated. No model call.
2. Swipe toward `inconnu`: generation starts (section 8). On completion the new place is added to the grid, linked both ways, and becomes current.
3. Swipe toward `pas de passage`: status line `Pas de passage vers l'est.` (direction word adapted). Nothing else.
4. Offline and target not cached: status line `Hors ligne : ce lieu n'est pas encore dessiné. Vous restez ici.`
5. Budget exhausted and target not cached: message of section 9.

Rumours: the generation of a place also returns one short line per unknown exit (same call, no extra cost). Long press on an exit label shows it in the caption panel, for example `Vers le nord : une odeur de sel et un bruit de chaînes.` For a visited neighbour the caption shows its lore line.

## 6. Looking closer (tap an object)

1. On tap, immediately: the object box is outlined (4 px) and the caption panel shows its name and description. This is the instant feedback.
2. Detail cached: the detail scene replaces the scene in the same refresh cycle. Not cached: generation starts (section 8) with status `On s'approche... 3 s`.
3. Detail screen: header `<Lieu> › <Objet>`, north band empty, south band `↓ Retour au lieu`, exit ticks hidden.

Depth is one level. Parts inside a detail scene are labelled and answer to long press and tap with their description, but never open a deeper scene. Reasons: `Retour` is always one step; the cost of a place is bounded (its objects, once each); the map stays a map of places; a cheap model loses coherence when it nests context.

Leaving a detail: `Retour`, or a walk swipe downward (stepping back). Other swipe directions do nothing in a detail. The place scene comes back from cache.

## 7. Describing (long press)

- Fires at 600 ms with the finger still down. The region box is outlined and the caption panel shows `<Nom>` and its description. Offline, free.
- On an object that has no cached detail, a third line is added: `Toucher pour regarder de près.`
- On empty paper: nothing.
- The outline and caption stay until the next tap, long press or arrival.
- Works during pending pen strokes and on the map (place name + lore line).

## 8. Streaming a scene

- The scene square is cleared, then SVG groups are painted as they arrive, batched every 500 ms (one partial refresh per batch). The prompt asks for ground and horizon first, then decor, then objects, so the place builds up in a readable order. One full refresh when the scene is complete.
- Header during a walk: `Vers le nord...` until the title arrives (the model sends title and lore before the drawing).
- Status line, updated every 2 s: `Le monde se dessine... 4 s`. For an object: `On s'approche... 4 s`. For a pen addition: `Le monde change... 4 s`.
- Input while streaming: `Annuler`, `Fermer` and the close swipe only. Taps, long presses, walk swipes, pinch, pen, `Carte` and `Indices` are ignored (the three rail buttons other than `Annuler`, `Retour`, `Fermer` are dimmed). `Retour` acts as `Annuler`.
- `Annuler`: the request is aborted, the partial scene is discarded, the previous scene is restored from cache. Status: `Annulé. Rien n'a changé.` Tokens already spent are counted. Closing the app does the same.
- No data for 20 s, or an invalid SVG at the end: same restore, status `Le dessin s'est interrompu. Rien n'a changé.`
- On success: status `Dessiné en 8 s.` and the rail info block is updated.

## 9. Budget and offline

- A generation is refused before it starts when the remaining budget is below a reserve of one scene (constant, start at 6 000 tokens), so a stream is never cut by the budget.
- Refusal text in the caption panel: `Budget du jour épuisé. Les lieux déjà dessinés restent ouverts. Les jetons reviennent à minuit.`
- The rail shows `Jetons du jour` in inverted video when exhausted.
- Still working with no budget or no network: walking between visited places, cached details, long press, `Indices`, map and map travel, world list, delete. Not working: unknown exits, uncached details, `Ajouter au monde`, `Nouveau monde`.
- Offline is detected by the failed request, not by polling. `Hors ligne` stays shown until a request succeeds.

## 10. Map

- Opened by pinch in or `Carte`. Drawn locally from the graph, no model call.
- Replaces the scene square. Header: world name. Bands empty. Cells are squares of 120 px (10 x 10 visible), each with the place name on up to 3 lines of 20 px; lines between cells for connections. Current place: inverted cell. Unknown exits: dashed cell with `?`.
- More than 10 cells on an axis: cell size drops to 80 px (15 x 15). Beyond that the map is centred on the current place and a swipe pages by half a window in the swipe direction.
- Tap a visited cell: travel there at once and leave the map (cached, free, works offline). Tap the current cell: leave the map.
- Tap a `?` cell: status `Lieu inconnu : il faut y aller à pied.`
- Long press a cell: name and lore line in the caption panel.
- Leave without moving: `Retour`, `Carte` again, or pinch out.
- Status line on the map: `12 lieux visités, 5 passages inconnus.`
- Opening the map from a detail and leaving it returns to that detail.

## 11. Pen: adding to the world

- Source of truth is the input device type (stylus versus touch). A stylus contact on the scene square of a place draws a 3 px black stroke, live.
- The first stroke puts the scene in "dessin en attente": `Ajouter au monde` and `Annuler` light up, status `Dessin en attente.`
- Sending is explicit: `Ajouter au monde`. No timeout, because handwriting has pauses and a half drawing sent by a timer wastes tokens.
- `Annuler` wipes all pending strokes (one refresh). No per-stroke undo in the first version.
- While strokes are pending, finger long press still works. Finger tap on an object, walk swipe, `Carte` and `Retour` are refused with status `Dessin en attente : Ajouter au monde ou Annuler.` so strokes are never lost by accident. Pending strokes are not saved if the app closes.
- On send: the backend renders scene + strokes to one image, sends it with the place state. The model returns a state change, a one-line French summary and the redrawn scene, streamed as in section 8. Existing object ids are kept so their cached details stay valid.
- Success: caption `Ajouté : une porte basse dans le mur est.` A new exit updates the label and tick at once (`inconnu`).
- Not understood: `Le monde n'a pas compris ce dessin. Rien n'a changé.` Strokes stay pending so the user can add to them.
- The previous scene file is kept on disk as a backup (no button for it yet).
- Pen on a detail scene or on the map draws nothing; status `Le crayon ajoute au monde depuis un lieu.`
- Pen on the rail acts as a finger tap. Pen outside the scene square is ignored.

## 12. Indices

- `Indices` toggles outlines: objects with a cached detail get a solid 3 px box, objects never looked at get a dashed box, decor regions get nothing. Each box carries a small name tag (22 px). Free, offline.
- Status line: `5 objets, 2 déjà vus de près.`
- Turned off by pressing again, by leaving the scene, or by a pen stroke.

## 13. World list and creation

World list (first screen at launch unless a world was open at last close, in which case the app resumes in its last place):

- Header `Mondes`. One row per world, 180 px tall, full content width: world name (40 px bold), seed line (26 px), stats line `12 lieux visités, 7 objets vus de près. Dernière visite : 3 déc.`
- Tap a row selects it (inverted left bar, 12 px). Tap the selected row or `Ouvrir` opens it. Up to 8 worlds, no scrolling.
- Empty list: `Aucun monde. Appuyez sur Nouveau monde.`
- At 8 worlds `Nouveau monde` is dimmed; pressing it shows `Huit mondes au plus. Supprimez-en un pour en créer un autre.`
- `Supprimer` on the selected world: the content shows `Supprimer « <nom> » ? 12 lieux et leurs dessins seront effacés pour de bon.` `Oui, supprimer` deletes, `Retour` cancels.

Theme picker (`Nouveau monde`): header `Choisir une graine`, six rows:

1. `Un phare sur une île sans carte`
2. `Une ville bâtie dans un arbre immense`
3. `Une gare où les trains ne passent plus`
4. `Un jardin sous une cloche de verre`
5. `Une bibliothèque creusée dans la falaise`
6. `Un village de pêcheurs sur la glace`
7. `Écrire ma propre graine...`

Tap selects, `Créer` starts. Row 7 opens an AZERTY keyboard in the lower content area (keys 100 x 100 px, 80 characters max, `×` deletes one character); `Créer` lights up from 10 characters. Creation generates the world name, lore and first place in one call and streams the first scene on the scene screen. `Annuler` during this stream discards the world. Offline or no budget: `Créer` is dimmed with the matching message of section 9.

## 14. Discovering the gestures

During the first three places ever visited, the caption panel default is the hint, not the lore line:

```
Toucher un objet : regarder de près.   Appui long : décrire.
Glisser : marcher.   Pincer ou Carte : la carte.   Crayon : ajouter au monde.
```

After that the hints are gone. No tutorial screen, no help button.

## 15. Edge cases

- Tap on overlapping objects: smallest box wins; `Indices` shows the boxes.
- Scene with no object: `Indices` status `Aucun objet ici.`
- Swipe that starts on the scene and ends on the rail: judged by its vector.
- Touch that starts on a rail button and lifts outside it: nothing.
- Second walk requested while the first refresh is in progress: ignored until the scene is complete (one input queue of length zero).
- Two unknown places that would land on the same grid cell: the cell is the identity. Walking north then east then south then west returns to the start place; a place generated from one side is reused from the other.
- Day change while the app is open: the budget resets at the next request.
- Corrupt cached scene: treated as not cached; regenerated when online, otherwise `Ce dessin est abîmé. Il sera refait en ligne.`

## 16. Risks and things to verify on the device

1. Pinch: whether two touch points reach QML in AppLoad at all. `Carte` covers the case where they do not.
2. Pen versus finger: whether stylus events arrive with a distinct device type or as plain mouse events (a simulated finger arrives as mouse). The whole section 11 depends on it; fallback is a rail toggle `Crayon`.
3. Palm rejection: whether pen proximity (hover) is visible to QML; if not, use "ignore finger for 500 ms after any pen contact" alone.
4. Live pen stroke latency in a QML Canvas, and whether progressive SVG painting works without `QtQuick.Shapes` and `clip` (both showed blank in an earlier app). Backend rasterising each batch to an image is the fallback.
5. Swipe direction ("point where you go"): confirm it feels right in the hand; one constant inverts it.
6. Thresholds 40 / 250 / 600 / 150: tune with a thumb, holding the tablet by the right edge. Check accidental walks, which cost tokens.
7. Ghosting from 500 ms batches during a 20 s stream; batch period and the final full refresh may need tuning.
8. Model reliability: stable group labels, object ids kept across a redraw, usable bounding boxes for thin line-art, French text quality.
9. A pen redraw can replace a scene the user liked; decide after use whether the kept backup needs a `Revenir` action.
10. Status line updating every 2 s: check it does not flash the whole panel.
