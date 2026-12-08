.pragma library

// Column captions and width shares of every list: title, secondary, status,
// figure. A share of 0 leaves the column out.
var fallback = { heads: ["Item", "Details", "Status", ""], w: [40, 30, 14, 16] };

var table = {
    "activity/queue": { heads: ["Item", "Quality · indexer · size", "Status", "Speed, time left"], w: [32, 36, 15, 17] },
    "activity/history": { heads: ["Item", "Quality · indexer · size", "Status", "When"], w: [29, 44, 11, 16] },
    "activity/events": { heads: ["Subject", "Payload", "Event", "When"], w: [28, 32, 23, 17] },
    "activity/pending": { heads: ["Release", "Quality · reason", "Status", ""], w: [46, 40, 14, 0] },
    "activity/transcodes": { heads: ["Title", "Before · after", "Status", "Time"], w: [34, 34, 15, 17] },
    "torrents": { heads: ["Name", "Size · ratio · seeds · peers", "Status", "Down, up"], w: [31, 41, 14, 14] },
    "library/movies": { heads: ["Title", "Profile · runtime · genres", "Status", "Rating"], w: [40, 39, 14, 7] },
    "library/series": { heads: ["Title", "Episodes · seasons · network", "Status", ""], w: [34, 51, 15, 0] },
    "drill/episodes": { heads: ["Episode", "Aired · quality · size · group", "Status", ""], w: [30, 55, 15, 0] },
    "library/music": { heads: ["Artist", "Albums · tracks · size · genre", "Status", ""], w: [38, 46, 16, 0] },
    "library/books": { heads: ["Title", "Author · kind · year", "Status", ""], w: [40, 44, 16, 0] },
    "library/recent": { heads: ["Title", "Format", "Kind", "Added"], w: [48, 22, 12, 18] },
    "library/missing": { heads: ["Title", "Path", "Root", "Missing since"], w: [30, 40, 12, 18] },
    "requests": { heads: ["Title", "Requested by", "Type", "When"], w: [44, 26, 12, 18] },
    "system/status": { heads: ["Item", "Details", "State", "Figure"], w: [22, 52, 17, 9] },
    "system/jobs": { heads: ["Job", "Schedule", "Status", "Took"], w: [31, 50, 10, 9] },
    "system/indexers": { heads: ["Indexer", "Protocol · site · priority", "Status", ""], w: [26, 58, 16, 0] },
    "system/clients": { heads: ["Client", "Type · address · priority", "Status", ""], w: [26, 58, 16, 0] },
    "system/servers": { heads: ["Server", "Type · address", "Status", ""], w: [26, 58, 16, 0] },
    "system/settings": { heads: ["Page", "Contents", "", ""], w: [30, 70, 0, 0] },
    "system/users": { heads: ["User", "Email · sign-in · since", "Role", ""], w: [26, 54, 20, 0] },
    "system/stats": { heads: ["Measure", "Details", "", "Figure"], w: [28, 46, 10, 16] }
};

function forTab(section, tab) {
    return table[section + "/" + tab] || table[section] || fallback;
}
