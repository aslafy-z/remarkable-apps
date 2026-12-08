.pragma library

// Shared wording of states and types, so lists, the home page and the
// reader say the same thing.

function stateLabel(state) {
    switch (state) {
    case "open": return "Open";
    case "closed": return "Closed";
    case "merged": return "Merged";
    case "draft": return "Draft";
    case "private": return "Private";
    case "archived": return "Archived";
    case "public": return "";
    }
    return state || "";
}

// Merged and closed are the states worth a filled badge.
function stateFilled(state) {
    return state === "merged" || state === "closed";
}

function stateMuted(state) {
    return state === "closed" || state === "draft" || state === "archived";
}

function typeLabel(type) {
    switch (type) {
    case "pr": return "PR";
    case "issue": return "Issue";
    case "repo": return "Repo";
    case "release": return "Release";
    case "discussion": return "Discussion";
    case "commit": return "Commit";
    case "user": return "Personne";
    case "topic": return "Sujet";
    case "collection": return "Collection";
    case "starlist": return "Liste";
    case "section": return "Section";
    }
    return "Other";
}

// Where a row points, or "" when its title says it all.
function reference(row) {
    if (row.type === "user")
        return row.login && row.login !== row.title ? row.login : "";
    if (!row.repo)
        return "";
    return row.number > 0 ? row.repo + "#" + row.number : row.repo;
}

function checksLabel(state) {
    switch (state) {
    case "SUCCESS": return "Checks passed";
    case "FAILURE": case "ERROR": return "Checks failing";
    case "PENDING": case "EXPECTED": return "Checks running";
    }
    return "";
}

function reviewLabel(decision) {
    switch (decision) {
    case "APPROVED": return "Approved";
    case "CHANGES_REQUESTED": return "Changes requested";
    case "REVIEW_REQUIRED": return "Review required";
    }
    return "";
}

function mergeableLabel(m) {
    return m === "CONFLICTING" ? "Conflicts" : "";
}
