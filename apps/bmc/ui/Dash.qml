import QtQuick 2.15
import "Screens.js" as S

// Overview: the power state in large type with the server's identity, the
// figures that matter (draw, temperatures, fans), the last console capture,
// what needs attention and the latest events. The power buttons sit in the
// bottom strip, next to Refresh in the rail. Every block opens its screen.
Item {
    id: dash
    property var d: ({})
    property real u: 1
    property string armed: ""
    property bool busy: false
    property string screenUrl: ""
    signal go(string section, string tab)
    signal run(var action)

    readonly property var sys: d.system || ({})
    readonly property var mgr: d.manager || ({})
    readonly property var sum: S.summary(d)
    readonly property bool on: sys.PowerState === "On"
    readonly property var boot: sys.Boot || ({})
    readonly property var buttons: d.system ? S.powerButtons(sys) : []
    readonly property string led: S.ledState(sys)
    readonly property var ledAct: {
        var acts = S.ledActions(S.ids.system, sys);
        return led === "off" || led === "" ? acts[0] : acts[acts.length - 1];
    }

    readonly property real pad: 24 * u
    readonly property real headH: 44 * u
    readonly property real rowH: 50 * u

    component Head: Item {
        property string label: ""
        property string note: ""
        width: parent ? parent.width : 0
        height: dash.headH
        Text {
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 8 * dash.u
            text: parent.label.toUpperCase()
            color: "black"
            font.family: "Noto Sans"
            font.pixelSize: 18 * dash.u
            font.bold: true
            font.letterSpacing: 2 * dash.u
        }
        Text {
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 8 * dash.u
            text: parent.note
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 16 * dash.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 3 * dash.u; color: "black" }
    }

    // One figure: caption, value in large type, a line under it.
    component Figure: Item {
        id: fig
        property string label: ""
        property string value: ""
        property string sub: ""
        property bool loud: false
        signal tapped
        height: 150 * dash.u
        Rectangle { anchors.fill: parent; color: fig.loud ? "black" : "white" }
        Text {
            x: 16 * dash.u
            y: 14 * dash.u
            text: fig.label.toUpperCase()
            color: fig.loud ? "white" : "#333"
            font.family: "Noto Sans"
            font.pixelSize: 15 * dash.u
            font.bold: true
            font.letterSpacing: 1.5 * dash.u
        }
        Text {
            x: 16 * dash.u
            y: 40 * dash.u
            width: parent.width - 24 * dash.u
            elide: Text.ElideRight
            text: fig.value === "" ? "–" : fig.value
            color: fig.loud ? "white" : "black"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: 54 * dash.u
        }
        Text {
            x: 16 * dash.u
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 12 * dash.u
            width: parent.width - 24 * dash.u
            elide: Text.ElideRight
            text: fig.sub
            color: fig.loud ? "white" : "#333"
            font.family: "Noto Mono"
            font.pixelSize: 16 * dash.u
        }
        Rectangle { anchors.right: parent.right; width: 2 * dash.u; height: parent.height; color: "black" }
        Touch { anchors.fill: parent; unit: dash.u; onTapped: fig.tapped() }
    }

    component Fact: Item {
        property string label: ""
        property string value: ""
        width: parent ? parent.width : 0
        height: 40 * dash.u
        visible: value !== ""
        Text {
            anchors.verticalCenter: parent.verticalCenter
            width: 150 * dash.u
            text: parent.label
            color: "#555"
            font.family: "Noto Sans"
            font.pixelSize: 17 * dash.u
        }
        Text {
            x: 150 * dash.u
            width: parent.width - x
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideRight
            text: parent.value
            color: "black"
            font.family: /^[0-9]/.test(parent.value) ? "Noto Mono" : "Noto Sans"
            font.pixelSize: 19 * dash.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#bbb" }
    }

    Item {
        id: body
        x: dash.pad
        width: parent.width - 2 * dash.pad
        anchors.top: parent.top
        anchors.bottom: controls.top

        // ---- power state and identity
        Item {
            id: hero
            width: parent.width
            height: 300 * dash.u
            Text {
                y: 18 * dash.u
                text: "POWER"
                color: "#333"
                font.family: "Noto Sans"
                font.pixelSize: 16 * dash.u
                font.bold: true
                font.letterSpacing: 2 * dash.u
            }
            Text {
                id: big
                y: 30 * dash.u
                text: dash.d.system ? String(dash.sys.PowerState || "?").toUpperCase() : "…"
                color: "black"
                font.family: "Noto Serif"
                font.bold: true
                font.pixelSize: 170 * dash.u
            }
            Row {
                anchors.top: big.bottom
                anchors.topMargin: -6 * dash.u
                spacing: 14 * dash.u
                Tag { unit: dash.u; label: dash.d.system ? "health " + (S.health(dash.sys.Status) || "?") : ""; loud: S.problem(dash.sys.Status) }
                Tag { unit: dash.u; label: dash.led !== "" && dash.led !== "off" ? "locator " + dash.led : ""; loud: true }
                Tag { unit: dash.u; label: dash.boot.BootSourceOverrideEnabled && dash.boot.BootSourceOverrideEnabled !== "Disabled" && dash.boot.BootSourceOverrideTarget !== "None"
                                           ? "boot " + S.bootLabel(dash.boot.BootSourceOverrideTarget) + " " + (dash.boot.BootSourceOverrideEnabled === "Once" ? "once" : "always") : "" }
            }
            Column {
                x: parent.width * 0.42
                y: 16 * dash.u
                width: parent.width - x
                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: S.join([dash.sys.Manufacturer, dash.sys.Model]) || " "
                    color: "black"
                    font.family: "Noto Serif"
                    font.bold: true
                    font.pixelSize: 28 * dash.u
                }
                Item { width: 1; height: 8 * dash.u }
                Fact { label: "host"; value: dash.sys.HostName || "" }
                Fact { label: "serial"; value: dash.sys.SerialNumber || "" }
                Fact { label: "cpu"; value: dash.sys.ProcessorSummary ? dash.sys.ProcessorSummary.Count + " × " + String(dash.sys.ProcessorSummary.Model || "").replace(/\(R\)|\(TM\)|CPU /g, "") : "" }
                Fact { label: "memory"; value: dash.sys.MemorySummary && dash.sys.MemorySummary.TotalSystemMemoryGiB ? dash.sys.MemorySummary.TotalSystemMemoryGiB + " GiB" : "" }
                Fact { label: "firmware"; value: S.join([dash.sys.BiosVersion ? "BIOS " + dash.sys.BiosVersion : "", dash.mgr.FirmwareVersion ? "BMC " + dash.mgr.FirmwareVersion : ""]) }
            }
            Touch { width: parent.width * 0.4; height: parent.height; unit: dash.u; onTapped: dash.go("power", "actions") }
        }

        // ---- figures
        Rectangle { id: figTop; anchors.top: hero.bottom; width: parent.width; height: 3 * dash.u; color: "black" }
        Row {
            id: figures
            anchors.top: figTop.bottom
            width: parent.width
            readonly property real cell: width / 4
            Figure {
                width: figures.cell
                label: "Power draw"
                value: dash.sum.watts === null ? "" : dash.sum.watts + " W"
                sub: dash.sum.avg && dash.sum.avg.AverageConsumedWatts !== undefined ? "avg " + dash.sum.avg.AverageConsumedWatts + " · max " + dash.sum.avg.MaxConsumedWatts + " W" : ""
                onTapped: dash.go("sensors", "power")
            }
            Figure {
                width: figures.cell
                label: dash.sum.cpu ? dash.sum.cpu.Name : "CPU"
                value: dash.sum.cpu ? dash.sum.cpu.ReadingCelsius + " °C" : ""
                sub: dash.sum.cpu && dash.sum.cpu.UpperThresholdCritical ? "critical " + dash.sum.cpu.UpperThresholdCritical + " °C" : ""
                loud: dash.sum.cpu !== null && S.problem(dash.sum.cpu.Status)
                onTapped: dash.go("sensors", "temps")
            }
            Figure {
                width: figures.cell
                label: dash.sum.system ? dash.sum.system.Name : "System"
                value: dash.sum.system ? dash.sum.system.ReadingCelsius + " °C" : ""
                sub: dash.sum.hottest ? "max " + dash.sum.hottest.Name + " " + dash.sum.hottest.ReadingCelsius + " °C" : ""
                onTapped: dash.go("sensors", "temps")
            }
            Figure {
                width: figures.cell
                label: "Slowest fan"
                value: dash.sum.fanMin ? S.num(dash.sum.fanMin.Reading) + (dash.sum.fanMin.ReadingUnits === "Percent" ? " %" : " rpm") : ""
                sub: dash.sum.fanMin ? (dash.sum.fanMin.Name || "") + " · " + S.plural(dash.sum.fans, "fan") : ""
                loud: dash.sum.fanMin !== null && S.problem(dash.sum.fanMin.Status)
                onTapped: dash.go("sensors", "fans")
            }
        }
        Rectangle { id: figBottom; anchors.top: figures.bottom; width: parent.width; height: 3 * dash.u; color: "black" }

        // ---- console capture and alerts
        Item {
            id: middle
            anchors.top: figBottom.bottom
            anchors.topMargin: 12 * dash.u
            width: parent.width
            height: 540 * dash.u
            Item {
                id: shot
                width: parent.width * 0.5
                height: parent.height
                Head { id: shotHead; label: "Console"; note: dash.screenUrl !== "" && thumb.status === Image.Ready ? "last capture" : "" }
                Rectangle {
                    anchors.top: shotHead.bottom
                    anchors.topMargin: 10 * dash.u
                    width: parent.width
                    height: parent.height - shotHead.height - 10 * dash.u
                    color: "white"
                    border.width: 2 * dash.u
                    border.color: "black"
                    Image {
                        id: thumb
                        anchors.fill: parent
                        anchors.margins: 4 * dash.u
                        fillMode: Image.PreserveAspectFit
                        asynchronous: true
                        cache: false
                        source: dash.screenUrl
                    }
                    Text {
                        anchors.centerIn: parent
                        width: parent.width - 40 * dash.u
                        horizontalAlignment: Text.AlignHCenter
                        wrapMode: Text.WordWrap
                        visible: thumb.status !== Image.Ready
                        text: thumb.status === Image.Loading ? "Loading…" : "No capture yet. Open Console to take one."
                        color: "#333"
                        font.family: "Noto Serif"
                        font.italic: true
                        font.pixelSize: 22 * dash.u
                    }
                }
                Touch { anchors.fill: parent; unit: dash.u; onTapped: dash.go("console", "") }
            }
            Column {
                x: shot.width + 30 * dash.u
                width: parent.width - x
                Head { label: "Attention"; note: dash.sum.alerts.length ? S.plural(dash.sum.alerts.length, "item") : "" }
                Repeater {
                    model: dash.sum.alerts.slice(0, 9)
                    Item {
                        width: parent.width
                        height: dash.rowH
                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            width: parent.width - 200 * dash.u
                            elide: Text.ElideRight
                            text: modelData.name
                            color: "black"
                            font.family: "Noto Sans"
                            font.pixelSize: 21 * dash.u
                        }
                        Tag { unit: dash.u; anchors.verticalCenter: parent.verticalCenter; x: parent.width - 200 * dash.u; label: modelData.state; loud: true }
                        Text {
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            text: modelData.value
                            font.family: "Noto Mono"
                            font.pixelSize: 18 * dash.u
                        }
                        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#999" }
                    }
                }
                Text {
                    visible: dash.d.thermal !== null && dash.d.thermal !== undefined && dash.sum.alerts.length === 0
                    height: dash.rowH
                    verticalAlignment: Text.AlignVCenter
                    text: "Every sensor is within its limits."
                    font.family: "Noto Serif"
                    font.italic: true
                    font.pixelSize: 22 * dash.u
                }
                Repeater {
                    model: (dash.d.errors || []).slice(0, 3)
                    Text {
                        width: parent.width
                        wrapMode: Text.WordWrap
                        maximumLineCount: 3
                        elide: Text.ElideRight
                        text: modelData
                        color: "black"
                        font.family: "Noto Sans"
                        font.pixelSize: 19 * dash.u
                        bottomPadding: 8 * dash.u
                    }
                }
            }
            Touch {
                x: shot.width
                width: parent.width - x
                height: parent.height
                unit: dash.u
                onTapped: dash.go("sensors", "temps")
            }
        }

        // ---- latest events
        Column {
            anchors.top: middle.bottom
            anchors.topMargin: 12 * dash.u
            width: parent.width
            Head { label: "Latest events"; note: dash.d.eventCount || "" }
            Repeater {
                model: dash.d.events || []
                Item {
                    width: parent.width
                    height: dash.rowH
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width - 330 * dash.u
                        elide: Text.ElideRight
                        text: modelData.title
                        color: "black"
                        font.family: "Noto Sans"
                        font.pixelSize: 20 * dash.u
                    }
                    Tag { unit: dash.u; anchors.verticalCenter: parent.verticalCenter; x: parent.width - 310 * dash.u; label: modelData.chip; loud: S.isAlarming(modelData.chip) }
                    Text {
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        text: modelData.right
                        font.family: "Noto Mono"
                        font.pixelSize: 18 * dash.u
                    }
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#999" }
                }
            }
            Touch { width: parent.width; height: dash.rowH * Math.max(1, (dash.d.events || []).length); y: -height; unit: dash.u; onTapped: dash.go("events", "sel") }
        }
    }

    // ---- power controls, in line with Refresh in the rail
    Item {
        id: controls
        anchors.bottom: parent.bottom
        width: parent.width
        height: 92 * dash.u
        Rectangle { width: parent.width; height: 3 * dash.u; color: "black" }
        Text {
            x: dash.pad
            anchors.verticalCenter: parent.verticalCenter
            anchors.right: buttonRow.left
            anchors.rightMargin: 16 * dash.u
            elide: Text.ElideRight
            text: dash.busy ? "Sending…" : dash.armed !== "" ? "Tap again to confirm." : ""
            color: "#222"
            font.family: "Noto Mono"
            font.pixelSize: 18 * dash.u
        }
        Row {
            id: buttonRow
            anchors.right: parent.right
            anchors.rightMargin: dash.pad
            anchors.verticalCenter: parent.verticalCenter
            spacing: 10 * dash.u
            Btn {
                unit: dash.u
                visible: dash.d.system !== null && dash.d.system !== undefined
                label: dash.armed === dash.ledAct.label ? "Again: " + dash.ledAct.label : dash.led === "off" || dash.led === "" ? "Locator" : "Locator off"
                active: dash.armed === dash.ledAct.label
                onTapped: dash.run(dash.ledAct)
            }
            Repeater {
                model: dash.buttons
                Btn {
                    unit: dash.u
                    // A button that cannot apply to the current state is dimmed, not hidden, so positions stay.
                    dim: dash.busy || (modelData.body.ResetType === "On" ? dash.on : !dash.on)
                    label: dash.armed === modelData.label ? "Again: " + modelData.label : modelData.label
                    active: dash.armed === modelData.label
                    onTapped: dash.run(modelData)
                }
            }
        }
    }
}
