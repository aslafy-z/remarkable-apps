// Loads a QML JavaScript library of ui/ into Node, for the bulk checks
// that would be slow under qmltestrunner (tools/validate.js). The source
// runs inside a function, so that its top-level names are locals: as
// globals of a vm context they would be several times slower.
"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");

function load(name, imports) {
    const src = fs.readFileSync(path.join(__dirname, "..", "ui", name), "utf8")
        .replace(/^\.pragma library\s*$/m, "")
        .replace(/^\.import .*$/mg, "");
    const names = new Set();
    for (const m of src.matchAll(/^(?:function\s+([A-Za-z_$][\w$]*)|var\s+([A-Za-z_$][\w$]*))/mg))
        names.add(m[1] || m[2]);
    const body = `(function (${Object.keys(imports || {}).join(", ")}) {\n${src}\n` +
        `return { ${[...names].join(", ")} };\n})`;
    const fn = vm.runInThisContext(body, { filename: name });
    return fn(...Object.values(imports || {}));
}

module.exports = { load };
