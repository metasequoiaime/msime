# Agent Note: 微软双拼分号键参与 Emoji 与颜文字混输

Status: implemented

## Problem

普通组字把微软双拼的 `;` 当作 `ing` 韵母键，`j;gk` 能拼出「警告」。`local::emoji::query_mixed` 在归一化前只收字母和 `'`，因此同一组字的 Emoji 和颜文字混输查询直接返回空表，根本到不了 `jinggao` 的资源编码。符号混输的同类入口由 [符号候选笔记](../feature/2026-10-13-symbol-candidates.md) 归属，这里只修 Emoji 和颜文字共用的查询。

E、M 本地模式有同样的缺口，而且多一层：输入状态机也只收字母和 `'`，`Ej` 之后按 `;` 会先把 `Ej` 上屏，再把分号交还宿主，微软双拼用户在这两个模式里打不出任何 ing 音节。

## Decision

`query_mixed` 只在方案为双拼、且当前双拼键表实际使用分号键时接受 `;`。原始编码仍先作为一个查询前缀，`QueryPrefixes` 再用已有的 `normalize_input` 查全拼编码；`j;gk` 因而能命中 `jinggao`。全拼和不使用分号键的双拼方案仍拒绝它。E、M 本地模式的查询用同一个校验（`spells_code`）。

E、M 的输入状态机按[拆字模式](../feature/2026-10-13-builtin-chaizi-mode.md)已有的规则收 `;`：只补完奇数长度的片段，片段从上一个 `'` 或入口字母之后算起。三个模式共用 `InputSession::mode_takes_semicolon_final`，行末键入、光标处插入、宿主当标点送来都走它；收得下时 `;` 列进 `spelling_symbols`，宿主据此把它当字符送进来。入口字母会让宿主按组字原文数的奇偶错开一位，所以必须列出。

## Alternatives considered

- **让所有方案都接受分号。** 校验更短，也不必查看键表；但全拼和其他双拼方案并不把分号当拼写，放行会让无效输入进入资源查询。
- **只在 `QueryPrefixes` 里处理分号。** 归一化已经在那里完成，看起来可以集中处理；但调用在进入它之前就被拒绝，仍需调整入口校验，单改这一层不能修复故障。

## Consequences

使用分号韵母的微软双拼组字现在可以得到对应 Emoji 和颜文字混排行；其他方案的输入边界保持原样。命中时会多做一次原始编码的资源查询，随后复用已有的全拼查询路径。合成资源的回归测试先在修复前得到空表，修复后同时命中两类行；E、M 模式的会话测试 `expressive_modes_take_the_microsoft_shuangpin_ing_key` 覆盖三条输入路径和不用分号键的方案；平台宿主中的实际候选显示由 PR CI 的引擎与宿主构建继续覆盖。
