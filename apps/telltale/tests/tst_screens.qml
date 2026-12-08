import QtQuick 2.15
import QtTest 1.2
import "../ui/Screens.js" as S

// The data layer: quick actions build the requests TelltaleDNS 0.9.0
// accepts, and the hourly chart fills the hours the rollup has not written.
TestCase {
    name: "Screens"

    function test_ruleIdIsStableAndSafe() {
        compare(S.ruleId("allow", "Ads.Example.com", "127.0.0.1"), "rm-allow-ads-example-com-127-0-0-1");
        compare(S.ruleId("block", "x.y", ""), "rm-block-x-y");
        verify(S.ruleId("allow", new Array(60).join("ab."), "site-north").length <= 80);
    }

    function test_blockedQueryOffersAllowRules() {
        var row = S.queryRow({ name: "ads.example", client: "10.0.0.5", group: "north", status: "blocked", list: "ads", qtype: "A", time: new Date().toISOString() });
        compare(row.chip, "blocked");
        var a = row.detail.actions;
        compare(a[0].method, "PUT");
        compare(a[0].body.action, "allow");
        compare(a[0].body.devices[0], "10.0.0.5");
        compare(a[0].body.forMinutes, 60);
        compare(a[1].body.groups[0], "north");
        verify(a[1].confirm);
        compare(a[2].body.devices, undefined);
        compare(a[2].body.groups, undefined);
        compare(a[2].path, "/rules/rm-allow-ads-example");
        compare(a[3].drill.kind, "device");
    }

    function test_allowedQueryOffersBlockRules() {
        var row = S.queryRow({ name: "game.example", client: "10.0.0.6", status: "forwarded", rcode: "NOERROR", time: new Date().toISOString() });
        var a = row.detail.actions;
        compare(a[0].body.action, "block");
        verify(a[0].confirm);
        compare(a[1].label, "Block everywhere");
        compare(a.length, 3);
    }

    function test_errorAnswerShowsTheCode() {
        compare(S.statusChip({ status: "forwarded", rcode: "NXDOMAIN" }), "nxdomain");
    }

    function test_pauseAndResumeBodies() {
        var p = S.pauseSite("north", 15, "Pause");
        compare(p.path, "/blocking/pause");
        compare(p.body.minutes, 15);
        compare(p.body.group, "north");
        compare(S.resumeSite("north").body.group, "north");
    }

    function test_logPathCombinesFilters() {
        compare(S.logPath({ filter: "vpn", query: "a b", client: "10.0.0.1" }, "blocked", true),
                "/queries?limit=200&status=blocked&statusNot=true&group=vpn&name=a%20b&client=10.0.0.1");
    }

    function test_hourlyFillsTheCurrentHour() {
        var now = Math.floor(Date.now() / 3600000) * 3600;
        var bars = S.hourly([{ startUnixSeconds: now - 3600, total: 10, byStatus: { blocked: 2 } }], { queries: 7, blocked: 1 });
        compare(bars.length, 24);
        compare(bars[22].total, 10);
        compare(bars[22].blocked, 2);
        compare(bars[23].total, 0);
        bars = S.hourly([{ startUnixSeconds: now - 3600, total: 10, byStatus: { blocked: 2 } }], { queries: 17, blocked: 3 });
        compare(bars[23].total, 7);
        compare(bars[0].total, 0);
        // The last 60 minutes all fell in the previous bucket: nothing is
        // counted twice.
        bars = S.hourly([{ startUnixSeconds: now - 3600, total: 10, byStatus: { blocked: 2 } }], { queries: 10, blocked: 2 });
        compare(bars[23].total, 0);
    }

    function test_onlyApiRulesCanBeRemoved() {
        compare(S.ruleRow({ id: "a", action: "allow", domain: "x", source: "api", devices: [], groups: [] }).detail.actions.length, 1);
        compare(S.ruleRow({ id: "b", action: "block", domain: "y", source: "file", devices: [], groups: [] }).detail.actions.length, 0);
    }
}
