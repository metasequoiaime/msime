#!/usr/bin/env python3
"""从 Cargo.lock 固定的官方 crate 生成 Go 的根数据；只读取归档，不解包或联网。"""

import argparse
import ast
import base64
import hashlib
import json
from pathlib import Path
import tarfile
import tomllib


ROOT = Path(__file__).resolve().parent.parent
VERSION = "1.0.11"
CRATE_SHA256 = "f5f280bbb2b287bc8e7de7e3852945a0ff50d1bbcb5ed42b6c7a568c546df171"
SOURCE_SHA256 = "ca823883bfe1d1225a74d34e7b57c754dc2e2a8dd990fdcba556c0f4f3563e90"
DNS_CONSTRAINT = b"\xa0\x070\x05\x82\x03.tr"


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def require(condition, message):
    if not condition:
        raise ValueError(message)


def generate(archive):
    locked = [p for p in tomllib.loads((ROOT / "Cargo.lock").read_text())["package"] if p["name"] == "webpki-roots"]
    require(len(locked) == 1 and locked[0]["version"] == VERSION and locked[0]["checksum"] == CRATE_SHA256, "Cargo.lock 的根版本变化，需要重新审阅")
    require(sha256(archive.read_bytes()) == CRATE_SHA256, "crate 摘要与锁文件不符")
    with tarfile.open(archive, "r:gz") as package:
        source = package.extractfile(f"webpki-roots-{VERSION}/src/lib.rs").read()
        license_text = package.extractfile(f"webpki-roots-{VERSION}/LICENSE").read()
    require(sha256(source) == SOURCE_SHA256, "固定的根源码变化")
    roots, certificates = [], []
    collecting, pem, fingerprint, anchor = False, [], None, None
    for line in source.decode().splitlines():
        line = line.strip()
        comment = line.removeprefix("*").strip()
        if comment.startswith("SHA256 Fingerprint: "):
            fingerprint = comment.removeprefix("SHA256 Fingerprint: ").replace(":", "")
        elif comment == "-----BEGIN CERTIFICATE-----":
            require(not collecting, "重复 PEM 起点")
            collecting, pem = True, [comment]
        elif comment == "-----END CERTIFICATE-----":
            require(collecting, "缺少 PEM 起点")
            collecting = False
            pem.append(comment)
            der = base64.b64decode("".join(pem[1:-1]), validate=True)
            require(sha256(der) == fingerprint, "PEM 与上游指纹不符")
            certificates.append("\n".join(pem) + "\n")
        elif collecting:
            pem.append(comment)
        elif line == "TrustAnchor {":
            require(anchor is None and fingerprint, "信任锚缺少指纹或重复")
            anchor = {"certificate_sha256": fingerprint}
        elif anchor is not None:
            for field, key in [("subject", "subject_sha256"), ("subject_public_key_info", "spki_sha256")]:
                prefix = f"{field}: Der::from_slice("
                if line.startswith(prefix):
                    raw = ast.literal_eval(line.removeprefix(prefix).removesuffix("),"))
                    require(isinstance(raw, bytes), "上游字段不是字节串")
                    anchor[key] = sha256(raw)
            if line == "name_constraints: None":
                anchor["name_constraints_der"] = ""
            elif line.startswith("name_constraints: Some(Der::from_slice("):
                raw = ast.literal_eval(line.removeprefix("name_constraints: Some(Der::from_slice(").removesuffix("))"))
                require(raw == DNS_CONSTRAINT, "出现未经审阅的新名称约束")
                anchor["name_constraints_der"] = raw.hex()
            elif line == "},":
                require(set(anchor) == {"certificate_sha256", "subject_sha256", "spki_sha256", "name_constraints_der"}, "信任锚字段不完整")
                roots.append(anchor)
                anchor, fingerprint = None, None
    require(not collecting and anchor is None and len(roots) == len(certificates) == 118, "证书和信任锚数量不符")
    require(len({r["certificate_sha256"] for r in roots}) == len(roots), "重复信任锚")
    require(sum(bool(r["name_constraints_der"]) for r in roots) == 1, "附加约束数量变化")
    bundle = "\n".join(certificates).encode()
    manifest = {
        "format_version": 1,
        "source": f"https://static.crates.io/crates/webpki-roots/webpki-roots-{VERSION}.crate",
        "crate_sha256": CRATE_SHA256,
        "source_sha256": SOURCE_SHA256,
        "bundle_sha256": sha256(bundle),
        "license_sha256": sha256(license_text),
        "roots": roots,
    }
    return {"mozilla.pem": bundle, "anchors.json": (json.dumps(manifest, indent=2) + "\n").encode(), "LICENSE": license_text}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--crate-archive", type=Path, required=True)
    parser.add_argument("--write", action="store_true", help="写入快照；默认只校验")
    args = parser.parse_args()
    destination = ROOT / "core/netx/roots"
    for name, data in generate(args.crate_archive).items():
        output = destination / name
        if args.write:
            destination.mkdir(parents=True, exist_ok=True)
            output.write_bytes(data)
        else:
            require(output.read_bytes() == data, f"根快照不一致：{name}")
    print("118 个固定信任锚、1 个附加名称约束及原许可证一致")


if __name__ == "__main__":
    main()
