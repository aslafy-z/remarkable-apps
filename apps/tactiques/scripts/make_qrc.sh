#!/usr/bin/env bash
# Writes application.qrc from the files in ui/ and data/.
set -euo pipefail
cd "$(dirname "$0")/.."
{
    echo "<RCC>"
    echo "    <qresource>"
    for f in ui/*.qml ui/*.js data/*.txt; do
        echo "        <file>$f</file>"
    done
    echo "    </qresource>"
    echo "</RCC>"
} > application.qrc
