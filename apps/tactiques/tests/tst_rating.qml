import QtQuick 2.15
import QtTest 1.15
import "../ui/Rating.js" as Rating

TestCase {
    name: "Rating"

    function test_expected() {
        fuzzyCompare(Rating.expected(1500, 1500, 75), 0.5, 1e-9);
        verify(Rating.expected(1700, 1500, 75) > 0.7);
        verify(Rating.expected(1300, 1500, 75) < 0.3);
    }

    function test_updateDirection() {
        var win = Rating.update(1500, 350, 1500, true);
        var loss = Rating.update(1500, 350, 1500, false);
        verify(win.rating > 1500);
        verify(loss.rating < 1500);
        // Symmetric around an even match.
        compare(win.rating - 1500, 1500 - loss.rating);
        verify(win.rd < 350);
    }

    function test_values() {
        // Glicko-1 with a new player: large first step.
        var r = Rating.update(1500, 350, 1500, true);
        compare(r.rating, 1675);
        compare(r.rd, 250);
        // A settled player moves little, more for an upset.
        var easy = Rating.update(1800, 60, 1200, true);
        var upset = Rating.update(1800, 60, 1200, false);
        verify(easy.rating - 1800 <= 1);
        verify(1800 - upset.rating > 10);
    }

    function test_bounds() {
        var r = { rating: 1500, rd: 350 };
        // Even results against puzzles at the player's level shrink the
        // deviation down to its floor.
        for (var i = 0; i < 200; i++) r = Rating.update(r.rating, r.rd, r.rating, i % 2 === 0);
        compare(r.rd, Rating.MIN_RD);
        for (var k = 0; k < 500; k++) r = Rating.update(r.rating, r.rd, 2900, true);
        verify(r.rating <= Rating.MAX_RATING);
        var low = { rating: 450, rd: 200 };
        for (var j = 0; j < 50; j++) low = Rating.update(low.rating, low.rd, low.rating, false);
        compare(low.rating, Rating.MIN_RATING);
    }

    function test_converges() {
        // A player who solves everything up to 1800 and nothing above
        // settles near 1800.
        var r = { rating: 1500, rd: 350 };
        for (var i = 0; i < 300; i++) {
            var pr = r.rating;
            r = Rating.update(r.rating, r.rd, pr, pr < 1800);
        }
        verify(Math.abs(r.rating - 1800) < 60, r.rating);
    }
}
