#!/usr/bin/env python3
"""使用独立 Rust matcher 记录合成代理向量；无网络请求，不读取实际代理环境。"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tomllib


ROOT = Path(__file__).resolve().parents[2]


def cases():
    records = []

    def add(name, *, all="http://all.synthetic:8000", http="", https="", no="", target="https://public.synthetic/v1", environment=None):
        row = {"id": name, "mode": "env" if environment is not None else "builder", "all": all, "http": http, "https": https, "no_proxy": no, "target": target}
        if environment is not None:
            row["environment"] = environment
        records.append(row)

    proxies = ["", "proxy.synthetic", "proxy.synthetic:7890", "http://proxy.synthetic:7890", "https://proxy.synthetic:7890", "HTTP://proxy.synthetic:7890", "http://proxy.synthetic:0", "http://proxy.synthetic:65536", "http://proxy.synthetic:abc", "http://proxy.synthetic/path?ignored=1", "http://proxy.synthetic/#fragment", "http://proxy.synthetic\\path", "http://user:synthetic-pass@proxy.synthetic:7890", "http://user@proxy.synthetic:7890", "http://synthetic%20user:p%40ss@proxy.synthetic:7890", "http://%FF:synthetic@proxy.synthetic:7890", "http://user:synthetic@one@proxy.synthetic:7890", "socks4://proxy.synthetic:7890", "socks4a://proxy.synthetic:7890", "socks5://proxy.synthetic:7890", "socks5h://proxy.synthetic:7890", "ftp://proxy.synthetic:7890", "http://[2001:db8::1]:7890", "[2001:db8::1]:7890", " http://proxy.synthetic:7890 ", "http://代理.synthetic:7890", "http://proxy.synthetic:7890\n", "http://proxy.synthetic:7890\x00", "http://", ":7890"]
    for slot in ["all", "http", "https"]:
        for index, proxy in enumerate(proxies):
            for scheme in ["http", "https"]:
                add(f"proxy-{slot}-{index}-{scheme}", **{slot: proxy}, target=f"{scheme}://public.synthetic/v1")
    exclusions = ["", "*", "public.synthetic", ".public.synthetic", "*.public.synthetic", "PUBLIC.SYNTHETIC", "public.synthetic:443", "public.synthetic:80", "192.0.2.1", "192.0.2.0/24", "192.0.2.1:443", "2001:db8::1", "[2001:db8::1]", "2001:db8::/32", "::ffff:192.0.2.0/120", " , public.synthetic , 192.0.2.0/24 , ", "<local>"]
    targets = ["https://public.synthetic/v1", "https://sub.public.synthetic/v1", "https://notpublic.synthetic/v1", "https://PUBLIC.SYNTHETIC/v1", "https://192.0.2.1/v1", "https://192.0.3.1/v1", "https://[2001:db8::1]/v1", "https://[2002:db8::1]/v1", "https://[::ffff:192.0.2.1]/v1", "https://localhost/v1"]
    for i, exclusion in enumerate(exclusions):
        for j, target in enumerate(targets):
            add(f"no-proxy-{i}-{j}", no=exclusion, target=target)
    environment_cases = [
        {},
        {"ALL_PROXY": "http://upper-all.synthetic:8000", "all_proxy": "http://lower-all.synthetic:8001"},
        {"ALL_PROXY": "", "all_proxy": "http://lower-all.synthetic:8001"},
        {"all_proxy": "http://lower-all.synthetic:8001"},
        {"HTTP_PROXY": "http://upper-http.synthetic:8002", "http_proxy": "http://lower-http.synthetic:8003", "ALL_PROXY": "http://all.synthetic:8000"},
        {"HTTP_PROXY": "", "http_proxy": "http://lower-http.synthetic:8003", "ALL_PROXY": "http://all.synthetic:8000"},
        {"HTTPS_PROXY": "http://upper-https.synthetic:8004", "https_proxy": "http://lower-https.synthetic:8005", "ALL_PROXY": "http://all.synthetic:8000"},
        {"HTTPS_PROXY": "", "https_proxy": "http://lower-https.synthetic:8005", "ALL_PROXY": "http://all.synthetic:8000"},
        {"ALL_PROXY": "http://all.synthetic:8000", "NO_PROXY": "", "no_proxy": "public.synthetic"},
        {"ALL_PROXY": "http://all.synthetic:8000", "NO_PROXY": "public.synthetic", "no_proxy": "other.synthetic"},
    ]
    for i, environment in enumerate(environment_cases):
        for cgi in [None, "", "GET"]:
            for scheme in ["http", "https"]:
                env = dict(environment)
                if cgi is not None:
                    env["REQUEST_METHOD"] = cgi
                add(f"env-{i}-{cgi!r}-{scheme}", environment=env, target=f"{scheme}://public.synthetic/v1")
    return records


def record(oracle, library):
    locked = [p for p in tomllib.loads((ROOT / "Cargo.lock").read_text())["package"] if p["name"] == "hyper-util"]
    if len(locked) != 1 or locked[0]["version"] != "0.1.20":
        raise ValueError("hyper-util 版本变化，需要重新审阅")
    rows = cases()
    for row in rows:
        result = subprocess.run([str(oracle)], input=json.dumps(row), env={"PATH": os.defpath, **row.get("environment", {})}, capture_output=True, text=True, check=True, timeout=5)
        answer = json.loads(result.stdout)
        if set(answer) != {"proxy", "basic_auth", "host", "port"} or result.stderr:
            raise ValueError(f"意外的 Rust 输出：{row['id']}")
        row.update(answer)
    return {
        "format_version": 1,
        "scope": "hyper-util matcher, before product local/plaintext bypass and reqwest connector",
        "dependency": locked[0],
        "recorder_source_sha256": hashlib.sha256(Path(__file__).with_name("proxy_matcher.rs").read_bytes()).hexdigest(),
        "oracle_sha256": hashlib.sha256(oracle.read_bytes()).hexdigest(),
        "hyper_util_rlib_sha256": hashlib.sha256(library.read_bytes()).hexdigest(),
        "cases": rows,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--oracle", type=Path, required=True)
    parser.add_argument("--hyper-util-rlib", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    data = record(args.oracle.resolve(), args.hyper_util_rlib.resolve())
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n")
    print(f"记录 {len(data['cases'])} 个原 Rust matcher 合成向量")


if __name__ == "__main__":
    main()
