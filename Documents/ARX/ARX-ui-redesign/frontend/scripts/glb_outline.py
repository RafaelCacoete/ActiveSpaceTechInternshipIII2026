#!/usr/bin/env python3
"""Prints the rocket's side outline as an SVG path, for pages/v2/rocketOutline.ts.

Run it when public/models/rocket.glb changes:
    python3 frontend/scripts/glb_outline.py frontend/public/models/rocket.glb

The path is drawn nose right on the console's diagram: x0 20, width 1060, axis y 120.
"""
import json
import struct
import sys

import numpy as np
from PIL import Image, ImageDraw

X0, WIDTH, AXIS = 20, 1060, 120
RASTER = 2400


def accessor(gltf, binary, index):
    a = gltf["accessors"][index]
    view = gltf["bufferViews"][a["bufferView"]]
    offset = view.get("byteOffset", 0) + a.get("byteOffset", 0)
    size = {"SCALAR": 1, "VEC3": 3}[a["type"]]
    kind = {5126: "f4", 5123: "u2", 5125: "u4"}[a["componentType"]]
    return np.frombuffer(binary, dtype=kind, count=a["count"] * size, offset=offset).reshape(-1, size)


def main(path):
    raw = open(path, "rb").read()
    length = struct.unpack("<I", raw[12:16])[0]
    gltf = json.loads(raw[20:20 + length])
    binary = raw[20 + length + 8:]

    points, faces, base = [], [], 0
    for mesh in gltf["meshes"]:
        for prim in mesh["primitives"]:
            v = accessor(gltf, binary, prim["attributes"]["POSITION"])
            points.append(v)
            faces.append(accessor(gltf, binary, prim["indices"]).ravel() + base)
            base += len(v)
    points = np.vstack(points)
    faces = np.hstack(faces).reshape(-1, 3)

    scale = RASTER / (points[:, 1].max() - points[:, 1].min())
    height = int((points[:, 0].max() - points[:, 0].min()) * scale) + 8
    image = Image.new("L", (RASTER + 8, height), 0)
    draw = ImageDraw.Draw(image)
    xs = (points[:, 1] - points[:, 1].min()) * scale + 4
    ys = (points[:, 0] - points[:, 0].min()) * scale + 4
    for face in faces:
        draw.polygon([(xs[k], ys[k]) for k in face], fill=255)
    filled = np.array(image) > 0

    top, bottom = [], []
    for x in range(0, RASTER + 8, 4):
        rows = np.where(filled[:, x])[0]
        if len(rows):
            top.append((x, int(rows[0])))
            bottom.append((x, int(rows[-1])))

    k = WIDTH / RASTER
    outline = [(X0 + a * k, AXIS + (b - height / 2) * k) for a, b in top + bottom[::-1]]
    kept = [outline[0]]
    for i in range(1, len(outline) - 1):
        a, b, c = kept[-1], outline[i], outline[i + 1]
        if abs((b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0])) > 0.25:
            kept.append(b)
    kept.append(outline[-1])
    print("M" + " L".join(f"{x:.1f} {y:.1f}" for x, y in kept) + " Z")


if __name__ == "__main__":
    main(sys.argv[1])
