#!/usr/bin/env python3
"""编译执行真实的 `_HandleCompositionPunctuation`：标点上屏的文字来自 Server（组字时的逗号、句号）时，TIP 的宿主会话必须丢掉刚刚上屏的组字（#12006）。

逗号句号翻页关掉之后，组字时的 `,` `.` 归 Server 决定：它连同高亮候选一起上屏，回 CommitExactText，TIP 经 WM_AsyncServerCandidateKey 把这段文字作为预取文本交给 `_HandleCompositionPunctuation`。这条路不经过宿主会话，宿主会话还留着整段拼写，「原始按键」样式的行内预编辑画的正是它，于是之后每次输入前面都带着上一次的拼写。测试替身与生产函数的摘取和 test-windows-smart-punctuation-revert.py 共用。
"""
from __future__ import annotations
import importlib.util
import pathlib

HERE = pathlib.Path(__file__).resolve().parent
_spec = importlib.util.spec_from_file_location('smart_punctuation_revert', HERE / 'test-windows-smart-punctuation-revert.py')
harness = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(harness)

TESTS = r'''
int checks = 0, failures = 0;
void check(bool condition, const char *what) {
    ++checks;
    if (!condition) { ++failures; std::fprintf(stderr, "FAIL: %s\n", what); }
}

// 组字中按标点，Server 回的整段上屏文字作为预取文本交进来；宿主会话还在组 hostComposition。
void serverCommit(CMetasequoiaIME &ime, const std::string &hostComposition, UINT code, WCHAR wch,
                  const std::wstring &serverText) {
    ime.composing = true;
    ime._candidateMode = CANDIDATE_INCREMENTAL;
    ime.engine.host.composition = hostComposition;
    ime._HandleCompositionPunctuation(0, nullptr, code, wch, 1, serverText);
}

int main() {
    for (int i = 0; i < 0x5f; ++i) Global::FullWidthCharTable[i] = static_cast<WCHAR>(i == 0 ? 0x3000 : 0xFF00 + i);

    // 1. 首选是英文词时按句号：文档里是 Server 给的整段，宿主会话的组字被丢掉，下一个键从空组字开始。
    {
        CMetasequoiaIME ime;
        serverCommit(ime, "github", VK_OEM_PERIOD, L'.', L"github。");
        check(ime.document == L"github。", "英文首选加句号按 Server 的文字上屏");
        check(ime.engine.host.composition.empty(), "英文首选：宿主会话不再留着 github");
        check(ime.engine.host.cancels == 1, "英文首选：宿主会话的组字丢掉一次");
        check(ime.engine.host.calls == 0, "Server 已经决定了上屏文字，不再让宿主会话自己出标点");
    }
    // 2. 中文首选加逗号（双拼按键 ciui）同样如此。
    {
        CMetasequoiaIME ime;
        serverCommit(ime, "ciui", VK_OEM_COMMA, L',', L"此时，");
        check(ime.document == L"此时，", "中文首选加逗号按 Server 的文字上屏");
        check(ime.engine.host.composition.empty() && ime.engine.host.cancels == 1, "中文首选：宿主会话的组字被丢掉");
    }
    // 3. 写进文档失败时返回错误等重放，宿主会话的组字原样留着。
    {
        CMetasequoiaIME ime;
        ime.failWrites = true;
        ime.composing = true;
        ime._candidateMode = CANDIDATE_INCREMENTAL;
        ime.engine.host.composition = "github";
        const HRESULT hr = ime._HandleCompositionPunctuation(0, nullptr, VK_OEM_PERIOD, L'.', 1, L"github。");
        check(FAILED(hr), "写入失败时报告失败");
        check(ime.engine.host.composition == "github" && ime.engine.host.cancels == 0, "写入失败：宿主会话的组字留着");
    }
    // 4. 没有组字时单独打的标点：宿主会话本来就空闲，不给它发取消（取消会清掉引擎的退格撤销窗口）。
    {
        CMetasequoiaIME ime;
        const bool smartPunctuation = Global::SmartPunctuationEnabled.exchange(false);
        ime._HandleCompositionPunctuation(0, nullptr, VK_OEM_COMMA, L',', 0,
                                          ime._PrefetchPunctuationCommitText(VK_OEM_COMMA, L','));
        Global::SmartPunctuationEnabled.store(smartPunctuation);
        check(ime.document == L"，", "空闲时的逗号照常上屏");
        check(ime.engine.host.cancels == 0, "宿主会话空闲：不发取消");
    }

    std::printf("windows punctuation host session: %d checks, %d failures\n", checks, failures);
    return failures ? 1 : 0;
}
'''


def main() -> int:
    compiler = harness.compiler_path()
    if compiler is None:
        print('skipped: C++ compiler unavailable for Windows punctuation host-session regression')
        return 0
    # 接线：组字时的逗号、句号交给 Server，它回的 CommitExactText 作为预取文本进入 `_HandleCompositionPunctuation`。
    tip = (harness.TSF / 'IME/MetasequoiaIME.cpp').read_text(encoding='utf-8')
    reply = tip.index('else if (receivedData->msg_type == Global::DataFromServerMsgType::CommitExactText)')
    assert 'pIME->_PostAsyncKeyRequest(WM_AsyncPunctuationCommit, code, wch, request.requestId,\n                                       receivedData->candidate_string' in tip[reply:reply + 400]
    assert '_HandleCompositionPunctuation(ec, _pContext, _code, _wch, _requestId, _prefetchedText)' in tip
    return harness.compile_and_run(compiler, harness.harness_source() + TESTS, 'msime-punctuation-host-session-')


if __name__ == '__main__':
    raise SystemExit(main())
