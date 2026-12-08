import QtQuick

// Full-size grid of AppLoad applications in front of the documents.
// Installed as Home.qml and hosted by appload-home.qmd.
//
// The grid is the first thing shown after the UI starts. The "My files" tile
// reveals the documents, and so does picking "My files" in the sidebar from
// another view. A tap on the reMarkable logo brings the grid back.
Item {
    id: home

    // The Loader in Navigator.qml: applications, inMyFiles, inRoot, busy,
    // launch(application), logoClicked().
    property var host: null

    // Documents stay where the stock layout puts them.
    readonly property real reservedHeight: 0

    property bool wanted: true
    // False while the UI starts, when the active view may still be changing
    // without the user asking for it.
    property bool settled: false
    readonly property bool shown: host !== null && wanted && host.inMyFiles && !host.busy

    // Own AppLoadLibrary, created on the first refresh. AppLoad's Reload
    // button refreshes the launcher's library, whose application objects
    // this grid also holds: every read of `applications` deletes the
    // objects handed out before, and a tap on a deleted one opens a window
    // that cannot be closed. A separate library keeps the two apart.
    property var library: null
    // Applications read from that library, copied once per successful
    // refresh; null until then.
    property var libraryApps: null
    readonly property var applications: libraryApps !== null ? libraryApps
                                                             : (host ? host.applications : [])
    // Short message under the grid, empty when there is nothing to say.
    property string notice: ""
    // Creates the library; replaced in tests.
    property var libraryFactory: function() {
        return Qt.createQmlObject("import net.asivery.AppLoad 1.0; AppLoadLibrary {}", home, "appLoadHomeLibrary");
    }

    // Rescans the application folder, so a newly installed app shows
    // without a UI restart. AppLoad refuses while an app is open.
    function refresh() {
        if (library === null) {
            try {
                library = libraryFactory();
            } catch (e) {
                console.log("[appload-home] no AppLoadLibrary: " + e);
                library = null;
            }
        }
        if (library === null) {
            notice = "Refresh is not available.";
            return;
        }
        if (library.reloadList() === 0) {
            notice = "Close the open apps, then refresh again.";
            return;
        }
        // One read only: a second read would delete these objects.
        const apps = library.applications;
        const copy = [];
        for (let i = 0; i < apps.length; i++) {
            copy.push(apps[i]);
        }
        libraryApps = copy;
        notice = "";
    }

    readonly property int columns: 4
    readonly property int iconSize: 168
    readonly property int sideMargin: 40

    Timer {
        interval: 3000
        running: home.host !== null
        onTriggered: home.settled = true
    }

    Connections {
        target: home.host

        function onInMyFilesChanged() {
            if (home.settled && home.host.inMyFiles) {
                home.wanted = false;
            }
        }

        function onLogoClicked() {
            // The stock handler switches to "My files" on the same signal;
            // run after it so the grid is what ends up on screen.
            Qt.callLater(function() { home.wanted = true; });
        }
    }

    Rectangle {
        id: panel
        objectName: "appLoadHomeGrid"
        visible: home.shown
        anchors.fill: parent
        color: "white"

        // Keeps taps away from the documents behind the grid.
        MouseArea {
            anchors.fill: parent
        }

        Text {
            objectName: "appLoadHomeNotice"
            visible: home.notice !== ""
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 200
            horizontalAlignment: Text.AlignHCenter
            font.pixelSize: 30
            color: "black"
            text: home.notice
        }

        GridView {
            id: grid
            objectName: "appLoadHomeGridView"
            anchors.fill: parent
            anchors.leftMargin: home.sideMargin
            anchors.rightMargin: home.sideMargin
            anchors.topMargin: 24
            // The stock create menu floats over the bottom of the navigator.
            anchors.bottomMargin: 260
            cellWidth: Math.floor(width / home.columns)
            cellHeight: home.iconSize + 96
            boundsBehavior: Flickable.StopAtBounds
            interactive: contentHeight > height
            clip: true

            // Entry 0 is the "My files" tile, the applications follow, then
            // the refresh tile.
            model: 2 + home.applications.length

            delegate: Item {
                id: tile
                required property int index

                readonly property bool isFiles: index === 0
                readonly property bool isRefresh: index === home.applications.length + 1
                readonly property var application: isFiles || isRefresh ? null : home.applications[index - 1]

                objectName: isFiles ? "appLoadHomeFiles"
                                    : isRefresh ? "appLoadHomeRefresh" : "appLoadHomeApp-" + application.id
                width: grid.cellWidth
                height: grid.cellHeight

                Rectangle {
                    id: frame
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: 16
                    width: home.iconSize + 24
                    height: home.iconSize + 24
                    radius: 16
                    color: "white"
                    border.color: "black"
                    border.width: tap.pressed ? 6 : (tile.isFiles || tile.isRefresh ? 3 : 0)

                    Image {
                        anchors.centerIn: parent
                        visible: tile.application !== null
                        width: home.iconSize
                        height: home.iconSize
                        sourceSize.width: home.iconSize
                        sourceSize.height: home.iconSize
                        fillMode: Image.PreserveAspectFit
                        source: tile.application !== null ? tile.application.icon : ""
                    }

                    // Circular arrow drawn by hand: the tablet has no symbol
                    // font.
                    Canvas {
                        anchors.centerIn: parent
                        visible: tile.isRefresh
                        width: 96
                        height: 96
                        onPaint: {
                            const ctx = getContext("2d");
                            ctx.reset();
                            ctx.strokeStyle = "black";
                            ctx.fillStyle = "black";
                            ctx.lineWidth = 10;
                            ctx.beginPath();
                            ctx.arc(48, 48, 34, -Math.PI * 0.35, Math.PI * 1.45);
                            ctx.stroke();
                            ctx.beginPath();
                            ctx.moveTo(62, 2);
                            ctx.lineTo(90, 22);
                            ctx.lineTo(58, 36);
                            ctx.closePath();
                            ctx.fill();
                        }
                    }

                    // Folder drawn from rectangles: the tablet has no symbol
                    // font.
                    Item {
                        anchors.centerIn: parent
                        visible: tile.isFiles
                        width: 96
                        height: 76

                        Rectangle {
                            width: 44
                            height: 20
                            radius: 6
                            color: "black"
                        }

                        Rectangle {
                            y: 12
                            width: parent.width
                            height: parent.height - 12
                            radius: 6
                            color: "black"
                        }
                    }
                }

                Text {
                    anchors.top: frame.bottom
                    anchors.topMargin: 12
                    anchors.horizontalCenter: parent.horizontalCenter
                    width: parent.width - 16
                    horizontalAlignment: Text.AlignHCenter
                    elide: Text.ElideRight
                    font.pixelSize: 28
                    color: "black"
                    text: tile.isFiles ? "My files" : tile.isRefresh ? "Refresh" : tile.application.name
                }

                MouseArea {
                    id: tap
                    anchors.fill: parent
                    onClicked: {
                        if (tile.isFiles) {
                            home.wanted = false;
                        } else if (tile.isRefresh) {
                            home.refresh();
                        } else {
                            home.host.launch(tile.application);
                        }
                    }
                }
            }
        }
    }
}
