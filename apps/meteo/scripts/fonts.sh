#!/usr/bin/env bash
# Prints a fontconfig file that adds the tablet's Noto Sans to the PC's
# fonts, so that text is measured as on the device. The fonts are copied
# from the tablet once (RM_HOST), into build/fonts.
set -euo pipefail
cd "$(dirname "$0")/.."

fonts="$PWD/build/fonts"
if [ ! -f "$fonts/NotoSans-Regular.ttf" ]; then
    mkdir -p "$fonts"
    scp -q "${RM_HOST:-root@10.11.99.1}:/usr/share/fonts/ttf/noto/NotoSans-*.ttf" "$fonts/" >&2 ||
        echo "Tablet unreachable: rendering with the PC's fonts." >&2
fi
cat > build/fonts.conf <<EOF
<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "fonts.dtd">
<fontconfig>
  <include ignore_missing="yes">/etc/fonts/fonts.conf</include>
  <dir>$fonts</dir>
  <cachedir>$PWD/build/fontcache</cachedir>
</fontconfig>
EOF
echo "$PWD/build/fonts.conf"
