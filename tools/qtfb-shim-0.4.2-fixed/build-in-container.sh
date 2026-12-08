set -e
apt-get update -qq >/dev/null && apt-get install -y -qq --no-install-recommends g++-arm-linux-gnueabihf >/dev/null
cd /src/shim
SRC="src/shim.cpp src/connection.cpp src/input-shim.cpp src/fb-shim.cpp src/fileident.cpp src/qtfb-client/qtfb-client.cpp"
F="-O2 -fPIC -shared -std=c++17 -march=armv7-a -mfpu=neon -mfloat-abi=hard -pthread"
arm-linux-gnueabihf-g++ $F -D_32BITFIXEDINFO $SRC -o /out/qtfb-shim-32bit.so
arm-linux-gnueabihf-objdump -T /out/qtfb-shim-32bit.so | grep -o -E "GLIBC(XX)?_[0-9.]+" | sort -V -u | tail -4
arm-linux-gnueabihf-objdump -p /out/qtfb-shim-32bit.so | grep NEEDED
