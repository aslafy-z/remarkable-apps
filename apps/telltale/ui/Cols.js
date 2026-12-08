.pragma library

// Column captions and width shares of every list: title, secondary, status,
// figure. A share of 0 leaves the column out.
var fallback = { heads: ["Item", "Details", "Status", ""], w: [40, 30, 14, 16] };

var table = {
    "log": { heads: ["Domain", "Device · site · type", "Status", "Time, took"], w: [38, 32, 12, 18] },
    "drill/queries": { heads: ["Domain", "Device · site · type", "Status", "Time, took"], w: [38, 32, 12, 18] },
    "devices/active": { heads: ["Device", "Address · site", "", "Queries, 1 h"], w: [36, 44, 0, 20] },
    "drill/clients": { heads: ["Device", "Address · site", "", "Queries, 1 h"], w: [36, 44, 0, 20] },
    "drill/device": { heads: ["Device", "Address · site", "", "Queries, 1 h"], w: [36, 34, 10, 20] },
    "devices/named": { heads: ["Device", "Matched by · site", "Source", "Queries"], w: [32, 44, 10, 14] },
    "devices/sites": { heads: ["Site", "Devices · lists · block mode", "State", "24 h"], w: [18, 46, 12, 24] },
    "rules/quick": { heads: ["Domain", "For · note", "Action", "Left"], w: [36, 38, 10, 16] },
    "rules/pauses": { heads: ["Who", "Node · until", "State", "Left"], w: [30, 44, 10, 16] },
    "system/nodes": { heads: ["Node", "Role · site · kube node · version", "State", "Load"], w: [30, 42, 12, 16] },
    "system/lists": { heads: ["List", "Kind · mode · source · entries", "State", "Hits"], w: [26, 50, 10, 14] },
    "system/upstreams": { heads: ["Upstream", "Address · protocol", "State", "p90"], w: [28, 48, 12, 12] },
    "system/account": { heads: ["User", "Sign-in", "Role", ""], w: [36, 48, 16, 0] }
};

function forTab(section, tab) {
    return table[section + "/" + tab] || table[section] || fallback;
}
