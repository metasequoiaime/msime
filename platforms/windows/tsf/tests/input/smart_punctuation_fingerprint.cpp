#include "SmartPunctuationFingerprint.h"
#include <cassert>
#include <initializer_list>

int main()
{
    using Global::SmartPunctuationFingerprintMatches;

    // "你，" armed after 你; the same two characters read back.
    assert(SmartPunctuationFingerprintMatches(2, L'你', L'你'));

    // The caret was moved onto an identical punctuation elsewhere: the
    // punctuation still matches, the character before it does not.
    assert(!SmartPunctuationFingerprintMatches(2, L'好', L'你'));

    // Only the punctuation exists, so it is at the very start of the document
    // and cannot be the one that armed after a character.
    assert(!SmartPunctuationFingerprintMatches(1, L'，', L'你'));

    // A text store that exposes no text (terminals, proxy stores) offers no
    // evidence; refusing would disable the feature there outright.
    assert(SmartPunctuationFingerprintMatches(0, L'\0', L'你'));

    // Nothing recorded at commit time - the punctuation opened the document.
    assert(SmartPunctuationFingerprintMatches(2, L'x', 0));
    assert(SmartPunctuationFingerprintMatches(1, L'\0', 0));
    assert(SmartPunctuationFingerprintMatches(0, L'\0', 0));

    // ASCII and non-BMP-adjacent characters take the same path.
    assert(SmartPunctuationFingerprintMatches(2, L'a', L'a'));
    assert(!SmartPunctuationFingerprintMatches(2, L'a', L'b'));

    // 分句、句末标点转换后补空格，括号和引号不补。
    for (const wchar_t ascii : {L',', L'.', L'!', L'?', L';', L':'})
    {
        assert(Global::SmartPunctuationSpaceTrailsSpace(ascii));
    }
    for (const wchar_t ascii : {L'(', L')', L'[', L']', L'<', L'>', L'"', L'\'', L'\\', L'/'})
    {
        assert(!Global::SmartPunctuationSpaceTrailsSpace(ascii));
    }

    // 反悔时读回「你, 」：指纹、标点和空格都对。
    using Global::SmartPunctuationTrailingSpaceMatches;
    const wchar_t armed[] = {L'你', L',', L' '};
    assert(SmartPunctuationTrailingSpaceMatches(3, armed, L',', L'你'));
    // 指纹不对：光标挪到了别处一模一样的「, 」后面。
    const wchar_t elsewhere[] = {L'好', L',', L' '};
    assert(!SmartPunctuationTrailingSpaceMatches(3, elsewhere, L',', L'你'));
    // 空格被删掉了，或者空格前不是那个标点。
    const wchar_t spaceGone[] = {L'x', L'你', L','};
    assert(!SmartPunctuationTrailingSpaceMatches(3, spaceGone, L',', L'你'));
    const wchar_t markGone[] = {L'你', L'x', L' '};
    assert(!SmartPunctuationTrailingSpaceMatches(3, markGone, L',', L'你'));
    // 文档从「, 」开始：没有指纹可比，和单字时一样按不吻合算；没记指纹时算吻合。
    const wchar_t start[] = {L',', L' '};
    assert(!SmartPunctuationTrailingSpaceMatches(2, start, L',', L'你'));
    assert(SmartPunctuationTrailingSpaceMatches(2, start, L',', 0));
    // 读不回文本的存储照旧算吻合；只读回一个字不可能是「标点加空格」。
    assert(SmartPunctuationTrailingSpaceMatches(0, armed, L',', L'你'));
    assert(!SmartPunctuationTrailingSpaceMatches(1, armed + 2, L',', L'你'));
}
