import QtQuick 2.15
import QtTest 1.2
import "../ui/Screens.js" as S

// The data layer: Redfish answers become rows, and actions build the
// requests a Supermicro BMC accepts.
TestCase {
    name: "Screens"

    function init() {
        S.ids.system = "/redfish/v1/Systems/1";
        S.ids.chassis = "/redfish/v1/Chassis/1";
        S.ids.manager = "/redfish/v1/Managers/1";
    }

    function test_healthTakesTheWorstOfRollup() {
        compare(S.health({ State: "Enabled", Health: "OK", HealthRollup: "Critical" }), "critical");
        compare(S.health({ State: "Absent", Health: "OK" }), "absent");
        compare(S.health({ State: "Enabled", Health: "Warning", HealthRollup: "OK" }), "warning");
        verify(S.problem({ Health: "Critical" }));
        verify(!S.problem({ State: "Absent" }));
    }

    function test_powerButtonsFollowTheAllowedResets() {
        var sys = { PowerState: "On", Actions: { "#ComputerSystem.Reset": { "ResetType@Redfish.AllowableValues": ["On", "ForceOff", "GracefulShutdown"] } } };
        var b = S.powerButtons(sys);
        compare(b.length, 3);
        compare(b[0].body.ResetType, "On");
        verify(!b[0].confirm);
        compare(b[1].body.ResetType, "GracefulShutdown");
        verify(b[1].confirm);
        compare(b[2].path, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset");
    }

    function test_bootOverrideRows() {
        var sys = { PowerState: "On", Boot: { BootSourceOverrideEnabled: "Once", BootSourceOverrideTarget: "Pxe",
                    "BootSourceOverrideTarget@Redfish.AllowableValues": ["None", "Pxe", "BiosSetup"] } };
        var r = S.bootRows(sys);
        compare(r.rows.length, 3);
        compare(r.rows[1].title, "PXE");
        compare(r.rows[1].chip, "next boot");
        compare(r.rows[0].detail.actions[0].body.Boot.BootSourceOverrideEnabled, "Disabled");
        var restart = r.rows[2].detail.actions[2];
        compare(restart.body.Boot.BootSourceOverrideTarget, "BiosSetup");
        compare(restart.then.body.ResetType, "ForceRestart");
        compare(r.note, "PXE, next boot");
    }

    function test_eventsNewestFirstAndFiltered() {
        var d = { Members: [
            { Id: "1", Severity: "OK", Message: "old", Created: "2026-12-01T10:00:00Z" },
            { Id: "2", Severity: "Critical", Message: "fan low", SensorType: "Fan", Created: "2026-12-02T10:00:00Z" },
            { Id: "3", Severity: "Warning", Message: "hot", Created: "2026-12-01T12:00:00Z" } ] };
        var r = S.eventRows(d, { filter: "", query: "" }, "/clear");
        compare(r.rows[0].title, "fan low");
        compare(r.rows[0].chip, "critical");
        compare(r.rows[2].title, "old");
        compare(r.rows[0].detail.actions[0].path, "/clear");
        verify(r.rows[0].detail.actions[0].confirm);
        compare(S.eventRows(d, { filter: "problems", query: "" }).rows.length, 2);
        compare(S.eventRows(d, { filter: "", query: "FAN" }).rows.length, 1);
    }

    function test_locatorUsesWhatTheBmcOffers() {
        var older = S.ledActions("/s", { IndicatorLED: "Off" });
        compare(older[0].body.IndicatorLED, "Blinking");
        compare(older[0].method, "PATCH");
        var newer = S.ledActions("/s", { LocationIndicatorActive: false });
        compare(newer[0].body.LocationIndicatorActive, true);
        compare(S.ledState({ LocationIndicatorActive: true }), "lit");
    }

    function test_summaryFindsFiguresAndAlerts() {
        var s = S.summary({
            thermal: { Temperatures: [{ Name: "CPU Temp", ReadingCelsius: 60, Status: { Health: "OK" } },
                                      { Name: "VRMCpu Temp", ReadingCelsius: 70, Status: { Health: "OK" } },
                                      { Name: "System Temp", ReadingCelsius: 30, Status: { Health: "OK" } }],
                       Fans: [{ Name: "FAN1", Reading: 3000, Status: { Health: "OK" } }, { Name: "FAN2", Reading: 200, Status: { Health: "Critical" } },
                              { Name: "FAN3", Status: { State: "Absent" } }] },
            power: { PowerControl: [{ PowerConsumedWatts: 80 }], PowerSupplies: [{ Name: "PS2", Status: { Health: "Critical" } }] },
            chassis: { PhysicalSecurity: { IntrusionSensor: "HardwareIntrusion" } } });
        compare(s.cpu.Name, "CPU Temp");
        compare(s.hottest.Name, "VRMCpu Temp");
        compare(s.fanMin.Name, "FAN2");
        compare(s.fans, 2);
        compare(s.watts, 80);
        compare(s.alerts.length, 3);
    }

    function test_wordsKeepsAcronyms() {
        compare(S.words("GracefulShutdown"), "Graceful Shutdown");
        compare(S.words("NMI"), "NMI");
        compare(S.words("LinkDown"), "Link Down");
    }
}
