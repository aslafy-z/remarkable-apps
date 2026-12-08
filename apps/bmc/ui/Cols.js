.pragma library

// Column captions and width shares of every list: title, secondary, status,
// figure. A share of 0 leaves the column out.
var fallback = { heads: ["Item", "Details", "State", ""], w: [36, 40, 12, 12] };

var table = {
    "power/actions": { heads: ["Action", "What it does", "", ""], w: [22, 78, 0, 0] },
    "power/boot": { heads: ["Boot from", "Device", "Override", ""], w: [22, 58, 20, 0] },
    "power/uid": { heads: ["Light", "", "State", ""], w: [36, 48, 16, 0] },
    "sensors/temps": { heads: ["Sensor", "Thresholds", "State", "Reading"], w: [26, 40, 18, 16] },
    "sensors/fans": { heads: ["Fan", "Thresholds", "State", "Speed"], w: [20, 46, 18, 16] },
    "sensors/power": { heads: ["Source", "Model · capacity · input", "State", "Watts"], w: [28, 46, 14, 12] },
    "sensors/volts": { heads: ["Rail", "Range", "State", "Reading"], w: [26, 44, 14, 16] },
    "events": { heads: ["Event", "Sensor", "Severity", "When"], w: [54, 16, 14, 16] },
    "hardware/cpu": { heads: ["Socket", "Model", "State", "Cores"], w: [14, 56, 12, 18] },
    "hardware/memory": { heads: ["Slot", "Type · speed · maker · part", "State", "Size"], w: [14, 62, 12, 12] },
    "hardware/drives": { heads: ["Model", "Slot · media · protocol · controller", "State", "Size"], w: [30, 44, 12, 14] },
    "hardware/nics": { heads: ["Port", "MAC · address", "Link", "Speed"], w: [16, 54, 16, 14] },
    "hardware/pcie": { heads: ["Device", "Maker · model · type", "State", "Link"], w: [26, 50, 10, 14] },
    "hardware/firmware": { heads: ["Component", "Release", "State", "Version"], w: [30, 40, 10, 20] },
    "bmc/manager": { heads: ["BMC", "Firmware", "State", "Version"], w: [30, 40, 10, 20] },
    "bmc/network": { heads: ["Port", "MAC · address · host", "Link", "Speed"], w: [20, 54, 12, 14] },
    "bmc/services": { heads: ["Service", "Servers", "State", "Port"], w: [24, 50, 10, 16] },
    "bmc/accounts": { heads: ["User", "Role", "State", "Slot"], w: [36, 40, 14, 10] },
    "bmc/tablet": { heads: ["Who", "User · address", "", ""], w: [30, 70, 0, 0] }
};

function forTab(section, tab) {
    return table[section + "/" + tab] || table[section] || fallback;
}
