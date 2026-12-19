"""跨平台串行执行仓库契约检查中的 Cargo 导出器。"""

from contextlib import contextmanager
import errno
import os
from pathlib import Path
import subprocess
import tempfile
import time


# 冷 runner 上第一个用到 Cargo 的检查要先装固定工具链、下载依赖再编译整个 crate；作业本身 10 分钟封顶。
BUILD_TIMEOUT = 420
CHECK_TIMEOUT = 60


@contextmanager
def contract_cargo_lock(path=None):
    lock_path = Path(path) if path is not None else Path(tempfile.gettempdir()) / "msime-contract-cargo.lock"
    with lock_path.open("a+b") as lock:
        if os.name == "nt":
            import msvcrt

            # Windows 可锁定文件末尾以外的区域，空锁文件无需并发写入初始化字节。
            lock.seek(0)
            while True:
                try:
                    msvcrt.locking(lock.fileno(), msvcrt.LK_NBLCK, 1)
                    break
                except OSError as error:
                    if error.errno != errno.EACCES:
                        raise
                    time.sleep(0.05)
        else:
            import fcntl

            fcntl.flock(lock.fileno(), fcntl.LOCK_EX)
        try:
            yield
        finally:
            if os.name == "nt":
                lock.seek(0)
                msvcrt.locking(lock.fileno(), msvcrt.LK_UNLCK, 1)
            else:
                fcntl.flock(lock.fileno(), fcntl.LOCK_UN)


def run_contract_example(cargo, root, package, example):
    """编译并以 ``--check`` 运行一个 Cargo 导出器；编译和检查各有时限，编译慢不会被当成检查失败。"""
    target = ["--quiet", "--locked", "-p", package, "--example", example]
    with contract_cargo_lock():
        subprocess.run([cargo, "build", *target], cwd=root, check=True, timeout=BUILD_TIMEOUT)
        subprocess.run([cargo, "run", *target, "--", "--check"], cwd=root, check=True, timeout=CHECK_TIMEOUT)
