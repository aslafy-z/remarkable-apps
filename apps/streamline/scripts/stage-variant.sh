#!/usr/bin/env bash
# Assembles the sources of a UI variant in build/stage-<variant>: the shared
# JavaScript of ui/, the shared components named in the variant's `shared`
# file, the variant's own files, and the resource list. Prints the staging
# directory.
set -euo pipefail
cd "$(dirname "$0")/.."

variant="${1:?usage: stage-variant.sh <variant>}"
src="variants/$variant/ui"
if [ ! -f "$src/Main.qml" ]; then
    echo "no variant in $src" >&2
    exit 1
fi

stage="build/stage-$variant"
rm -rf "$stage"
mkdir -p "$stage/ui"
cp ui/*.js "$stage/ui/"
if [ -f "variants/$variant/shared" ]; then
    while read -r name; do
        [ -n "$name" ] && cp "ui/$name" "$stage/ui/"
    done < "variants/$variant/shared"
fi
cp "$src"/* "$stage/ui/"
{
    echo '<RCC>'
    echo '    <qresource>'
    for file in "$stage"/ui/*; do
        echo "        <file>ui/$(basename "$file")</file>"
    done
    echo '    </qresource>'
    echo '</RCC>'
} > "$stage/application.qrc"
realpath "$stage"
