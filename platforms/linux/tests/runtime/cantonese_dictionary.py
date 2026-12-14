#!/usr/bin/env python3
"""为 Linux 宿主测试创建只含合成词条的粤拼词库。"""

import sqlite3
import sys
from contextlib import closing
from pathlib import Path


if __name__ == "__main__":
    path = Path(sys.argv[1]) / "msime-cantonese.db"
    with closing(sqlite3.connect(path)) as connection:
        connection.executescript("""
            CREATE TABLE metadata(name TEXT PRIMARY KEY, value TEXT NOT NULL) WITHOUT ROWID;
            CREATE TABLE syllables(syllable TEXT PRIMARY KEY) WITHOUT ROWID;
            CREATE TABLE entries(key TEXT NOT NULL, text TEXT NOT NULL, weight INTEGER NOT NULL,
                                 PRIMARY KEY(key, text)) WITHOUT ROWID;
            CREATE INDEX entries_by_key_weight ON entries(key, weight DESC);
            INSERT INTO metadata VALUES ('format_version', '1');
            INSERT INTO syllables VALUES ('nei'), ('hou'), ('hoi');
            INSERT INTO entries VALUES ('nei hou', '你好', 900), ('nei hoi', '你開', 300),
                                       ('nei', '你', 500);
        """)
