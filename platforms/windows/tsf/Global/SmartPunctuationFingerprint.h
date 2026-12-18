#pragma once

namespace Global
{
// Does the document still look the way it did when the smart-punctuation
// rewrite was armed?
//
// Arming records the character that sat immediately before the punctuation.
// Before rewriting, the two characters left of the caret are read back: the
// punctuation itself, and before it the one compared here. Checking only that
// the caret is preceded by the expected punctuation is not enough, because the
// same punctuation usually appears more than once - a click onto an earlier
// one in the same window keeps the focus session and the foreground window, so
// nothing else in the armed state notices, and the rewrite lands on the wrong
// character.
//
// `readCount` is how many characters came back and `firstChar` is the earlier
// of the two. Both undecidable cases read as a match rather than a mismatch:
//
//   readCount == 0  a shallow text store (terminals, some Electron hosts)
//                   accepts the shift and returns nothing. There is no
//                   evidence either way, and refusing here would disable the
//                   feature in those hosts entirely.
//   beforeChar == 0 nothing was recorded at commit time, usually because the
//                   punctuation opened the document.
//
// readCount == 1 is a real mismatch: only the punctuation exists, so it is at
// the very start of the document, which is not where it was armed.
constexpr bool SmartPunctuationFingerprintMatches(int readCount, wchar_t firstChar, wchar_t beforeChar)
{
    if (beforeChar == 0 || readCount == 0)
    {
        return true;
    }
    if (readCount == 1)
    {
        return false;
    }
    return firstChar == beforeChar;
}

// 空格转换在分句、句末标点（, . ! ? ; :）后补一个空格，与共享层
// `space_convert_trails_space` 同一张表；括号、引号和顿号键后面不补。
constexpr bool SmartPunctuationSpaceTrailsSpace(wchar_t ascii)
{
    return ascii == L',' || ascii == L'.' || ascii == L'!' || ascii == L'?' || ascii == L';' || ascii == L':';
}

// 转换补了空格之后再反悔：光标前读回的应当是「指纹字、ASCII 标点、空格」。`chars`
// 是读回的 `readCount`（至多 3）个字，从早到晚。读回 0 个字（终端这类不暴露文本的
// 存储）和上面一样算吻合；读回了就必须是那个标点加空格，指纹按去掉空格后的两个字判。
constexpr bool SmartPunctuationTrailingSpaceMatches(int readCount, const wchar_t *chars, wchar_t ascii,
                                                    wchar_t beforeChar)
{
    if (readCount == 0)
    {
        return true;
    }
    if (readCount < 2 || chars[readCount - 1] != L' ' || chars[readCount - 2] != ascii)
    {
        return false;
    }
    return SmartPunctuationFingerprintMatches(readCount - 1, chars[0], beforeChar);
}
} // namespace Global
