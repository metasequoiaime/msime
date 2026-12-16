#!/usr/bin/env python3
"""统计随包句子模型对原始粤语词面的汉字覆盖率。"""
import argparse
import hashlib
import json
import sqlite3
import struct
from contextlib import closing
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MOST_WEIGHTED_SURFACES = 5000


def verify(path, artifact):
    data = path.read_bytes()
    if len(data) != artifact['size'] or hashlib.sha256(data).hexdigest() != artifact['sha256']:
        raise ValueError(f'{path.name} 与资源锁不符')


def han(character):
    codepoint = ord(character)
    return (0x3400 <= codepoint <= 0x4DBF or 0x4E00 <= codepoint <= 0x9FFF
            or 0xF900 <= codepoint <= 0xFAFF or 0x20000 <= codepoint <= 0x323AF)


def vocabulary(path):
    with path.open('rb') as model:
        size, = struct.unpack('<Q', model.read(8))
        header = json.loads(model.read(size))
    # chinese-ime-lm 只把单字符词元加入字符索引，其余用于特殊标记。
    return {token for token in json.loads(header['__metadata__']['vocab']) if len(token) == 1}


def evaluate(directory):
    dictionary_lock = json.loads((ROOT / 'resources/language-dictionaries.lock.json').read_text())
    artifact = next(item for item in dictionary_lock['artifacts'] if item['name'] == 'msime-cantonese.db')
    dictionary = directory / artifact['name']
    verify(dictionary, artifact)
    with closing(sqlite3.connect(dictionary.resolve().as_uri() + '?mode=ro', uri=True)) as database:
        surfaces = [text for text, in database.execute(
            'SELECT text FROM entries GROUP BY text ORDER BY MAX(weight) DESC, text ASC')]
    characters = {character for text in surfaces for character in text if han(character)}
    result = {'dictionary_sha256': artifact['sha256'], 'han_types': len(characters),
              'surface_types': len(surfaces),
              'most_weighted_surface_types': min(MOST_WEIGHTED_SURFACES, len(surfaces)), 'models': {}}
    model_lock = json.loads((ROOT / 'resources/neural-model.lock.json').read_text())
    for model in model_lock['models']:
        path = directory / model['file']
        verify(path, model)
        missing = characters - vocabulary(path)
        unknown_by_surface = [any(character in missing for character in text) for text in surfaces]
        result['models'][model['preset']] = {
            'sha256': model['sha256'],
            'unknown_han_types': len(missing),
            'surfaces_with_unknown_han': sum(unknown_by_surface),
            'most_weighted_surfaces_with_unknown_han': sum(unknown_by_surface[:MOST_WEIGHTED_SURFACES]),
        }
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('directory', type=Path, help='词库和两个模型文件所在的目录')
    args = parser.parse_args()
    print(json.dumps(evaluate(args.directory), ensure_ascii=False, indent=2))


if __name__ == '__main__':
    main()
