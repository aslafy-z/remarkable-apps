.pragma library

// Every screen of the client as data: a loader turns Redfish answers into
// rows, and a row may carry a detail sheet with fields and actions. The QML
// side only knows how to draw rows, sheets and buttons.

var PAGE = 20;
function setPage(n) { PAGE = n; }

var R = "/redfish/v1";

var sections = [
    { id: "home", label: "Overview", tabs: [] },
    { id: "console", label: "Console", tabs: [] },
    { id: "power", label: "Power", tabs: [["actions", "Power"], ["boot", "Boot"], ["uid", "Locator"]] },
    { id: "sensors", label: "Sensors", tabs: [["temps", "Temperatures"], ["fans", "Fans"], ["power", "Power"], ["volts", "Voltages"]] },
    { id: "events", label: "Events", tabs: [["sel", "System log"], ["bmc", "BMC log"]] },
    { id: "hardware", label: "Hardware", tabs: [["cpu", "Processors"], ["memory", "Memory"], ["drives", "Drives"], ["nics", "Network"], ["pcie", "PCIe"], ["firmware", "Firmware"]] },
    { id: "bmc", label: "BMC", tabs: [["manager", "BMC"], ["network", "Network"], ["services", "Services"], ["accounts", "Accounts"], ["tablet", "Tablet"]] }
];

function filtersFor(section, tab) {
    if (section === "events") return [["", "All"], ["problems", "Problems"]];
    if (section === "sensors" && tab !== "power") return [["", "All"], ["problems", "Problems"]];
    return [];
}

function searchable(section, tab) { return section === "events"; }

function live(section, tab) { return section === "home" || section === "sensors" || section === "events"; }

// ---- the BMC's own resource paths, learnt from the service root once

var ids = { system: "", chassis: "", manager: "" };

function discover(api, cb) {
    if (ids.system && ids.chassis && ids.manager) { cb(null); return; }
    var left = 3, failed = null;
    [["system", "/Systems"], ["chassis", "/Chassis"], ["manager", "/Managers"]].forEach(function (p) {
        api("GET", R + p[1], null, function (err, d) {
            if (err) failed = failed || err;
            else if (d && d.Members && d.Members.length) ids[p[0]] = d.Members[0]["@odata.id"];
            if (--left === 0) cb(ids.system ? null : (failed || { message: "The BMC lists no system." }));
        });
    });
}

function reset() { ids = { system: "", chassis: "", manager: "" }; }

// ---- formatting

function pad2(n) { return (n < 10 ? "0" : "") + n; }

function num(n, digits) {
    if (n === undefined || n === null || n === "") return "";
    n = Number(n);
    if (isNaN(n)) return "";
    if (digits !== undefined) return n.toFixed(digits);
    return String(Math.round(n * 100) / 100);
}

function bytes(n) {
    if (n === undefined || n === null) return "";
    var units = ["B", "KB", "MB", "GB", "TB", "PB"], i = 0, v = Number(n);
    while (v >= 1000 && i < units.length - 1) { v /= 1000; i++; }
    return (v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)) + " " + units[i];
}

function mib(n) {
    if (!n) return "";
    return n >= 1024 ? Math.round(n / 1024) + " GiB" : n + " MiB";
}

function duration(s) {
    if (s === undefined || s === null || s < 0) return "";
    if (s < 60) return Math.round(s) + " s";
    if (s < 3600) return Math.round(s / 60) + " min";
    if (s < 86400) { var h = Math.floor(s / 3600), m = Math.round((s % 3600) / 60); return h + " h" + (m ? " " + pad2(m) : ""); }
    return Math.floor(s / 86400) + " d " + Math.floor((s % 86400) / 3600) + " h";
}

function clockOf(d) { return pad2(d.getHours()) + ":" + pad2(d.getMinutes()); }

var months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function day(iso) {
    var d = new Date(iso);
    if (!iso || isNaN(d.getTime())) return "";
    return d.getDate() + " " + months[d.getMonth()] + " " + clockOf(d);
}

// when shows the time of a recent instant, the date of an older one.
function when(iso) {
    var d = new Date(iso);
    if (!iso || isNaN(d.getTime())) return "";
    if (Date.now() - d.getTime() > 20 * 3600 * 1000) return day(iso);
    return clockOf(d);
}

function ago(iso) {
    var s = (Date.now() - new Date(iso).getTime()) / 1000;
    if (!iso || isNaN(s)) return "";
    if (s < 60) return "now";
    return duration(s) + " ago";
}

function words(s) {
    if (s === undefined || s === null) return "";
    // GracefulShutdown → graceful shutdown, but keep acronyms (BMC, NMI).
    return String(s).replace(/_/g, " ").replace(/([a-z])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2");
}

function join(parts) {
    var out = [];
    for (var i = 0; i < parts.length; i++)
        if (parts[i] !== undefined && parts[i] !== null && parts[i] !== "") out.push(parts[i]);
    return out.join("  ·  ");
}

function plural(n, one, many) { return n + " " + (n === 1 ? one : (many || one + "s")); }

function yes(b) { return b === true ? "yes" : b === false ? "no" : ""; }

var alarming = ["warning", "critical", "off", "down", "absent", "failing", "error", "locked", "link down", "lit", "blinking"];

function isAlarming(chip) { return alarming.indexOf(String(chip).toLowerCase()) >= 0; }

// health turns a Redfish Status into one word: absent, disabled, or the
// worst of the health and its rollup.
function health(st) {
    if (!st) return "";
    if (st.State === "Absent") return "absent";
    if (st.State === "Disabled" || st.State === "StandbyOffline") return "disabled";
    var order = ["OK", "Warning", "Critical"], h = st.HealthRollup && order.indexOf(st.HealthRollup) > order.indexOf(st.Health || "OK") ? st.HealthRollup : st.Health;
    return h ? String(h).toLowerCase() : "";
}

function problem(st) { var h = health(st); return h === "warning" || h === "critical"; }

function act(label, method, path, opts) {
    var a = { label: label, method: method, path: path, body: null, confirm: false };
    if (opts) for (var k in opts) a[k] = opts[k];
    return a;
}

function wrap(api, path, done, build) {
    discover(api, function (err) {
        if (err) { done({ error: err.message, rows: [] }); return; }
        var p = typeof path === "function" ? path() : path;
        if (!p) { done({ rows: [], note: "not offered by this BMC" }); return; }
        api("GET", p, null, function (err, data) {
            if (err) { done({ error: err.message, rows: [] }); return; }
            try { done(build(data)); } catch (e) { done({ error: "Unexpected answer: " + e, rows: [] }); }
        });
    });
}

function matches(text, query) { return !query || String(text).toLowerCase().indexOf(query.toLowerCase()) >= 0; }

// ---- power

var resets = {
    On: ["Power on", "Turns the server on.", false],
    ForceOn: ["Force on", "Turns the server on even if the BMC believes it is already on.", true],
    GracefulShutdown: ["Shut down", "Asks the operating system to shut down cleanly (ACPI power button). The server stays on if the OS ignores it.", true],
    ForceOff: ["Force off", "Cuts the power at once, like holding the power button. Unsaved data is lost.", true],
    GracefulRestart: ["Restart", "Asks the operating system to restart cleanly.", true],
    ForceRestart: ["Reset", "Resets the server at once, like the reset button. Unsaved data is lost.", true],
    PowerCycle: ["Power cycle", "Turns the power off, then on again.", true],
    Nmi: ["NMI", "Sends a non-maskable interrupt, which makes most kernels dump and stop. For debugging a hung server.", true],
    PushPowerButton: ["Press power button", "Presses the power button once.", true]
};

function resetAction(system, type) {
    var def = resets[type] || [words(type), "", true];
    return act(def[0], "POST", system + "/Actions/ComputerSystem.Reset", { body: { ResetType: type }, confirm: def[2] });
}

function resetTypes(sys) {
    var a = sys.Actions && sys.Actions["#ComputerSystem.Reset"];
    return (a && a["ResetType@Redfish.AllowableValues"]) || ["On", "GracefulShutdown", "ForceOff", "GracefulRestart", "ForceRestart"];
}

// The buttons of the overview, in a stable order: the most common first.
function powerButtons(sys) {
    var types = resetTypes(sys), out = [];
    ["On", "GracefulShutdown", "ForceRestart", "ForceOff"].forEach(function (t) {
        if (types.indexOf(t) >= 0) out.push(resetAction(ids.system, t));
    });
    return out;
}

function ledActions(path, res) {
    if (res.LocationIndicatorActive !== undefined) {
        return [act("Locator on", "PATCH", path, { body: { LocationIndicatorActive: true } }),
                act("Locator off", "PATCH", path, { body: { LocationIndicatorActive: false } })];
    }
    return [act("Blink", "PATCH", path, { body: { IndicatorLED: "Blinking" } }),
            act("Light", "PATCH", path, { body: { IndicatorLED: "Lit" } }),
            act("Off", "PATCH", path, { body: { IndicatorLED: "Off" } })];
}

function ledState(res) {
    if (res.LocationIndicatorActive !== undefined) return res.LocationIndicatorActive ? "lit" : "off";
    return res.IndicatorLED ? String(res.IndicatorLED).toLowerCase() : "";
}

var bootTargets = {
    None: "No override: the boot order of the BIOS",
    Pxe: "Network boot (PXE)",
    Hdd: "First hard disk",
    Cd: "CD or DVD, virtual media included",
    Usb: "USB device",
    BiosSetup: "BIOS setup screen",
    UefiShell: "UEFI shell",
    UefiHttp: "UEFI HTTP boot",
    UefiTarget: "A UEFI device path",
    Floppy: "Floppy or virtual floppy",
    Diags: "Diagnostics partition",
    Utilities: "Utilities partition",
    RemoteDrive: "Remote drive",
    SDCard: "SD card"
};

var bootLabels = { None: "None", Pxe: "PXE", Hdd: "HDD", Cd: "CD / DVD", Usb: "USB", BiosSetup: "BIOS setup", UefiShell: "UEFI shell",
                   UefiHttp: "UEFI HTTP", UefiTarget: "UEFI target", SDCard: "SD card", RemoteDrive: "Remote drive" };

function bootLabel(t) { return bootLabels[t] || words(t); }

function bootRows(sys) {
    var b = sys.Boot || {};
    var targets = b["BootSourceOverrideTarget@Redfish.AllowableValues"] || ["None", "Pxe", "Hdd", "Cd", "Usb", "BiosSetup"];
    var enabled = b.BootSourceOverrideEnabled || "Disabled";
    var rows = targets.map(function (t) {
        var current = b.BootSourceOverrideTarget === t && enabled !== "Disabled" && t !== "None";
        var chip = current ? (enabled === "Continuous" ? "always" : "next boot") : "";
        var acts = t === "None"
            ? [act("Clear override", "PATCH", ids.system, { body: { Boot: { BootSourceOverrideEnabled: "Disabled", BootSourceOverrideTarget: "None" } } })]
            : [act("Next boot only", "PATCH", ids.system, { body: { Boot: { BootSourceOverrideEnabled: "Once", BootSourceOverrideTarget: t } } }),
               act("Every boot", "PATCH", ids.system, { body: { Boot: { BootSourceOverrideEnabled: "Continuous", BootSourceOverrideTarget: t } }, confirm: true }),
               act("Next boot + restart", "PATCH", ids.system, { body: { Boot: { BootSourceOverrideEnabled: "Once", BootSourceOverrideTarget: t } }, confirm: true,
                   then: sys.PowerState === "On" ? resetAction(ids.system, "ForceRestart") : resetAction(ids.system, "On") })];
        return {
            title: bootLabel(t), chip: chip, sub: bootTargets[t] || "",
            right: "",
            detail: { title: t === "None" ? "Clear the boot override" : "Boot from " + bootLabel(t), chip: chip, text: bootTargets[t] || "",
                      fields: [["current", enabled === "Disabled" ? "no override" : bootLabel(b.BootSourceOverrideTarget) + ", " + (enabled === "Once" ? "next boot" : "every boot")],
                               ["mode", b.BootSourceOverrideMode], ["power", sys.PowerState]],
                      actions: acts }
        };
    });
    return { rows: rows, note: enabled === "Disabled" ? "no override" : bootLabel(b.BootSourceOverrideTarget) + ", " + (enabled === "Once" ? "next boot" : "every boot") };
}

// ---- sensors

function tempRow(t) {
    var st = health(t.Status), absent = st === "absent";
    var c = t.ReadingCelsius, hi = t.UpperThresholdNonCritical || t.UpperThresholdCritical, crit = t.UpperThresholdCritical;
    return {
        title: t.Name, chip: st === "ok" ? "" : st,
        sub: absent ? "no reading" : join([hi ? "warn " + hi + " °C" : "", crit ? "critical " + crit + " °C" : "", t.PhysicalContext ? words(t.PhysicalContext) : ""]),
        right: absent || c === undefined || c === null ? "" : num(c) + " °C",
        progress: !absent && crit ? Math.min(1, c / crit) : -1,
        problem: problem(t.Status),
        detail: { title: t.Name, chip: st,
                  fields: [["reading", absent ? "" : num(c) + " °C"], ["upper warning", t.UpperThresholdNonCritical], ["upper critical", t.UpperThresholdCritical],
                           ["upper fatal", t.UpperThresholdFatal], ["lower warning", t.LowerThresholdNonCritical], ["lower critical", t.LowerThresholdCritical],
                           ["sensor", t.SensorNumber], ["context", words(t.PhysicalContext)], ["state", t.Status && t.Status.State]],
                  actions: [] }
    };
}

function fanRow(f) {
    var st = health(f.Status), absent = st === "absent";
    var unit = f.ReadingUnits === "Percent" ? " %" : " rpm";
    var name = f.Name || f.FanName;
    return {
        title: name, chip: st === "ok" ? "" : st,
        sub: absent ? "no fan" : join([f.LowerThresholdCritical ? "critical below " + f.LowerThresholdCritical : "", f.LowerThresholdFatal ? "fatal below " + f.LowerThresholdFatal : ""]),
        right: absent || f.Reading === undefined || f.Reading === null ? "" : num(f.Reading) + unit,
        progress: !absent && f.Reading !== undefined ? Math.min(1, f.Reading / (f.ReadingUnits === "Percent" ? 100 : 6000)) : -1,
        problem: problem(f.Status),
        detail: { title: name, chip: st,
                  fields: [["reading", absent ? "" : num(f.Reading) + unit], ["lower warning", f.LowerThresholdNonCritical], ["lower critical", f.LowerThresholdCritical],
                           ["lower fatal", f.LowerThresholdFatal], ["upper critical", f.UpperThresholdCritical], ["sensor", f.SensorNumber], ["state", f.Status && f.Status.State]],
                  actions: [] }
    };
}

function voltRow(v) {
    var st = health(v.Status);
    return {
        title: v.Name, chip: st === "ok" ? "" : st,
        sub: join([v.LowerThresholdCritical !== undefined ? "range " + v.LowerThresholdCritical + " – " + v.UpperThresholdCritical + " V" : ""]),
        right: v.ReadingVolts === undefined || v.ReadingVolts === null ? "" : num(v.ReadingVolts, 2) + " V",
        problem: problem(v.Status),
        detail: { title: v.Name, chip: st,
                  fields: [["reading", num(v.ReadingVolts, 3) + " V"], ["lower critical", v.LowerThresholdCritical], ["upper critical", v.UpperThresholdCritical],
                           ["lower warning", v.LowerThresholdNonCritical], ["upper warning", v.UpperThresholdNonCritical], ["sensor", v.SensorNumber]],
                  actions: [] }
    };
}

function powerRows(p) {
    var rows = [];
    (p.PowerControl || []).forEach(function (c) {
        var m = c.PowerMetrics || {};
        rows.push({ title: c.Name || "Power draw", chip: "", sub: join([m.IntervalInMin ? "last " + m.IntervalInMin + " min" : "",
                    m.AverageConsumedWatts !== undefined ? "avg " + m.AverageConsumedWatts + " W" : "",
                    m.MinConsumedWatts !== undefined ? "min " + m.MinConsumedWatts + " W" : "", m.MaxConsumedWatts !== undefined ? "max " + m.MaxConsumedWatts + " W" : ""]),
                    right: c.PowerConsumedWatts !== undefined ? c.PowerConsumedWatts + " W" : "",
                    progress: c.PowerCapacityWatts ? Math.min(1, (c.PowerConsumedWatts || 0) / c.PowerCapacityWatts) : -1,
                    detail: { title: c.Name || "Power draw", chip: "",
                              fields: [["now", c.PowerConsumedWatts + " W"], ["capacity", c.PowerCapacityWatts ? c.PowerCapacityWatts + " W" : ""],
                                       ["average", m.AverageConsumedWatts !== undefined ? m.AverageConsumedWatts + " W" : ""],
                                       ["minimum", m.MinConsumedWatts !== undefined ? m.MinConsumedWatts + " W" : ""],
                                       ["maximum", m.MaxConsumedWatts !== undefined ? m.MaxConsumedWatts + " W" : ""],
                                       ["over", m.IntervalInMin ? m.IntervalInMin + " min" : ""],
                                       ["limit", c.PowerLimit && c.PowerLimit.LimitInWatts ? c.PowerLimit.LimitInWatts + " W" : ""]],
                              actions: [] } });
    });
    (p.PowerSupplies || []).forEach(function (s) {
        var st = health(s.Status);
        rows.push({ title: s.Name || "Power supply", chip: st === "ok" ? "" : st,
                    sub: join([s.Model, s.PowerCapacityWatts ? s.PowerCapacityWatts + " W" : "", s.LineInputVoltage ? s.LineInputVoltage + " V in" : ""]),
                    right: s.LastPowerOutputWatts !== undefined && s.LastPowerOutputWatts !== null ? s.LastPowerOutputWatts + " W" : "",
                    problem: problem(s.Status),
                    detail: { title: s.Name || "Power supply", chip: st,
                              fields: [["model", s.Model], ["serial", s.SerialNumber], ["firmware", s.FirmwareVersion], ["capacity", s.PowerCapacityWatts ? s.PowerCapacityWatts + " W" : ""],
                                       ["output", s.LastPowerOutputWatts !== undefined ? s.LastPowerOutputWatts + " W" : ""], ["input", s.LineInputVoltage ? s.LineInputVoltage + " V" : ""],
                                       ["type", words(s.PowerSupplyType)], ["state", s.Status && s.Status.State]],
                              actions: [] } });
    });
    return { rows: rows };
}

function onlyProblems(rows, filter) {
    return filter === "problems" ? rows.filter(function (r) { return r.problem; }) : rows;
}

// ---- events

function severityChip(e) {
    var s = String(e.Severity || "").toLowerCase();
    return s === "ok" ? "" : s;
}

function eventRows(d, opts, clearPath) {
    var list = (d.Members || []).slice();
    // Newest first, whatever order the BMC lists them in.
    list.sort(function (a, b) {
        var ta = new Date(a.Created || 0).getTime(), tb = new Date(b.Created || 0).getTime();
        if (ta !== tb) return tb - ta;
        return Number(b.Id) - Number(a.Id);
    });
    if (opts.filter === "problems") list = list.filter(function (e) { return e.Severity && e.Severity !== "OK"; });
    if (opts.query) list = list.filter(function (e) { return matches(e.Message + " " + (e.SensorType || "") + " " + (e.Name || ""), opts.query); });
    var rows = list.map(function (e) {
        var acts = clearPath ? [act("Clear the whole log", "POST", clearPath, { body: {}, confirm: true })] : [];
        return {
            title: e.Message || e.Name, chip: severityChip(e),
            sub: join([words(e.SensorType), e.EntryType === "SEL" ? "" : words(e.EntryType), e.MessageId]),
            right: when(e.Created),
            detail: { title: e.Message || e.Name, chip: severityChip(e) || "ok",
                      fields: [["when", day(e.Created)], ["", ""], ["severity", e.Severity], ["sensor type", words(e.SensorType)], ["sensor", e.SensorNumber],
                               ["entry type", e.EntryType], ["message id", e.MessageId], ["code", e.EntryCode], ["id", e.Id],
                               ["args", e.MessageArgs ? e.MessageArgs.join(", ") : ""]],
                      actions: acts }
        };
    });
    return { rows: rows, note: (d.Members || []).length + " entries" };
}

function logEntries(api, owner, done, opts) {
    // The first log service of the system (SEL) or the manager.
    api("GET", owner + "/LogServices", null, function (err, svc) {
        if (err) { done({ error: err.message, rows: [] }); return; }
        var first = svc.Members && svc.Members.length ? svc.Members[0]["@odata.id"] : "";
        if (!first) { done({ rows: [], note: "no log on this BMC" }); return; }
        api("GET", first, null, function (err, log) {
            if (err) { done({ error: err.message, rows: [] }); return; }
            var clear = log.Actions && log.Actions["#LogService.ClearLog"] ? log.Actions["#LogService.ClearLog"].target : "";
            var entries = log.Entries ? log.Entries["@odata.id"] : first + "/Entries";
            api("GET", entries, null, function (err, d) {
                if (err) { done({ error: err.message, rows: [] }); return; }
                try { done(eventRows(d, opts, clear)); } catch (e) { done({ error: "Unexpected answer: " + e, rows: [] }); }
            });
        });
    });
}

// ---- hardware

function memberRows(d, build) {
    return { rows: (d.Members || []).filter(function (m) { return !m.rm_error; }).map(build) };
}

function cpuRow(c) {
    var st = health(c.Status);
    return { title: c.Socket || c.Name || c.Id, chip: st === "ok" ? "" : st,
             sub: c.Model, right: c.TotalCores ? c.TotalCores + " c / " + c.TotalThreads + " t" : "",
             detail: { title: c.Model || c.Name, chip: st,
                       fields: [["socket", c.Socket], ["maker", c.Manufacturer], ["cores", c.TotalCores], ["threads", c.TotalThreads],
                                ["max speed", c.MaxSpeedMHz ? c.MaxSpeedMHz + " MHz" : ""], ["architecture", c.ProcessorArchitecture], ["instructions", c.InstructionSet],
                                ["state", c.Status && c.Status.State]],
                       actions: [] } };
}

function dimmRow(m) {
    var st = health(m.Status), absent = st === "absent" || !m.CapacityMiB;
    return { title: m.DeviceLocator || m.Name || m.Id, chip: absent ? "empty" : st === "ok" ? "" : st,
             sub: absent ? "" : join([m.MemoryDeviceType, m.OperatingSpeedMhz ? m.OperatingSpeedMhz + " MT/s" : "", m.Manufacturer, m.PartNumber]),
             right: absent ? "" : mib(m.CapacityMiB),
             detail: { title: m.DeviceLocator || m.Name, chip: absent ? "empty" : st,
                       fields: [["size", mib(m.CapacityMiB)], ["type", m.MemoryDeviceType], ["speed", m.OperatingSpeedMhz ? m.OperatingSpeedMhz + " MT/s" : ""],
                                ["maker", m.Manufacturer], ["part", m.PartNumber], ["serial", m.SerialNumber], ["ecc", words(m.ErrorCorrection)],
                                ["rank", m.RankCount], ["width", m.DataWidthBits ? m.DataWidthBits + " bit" : ""]],
                       actions: [] } };
}

function driveRow(d, controller) {
    var st = health(d.Status);
    var chip = d.FailurePredicted ? "failing" : st === "ok" ? "" : st;
    return { title: d.Model || d.Name, chip: chip,
             sub: join([d.Name, d.MediaType, d.Protocol, controller]),
             right: bytes(d.CapacityBytes),
             detail: { title: d.Model || d.Name, chip: chip || st,
                       text: d.FailurePredicted ? "The drive predicts its own failure (SMART). Replace it soon." : "",
                       fields: [["slot", d.Name], ["size", bytes(d.CapacityBytes)], ["media", d.MediaType], ["protocol", d.Protocol], ["serial", d.SerialNumber],
                                ["firmware", d.Revision], ["maker", d.Manufacturer], ["controller", controller],
                                ["life left", d.PredictedMediaLifeLeftPercent !== undefined ? d.PredictedMediaLifeLeftPercent + " %" : ""],
                                ["speed", d.CapableSpeedGbs ? d.CapableSpeedGbs + " Gb/s" : ""], ["rotation", d.RotationSpeedRPM ? d.RotationSpeedRPM + " rpm" : ""]],
                       actions: [] } };
}

function nicRow(n) {
    var st = health(n.Status), link = n.LinkStatus ? words(n.LinkStatus).toLowerCase() : "";
    var ips = (n.IPv4Addresses || []).map(function (a) { return a.Address; }).filter(function (a) { return a; });
    return { title: n.Name || n.Id, chip: link === "link down" ? "link down" : st === "ok" ? "" : st,
             sub: join([n.MACAddress, ips.join(", "), n.HostName]),
             right: n.SpeedMbps ? (n.SpeedMbps >= 1000 ? n.SpeedMbps / 1000 + " Gb/s" : n.SpeedMbps + " Mb/s") : "",
             detail: { title: n.Name || n.Id, chip: link || st,
                       fields: [["mac", n.MACAddress], ["link", link], ["speed", n.SpeedMbps ? n.SpeedMbps + " Mb/s" : ""], ["full duplex", yes(n.FullDuplex)],
                                ["addresses", ips.join(", ")], ["gateway", (n.IPv4Addresses || []).map(function (a) { return a.Gateway; }).filter(function (a) { return a; }).join(", ")],
                                ["dhcp", n.DHCPv4 ? (n.DHCPv4.DHCPEnabled ? "on" : "off") : ""], ["origin", (n.IPv4Addresses || []).map(function (a) { return a.AddressOrigin; }).join(", ")],
                                ["dns", (n.NameServers || []).filter(function (a) { return a; }).join(", ")], ["host name", n.HostName], ["fqdn", n.FQDN],
                                ["vlan", n.VLAN ? (n.VLAN.VLANEnable ? n.VLAN.VLANId : "off") : ""], ["ipv6", (n.IPv6Addresses || []).map(function (a) { return a.Address; }).join(", ")]],
                       actions: [] } };
}

function pcieRow(p) {
    var st = health(p.Status), ifc = p.PCIeInterface || {};
    return { title: p.Name || p.Id, chip: st === "ok" ? "" : st,
             sub: join([p.Manufacturer, p.Model, words(p.DeviceType)]),
             right: join([ifc.PCIeType, ifc.LanesInUse ? "x" + ifc.LanesInUse : ""]),
             detail: { title: p.Name || p.Id, chip: st,
                       fields: [["maker", p.Manufacturer], ["model", p.Model], ["type", words(p.DeviceType)], ["firmware", p.FirmwareVersion],
                                ["serial", p.SerialNumber], ["part", p.PartNumber], ["generation", ifc.PCIeType], ["lanes", ifc.LanesInUse],
                                ["max lanes", ifc.MaxLanes]],
                       actions: [] } };
}

function firmwareRow(f) {
    var st = health(f.Status);
    return { title: f.Name || f.Id, chip: st === "ok" ? "" : st, sub: join([f.ReleaseDate ? "released " + day(f.ReleaseDate).replace(/ 00:00$/, "") : "", f.Updateable ? "updatable" : ""]),
             right: f.Version || "",
             detail: { title: f.Name || f.Id, chip: st, fields: [["version", f.Version], ["released", day(f.ReleaseDate)], ["updatable", yes(f.Updateable)], ["id", f.Id]],
                       actions: [] } };
}

// ---- loaders. Each calls done({rows, note}) or done({error}).

function load(section, tab, opts, api, done) {
    switch (section + "/" + tab) {
    case "power/actions":
        return wrap(api, function () { return ids.system; }, done, function (sys) {
            var rows = resetTypes(sys).map(function (t) {
                var a = resetAction(ids.system, t), def = resets[t] || [words(t), ""];
                return { title: def[0], chip: "", sub: def[1], right: "",
                         detail: { title: def[0], chip: sys.PowerState ? String(sys.PowerState).toLowerCase() : "", text: def[1],
                                   fields: [["power now", sys.PowerState], ["reset type", t]], actions: [a] } };
            });
            return { rows: rows, note: "power is " + String(sys.PowerState || "unknown").toLowerCase() };
        });
    case "power/boot":
        return wrap(api, function () { return ids.system; }, done, bootRows);
    case "power/uid":
        return wrap(api, function () { return ids.system; }, done, function (sys) {
            var st = ledState(sys);
            return { rows: [{ title: "Locator light (UID)", chip: st, sub: "the blue light at the front and back of the server", right: "",
                              detail: { title: "Locator light (UID)", chip: st, text: "Lights the server's ID light so it can be found in the rack.",
                                        fields: [["state", st]], actions: ledActions(ids.system, sys) } }] };
        });

    case "sensors/temps":
        return wrap(api, function () { return ids.chassis + "/Thermal"; }, done, function (d) {
            return { rows: onlyProblems((d.Temperatures || []).map(tempRow), opts.filter) };
        });
    case "sensors/fans":
        return wrap(api, function () { return ids.chassis + "/Thermal"; }, done, function (d) {
            return { rows: onlyProblems((d.Fans || []).map(fanRow), opts.filter) };
        });
    case "sensors/power":
        return wrap(api, function () { return ids.chassis + "/Power"; }, done, powerRows);
    case "sensors/volts":
        return wrap(api, function () { return ids.chassis + "/Power"; }, done, function (d) {
            return { rows: onlyProblems((d.Voltages || []).map(voltRow), opts.filter) };
        });

    case "events/sel":
        return discover(api, function (err) {
            if (err) done({ error: err.message, rows: [] });
            else logEntries(api, ids.system, done, opts);
        });
    case "events/bmc":
        return discover(api, function (err) {
            if (err) done({ error: err.message, rows: [] });
            else logEntries(api, ids.manager, done, opts);
        });

    case "hardware/cpu":
        return wrap(api, function () { return ids.system + "/Processors?rm_expand=1"; }, done, function (d) { return memberRows(d, cpuRow); });
    case "hardware/memory":
        return wrap(api, function () { return ids.system + "/Memory?rm_expand=1"; }, done, function (d) {
            var r = memberRows(d, dimmRow), total = 0;
            (d.Members || []).forEach(function (m) { total += m.CapacityMiB || 0; });
            r.note = mib(total) + " installed";
            return r;
        });
    case "hardware/drives":
        return wrap(api, function () { return ids.system + "/Storage?rm_expand=1&rm_follow=Drives"; }, done, function (d) {
            var rows = [];
            (d.Members || []).forEach(function (s) {
                var ctl = s.StorageControllers && s.StorageControllers.length ? s.StorageControllers[0].Name : s.Name;
                (s.Drives || []).forEach(function (dr) { if (dr.Model || dr.Name) rows.push(driveRow(dr, ctl)); });
            });
            return { rows: rows };
        });
    case "hardware/nics":
        return wrap(api, function () { return ids.system + "/EthernetInterfaces?rm_expand=1"; }, done, function (d) { return memberRows(d, nicRow); });
    case "hardware/pcie":
        return wrap(api, function () { return ids.chassis + "/PCIeDevices?rm_expand=1"; }, done, function (d) { return memberRows(d, pcieRow); });
    case "hardware/firmware":
        return wrap(api, R + "/UpdateService/FirmwareInventory?rm_expand=1", done, function (d) { return memberRows(d, firmwareRow); });

    case "bmc/manager":
        return wrap(api, function () { return ids.manager; }, done, function (m) {
            var st = health(m.Status);
            var reset = m.Actions && m.Actions["#Manager.Reset"];
            var acts = reset ? [act("Restart the BMC", "POST", reset.target, { body: { ResetType: (reset["ResetType@Redfish.AllowableValues"] || ["GracefulRestart"])[0] }, confirm: true })] : [];
            var drift = m.DateTime ? Math.round((new Date(m.DateTime).getTime() - Date.now()) / 1000) : null;
            return { rows: [{ title: join([m.Model, m.ManagerType]) || "BMC", chip: st === "ok" ? "" : st, sub: "firmware " + (m.FirmwareVersion || "?"), right: m.FirmwareVersion || "",
                              detail: { title: "Baseboard management controller", chip: st,
                                        text: "Restarting the BMC drops the tablet's connection for about two minutes. The server keeps running.",
                                        fields: [["firmware", m.FirmwareVersion], ["model", m.Model], ["type", m.ManagerType], ["uuid", m.UUID],
                                                 ["clock", day(m.DateTime) + (m.DateTimeLocalOffset ? " " + m.DateTimeLocalOffset : "")],
                                                 ["clock drift", drift === null ? "" : (Math.abs(drift) < 5 ? "none" : duration(Math.abs(drift)) + (drift > 0 ? " ahead" : " behind"))]],
                                        actions: acts } }] };
        });
    case "bmc/network":
        return wrap(api, function () { return ids.manager + "/EthernetInterfaces?rm_expand=1"; }, done, function (d) { return memberRows(d, nicRow); });
    case "bmc/services":
        return wrap(api, function () { return ids.manager + "/NetworkProtocol"; }, done, function (p) {
            var rows = [];
            for (var k in p) {
                var v = p[k];
                if (!v || typeof v !== "object" || v.ProtocolEnabled === undefined) continue;
                var extra = k === "NTP" ? (v.NTPServers || []).filter(function (s) { return s; }).join(", ") : "";
                rows.push({ title: k, chip: v.ProtocolEnabled ? "" : "off", sub: extra, right: v.Port ? "port " + v.Port : "",
                            detail: { title: k, chip: v.ProtocolEnabled ? "on" : "off", fields: [["enabled", yes(v.ProtocolEnabled)], ["port", v.Port], ["servers", extra]], actions: [] } });
            }
            rows.sort(function (a, b) { return a.chip === b.chip ? (a.title < b.title ? -1 : 1) : (a.chip === "" ? -1 : 1); });
            return { rows: rows, note: join([p.HostName, p.FQDN]) };
        });
    case "bmc/accounts":
        return wrap(api, R + "/AccountService/Accounts?rm_expand=1", done, function (d) {
            return memberRows(d, function (a) {
                var chip = a.Locked ? "locked" : a.Enabled === false ? "disabled" : "";
                return { title: a.UserName || "(empty slot)", chip: chip, sub: words(a.RoleId), right: "#" + a.Id,
                         detail: { title: a.UserName, chip: chip || words(a.RoleId).toLowerCase(),
                                   fields: [["role", words(a.RoleId)], ["enabled", yes(a.Enabled)], ["locked", yes(a.Locked)], ["id", a.Id],
                                            ["password expires", day(a.PasswordExpiration)]],
                                   actions: [] } };
            });
        });
    case "bmc/tablet":
        return wrap(api, R + "/SessionService/Sessions?rm_expand=1", done, function (d) {
            var rows = [{ title: "This tablet", chip: "", sub: "signs in with the stored account, certificate pinned", right: "",
                          detail: { title: "This tablet", chip: "", text: "Signing out removes the stored password and the pinned certificate from the tablet.",
                                    fields: [], actions: [act("Sign out of this tablet", "", "", { local: "unpair", confirm: true })] } }];
            (d.Members || []).forEach(function (s) {
                if (s.rm_error) return;
                rows.push({ title: "Session " + s.Id, chip: "", sub: join([s.UserName, s.ClientOriginIPAddress || (s.Oem && s.Oem.Supermicro && s.Oem.Supermicro.ClientIP)]), right: "",
                            detail: { title: "Session " + s.Id, chip: "", fields: [["user", s.UserName], ["id", s.Id], ["name", s.Name]],
                                      actions: [act("End session", "DELETE", s["@odata.id"], { confirm: true })] } });
            });
            return { rows: rows };
        });
    }
    done({ rows: [], error: "Unknown screen " + section + "/" + tab });
}

// ---- overview

function loadHome(api, update) {
    var home = { system: null, chassis: null, thermal: null, power: null, manager: null, events: null, errors: [] };
    discover(api, function (err) {
        if (err) { home.errors.push(err.message); update(home); return; }
        function part(name, path, pick) {
            api("GET", path, null, function (err, data) {
                if (err) home.errors.push(name + ": " + err.message);
                else { try { home[name] = pick ? pick(data) : data; } catch (e) { home.errors.push(name + ": " + e); } }
                update(home);
            });
        }
        part("system", ids.system);
        if (ids.chassis) {
            part("chassis", ids.chassis);
            part("thermal", ids.chassis + "/Thermal");
            part("power", ids.chassis + "/Power");
        }
        if (ids.manager) part("manager", ids.manager);
        logEntries(api, ids.system, function (r) {
            if (r.error) home.errors.push("events: " + r.error);
            home.events = (r.rows || []).slice(0, 10);
            home.eventCount = r.note || "";
            update(home);
        }, { filter: "", query: "" });
    });
}

// summary picks the overview's figures out of the thermal and power answers.
function summary(home) {
    var out = { cpu: null, system: null, hottest: null, fanMin: null, fans: 0, watts: null, avg: null, alerts: [] };
    var th = home.thermal || {};
    (th.Temperatures || []).forEach(function (t) {
        if (t.ReadingCelsius === undefined || t.ReadingCelsius === null || health(t.Status) === "absent") return;
        if (/cpu/i.test(t.Name) && !/vrm/i.test(t.Name) && out.cpu === null) out.cpu = t;
        if (/system|inlet|ambient/i.test(t.Name) && out.system === null) out.system = t;
        if (!out.hottest || t.ReadingCelsius > out.hottest.ReadingCelsius) out.hottest = t;
        if (problem(t.Status)) out.alerts.push({ name: t.Name, state: health(t.Status), value: t.ReadingCelsius + " °C" });
    });
    (th.Fans || []).forEach(function (f) {
        if (health(f.Status) === "absent" || f.Reading === undefined || f.Reading === null) return;
        out.fans++;
        if (!out.fanMin || f.Reading < out.fanMin.Reading) out.fanMin = f;
        if (problem(f.Status)) out.alerts.push({ name: f.Name || f.FanName, state: health(f.Status), value: f.Reading + (f.ReadingUnits === "Percent" ? " %" : " rpm") });
    });
    var pw = home.power || {};
    (pw.PowerControl || []).forEach(function (c) {
        if (out.watts === null && c.PowerConsumedWatts !== undefined) {
            out.watts = c.PowerConsumedWatts;
            out.avg = c.PowerMetrics || null;
        }
    });
    (pw.PowerSupplies || []).forEach(function (s) {
        if (problem(s.Status)) out.alerts.push({ name: s.Name, state: health(s.Status), value: "" });
    });
    (pw.Voltages || []).forEach(function (v) {
        if (problem(v.Status)) out.alerts.push({ name: v.Name, state: health(v.Status), value: v.ReadingVolts + " V" });
    });
    var ch = home.chassis || {};
    if (ch.PhysicalSecurity && ch.PhysicalSecurity.IntrusionSensor && ch.PhysicalSecurity.IntrusionSensor !== "Normal")
        out.alerts.push({ name: "Chassis intrusion", state: "warning", value: words(ch.PhysicalSecurity.IntrusionSensor) });
    return out;
}
