.pragma library

// Backend events shared by the tests and the screen renderer.

// 2026-12-02 09:41 UTC, as the backend stamps a payload.
var syncedAt = 1796204460;

var tiles = [
    { key: "inbox", label: "Inbox", list: "inbox", filter: "", count: 15 },
    { key: "review", label: "Review requests", list: "pulls", filter: "review", count: 4 },
    { key: "mine", label: "My pull requests", list: "pulls", filter: "created", count: 12 },
    { key: "assigned", label: "Assigned issues", list: "issues", filter: "assigned", count: 0 }
];

var inboxRows = [
    { key: "n7", type: "pr", repo: "acme/api", number: 412, title: "Add rate limiting to the public endpoints", meta: "pull request · review requested · 2h ago", unread: true, reason: "review requested", thread: "7" },
    { key: "n8", type: "issue", repo: "acme/web", number: 88, title: "Login page breaks on narrow screens", meta: "issue · mentioned · 5h ago", unread: true, reason: "mentioned", thread: "8" },
    { key: "n9", type: "release", repo: "acme/cli", number: 0, title: "v2.4.0", meta: "release · watching · 1d ago", unread: false, reason: "watching", thread: "9" },
    { key: "n10", type: "pr", repo: "acme/api", number: 405, title: "chore(deps): update module golang.org/x/net to v0.63.0", meta: "pull request · watching · 2d ago", unread: false, reason: "watching", thread: "10" }
];

var pullRows = [
    { key: "acme/api#412", type: "pr", repo: "acme/api", number: 412, title: "Add rate limiting to the public endpoints", state: "open", meta: "ann · 2h ago · 4 comments", labels: ["enhancement"] },
    { key: "acme/api#409", type: "pr", repo: "acme/api", number: 409, title: "Drop the legacy session store", state: "draft", meta: "bob · 1d ago" },
    { key: "acme/web#90", type: "pr", repo: "acme/web", number: 90, title: "Fix the navigation on small screens", state: "merged", meta: "cy · 3d ago · 2 comments" }
];

var prHead = {
    kind: "pr", repo: "acme/api", number: 412, title: "Add rate limiting to the public endpoints",
    state: "open", author: "ann", created: "2d ago", url: "https://github.com/acme/api/pull/412",
    labels: ["enhancement", "api"], comments: 3, canWrite: true,
    branches: "rate-limit → main", diffstat: "+214 −12 in 6 files", files: 6,
    checks: "FAILURE", checksLine: "1 failed, 11 passed", review: "APPROVED", mergeable: "MERGEABLE",
    mergeMethods: ["squash", "rebase"], isAuthor: false,
    headOid: "0123456789abcdef", linked: [{ repo: "acme/api", number: 401, title: "Public endpoints can be flooded" }]
};

var prBlocks = [
    { k: "c", t: "ann opened 2d ago" },
    { k: "p", d: 1, t: "Public endpoints have no limit today. This adds a token bucket per API key, with limits from the configuration." },
    { k: "h", d: 1, t: "Testing" },
    { k: "li", d: 1, t: "• [x] unit tests for the bucket" },
    { k: "li", d: 1, t: "• [ ] load test on staging" },
    { k: "pre", d: 1, t: "rate_limit:\n  per_key: 100/min\n  burst: 20" },
    { k: "c", t: "Checks: 1 failed, 11 passed" },
    { k: "li", d: 1, t: "• failed: integration (failure)" },
    { k: "c", t: "bob on internal/limit/bucket.go:42 · 1d ago · resolved", n: "1 reply" },
    { k: "p", d: 1, t: "Should this use the monotonic clock?" },
    { k: "meta", d: 1, t: "ann replied · 1d ago" },
    { k: "p", d: 1, t: "Yes, fixed in the last push." },
    { k: "c", t: "cy approved · 3h ago" },
    { k: "p", d: 1, t: "Looks good. Let's ship it once integration is green." }
];

var filesHead = { kind: "files", repo: "acme/api", number: 412, title: "Files of #412", files: 2, diffstat: "+5 −1 in 2 files" };

var filesBlocks = [
    { k: "file", t: "M internal/limit/bucket.go", n: "+4 −1" },
    { k: "hunk", d: 1, t: "@@ -38,7 +38,10 @@ func (b *Bucket) Take() bool {" },
    { k: "ctx", d: 1, t: " \tb.mu.Lock()\n \tdefer b.mu.Unlock()" },
    { k: "del", d: 1, t: "-\tnow := time.Now().Unix()" },
    { k: "add", d: 1, t: "+\tnow := b.clock.Now()\n+\telapsed := now.Sub(b.last)\n+\tb.last = now\n+\tb.fill(elapsed)" },
    { k: "ctx", d: 1, t: " \tif b.tokens == 0 {\n \t\treturn false" },
    { k: "file", t: "A config/limits.yaml", n: "+1 −0" },
    { k: "hunk", d: 1, t: "@@ -0,0 +1 @@" },
    { k: "add", d: 1, t: "+per_key: 100/min" }
];

// Drafts as the backend lists them: newest first, bodies cut to excerpts.
var drafts = [
    { id: "d1", repo: "acme/api", number: 412, kind: "pr", title: "Add rate limiting to the public endpoints", action: "approve", body: "Bucket logic reads well. Ship it once integration is green.", login: "octo", canReview: true, commit: "0123456789abcdef", readAt: 1796204460, created: 1796204460, updated: 1796208060 },
    { id: "d2", repo: "acme/web", number: 88, kind: "issue", title: "Login page breaks on narrow screens", action: "comment", body: "I can reproduce on a 360 px viewport. The form overflows because of the fixed width on the submit row.", login: "octo", created: 1796204000, updated: 1796204100, uncertain: true }
];

// Pack status after a complete run.
var packReady = { ev: "prep", running: false, done: 0, total: 0, bytes: 24379392, at: 1796204460, items: 131, failed: 0 };
var packRunning = { ev: "prep", running: true, done: 34, total: 120, bytes: 12582912, at: 1796204460, items: 131, failed: 0 };

// Explorer hub as the backend's localList sends it: key s:<filter>, ref
// the filter, left out for Tendances (filter "").
var hubRows = [
    { key: "s:trending", type: "section", repo: "", title: "Tendances", meta: "Les dépôts qui montent cette semaine" },
    { key: "s:foryou", type: "section", repo: "", ref: "foryou", title: "Pour toi", meta: "Étoilés par les gens que tu suis" },
    { key: "s:developers", type: "section", repo: "", ref: "developers", title: "Développeurs", meta: "Les développeurs en vue cette semaine" },
    { key: "s:releases", type: "section", repo: "", ref: "releases", title: "Sorties", meta: "Nouvelles versions dans ton fil" },
    { key: "s:activity", type: "section", repo: "", ref: "activity", title: "Activité", meta: "Ce que font les gens et les dépôts suivis" },
    { key: "s:lists", type: "section", repo: "", ref: "lists", title: "Mes listes", meta: "Tes listes d'étoiles" },
    { key: "s:topics", type: "section", repo: "", ref: "topics", title: "Sujets", meta: "Les sujets mis en avant par GitHub" },
    { key: "s:collections", type: "section", repo: "", ref: "collections", title: "Collections", meta: "Les sélections thématiques de GitHub" },
    { key: "s:mostviewed", type: "section", repo: "", ref: "mostviewed", title: "Les plus vus", meta: "Ce que tu ouvres le plus souvent" },
    { key: "s:search", type: "section", repo: "", ref: "search", title: "Recherche", meta: "Chercher un dépôt par son nom" }
];

var trendingRows = [
    { key: "acme/llm-router", type: "repo", repo: "acme/llm-router", title: "acme/llm-router", meta: "Go · 12 345 stars · +1 234 cette semaine · Route prompts to the cheapest model that answers well", labels: ["llm", "proxy"] },
    { key: "ann/tiny-db", type: "repo", repo: "ann/tiny-db", title: "ann/tiny-db", meta: "Go · 3 210 stars · +845 cette semaine · An embedded key-value store in one file" },
    { key: "bob/nixos-config", type: "repo", repo: "bob/nixos-config", title: "bob/nixos-config", state: "archived", meta: "Nix · 980 stars · +301 cette semaine" }
];

var developerRows = [
    { key: "u:octocat", type: "user", repo: "", login: "octocat", title: "The Octocat", meta: "octocat/hello-world · My first repository on GitHub" },
    { key: "u:ann", type: "user", repo: "", login: "ann", title: "ann", meta: "ann/tiny-db · An embedded key-value store in one file" }
];

var topicRows = [
    { key: "t:go", type: "topic", repo: "", ref: "go", title: "Go", meta: "Go is a programming language built to resemble a simplified version of the C programming language." },
    { key: "t:nix", type: "topic", repo: "", ref: "nix", title: "Nix", meta: "A purely functional package manager" }
];

var collectionRows = [
    { key: "c:devops-tools", type: "collection", repo: "", ref: "devops-tools", title: "DevOps tools", meta: "Tools to help you automate, monitor and ship" }
];

var starlistRows = [
    { key: "l:UL_kwDOA", type: "starlist", repo: "", ref: "UL_kwDOA", title: "To read", meta: "12 dépôts · Things to look at on the plane" }
];

// Releases seen in the following feed: ref is the tag.
var releaseRows = [
    { key: "acme/cli@v2.4.0", type: "release", repo: "acme/cli", ref: "v2.4.0", title: "Faster startup", meta: "v2.4.0 · bob · 1d ago" },
    { key: "ann/tiny-db@v0.9.1", type: "release", repo: "ann/tiny-db", ref: "v0.9.1", title: "v0.9.1", meta: "ann · 3d ago" }
];

// A person: pinned repositories, then recent stars.
var userNote = "The Octocat · GitHub mascot, building things since 2008 · 18 204 followers · San Francisco";
var userRows = [
    { key: "octocat/hello-world", type: "repo", repo: "octocat/hello-world", title: "octocat/hello-world", meta: "épinglé · 2 600 stars · My first repository on GitHub" },
    { key: "octocat/Spoon-Knife", type: "repo", repo: "octocat/Spoon-Knife", title: "octocat/Spoon-Knife", meta: "épinglé · HTML · 12 000 stars · This repo is for demonstration purposes only." },
    { key: "acme/llm-router", type: "repo", repo: "acme/llm-router", title: "acme/llm-router", meta: "étoilé · Go · 12 345 stars" }
];

// Bookmarks and history, as the backend serves them (cleaned snapshots).
var savedRows = [
    { key: "acme/api#412", type: "pr", repo: "acme/api", number: 412, title: "Add rate limiting to the public endpoints", state: "open", meta: "gardé le 02/12 · ann" },
    { key: "u:octocat", type: "user", repo: "", login: "octocat", title: "The Octocat", meta: "gardé le 01/12" },
    { key: "t:go", type: "topic", repo: "", ref: "go", title: "Go", meta: "gardé le 28/11" },
    { key: "ann/tiny-db", type: "repo", repo: "ann/tiny-db", title: "ann/tiny-db", meta: "gardé le 27/11 · Go · 3 210 stars" }
];

var historyRows = [
    { key: "acme/api#412", type: "pr", repo: "acme/api", number: 412, title: "Add rate limiting to the public endpoints", state: "open", meta: "vu le 02/12 10:41 · ann" },
    { key: "acme/web", type: "repo", repo: "acme/web", title: "acme/web", meta: "vu le 02/12 09:58 · Web front end" },
    { key: "c:devops-tools", type: "collection", repo: "", ref: "devops-tools", title: "DevOps tools", meta: "vu le 01/12 18:20" },
    { key: "acme/api#409", type: "pr", repo: "acme/api", number: 409, title: "Drop the legacy session store", state: "draft", meta: "vu le 01/12 17:02 · bob" }
];

var releaseHead = { kind: "release", repo: "acme/cli", title: "v2.4.0 · Faster startup", tag: "v2.4.0", author: "bob", published: "1d ago", url: "https://github.com/acme/cli/releases/tag/v2.4.0" };

var releaseBlocks = [
    { k: "h", t: "Highlights" },
    { k: "li", t: "• Startup is 3 times faster: plugins load on first use." },
    { k: "li", t: "• New --json flag on every list command." },
    { k: "h", t: "Fixes" },
    { k: "li", t: "• The config file is read once, not on every command." }
];

var repoHead = {
    kind: "repo", repo: "acme/cli", title: "acme/cli", owner: "acme", description: "The command line client of the Acme platform",
    meta: "Go · 1 204 stars · 88 forks · pushed 2d ago", issues: 12, pulls: 3, releases: 41,
    topics: ["cli", "go", "platform", "developer-tools"], url: "https://github.com/acme/cli"
};
