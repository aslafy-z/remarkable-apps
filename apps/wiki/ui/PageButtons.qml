import QtQuick 2.15

// The four buttons at the bottom of the rail in every view, always in the
// same place: previous page, next page, back, close. A button with nothing
// to do is dimmed, never hidden.
Column {
    id: buttons

    // Layout scale, see main.qml.
    property real s: 1
    property bool canPrevious: false
    property bool canNext: false
    property bool canBack: true

    signal previous
    signal next
    signal back
    signal closeRequested

    spacing: Math.round(12 * s)

    RailButton {
        objectName: "previousPage"
        s: buttons.s
        text: "Page préc."
        enabled: buttons.canPrevious
        onClicked: buttons.previous()
    }

    RailButton {
        objectName: "nextPage"
        s: buttons.s
        text: "Page suiv."
        enabled: buttons.canNext
        onClicked: buttons.next()
    }

    RailButton {
        objectName: "backButton"
        s: buttons.s
        text: "Retour"
        enabled: buttons.canBack
        onClicked: buttons.back()
    }

    RailButton {
        objectName: "closeButton"
        s: buttons.s
        text: "Fermer"
        onClicked: buttons.closeRequested()
    }
}
