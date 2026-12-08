# FOST Paris session picker

Frontend-only AppLoad app (id `fost-paris`) built for the FOST Paris 2026 conference (2 and 3 December 2026): it lists the sessions and side events, draws the room plan on a Canvas, and hands the picked sessions to a phone as a QR code.

The conference is over; the app is kept as a small, complete example of a QML-only AppLoad app.

* `ui/events.js` holds the public programme as scraped on 2026-12-02. No session is pre-selected.
* The QR code encodes `pageUrl#sel-<ids>` (`pageUrl` in `ui/Main.qml`). The companion web page that ticked those sessions on the phone is not part of this repository: point `pageUrl` at your own page.
* `./build.sh` builds `output/` with Qt's `rcc`; `./deploy.sh [host]` copies it to `/home/root/xovi/exthome/appload/fost-paris/` and restarts the tablet UI through `tools/rm-restart-ui`.
* `test.qml` renders each view offscreen at 1404x1872: `QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software /usr/lib/qt6/bin/qml test.qml -- <out dir>`.

The scraper and the tick-box PDF fallback are left out: they embedded a personal calendar.
