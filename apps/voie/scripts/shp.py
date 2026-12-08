"""Minimal reader for the ESRI shapefiles Natural Earth publishes.

Only what the data preparation needs: polygon and polyline geometry from
the .shp file and the attribute table from the .dbf file. Run Python with
-I when reading downloaded files.
"""

import struct

POLYLINE = 3
POLYGON = 5


def read_shapes(path):
    """Returns one list of parts per record; a part is a list of (x, y)."""
    with open(path, "rb") as f:
        data = f.read()
    pos = 100
    shapes = []
    while pos < len(data):
        _, words = struct.unpack(">ii", data[pos:pos + 8])
        content = data[pos + 8:pos + 8 + 2 * words]
        pos += 8 + 2 * words
        kind = struct.unpack("<i", content[:4])[0]
        if kind == 0:
            shapes.append([])
            continue
        if kind not in (POLYLINE, POLYGON):
            raise ValueError(f"unsupported shape type {kind} in {path}")
        nparts, npoints = struct.unpack("<ii", content[36:44])
        parts = list(struct.unpack(f"<{nparts}i", content[44:44 + 4 * nparts]))
        off = 44 + 4 * nparts
        coords = struct.unpack(f"<{2 * npoints}d", content[off:off + 16 * npoints])
        points = list(zip(coords[0::2], coords[1::2]))
        bounds = parts + [npoints]
        shapes.append([points[bounds[i]:bounds[i + 1]] for i in range(nparts)])
    return shapes


def read_records(path, encoding="utf-8"):
    """Returns the attribute table as a list of dicts of stripped strings."""
    with open(path, "rb") as f:
        data = f.read()
    count, header_len, record_len = struct.unpack("<IHH", data[4:12])
    fields = []
    pos = 32
    while data[pos] != 0x0D:
        name = data[pos:pos + 11].split(b"\0")[0].decode("ascii")
        fields.append((name, data[pos + 16]))
        pos += 32
    records = []
    for i in range(count):
        rec = data[header_len + i * record_len:header_len + (i + 1) * record_len]
        if rec[:1] == b"*":
            continue
        row = {}
        off = 1
        for name, length in fields:
            row[name] = rec[off:off + length].decode(encoding, "replace").strip("\x00 ")
            off += length
        records.append(row)
    return records
