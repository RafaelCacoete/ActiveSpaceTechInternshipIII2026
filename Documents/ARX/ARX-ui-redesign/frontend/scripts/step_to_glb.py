#!/usr/bin/env python3
"""Tessellate the rocket's STEP file into the GLB that Rocket3DPanel draws.

    python3 -m venv /tmp/occt && /tmp/occt/bin/pip install cadquery-ocp numpy
    /tmp/occt/bin/python frontend/scripts/step_to_glb.py docs/NEW.step

The output is in metres with the long axis on y, nose towards +y, which is what
utils/attitude.ts expects. The STEP's long axis must be its x. Each CAD face gets
its own vertices, so the fin edges stay sharp, and normals come from the surfaces.
"""

import argparse
import json
import struct

import numpy as np
from OCP.BRep import BRep_Tool
from OCP.BRepGProp import BRepGProp_Face
from OCP.BRepMesh import BRepMesh_IncrementalMesh
from OCP.gp import gp_Pnt, gp_Vec
from OCP.IFSelect import IFSelect_RetDone
from OCP.STEPControl import STEPControl_Reader
from OCP.TopAbs import TopAbs_FACE, TopAbs_REVERSED
from OCP.TopExp import TopExp_Explorer
from OCP.TopLoc import TopLoc_Location
from OCP.TopoDS import TopoDS

# Dark, because the panel's lights are bright enough to wash out anything paler.
BASE_COLOR = [0.13, 0.13, 0.125, 1]


def tessellate(path, linear_mm, angular_rad):
    """Returns positions and normals (mm, unit) and triangles, over all faces."""
    reader = STEPControl_Reader()
    if reader.ReadFile(path) != IFSelect_RetDone:
        raise SystemExit(f"cannot read {path}")
    reader.TransferRoots()
    shape = reader.OneShape()
    BRepMesh_IncrementalMesh(shape, linear_mm, False, angular_rad, True)

    positions, normals, triangles, base = [], [], [], 0
    faces = TopExp_Explorer(shape, TopAbs_FACE)
    while faces.More():
        face = TopoDS.Face_s(faces.Current())
        faces.Next()
        location = TopLoc_Location()
        mesh = BRep_Tool.Triangulation_s(face, location)
        surface = BRepGProp_Face(face)

        pts, nor = [], []
        for i in range(1, mesh.NbNodes() + 1):
            node = mesh.Node(i).Transformed(location.Transformation())
            uv = mesh.UVNode(i)
            on_surface, normal = gp_Pnt(), gp_Vec()
            surface.Normal(uv.X(), uv.Y(), on_surface, normal)
            pts.append([node.X(), node.Y(), node.Z()])
            nor.append([normal.X(), normal.Y(), normal.Z()])
        pts, nor = np.array(pts), np.array(nor)

        reverse = face.Orientation() == TopAbs_REVERSED
        tris = []
        for i in range(1, mesh.NbTriangles() + 1):
            a, b, c = mesh.Triangle(i).Get()
            tris.append((a - 1, c - 1, b - 1) if reverse else (a - 1, b - 1, c - 1))
        tris = np.array(tris)

        length = np.linalg.norm(nor, axis=1, keepdims=True)
        degenerate = length[:, 0] < 1e-12
        nor = np.where(degenerate[:, None], 0, nor / np.maximum(length, 1e-12))
        # The nose tip is a pole with no surface normal: average its neighbours'.
        for k in np.where(degenerate)[0]:
            around = nor[tris[(tris == k).any(1)].ravel()].mean(0)
            nor[k] = around / np.linalg.norm(around)

        positions.append(pts)
        normals.append(nor)
        triangles.append(tris + base)
        base += len(pts)

    return np.vstack(positions), np.vstack(normals), np.vstack(triangles)


def nose_up(positions, normals):
    """Rotates about z (never mirrors) so that tail -> nose points along +y."""
    lo, hi = positions.min(0), positions.max(0)
    if np.argmax(hi - lo) != 0:
        raise SystemExit(f"expected the long axis on x, extents are {hi - lo}")

    radius = np.hypot(positions[:, 1], positions[:, 2])
    at = lambda x: radius[np.abs(positions[:, 0] - x) < 1e-3].max()
    if at(lo[0]) < at(hi[0]):
        turn = lambda a: np.stack([a[:, 1], -a[:, 0], a[:, 2]], 1)
    else:
        turn = lambda a: np.stack([-a[:, 1], a[:, 0], a[:, 2]], 1)
    return turn(positions), turn(normals)


def write_glb(path, positions, normals, triangles, source):
    if triangles.max() >= 65536:
        raise SystemExit("too many vertices for 16-bit indices: tessellate coarser")
    pos = positions.astype("<f4")
    indices = triangles.astype("<u2").ravel().tobytes()
    indices += b"\0" * (-len(indices) % 4)
    pos_bytes, nor_bytes = pos.tobytes(), normals.astype("<f4").tobytes()
    blob = indices + pos_bytes + nor_bytes

    gltf = {
        "asset": {"version": "2.0", "generator": f"step_to_glb.py, {source}"},
        "scene": 0,
        "scenes": [{"nodes": [0]}],
        "nodes": [{"mesh": 0, "name": "rocket"}],
        "meshes": [
            {
                "name": "rocket",
                "primitives": [
                    {
                        "attributes": {"POSITION": 1, "NORMAL": 2},
                        "indices": 0,
                        "material": 0,
                    }
                ],
            }
        ],
        "materials": [
            {
                "name": "body",
                "pbrMetallicRoughness": {
                    "baseColorFactor": BASE_COLOR,
                    "metallicFactor": 0,
                    "roughnessFactor": 0.6,
                },
            }
        ],
        "buffers": [{"byteLength": len(blob)}],
        "bufferViews": [
            {
                "buffer": 0,
                "byteOffset": 0,
                "byteLength": triangles.size * 2,
                "target": 34963,
            },
            {
                "buffer": 0,
                "byteOffset": len(indices),
                "byteLength": len(pos_bytes),
                "target": 34962,
            },
            {
                "buffer": 0,
                "byteOffset": len(indices) + len(pos_bytes),
                "byteLength": len(nor_bytes),
                "target": 34962,
            },
        ],
        "accessors": [
            {
                "bufferView": 0,
                "componentType": 5123,
                "count": int(triangles.size),
                "type": "SCALAR",
            },
            {
                "bufferView": 1,
                "componentType": 5126,
                "count": len(pos),
                "type": "VEC3",
                "min": pos.min(0).tolist(),
                "max": pos.max(0).tolist(),
            },
            {
                "bufferView": 2,
                "componentType": 5126,
                "count": len(pos),
                "type": "VEC3",
            },
        ],
    }
    header = json.dumps(gltf, separators=(",", ":")).encode()
    header += b" " * (-len(header) % 4)
    with open(path, "wb") as f:
        f.write(struct.pack("<III", 0x46546C67, 2, 28 + len(header) + len(blob)))
        f.write(struct.pack("<II", len(header), 0x4E4F534A) + header)
        f.write(struct.pack("<II", len(blob), 0x004E4942) + blob)


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("step")
    parser.add_argument("--out", default="frontend/public/models/rocket.glb")
    parser.add_argument("--linear-mm", type=float, default=2)
    parser.add_argument("--angular-rad", type=float, default=0.2)
    args = parser.parse_args()

    positions, normals, triangles = tessellate(
        args.step, args.linear_mm, args.angular_rad
    )
    positions, normals = nose_up(positions, normals)
    write_glb(args.out, positions / 1000, normals, triangles, args.step)

    size = positions.max(0) - positions.min(0)
    print(f"{args.out}: {len(triangles)} triangles, {size} mm")


if __name__ == "__main__":
    main()
