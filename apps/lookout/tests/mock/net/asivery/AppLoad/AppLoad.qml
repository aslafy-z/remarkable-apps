import QtQuick 2.15

// Stand-in for AppLoad's backend endpoint: records what the frontend sends
// and lets a test play the backend by emitting messageReceived.
QtObject {
    property string applicationID
    // Parsed bodies of the messages sent so far.
    property var sent: []
    // Calls to terminate() so far.
    property int terminations: 0

    signal messageReceived(int type, string contents)

    function sendMessage(type, contents) {
        sent.push(JSON.parse(contents));
    }

    function terminate() {
        terminations += 1;
    }
}
