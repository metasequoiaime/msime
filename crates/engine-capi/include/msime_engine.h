/*
 * 水杉输入法引擎的 C 接口（msime-engine-capi）。
 *
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 *
 * 本文件由 cbindgen 从 crates/engine-capi/src 生成，不要手改；用法、线程与内存约定见 crates/engine-capi/README.md。
 */

#ifndef MSIME_ENGINE_H
#define MSIME_ENGINE_H

#include <stddef.h>
#include <stdint.h>

// ABI 主版本。同一个主版本内只追加函数、常量和结构体尾部的字段，不改已有的含义；Linux 的 SONAME 带的就是它（`libmsime_engine.so.1`）。
#define MSIME_ENGINE_ABI_MAJOR 1

// ABI 次版本，每次追加加一。调用方可以按 `msime_engine_abi_version()` 判断运行时的库有没有某个后加的函数。
#define MSIME_ENGINE_ABI_MINOR 29

// 成功。
#define MSIME_ENGINE_OK 0

// 参数不合法：选项 JSON 有未知键或取值不对、索引越界、不是 UTF-8、`struct_size` 比 1.0 的布局还小等。
#define MSIME_ENGINE_INVALID_ARGUMENT 1

// 引擎没能完成操作（例如换到一个没有词库的方案）。
#define MSIME_ENGINE_FAILED 2

// SQLite 或文件系统出错。
#define MSIME_ENGINE_STORAGE 3

// 这个库不认识的选项编号、模型种类或标志位。
#define MSIME_ENGINE_UNSUPPORTED 4

// 传入的 `revision` 不是会话当前的候选修订号：候选已经变了，先重新 `msime_engine_state_get`。
#define MSIME_ENGINE_STALE 5

// 会话正被另一个线程调用（同一会话的调用不能并发），或者词库正被别的会话、别的进程占着（维护要等所有会话关掉）。什么也没做，稍后重试。
#define MSIME_ENGINE_BUSY 6

// 之前的某次调用在库里 panic 了，会话已作废，只能 `msime_engine_session_free`。进程级函数 panic 时也返回它，但不作废任何东西。
#define MSIME_ENGINE_PANIC 7

// 必需的指针参数是 NULL。
#define MSIME_ENGINE_NULL 8

// ABI 1.2 起：输入句柄（`msime_engine_input`）绑定创建它的线程，从别的线程调用它的任何函数（包括 `msime_engine_input_free`）都返回这个码，句柄原样不动。
#define MSIME_ENGINE_WRONG_THREAD 9

#define MSIME_ENGINE_SCHEME_QUANPIN 0

#define MSIME_ENGINE_SCHEME_SHUANGPIN 1

#define MSIME_ENGINE_SCHEME_WUBI 2

#define MSIME_ENGINE_SCHEME_JAPANESE 3

#define MSIME_ENGINE_SCHEME_KOREAN 4

#define MSIME_ENGINE_SCHEME_CANTONESE 5

#define MSIME_ENGINE_SCHEME_ZHUYIN 6

#define MSIME_ENGINE_SCHEME_VIETNAMESE 7

#define MSIME_ENGINE_SCHEME_TIBETAN 8

#define MSIME_ENGINE_SCHEME_STROKE 9

#define MSIME_ENGINE_COMMAND_BACKSPACE 0

// 上屏首选（引擎顺序的第 0 行）。宿主自己高亮了别的行时用 `msime_engine_select`。
#define MSIME_ENGINE_COMMAND_COMMIT_CANDIDATE 1

// 上屏按键原文（回车）。专用英文里打的词学进英文词库；选项 `english.learn_typed_spellings_on_enter` 打开时，临时英文的字母和拼不成音节的拼音也学。
#define MSIME_ENGINE_COMMAND_COMMIT_RAW 2

// 丢弃组字（Esc）。越南文和藏文的第一次只把显示切回按键原文，再发一次才丢弃；开着可打开的候选列表（韩文汉字）时第一次只关列表。
#define MSIME_ENGINE_COMMAND_CANCEL 3

#define MSIME_ENGINE_COMMAND_MOVE_LEFT 4

#define MSIME_ENGINE_COMMAND_MOVE_RIGHT 5

#define MSIME_ENGINE_COMMAND_MOVE_HOME 6

#define MSIME_ENGINE_COMMAND_MOVE_END 7

#define MSIME_ENGINE_COMMAND_DELETE_FORWARD 8

// 只用于日文：切换假名写法。
#define MSIME_ENGINE_COMMAND_CYCLE_KANA_VARIANT 9

// 只用于日文：上屏假名读音。
#define MSIME_ENGINE_COMMAND_COMMIT_READING 10

// 打开或关闭当前方案可打开的候选列表：韩文当前音节的汉字、注音整句的其他转换。
#define MSIME_ENGINE_COMMAND_OPEN_CANDIDATE_LIST 11

// 整句改字的光标左移一个字；进不了改字时与 `MOVE_LEFT` 相同。
#define MSIME_ENGINE_COMMAND_CONVERSION_LEFT 12

// 整句改字的光标右移一个字；不在改字里时与 `MOVE_RIGHT` 相同。
#define MSIME_ENGINE_COMMAND_CONVERSION_RIGHT 13

// ABI 1.1 起：与 `COMMIT_RAW` 上屏同样的原文，但不学英文词（例如宿主的 Shift+回车）。1.0 的库对它返回 `MSIME_ENGINE_UNSUPPORTED`。
#define MSIME_ENGINE_COMMAND_COMMIT_RAW_WITHOUT_LEARNING 14

#define MSIME_ENGINE_SOURCE_DATABASE 0

#define MSIME_ENGINE_SOURCE_USER_DATABASE 1

#define MSIME_ENGINE_SOURCE_CLOUD_SUGGESTION 2

#define MSIME_ENGINE_SOURCE_AI_SUGGESTION 3

#define MSIME_ENGINE_SOURCE_ENGLISH_DICTIONARY 4

#define MSIME_ENGINE_SOURCE_QUICK_PHRASE 5

// emoji 行，也用于打拼音出符号的符号行：选中时整段上屏，不学习。
#define MSIME_ENGINE_SOURCE_EMOJI 6

#define MSIME_ENGINE_SOURCE_KAOMOJI 7

// 词格解出的整句。
#define MSIME_ENGINE_SOURCE_GENERATED 8

// 解码器给不出词时的原文或兜底行。
#define MSIME_ENGINE_SOURCE_FALLBACK 9

#define MSIME_ENGINE_SOURCE_NEURAL_KEYBOARD 11

#define MSIME_ENGINE_SOURCE_AI_PENDING 12

#define MSIME_ENGINE_SOURCE_MIXED_JAPANESE 13

#define MSIME_ENGINE_SOURCE_PLUGIN 14

#define MSIME_ENGINE_SOURCE_CLOUD_PENDING 15

#define MSIME_ENGINE_SOURCE_CONTACT 16

#define MSIME_ENGINE_SOURCE_COLLOCATION 17

#define MSIME_ENGINE_SOURCE_MULTILINGUAL 18

#define MSIME_ENGINE_LOCAL_MODE_NONE 0

#define MSIME_ENGINE_LOCAL_MODE_UNICODE 1

#define MSIME_ENGINE_LOCAL_MODE_DATE_TIME 2

#define MSIME_ENGINE_LOCAL_MODE_QUICK_PHRASE 3

#define MSIME_ENGINE_LOCAL_MODE_EMOJI 4

#define MSIME_ENGINE_LOCAL_MODE_KAOMOJI 5

#define MSIME_ENGINE_LOCAL_MODE_SUPER_JIANPIN 6

#define MSIME_ENGINE_LOCAL_MODE_TEMPORARY_ENGLISH 7

#define MSIME_ENGINE_LOCAL_MODE_TEMPORARY_JAPANESE 8

#define MSIME_ENGINE_LOCAL_MODE_EXPRESSION 9

#define MSIME_ENGINE_LOCAL_MODE_COMMAND 10

#define MSIME_ENGINE_LOCAL_MODE_MENTION 11

#define MSIME_ENGINE_LOCAL_MODE_URL 12

#define MSIME_ENGINE_LOCAL_MODE_CHAIZI 13

#define MSIME_ENGINE_LOCAL_MODE_SYMBOL 14

// `msime_engine_key_char` 的 `flags`：这是单独按下的 Shift 加字母（大写字母开本地模式的入口）。
#define MSIME_ENGINE_KEY_SHIFT_ONLY (1 << 0)

// `msime_engine_state::flags`：候选是上屏后的联想，只接受显式选择，空格、回车不上屏它们。
#define MSIME_ENGINE_STATE_PREDICTION (1 << 0)

// `msime_engine_state::flags`：专用英文模式开着。
#define MSIME_ENGINE_STATE_DEDICATED_ENGLISH (1 << 1)

// `msime_engine_state::flags`：方案可打开的候选列表（韩文汉字）正开着。
#define MSIME_ENGINE_STATE_CANDIDATE_LIST_OPEN (1 << 2)

// `msime_engine_state::flags`：此刻的 `'` 是分隔符（单位与目标之间、`/fy` 的词之间），要按字符交给 `msime_engine_key_char`，不能当标点结束组字。
#define MSIME_ENGINE_STATE_TAKES_SEPARATOR (1 << 3)

// `msime_engine_candidate::flags`：按模糊音读出的行。
#define MSIME_ENGINE_CANDIDATE_FUZZY (1 << 0)

// `msime_engine_candidate::flags`：这一行回答的是整段输入，不是它的前缀或更长的补全。
#define MSIME_ENGINE_CANDIDATE_ANSWERS_KEY (1 << 1)

// `msime_engine_candidate::flags`：整句联想解出的整句。
#define MSIME_ENGINE_CANDIDATE_SENTENCE (1 << 2)

// `msime_engine_select_edge` 的 `edge`：上屏这一行的第一个汉字。
#define MSIME_ENGINE_EDGE_FIRST_HAN 0

// `msime_engine_select_edge` 的 `edge`：上屏这一行的最后一个汉字。
#define MSIME_ENGINE_EDGE_LAST_HAN 1

// `msime_engine_flush_learning` 的 `flags`：写完之后停掉后台写线程并等它结束。卸载库或退出进程前用；之后会话照常可用，下一次学习重新起线程。
#define MSIME_ENGINE_FLUSH_STOP_THREAD (1 << 0)

// `msime_engine_user_dict_list` 的 `flags`：同时列出随包多字词被学习或编辑过的拼音权重。
#define MSIME_ENGINE_USER_DICT_INCLUDE_LEARNED (1 << 0)

// `msime_engine_preload_model` 的 `kind`：`msime-japanese.dat`。
#define MSIME_ENGINE_MODEL_JAPANESE 1

// `msime_engine_set_caret` 的 `caret_byte` 取这个值（或任何负数）时光标回到末尾。
#define MSIME_ENGINE_CARET_END -1

// 整数：中文标点开关，0 或 1。
#define MSIME_ENGINE_OPTION_CHINESE_PUNCT 1

// 整数：成对标点开关，0 或 1。
#define MSIME_ENGINE_OPTION_PAIRED_PUNCT 2

// 整数：标点锁，0 跟随模式、1 强制中文、2 强制 ASCII。
#define MSIME_ENGINE_OPTION_PUNCT_LOCK 3

// 整数：专用英文模式，0 或 1；只在模式真的改变时丢弃组字。
#define MSIME_ENGINE_OPTION_DEDICATED_ENGLISH 4

// 整数：辅助码开关（全拼和双拼一起），0 或 1。
#define MSIME_ENGINE_OPTION_HELPCODE_ENABLED 5

// 字符串：辅助码表名，例如 `wubi86`；读不到表时 `MSIME_ENGINE_FAILED`。
#define MSIME_ENGINE_OPTION_HELPCODE_SCHEMA 6

// 整数：个人上下文学习（词序与搭配），0 或 1；关掉时也结束当前上下文。
#define MSIME_ENGINE_OPTION_PERSONAL_CONTEXT 7

// 整数：宿主的即时隐私门禁，0 时清掉上屏后联想、之后不再给出，选项 `next_word_prediction` 本身不变。
#define MSIME_ENGINE_OPTION_PREDICTION_ALLOWED 8

// 整数：宿主每页的候选数（1 到 255）；决定全长组的同音词够多少行就不再并入更长的补全词。
#define MSIME_ENGINE_OPTION_FIRST_PAGE_ROWS 9

// 字符串：整句模型参照的已上屏文字（只看最后 64 个字），宿主在光标前文字变化时交来。
#define MSIME_ENGINE_OPTION_RESCORING_CONTEXT 10

// 整数，ABI 1.1 起：调频方式，`MSIME_ENGINE_FREQUENCY_*`，与选项 `frequency.mode` 相同。从下一次选择起按新方式学，已经学下的排序照旧生效，眼前的候选不重排。
#define MSIME_ENGINE_OPTION_FREQUENCY_MODE 11

// 整数，ABI 1.1 起：同一个词要被选中几次才挪位（1 到 10），与选项 `frequency.trigger_count` 相同。
#define MSIME_ENGINE_OPTION_FREQUENCY_TRIGGER_COUNT 12

// 整数，ABI 1.1 起：`MSIME_ENGINE_FREQUENCY_LINEAR` 每次前移几位（1 到 10），与选项 `frequency.linear_step` 相同。
#define MSIME_ENGINE_OPTION_FREQUENCY_LINEAR_STEP 13

// 整数，ABI 1.1 起：五笔拼音混输（码表没有时按全拼出字），0 或 1，与选项 `wubi.mixed_pinyin` 相同；五笔组字中切换时立即按新设置重查候选。
#define MSIME_ENGINE_OPTION_WUBI_MIXED_PINYIN 14

// 不调频：选词不改变以后的排序（缺省）。
#define MSIME_ENGINE_FREQUENCY_DISABLED 0

// 选中的词直接排到首位。
#define MSIME_ENGINE_FREQUENCY_PIN 1

// 选中的词挪到原位置的一半处：下标 n 挪到 n/2（下标从 0 数）。
#define MSIME_ENGINE_FREQUENCY_HALVE 2

// 选中的词前移 `linear_step` 位。
#define MSIME_ENGINE_FREQUENCY_LINEAR 3

// 选中的词前移一位；下标大于 4 的直接挪到下标 4（第 5 位）。
#define MSIME_ENGINE_FREQUENCY_PROMOTE 4

// 字符键，同 `msime_client_character`（msime_client.h:927）：`codepoint` 是 Unicode 标量，`modifiers` 可带 `MSIME_ENGINE_INPUT_KEY_SHIFT`。
#define MSIME_ENGINE_INPUT_KEY_CHAR 0

// 标点键，同 `msime_client_punctuation`（msime_client.h:935）；`context_before` 非零时同 `msime_client_punctuation_with_context`（msime_client.h:939），是光标前的那个 Unicode 标量。
#define MSIME_ENGINE_INPUT_KEY_PUNCT 1

// 结束高亮的组字后原样上屏 ASCII 标点，同 `msime_client_punctuation_ascii`（msime_client.h:951）。
#define MSIME_ENGINE_INPUT_KEY_PUNCT_ASCII 2

// 一次物理按下，开启生命周期的新一轮，同 `msime_client_key`（msime_client.h:1340，位布局见 :1322）：`press` 是按键类别 `MSIME_ENGINE_KEY_CLASS_*` 与 `MSIME_ENGINE_PRESS_*` 位的组合，`codepoint` 不用。FEEDBACK 下的打字特效写进结果的 `typing_effect`，按键音写进 `sound_cue`。
#define MSIME_ENGINE_INPUT_KEY_PRESS 3

// 触屏 26 键带落点的一键，同 `msime_client_touch_character`（msime_client.h:931）：`geometry_id` 是 `msime_engine_input_set_key_geometry` 注册的那份几何，`x`、`y` 是按下点。
#define MSIME_ENGINE_INPUT_KEY_TOUCH 4

// `msime_engine_key_event::modifiers`：Shift，同 `msime_client_character` 的 `shift`。
#define MSIME_ENGINE_INPUT_KEY_SHIFT (1 << 0)

// `msime_engine_key_event::press` 的低 7 位：按键类别，同 `msime_client_key_sound` 的类别（msime_client.h:1305-1306）。其余键。
#define MSIME_ENGINE_KEY_CLASS_OTHER 0

// 空格。
#define MSIME_ENGINE_KEY_CLASS_SPACE 1

// 回车。
#define MSIME_ENGINE_KEY_CLASS_ENTER 2

// 退格。
#define MSIME_ENGINE_KEY_CLASS_BACKSPACE 3

// `press` 里按键类别所占的位。
#define MSIME_ENGINE_PRESS_CLASS_MASK 127

// 指针点选或翻页：开启新的一轮，不出声、不计连击，同 `MSIME_KEY_POINTER`（msime_client.h:1328）。
#define MSIME_ENGINE_PRESS_POINTER 128

// 按住不放的自动重复：画但不计连击，同 `MSIME_KEY_REPEAT`。
#define MSIME_ENGINE_PRESS_REPEAT 256

// 交给应用的键：不开新的一轮，同 `MSIME_KEY_PASSTHROUGH`。
#define MSIME_ENGINE_PRESS_PASSTHROUGH 1024

#define MSIME_ENGINE_INPUT_COMMAND_BACKSPACE 0

// 上屏高亮的候选。
#define MSIME_ENGINE_INPUT_COMMAND_COMMIT_CANDIDATE 1

#define MSIME_ENGINE_INPUT_COMMAND_COMMIT_RAW 2

#define MSIME_ENGINE_INPUT_COMMAND_CANCEL 3

#define MSIME_ENGINE_INPUT_COMMAND_MOVE_LEFT 4

#define MSIME_ENGINE_INPUT_COMMAND_MOVE_RIGHT 5

#define MSIME_ENGINE_INPUT_COMMAND_MOVE_HOME 6

#define MSIME_ENGINE_INPUT_COMMAND_MOVE_END 7

#define MSIME_ENGINE_INPUT_COMMAND_DELETE_FORWARD 8

#define MSIME_ENGINE_INPUT_COMMAND_FINISH_COMPOSITION 9

#define MSIME_ENGINE_INPUT_COMMAND_CYCLE_KANA_VARIANT 10

#define MSIME_ENGINE_INPUT_COMMAND_COMMIT_READING 11

#define MSIME_ENGINE_INPUT_COMMAND_BACKSPACE_SEGMENT 12

#define MSIME_ENGINE_INPUT_COMMAND_MOVE_LEFT_SEGMENT 13

#define MSIME_ENGINE_INPUT_COMMAND_MOVE_RIGHT_SEGMENT 14

#define MSIME_ENGINE_INPUT_COMMAND_COMMIT_RAW_WITHOUT_LEARNING 15

// 打开或关闭当前方案可打开的候选列表；`MSIME_CONVERT_HANJA` 是它的旧名，同一个编号。
#define MSIME_ENGINE_INPUT_COMMAND_OPEN_CANDIDATE_LIST 16

#define MSIME_ENGINE_INPUT_COMMAND_CONVERSION_LEFT 17

#define MSIME_ENGINE_INPUT_COMMAND_CONVERSION_RIGHT 18

// 宿主已经自己把文本写进文档，再丢弃组字：对会话同 `CANCEL`，生命周期里结束原因记 HostCommit（msime_client.h:974-975）。
#define MSIME_ENGINE_INPUT_COMMAND_CANCEL_AFTER_HOST_COMMIT 19

// 焦点即将离开或会话即将关闭，宿主替用户结束组字：对会话同 `FINISH_COMPOSITION`，上屏来源记 `MSIME_ENGINE_COMMIT_SOURCE_FOCUS_LOSS`（msime_client.h:976-977）。
#define MSIME_ENGINE_INPUT_COMMAND_FINISH_ON_FOCUS_LOSS 20

#define MSIME_ENGINE_INPUT_COMMAND_NEXT_PAGE 100

#define MSIME_ENGINE_INPUT_COMMAND_PREVIOUS_PAGE 101

#define MSIME_ENGINE_INPUT_COMMAND_NEXT_CANDIDATE 102

#define MSIME_ENGINE_INPUT_COMMAND_PREVIOUS_CANDIDATE 103

#define MSIME_ENGINE_INPUT_COMMAND_FIRST_CANDIDATE 104

#define MSIME_ENGINE_INPUT_COMMAND_LAST_CANDIDATE 105

// 候选窗显示时的 Home 键（msime_client.h:980-981）。
#define MSIME_ENGINE_INPUT_COMMAND_FIRST_CANDIDATE_OR_HOME 106

// 选当前页的一行，同 `msime_client_select`（msime_client.h:1001）。
#define MSIME_ENGINE_SELECT 0

// 选整代候选里的任一行，同 `msime_client_select_any_candidate`（msime_client.h:1004）。
#define MSIME_ENGINE_SELECT_ANY 1

// 置顶，同 `msime_client_pin_candidate`（msime_client.h:1005）。
#define MSIME_ENGINE_SELECT_PIN 2

// 删词，同 `msime_client_remove_candidate`（msime_client.h:1006）。
#define MSIME_ENGINE_SELECT_REMOVE 3

// 把词固定到第 `position` 位（1..=5），同 `msime_client_fix_candidate_position`（msime_client.h:1008）；只有这个 op 读 `position`。
#define MSIME_ENGINE_SELECT_FIX_POSITION 4

// 清掉固定位置，同 `msime_client_clear_candidate_position`（msime_client.h:1011）。
#define MSIME_ENGINE_SELECT_CLEAR_POSITION 5

// 中文标点开关，0 或 1，同 `msime_client_set_chinese_punctuation`（msime_client.h:892）。
#define MSIME_ENGINE_INPUT_MODE_CHINESE_PUNCT 1

// 成对标点开关，0 或 1，同 `msime_client_set_paired_punctuation`（msime_client.h:923）。
#define MSIME_ENGINE_INPUT_MODE_PAIRED_PUNCT 2

// 标点锁，0 跟随模式、1 中文、2 英文，同 `msime_client_set_punctuation_lock`（msime_client.h:924）。
#define MSIME_ENGINE_INPUT_MODE_PUNCT_LOCK 3

// 专用英文，0 或 1，同 `msime_client_set_english_mode`（msime_client.h:897）。
#define MSIME_ENGINE_INPUT_MODE_ENGLISH 4

// 全角（1）或半角（0），同 `msime_client_set_character_width`（msime_client.h:896）。
#define MSIME_ENGINE_INPUT_MODE_WIDTH 5

// 混合候选的中文片段输出繁体（1）或简体（0），同 `msime_client_set_multilingual_output`（msime_client.h:895）。
#define MSIME_ENGINE_INPUT_MODE_MULTILINGUAL 6

// 引擎的九键模式，0 或 1，同 `msime_client_set_nine_key_mode`（msime_client.h:901）。
#define MSIME_ENGINE_INPUT_MODE_NINE_KEY 7

// 组码网格 0..=5，同 `msime_client_set_key_grid`（msime_client.h:904）。
#define MSIME_ENGINE_INPUT_MODE_KEY_GRID 8

// 大写锁定状态，0 或 1，同 `msime_client_set_caps_lock`（msime_client.h:922）。
#define MSIME_ENGINE_INPUT_MODE_CAPS_LOCK 9

// 每页候选数 1..=10，同 `msime_client_set_candidate_page_size`（msime_client.h:926）；按平台上限截断，`out_applied` 是实际值。
#define MSIME_ENGINE_INPUT_MODE_PAGE_SIZE 10

// 隐私会话，0 或 1，同 `msime_client_set_private_session`（msime_client.h:913）。
#define MSIME_ENGINE_INPUT_MODE_PRIVATE_SESSION 11

// 生命周期选择加入，`MSIME_ENGINE_LIFECYCLE_*` 的组合，同 `msime_client_set_lifecycle`（msime_client.h:1339）；`out_applied` 是实际启用的位。
#define MSIME_ENGINE_INPUT_MODE_LIFECYCLE 12

// `msime_engine_input_set_mode(MSIME_ENGINE_INPUT_MODE_KEY_GRID)` 的取值与 `msime_engine_input_view_data::key_grid`：没有网格。视图里两种十八键都报 `EIGHTEEN_KEY`，按方案区分（msime_client.h:903）。
#define MSIME_ENGINE_KEY_GRID_NONE 0

#define MSIME_ENGINE_KEY_GRID_NINE_KEY 1

#define MSIME_ENGINE_KEY_GRID_FOURTEEN_KEY 2

#define MSIME_ENGINE_KEY_GRID_NINE_KEY_SHUANGPIN 3

#define MSIME_ENGINE_KEY_GRID_EIGHTEEN_KEY 4

// 十八键双拼；只作 `set_mode` 的取值，视图里报 `EIGHTEEN_KEY`。
#define MSIME_ENGINE_KEY_GRID_EIGHTEEN_KEY_SHUANGPIN 5

// 按键音、上屏音、打字特效和背景音乐改由核心驱动；声音与特效写进结果的 `sound_cue`、`typing_effect`，由宿主播放和绘制。
#define MSIME_ENGINE_LIFECYCLE_FEEDBACK 1

// 之后的上屏只能观察、不能改写；设着它时脚本插件的候选变换也停下。
#define MSIME_ENGINE_LIFECYCLE_COMMIT_OBSERVE_ONLY 4

// 宿主自己暂存部分选词，补齐整个词时才写进文档。
#define MSIME_ENGINE_LIFECYCLE_HOST_HOLDS_PIECES 8

#define MSIME_ENGINE_TRAIT_SECURE 1

#define MSIME_ENGINE_TRAIT_PRIVATE 2

#define MSIME_ENGINE_TRAIT_NO_SPELLCHECK 4

#define MSIME_ENGINE_TRAIT_FULLSCREEN 8

#define MSIME_ENGINE_TRAIT_VOICE_ACTIVE 16

#define MSIME_ENGINE_TRAIT_HOST_ENGLISH 32

#define MSIME_ENGINE_TRAIT_ELEVATED 64

// 宿主确实知道这个字段的属性；没有这一位时属性按未知处理（msime_client.h:1323）。
#define MSIME_ENGINE_TRAIT_KNOWN 2147483648

// 获得焦点，同 `msime_client_focus(true)`（msime_client.h:616）。
#define MSIME_ENGINE_FOCUS 0

// 失去焦点：失焦上屏、写下选词统计和延后的学习，同 `msime_client_focus(false)`。
#define MSIME_ENGINE_BLUR 1

// 输入法在这个会话里激活，同 `msime_client_set_active(true)`（msime_client.h:1342）；结果的 `answer` 是 1 表示会话已选择加入生命周期。
#define MSIME_ENGINE_ACTIVATE 2

// 输入法在这个会话里停用，同 `msime_client_set_active(false)`。
#define MSIME_ENGINE_DEACTIVATE 3

// 报告字段属性 `msime_engine_field::traits`，同 `msime_client_set_field_traits`（msime_client.h:1341）；结果的 `answer` 是现在生效的属性。
#define MSIME_ENGINE_TRAITS 4

// 引擎接管了这次输入；为零时宿主按自己的规则处理。
#define MSIME_ENGINE_INPUT_HANDLED (1 << 0)

// 没有接管并且会话原样未动：宿主可以把这个键交还给应用（例如原样插入字符）。
#define MSIME_ENGINE_INPUT_ALLOWS_FALLBACK (1 << 1)

// 视图变了，用 `msime_engine_input_view` 重新读。
#define MSIME_ENGINE_INPUT_VIEW_CHANGED (1 << 2)

// 有上屏文字，在 `commit`（也可能是空串），上屏时的模式在 `commit_scheme`、`commit_local_mode` 和 `COMMIT_SCRIPT_CONVERSION`。对应 transition JSON 的 `commit` 非 null。
#define MSIME_ENGINE_INPUT_HAS_COMMIT (1 << 3)

// `commit_cursor_suffix` 有值：上屏后光标停在它前面，空串表示末尾。对应 transition JSON 里出现 `commit_cursor_suffix`。
#define MSIME_ENGINE_INPUT_HAS_CURSOR_SUFFIX (1 << 4)

// 这次上屏计入打字统计（transition JSON 的 `commit_context.typing_statistics`）。
#define MSIME_ENGINE_INPUT_COUNTS_AS_TYPING (1 << 5)

// 宿主的简繁转换适用于这次上屏（`commit_context.script_conversion`）。
#define MSIME_ENGINE_INPUT_COMMIT_SCRIPT_CONVERSION (1 << 6)

// 有诊断文字，在 `diagnostic`（transition JSON 的 `diagnostic`）。
#define MSIME_ENGINE_INPUT_HAS_DIAGNOSTIC (1 << 7)

// `msime_engine_input_result::sound_cue`：不出声。
#define MSIME_ENGINE_SOUND_CUE_NONE 0

// 按键音，类别是这一轮 `PRESS` 的 `MSIME_ENGINE_KEY_CLASS_*`，放在 `sound_cue` 的位 8-15。
#define MSIME_ENGINE_SOUND_CUE_KEY 1

// 上屏音。
#define MSIME_ENGINE_SOUND_CUE_COMMIT 2

// `msime_engine_input_result::commit_source`（只在 `HAS_COMMIT` 时有意义，host-api `lifecycle.rs` 的 `CommitOrigin`，判别值只追加）：选中了候选。
#define MSIME_ENGINE_COMMIT_SOURCE_SELECTION 0

// 原样上屏的读音。
#define MSIME_ENGINE_COMMIT_SOURCE_RAW 1

// 暂存的词段随这次上屏送出。
#define MSIME_ENGINE_COMMIT_SOURCE_HELD_FLUSH 2

// 方案自己的文本：韩文音节、藏文、标点本身等。
#define MSIME_ENGINE_COMMIT_SOURCE_SCHEME_TEXT 3

// 失焦或命令 20 上屏的组字：不可改写，不出声、不画。
#define MSIME_ENGINE_COMMIT_SOURCE_FOCUS_LOSS 4

// 候选是上屏后的联想（View.prediction）。
#define MSIME_ENGINE_VIEW_PREDICTION (1 << 0)

// 组字等待用户明确选词（View.requires_candidate_selection）。
#define MSIME_ENGINE_VIEW_REQUIRES_CANDIDATE_SELECTION (1 << 1)

// 当前方案写中文（View.chinese_text）。
#define MSIME_ENGINE_VIEW_CHINESE_TEXT (1 << 2)

// 宿主的简繁转换适用于这个视图（View.script_conversion）。
#define MSIME_ENGINE_VIEW_SCRIPT_CONVERSION (1 << 3)

// 引擎的九键模式开着（View.nine_key）。
#define MSIME_ENGINE_VIEW_NINE_KEY (1 << 4)

// 这次组字在组码网格里打（View.grid_composing）。
#define MSIME_ENGINE_VIEW_GRID_COMPOSING (1 << 5)

// 专用英文开着（View.dedicated_english）。
#define MSIME_ENGINE_VIEW_DEDICATED_ENGLISH (1 << 6)

// 会话有焦点（View.focused）。
#define MSIME_ENGINE_VIEW_FOCUSED (1 << 7)

// 方案可打开的候选列表正开着（View.candidate_list_open）。
#define MSIME_ENGINE_VIEW_CANDIDATE_LIST_OPEN (1 << 8)

// 光标后编辑正在生效（View.caret_edit_suffix）。
#define MSIME_ENGINE_VIEW_CARET_EDIT_SUFFIX (1 << 9)

// 全角（View.character_width 为 Fullwidth）。
#define MSIME_ENGINE_VIEW_FULLWIDTH (1 << 10)

// 微软双拼，`;` 是字母键（View.microsoft_shuangpin）。
#define MSIME_ENGINE_VIEW_MICROSOFT_SHUANGPIN (1 << 11)

// 候选由拼音兜底给出（View.answered_by_pinyin_fallback）。
#define MSIME_ENGINE_VIEW_ANSWERED_BY_PINYIN_FALLBACK (1 << 12)

// 这次组字能用网格辅助码（View.grid_helpcode_available）。
#define MSIME_ENGINE_VIEW_GRID_HELPCODE_AVAILABLE (1 << 13)

// 九宫格候选只留单字（View.nine_key_single_character）。
#define MSIME_ENGINE_VIEW_NINE_KEY_SINGLE_CHARACTER (1 << 14)

// 这一行是高亮行（Candidate.highlighted）。
#define MSIME_ENGINE_INPUT_CANDIDATE_HIGHLIGHTED (1 << 0)

// 引擎纠正了拼写（Candidate.corrected）。
#define MSIME_ENGINE_INPUT_CANDIDATE_CORRECTED (1 << 1)

// 坐上第一位的触点纠错（Candidate.confident_correction）。
#define MSIME_ENGINE_INPUT_CANDIDATE_CONFIDENT_CORRECTION (1 << 2)

// 高亮行为译文留位置（Candidate.translation_reserved）。
#define MSIME_ENGINE_INPUT_CANDIDATE_TRANSLATION_RESERVED (1 << 3)

// `msime_engine_input_view_data::highlighted` 没有高亮行时的取值。
#define MSIME_ENGINE_NO_ROW UINT32_MAX

// 事件的位 0-7：其余键（0）、空格（1）、回车（2）、退格（3）计一键或结束连击，同按键类别。
#define MSIME_ENGINE_TYPING_EVENT_OTHER 0

#define MSIME_ENGINE_TYPING_EVENT_SPACE 1

#define MSIME_ENGINE_TYPING_EVENT_ENTER 2

#define MSIME_ENGINE_TYPING_EVENT_BACKSPACE 3

// 上屏：不计数，只报告状态。
#define MSIME_ENGINE_TYPING_EVENT_COMMIT 4

// 绕过按键音的删除，结束连击；不经 `PRESS`，FEEDBACK 下仍由宿主调用（msime_client.h:1315）。
#define MSIME_ENGINE_TYPING_EVENT_DELETE 5

// 事件的位 8：按住不放的自动重复，画但不计数。
#define MSIME_ENGINE_TYPING_EVENT_REPEAT 256

// 事件的位 9：此刻要静音（全屏前台应用），升档音既不排队也不报告。
#define MSIME_ENGINE_TYPING_EVENT_QUIET 512

// 回答的位 0-15：连击数（饱和于 65535，combo_counter 关着时恒为 0）。
#define MSIME_ENGINE_TYPING_COMBO_MASK 65535

// 回答的位 16：这一键让连击升了一档（到 10、25、50 或 100 键）。
#define MSIME_ENGINE_TYPING_TIER_UP (1 << 16)

// 回答的位 17-19：特效样式 `MSIME_ENGINE_TYPING_STYLE_*`，右移 `MSIME_ENGINE_TYPING_STYLE_SHIFT` 位读出。
#define MSIME_ENGINE_TYPING_STYLE_MASK (7 << 17)

#define MSIME_ENGINE_TYPING_STYLE_SHIFT 17

#define MSIME_ENGINE_TYPING_STYLE_OFF 0

#define MSIME_ENGINE_TYPING_STYLE_FLASH 1

#define MSIME_ENGINE_TYPING_STYLE_SPARKS 2

#define MSIME_ENGINE_TYPING_STYLE_POWER_MODE 3

// 回答的位 20：升档音该响了。这个库不出声，宿主自己播放。
#define MSIME_ENGINE_TYPING_TIER_SOUND_DUE (1 << 20)

// `msime_engine_input_grid_key` 的 `op`：字母网格的一键，同 `msime_client_grid_key`（msime_client.h:908）。
#define MSIME_ENGINE_GRID_KEY 0

// 网格辅助码：在组码后放下分隔符，同 `msime_client_grid_helpcode` 的 op 0（msime_client.h:909-911，host-api `ffi/input.rs:375-385`）。
#define MSIME_ENGINE_GRID_HELPCODE_BEGIN 1

// 网格辅助码：追加确定的小写字母 `key`（op 1）。
#define MSIME_ENGINE_GRID_HELPCODE_EXACT 2

// 网格辅助码：清掉分隔符和辅助码（op 2）。
#define MSIME_ENGINE_GRID_HELPCODE_CLEAR 3

// 网格辅助码：追加 `key` 所在键的整组字母（op 3）。
#define MSIME_ENGINE_GRID_HELPCODE_GROUP 4

// `msime_engine_input_nine_key` 的 `op`：从 View.nine_key_spellings 选一项（`generation`、`index`），同 `msime_client_choose_nine_key_spelling`（msime_client.h:1013）。
#define MSIME_ENGINE_NINE_KEY_CHOOSE_SPELLING 0

// 九键候选筛选（`msime_client_set_nine_key_filter`，msime_client.h:1017）。arg 是 `{single_character,strokes}` JSON。
#define MSIME_ENGINE_NINE_KEY_SET_FILTER 1

// 云候选（`msime_client_online_query`，msime_client.h:1054；`apply_cloud_response`、`apply_online_candidate(s)`、`resolve_online_candidates`）。
#define MSIME_ENGINE_ONLINE_CLOUD 0

// AI 候选（同上，来源 3 与 12）。
#define MSIME_ENGINE_ONLINE_AI 1

// 候选翻译（`msime_client_translation_query`，msime_client.h:1071；`apply_translations`，msime_client.h:858）。
#define MSIME_ENGINE_ONLINE_TRANSLATION 2

// 离线释义（翻译查询里的 `gloss_query`，msime_client.h:1069）。
#define MSIME_ENGINE_ONLINE_GLOSS 3

// 语音输入（`msime_client_voice_start`/`voice_apply`/`voice_cancel`，msime_client.h:662,688,663）。
#define MSIME_ENGINE_ONLINE_VOICE 4

// 完成：`moved`、`current` 有效。
#define MSIME_ENGINE_SETTLED_DONE 0

// 后台评分还在跑：用 `token` 调 `msime_engine_input_settled_poll`。
#define MSIME_ENGINE_SETTLED_PENDING 1

// 延后到停顿的逐键模型这一片没解完，再调一次 `msime_engine_input_settled_start`（host-api `ffi/settled.rs:185`）。
#define MSIME_ENGINE_SETTLED_CONTINUE 2

// 写好了（内容为空时删掉了存储）。
#define MSIME_ENGINE_STORAGE_SAVED 0

// 拒绝写入：插件不再授予 `persist_data`、存储被清过（代次变了）或超过上限；库随之丢掉手上的缓冲，插件看到的与今天相同（client-services `plugins/script_storage.rs:66-73`）。
#define MSIME_ENGINE_STORAGE_REFUSED 1

// 读写失败（I/O）；缓冲留着，下次再写。
#define MSIME_ENGINE_STORAGE_FAILED 2

// 选词位置批次 `{ranks}`。统计类按 spool 配置的 `statistics` 写。
#define MSIME_ENGINE_SPOOL_TYPING_SELECTIONS 1

// 上屏效率 `{commits:[{typed_keys, spelled_keys, sentence, prediction}]}`，不含上屏文字。
#define MSIME_ENGINE_SPOOL_TYPING_EFFICIENCY 2

// 遥测只在偏好同意使用情况上报时写，每行带同意的代次（设计 10.1 问题 12）。宿主进程活跃 `{platform, version}`，对应 `TelemetryStore::record_active`。种类码以 `shared/contracts/event-spool/v1/README.md` 和 engine-runtime `spool::Kind::code` 为准；TIP 的遥测会话开始/结束（`msime_client_telemetry_begin`/`_end`，msime_client.h:134-135）是同步、有状态的，目前不经 spool，是否改走 spool 由 G6 消费端设计（P3 B6）决定。
#define MSIME_ENGINE_SPOOL_TELEMETRY_ACTIVE 3

// 遥测会话之外的崩溃记录 `{platform, version, component, message, stack}`（`msime_client_telemetry_record_crash`，msime_client.h:136）。
#define MSIME_ENGINE_SPOOL_TELEMETRY_CRASH 4

// 会话租约，同 `msime_engine::DictionaryAccess::try_session`：可与别的会话共存，排斥维护。
#define MSIME_ENGINE_LEASE_SESSION 0

// 只读目录上的会话租约，同 `try_session_read_only`。
#define MSIME_ENGINE_LEASE_SESSION_READ_ONLY 1

// 维护租约，同 `try_maintenance`：要等所有会话关掉。
#define MSIME_ENGINE_LEASE_MAINTENANCE 2

// 一个输入句柄（ABI 1.2），`msime_engine_input_new` 建、`msime_engine_input_free` 放。不透明，只经指针使用。句柄绑定创建它的线程：从别的线程调用它的任何函数都返回 `MSIME_ENGINE_WRONG_THREAD`，同一线程上的重入调用返回 `MSIME_ENGINE_BUSY`。
typedef struct msime_engine_input msime_engine_input;

// 一份词库访问租约（ABI 1.2），`msime_engine_lease_acquire` 取、`msime_engine_lease_release` 还。不透明，只经指针使用。租约是进程级对象，不绑定线程。
typedef struct msime_engine_lease msime_engine_lease;

// 不透明的会话句柄，由 `msime_engine_session_new` 建、`msime_engine_session_free` 释放。
typedef struct msime_engine_session msime_engine_session;

// ABI 1.21：独占词库维护窗口，由 open 创建、close 释放。
typedef struct msime_engine_dictionary_writer {
  uint8_t _opaque[0];
} msime_engine_dictionary_writer;

// 库借给调用方的一段 UTF-8 文本：`len` 个字节，不以 NUL 结尾，按长度读。空串时 `ptr` 也不是 NULL。指向会话里缓存的数据，有效期见各个函数：热路径上的都到同一会话下一次改变状态的调用为止。
typedef struct msime_engine_str {
  const char *ptr;
  size_t len;
} msime_engine_str;

// 运行时的四个根目录（ABI 1.0），都要是绝对路径，UTF-8。库只读 min(调用方大小, 库内大小) 个字节，读不到的字段按全零处理。
typedef struct msime_engine_paths {
  uint32_t struct_size;
  // 只读的随包资源：词库、辅助码表、模型。
  struct msime_engine_str resources;
  // 用户数据：学习日志 `msime_user.db` 和代次目录 `dictionaries/`。
  struct msime_engine_str user_data;
  // 可以随时清空的缓存。
  struct msime_engine_str cache;
  // 代次目录，`msime_engine_prepare_runtime` 准备并交回；`msime_engine_prepare_runtime` 不读这一项，调用方可以不填。
  struct msime_engine_str dictionaries;
} msime_engine_paths;

// ABI 1.23 起。Engine 向 Go 交付一行输入习惯 JSON，返回 1 继续，0 停止。
typedef int32_t (*msime_engine_learning_habit_callback)(void *user_data,
                                                        const uint8_t *buffer,
                                                        size_t length);

// ABI 1.5 起。Go 交给 Engine 的快照记录读取回调，返回正的 UTF-8 JSON 字节数，0 表示确认 EOF，负数表示流失败。
typedef ptrdiff_t (*msime_engine_snapshot_record_callback)(void *user_data,
                                                           uint8_t *buffer,
                                                           size_t capacity);

// 一次按键（ABI 1.2），交给 `msime_engine_input_key`。各字段用到哪些由 `kind`（`MSIME_ENGINE_INPUT_KEY_*`）决定，用不到的填 0。
typedef struct msime_engine_key_event {
  uint32_t struct_size;
  // `MSIME_ENGINE_INPUT_KEY_*`。
  uint32_t kind;
  // 字符或标点的 Unicode 标量（UTF-32）。
  uint32_t codepoint;
  // `MSIME_ENGINE_INPUT_KEY_SHIFT` 等修饰键位。
  uint32_t modifiers;
  // `PRESS` 的按键字：`MSIME_ENGINE_KEY_CLASS_*` 与 `MSIME_ENGINE_PRESS_*` 的组合，同 `msime_client_key` 的 `key`。
  uint32_t press;
  // 非零：这一键时大写锁定开着。库在处理这一键之前按它设好会话的大写锁定状态，同 `MSIME_ENGINE_INPUT_MODE_CAPS_LOCK`。
  uint32_t caps_lock;
  // `PUNCT`：光标前的那个 Unicode 标量，0 表示拿不到。
  uint32_t context_before;
  // `TOUCH`：落点所在的那份按键几何的 id。
  uint32_t geometry_id;
  // `TOUCH`：按下点，与注册的几何同一个坐标系。
  float x;
  float y;
} msime_engine_key_event;

// 一次按键、命令、选择或焦点调用的结果（ABI 1.2），对应 `msime_client_*` 派发类调用回复的 transition JSON。字符串借自句柄，到同一句柄的下一次调用为止有效。视图本身不在这里：`status` 带 `MSIME_ENGINE_INPUT_VIEW_CHANGED` 时用 `msime_engine_input_view` 读。
typedef struct msime_engine_input_result {
  uint32_t struct_size;
  // `MSIME_ENGINE_INPUT_HANDLED`、`_ALLOWS_FALLBACK`、`_VIEW_CHANGED`、`_HAS_COMMIT`、`_HAS_CURSOR_SUFFIX`、`_COUNTS_AS_TYPING`、`_COMMIT_SCRIPT_CONVERSION`、`_HAS_DIAGNOSTIC` 的组合。
  uint32_t status;
  // 调用之后的候选代次（View.generation），选择类调用原样交回。
  uint64_t generation;
  // 组字光标在 `preedit` 里的位置，按 Unicode 标量计（View.preedit_caret）。
  uint32_t caret;
  // 这次选中的候选在整代候选里的位置，从 1 数；没有选择时 0。
  uint32_t selected_position;
  // 上屏效率记下的那一行的排位，从 1 数；不计效率时 0。
  uint32_t efficiency_rank;
  // 上屏文本末尾有几个字符（Unicode 标量）是接在选中文本后面的尾巴：结束组字的标点、顶字时打出的那个键。
  uint32_t tail_chars;
  // FEEDBACK 下该出的声音：位 0-7 是 `MSIME_ENGINE_SOUND_CUE_*`，`KEY` 时位 8-15 是按键类别。
  uint32_t sound_cue;
  // FEEDBACK 下这次调用的打字特效，位布局同 `msime_engine_input_typing_effect` 的回答（transition JSON 的 `feedback.typing_effect`）；没有时 0。
  uint32_t typing_effect;
  // `MSIME_ENGINE_COMMIT_SOURCE_*`，只在 `HAS_COMMIT` 时有意义。
  uint32_t commit_source;
  // 上屏时的方案，`MSIME_ENGINE_SCHEME_*`（`commit_context.scheme`），只在 `HAS_COMMIT` 时有意义。
  uint32_t commit_scheme;
  // 上屏时的本地模式，`MSIME_ENGINE_LOCAL_MODE_*`（`commit_context.local_mode`），只在 `HAS_COMMIT` 时有意义。
  uint32_t commit_local_mode;
  // 不回 transition 的那几个调用的回答：`TRAITS` 是现在生效的属性，`ACTIVATE`/`DEACTIVATE` 是 1 表示会话已选择加入生命周期；G3 的 apply/clear 是 applied 的 0/1；其余为 0。
  uint32_t answer;
  struct msime_engine_str commit;
  // 快捷短语指定的光标后文本，只在 `HAS_CURSOR_SUFFIX` 时有意义。
  struct msime_engine_str commit_cursor_suffix;
  // 调用之后给用户看的组字（View.preedit）。
  struct msime_engine_str preedit;
  // 诊断文字，只在 `HAS_DIAGNOSTIC` 时有意义。
  struct msime_engine_str diagnostic;
} msime_engine_input_result;

// 句柄当前的视图（ABI 1.2），`msime_engine_input_view` 填写；字符串借自句柄，到同一句柄的下一次调用为止有效。这里只有画组字区和候选窗的热路径字段，完整的 View（候选的译文、`nine_key_spellings`、标点样式等）用 `msime_engine_input_view_json` 取，它与 `msime_client_view` 逐字节相同。
typedef struct msime_engine_input_view_data {
  uint32_t struct_size;
  // `MSIME_ENGINE_VIEW_*` 的组合。
  uint32_t flags;
  // 候选代次，选择和取候选时原样交回。
  uint64_t generation;
  // `MSIME_ENGINE_SCHEME_*`。
  uint32_t scheme;
  // `MSIME_ENGINE_LOCAL_MODE_*`。
  uint32_t local_mode;
  // `MSIME_ENGINE_KEY_GRID_*`（View.key_grid）。
  uint32_t key_grid;
  // 组字光标在 `editing_text` 里的字节偏移（View.caret_position）。
  uint32_t caret_byte;
  // 组字光标在 `preedit` 里的位置，按 Unicode 标量计（View.preedit_caret）。
  uint32_t preedit_caret;
  // 整句改字的光标与那一段的结尾，按 `conversion` 的 Unicode 标量计。
  uint32_t conversion_focus_start;
  uint32_t conversion_focus_end;
  // 当前页、每页行数、总页数（View.page、page_size、page_count）。
  uint32_t page;
  uint32_t page_size;
  uint32_t page_count;
  // 这一页的行数，`msime_engine_input_candidate` 的 `row` 小于它。
  uint32_t candidate_count;
  // 高亮行在这一页里的行号，没有时 `MSIME_ENGINE_NO_ROW`。
  uint32_t highlighted;
  struct msime_engine_str preedit;
  // 按键原文（ASCII），`caret_byte` 指向它。
  struct msime_engine_str editing_text;
  struct msime_engine_str phrase_prefix;
  struct msime_engine_str reading;
  struct msime_engine_str display_reading;
  struct msime_engine_str conversion;
  struct msime_engine_str caret_edit_prefix;
  struct msime_engine_str spelling_symbols;
  struct msime_engine_str nine_key_reading;
  struct msime_engine_str nine_key_strokes;
  struct msime_engine_str grid_helpcode_display;
} msime_engine_input_view_data;

// 当前页的一行候选（ABI 1.2），`msime_engine_input_candidate` 填写，字符串的有效期同 `msime_engine_input_view_data`。
typedef struct msime_engine_input_candidate_data {
  uint32_t struct_size;
  // `MSIME_ENGINE_INPUT_CANDIDATE_*` 的组合。
  uint32_t flags;
  // 这一行所属的代次（Candidate.id.generation）。
  uint64_t generation;
  // 这一行在页里的行号（就是传进来的那个）。
  uint32_t row;
  // 这一行在整代候选里的座位（Candidate.id.index），交给 `msime_engine_input_select` 的 `index`。
  uint32_t seat;
  // `MSIME_ENGINE_SOURCE_*`。
  uint32_t source;
  // 用户固定的位置 1..=5，没固定时 0。
  uint32_t fixed_position;
  struct msime_engine_str text;
  struct msime_engine_str code;
  struct msime_engine_str annotation;
  // 候选译文，没有时为空串。
  struct msime_engine_str translation;
  // 脚本插件给这一行加的注释，没有时为空串。
  struct msime_engine_str script_annotation;
} msime_engine_input_candidate_data;

// 一次焦点类调用（ABI 1.2），交给 `msime_engine_input_focus`。
typedef struct msime_engine_field {
  uint32_t struct_size;
  // `MSIME_ENGINE_FOCUS`、`_BLUR`、`_ACTIVATE`、`_DEACTIVATE` 或 `_TRAITS`。
  uint32_t op;
  // `TRAITS` 时的字段属性，`MSIME_ENGINE_TRAIT_*` 的组合；其余 op 不读。
  uint32_t traits;
} msime_engine_field;

// 日志回调，ABI 1.1 起。`message` 是一行 UTF-8 的警告（不带 `msime: ` 前缀和换行），NUL 结尾，`message_len` 是不含 NUL 的字节数；只在这次调用期间有效。`user_data` 是注册时交来的那个指针，库不碰它。
typedef void (*msime_engine_log_callback)(void *user_data, const char *message, size_t message_len);

// 停顿重排的一步（ABI 1.2），`msime_engine_input_settled_start`、`_settled_poll`、`_settled_rerank` 填写，对应 `msime_client_*_settled_rerank` 回复的 JSON（msime_client.h:985-999）。
typedef struct msime_engine_settled_result {
  uint32_t struct_size;
  // `MSIME_ENGINE_SETTLED_*`。
  uint32_t status;
  // `PENDING` 时轮询用的令牌；其余为 0。
  uint64_t token;
  // 候选顺序变了（非零）。
  uint32_t moved;
  // 当前组字和配置已经评过分（非零）。
  uint32_t current;
  // 这一步交回了新的视图（回复 JSON 里有 `view`），用 `msime_engine_input_view` 读。
  uint32_t view_changed;
  // 把结构体补齐到 8 字节的倍数，库写 0。
  uint32_t padding;
} msime_engine_settled_result;

// 收到按 (id,hash) 排序的 JSON 数组，每项只有 `id`、`hash`、`disabled`；仅回调期间有效。返回 OK 表示发布成功，其他值保留待发布状态，不记录回调错误文本。
typedef int32_t (*msime_engine_script_health_write)(void *context, const char *records, size_t len);

// 读回一个插件的持久存储（`persist_data`）：把内容写进 `buffer`（容量 `capacity`，库给足存储上限），长度写进 `*len`，存储代次写进 `*epoch`。返回 `MSIME_ENGINE_STORAGE_SAVED` 表示读到了（没有存储时长度为 0），`MSIME_ENGINE_STORAGE_FAILED` 时按空的处理。只在句柄的线程上调用。
typedef int32_t (*msime_engine_storage_read)(void *context,
                                             const char *plugin_id,
                                             size_t plugin_id_len,
                                             uint8_t *buffer,
                                             size_t capacity,
                                             size_t *len,
                                             uint64_t *epoch);

// 把一个插件的持久存储整份换成 `bytes`（`len` 为 0 时删掉）。`epoch` 是成功读回时拿到的代次，宿主在插件目录的锁里核对授权和代次再写。返回 `MSIME_ENGINE_STORAGE_SAVED`、`_REFUSED` 或 `_FAILED`。只在句柄的 owner 线程、显式 flush、失焦、替换或释放的安全点调用，不在按键路径或后台线程调用；异线程的 flush 只登记统计刷新。`REFUSED` 清空插件缓冲，`FAILED` 保留脏缓冲供重试，不把输入内容写进诊断。
typedef int32_t (*msime_engine_storage_write)(void *context,
                                              const char *plugin_id,
                                              size_t plugin_id_len,
                                              uint64_t epoch,
                                              const uint8_t *bytes,
                                              size_t len);

// 脚本插件持久存储的回调（ABI 1.2），交给 `msime_engine_input_scripts_set`。授权和存储代次由宿主（Go）管，库不读授权文件（设计 10.3 节 G5）。库在 `msime_engine_input_scripts_set` 期间复制这个结构体；`context` 和两个回调要一直有效，直到成功释放句柄或成功 `scripts_set` 替换。`STORAGE` 失败后句柄和旧上下文仍有效，宿主必须保留 worker 和旧上下文以重试；只有返回 `OK` 才能销毁旧上下文。回调内重入 free、set 或 flush 返回 `BUSY`，回调不得 panic 或跨语言展开。
typedef struct msime_engine_script_storage {
  uint32_t struct_size;
  // 原样交给两个回调，库不碰它。
  void *context;
  msime_engine_storage_read read;
  msime_engine_storage_write write;
} msime_engine_script_storage;

// 一次按键、命令或选择的结果（ABI 1.0）。调用前把 `struct_size` 设为 `sizeof(msime_engine_result)`；库写入 min(调用方大小, 库内大小) 个字节，把 `struct_size` 改成写入的大小，多出的部分清零。`commit` 和 `diagnostic` 借自会话，到同一会话下一次改变状态的调用为止有效。
typedef struct msime_engine_result {
  uint32_t struct_size;
  // 引擎接管了这一键（非零）。为零时宿主按自己的规则处理，例如把字符原样交给应用。
  uint32_t handled;
  // 有上屏文字（非零），文字在 `commit`；上屏的也可能是空串。
  uint32_t has_commit;
  // 诊断的稳定数字码（引擎的 `DiagnosticCode`）；0 是没有诊断，0xFFFF 是表外的文字。诊断不是失败：键照样处理了，只是学习没能存下之类。
  uint32_t diagnostic_code;
  // 调用之后的候选修订号，与 `msime_engine_state::revision` 相同。
  uint64_t revision;
  struct msime_engine_str commit;
  // 诊断的说明文字（英文），没有时为空串。
  struct msime_engine_str diagnostic;
} msime_engine_result;

// 组字状态（ABI 1.0），`msime_engine_state_get` 填写，收发规则同 `msime_engine_result`。字符串借自会话按修订号缓存的快照，`msime_engine_state_get`、`msime_engine_candidate_get` 这类只读调用不让它们失效。
typedef struct msime_engine_state {
  uint32_t struct_size;
  // 当前方案，`MSIME_ENGINE_SCHEME_*`。
  uint32_t scheme;
  // 候选修订号：每次可能改变候选的调用都让它变，从 0 起只增不减。按下标选择和取候选时原样交回。
  uint64_t revision;
  uint32_t candidate_count;
  // `MSIME_ENGINE_STATE_*` 的组合。
  uint32_t flags;
  // `MSIME_ENGINE_LOCAL_MODE_*`。
  uint32_t local_mode;
  // 组字光标在 `editing_text` 里的字节偏移。
  uint32_t caret_byte;
  // 整句改字的光标，按 `conversion` 的字（Unicode 标量）计：光标在第 `conversion_focus_start_scalar` 个字之前，`[start, end)` 是候选替换的那一段；不在改字时两者都是 0。
  uint32_t conversion_focus_start_scalar;
  uint32_t conversion_focus_end_scalar;
  // 给用户看的组字：全拼按音节分开（`ni'hao`），双拼默认是按键原文，本地模式与专用英文是按键原文。
  struct msime_engine_str preedit;
  // 按键原文（ASCII），`caret_byte` 指向它；为空就是没有在组字。
  struct msime_engine_str editing_text;
  // 整句改字时改好的整句，宿主在它非空时把它画在行内代替拼音。
  struct msime_engine_str conversion;
  // 此刻要按字符（`msime_engine_key_char`）而不是按标点交来的非字母键，见 README 的按键路由。
  struct msime_engine_str spelling_symbols;
} msime_engine_state;

// 一行候选（ABI 1.0），`msime_engine_candidate_get` 填写，收发规则同 `msime_engine_result`，字符串的有效期同 `msime_engine_state`。
typedef struct msime_engine_candidate {
  uint32_t struct_size;
  // 这一行的下标（就是传进来的那个）。
  uint32_t index;
  // `MSIME_ENGINE_SOURCE_*`。
  uint32_t source;
  // 给出这一行的方案，`MSIME_ENGINE_SCHEME_*`（五笔混拼里的拼音行是全拼）。
  uint32_t scheme;
  // `MSIME_ENGINE_CANDIDATE_*` 的组合。
  uint32_t flags;
  // 用户固定的位置 1..=5，没固定时 0。
  int32_t fixed_position;
  struct msime_engine_str word;
  // 这一行匹配的编码，按输入的写法（全拼是带 `'` 的音节）。
  struct msime_engine_str code;
  // 注释：辅助码或纠错提示，没有时为空串。
  struct msime_engine_str annotation;
  // 纠错读出的行：用户实际打的字母；其余为空串。
  struct msime_engine_str corrected_from;
} msime_engine_candidate;

#ifdef __cplusplus
extern "C" {
#endif // __cplusplus

// ABI 1.16 起。返回 `{debug_assertions:bool,scripts:bool}`；`scripts` 表示此目标编入了桌面解释器，不表示运行时开关已开启。查询不执行脚本或访问文件，任何线程均可调用；成功的 JSON 用 `msime_engine_string_free` 释放，失败保持输出指针原值。
//
// # Safety
// 非空 `output` 可写一个指针。
int32_t msime_engine_build_info(char **output);

// ABI 1.28 起。读取 Engine 所有者持有的候选释义词典并返回位置安全的结果。
//
// # Safety
// 非空的 `request`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
int32_t msime_engine_candidate_gloss(const char *request,
                                     size_t request_length,
                                     const char *resources,
                                     size_t resources_length,
                                     char **output);

// ABI 1.12 起。使用 Engine 的只读主词库把纯汉字文本转成可导入的拼音词条。
//
// # Safety
// 非空的 `text`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
int32_t msime_engine_dictionary_hans_entries(const char *text,
                                             size_t text_length,
                                             const char *resources,
                                             size_t resources_length,
                                             char **output);

// ABI 1.27 起。读取 Engine 主词库中一批汉字词条的拼音，Go 负责导入文本和结果编排。
int32_t msime_engine_dictionary_hans_lookup(const char *request,
                                            size_t request_length,
                                            const char *resources,
                                            size_t resources_length,
                                            char **output);

// ABI 1.21 起。调用既有 Engine 校验、拼音切分或工作代次读音，不编排业务、不修改词库。
// validate 返回 `{entry,problem}`，problem 仅为 Engine 固定校验原因；其他操作返回字符串。
// 输出用 `msime_engine_string_free` 释放。
// # Safety
// request 指向 length 个可读 UTF-8 字节，output 可写一个指针；失败不修改输出。
int32_t msime_engine_dictionary_entry(const char *request,
                                      size_t length,
                                      char **output);

// ABI 1.21 起。由路径和方案集合创建独占维护窗口，Go 完成前置校验后再打开。
// 窗口存活期间共享会话及另一维护请求均被拒绝。
// # Safety
// paths 指向 length 个可读 UTF-8 字节，writer 可写一个指针；失败不修改输出。
int32_t msime_engine_dictionary_writer_open(const char *paths,
                                            size_t length,
                                            struct msime_engine_dictionary_writer **writer);

// ABI 1.21 起。在维护窗口内调用个人编辑、内置权重、最多 128 项批量事务或 Engine 重置。
// 单项成功返回 true；批量外层提交后返回逐项布尔值，整块失败返回 STORAGE，交 Go 决定重试。
// # Safety
// writer 是存活句柄，调用不得并发或与 close 重叠；request 可读 length 字节，output 可写一个指针。
int32_t msime_engine_dictionary_writer_apply(struct msime_engine_dictionary_writer *writer,
                                             const char *request,
                                             size_t length,
                                             char **output);

// ABI 1.21 起。释放维护窗口，不删除稳定锁文件。
// # Safety
// writer 是本库 open 返回且尚未 close 的句柄，调用期间无其他操作。
int32_t msime_engine_dictionary_writer_close(struct msime_engine_dictionary_writer *writer);

// ABI 1.19 起。读取个人、码表、导出或语言资源的一页，不执行宿主列表筛选或文本导出。
// 返回原语行、`has_more`、`available`；能判定来源的原语另含 `user_inserted`，导出不伪造来源。
// 输出用 `msime_engine_string_free` 释放。
// 路径与请求各至多 64 KiB，每次读取持有共享租约。分页边界沿用各 Engine 原语。
// ABI 1.20 起追加 `export_all`，带 `include_learned_pinyin`，沿用全库顺序分页且不输出来源。
//
// # Safety
// 输入指针指向指定长度的 UTF-8 字节，`output` 可写一个指针；失败不修改输出。
int32_t msime_engine_dictionary_read(const char *paths_json,
                                     size_t paths_length,
                                     const char *request_json,
                                     size_t request_length,
                                     char **output);

// ABI 1.14 起。按启用方案和代次读取词库列表，当前支持无查询筛选的 `list`。
//
// # Safety
// `paths_json`、`request_json` 指向指定长度的 UTF-8 字节，`output` 可写一个指针。
int32_t msime_engine_dictionary_request(const char *paths_json,
                                        size_t paths_length,
                                        const char *request_json,
                                        size_t request_length,
                                        char **output);

// 计算用户词库日志的精确 SHA-256 修订号并交回 UTF-8 十六进制字符串。
//
// 这是只读调用，不创建或替换词库文件。返回的字符串由
// `msime_engine_string_free` 释放，失败时不改输出。
//
// # Safety
// `paths` 按 `msime_engine_paths` 的 `struct_size` 约定可读，`revision` 可写一个指针。
int32_t msime_engine_dictionary_state_revision(const struct msime_engine_paths *paths,
                                               char **revision);

// ABI 1.22 起。读取本机学习记录和输入习惯的条数，不修改任何文件。
// `habits` 为 `-1` 表示输入习惯日志不可读；学习记录本身不可读时整个调用失败。
//
// # Safety
// `paths` 按 `msime_engine_paths` 的 `struct_size` 约定可读，`count` 与 `habits` 可各写一个 `uint64_t`。
int32_t msime_engine_dictionary_learning_count(const struct msime_engine_paths *paths,
                                               uint64_t *count,
                                               int64_t *habits);

// ABI 1.23 起。只读扫描 Engine 的输入习惯表，交给 Go 写入本地备份文件。
// `skipped` 是日志中不适合写入备份格式的行数，学习表读取失败时整个调用失败。
//
// # Safety
// `paths` 按 `msime_engine_paths` 的 `struct_size` 约定可读，`callback` 在调用期间有效，`skipped` 可写一个 `uint64_t`。
int32_t msime_engine_dictionary_learning_habits(const struct msime_engine_paths *paths,
                                                msime_engine_learning_habit_callback callback,
                                                void *user_data,
                                                uint64_t *skipped);

// ABI 1.24 起。只读扫描词库学习状态，交给 Go 生成本地快照记录。
int32_t msime_engine_dictionary_state_stream(const struct msime_engine_paths *paths,
                                             msime_engine_learning_habit_callback callback,
                                             void *user_data);

// ABI 1.25 起。在独占维护窗口内合并 Go 交付的本地快照学习记录。
int32_t msime_engine_dictionary_state_merge(const struct msime_engine_paths *paths,
                                            uint32_t main_dictionary,
                                            uint32_t maximum_records,
                                            msime_engine_snapshot_record_callback callback,
                                            void *user_data,
                                            char **output);

// ABI 1.26 起。在独占维护窗口内合并 Go 交付的输入习惯备份记录。
int32_t msime_engine_dictionary_learning_habits_merge(const struct msime_engine_paths *paths,
                                                      uint32_t maximum_records,
                                                      msime_engine_snapshot_record_callback callback,
                                                      void *user_data,
                                                      char **output);

// ABI 1.5 起。在新建的 `generation` 目录中从 Go 回调流暂存一整代词库状态。
// 成功时交回 `{resources,user_data,cache,dictionaries}` JSON，使用 `msime_engine_string_free` 释放。
//
// # Safety
// 所有字符串按对应长度可读，`callback` 在调用期间可安全执行，`output` 可写一个指针。
int32_t msime_engine_snapshot_stage(const struct msime_engine_paths *paths,
                                    const char *generation,
                                    size_t generation_len,
                                    const char *content_id,
                                    size_t content_id_len,
                                    uint32_t maximum_records,
                                    uint32_t schemes,
                                    msime_engine_snapshot_record_callback callback,
                                    void *user_data,
                                    char **output);

// ABI 1.3 起。执行云剪贴板或输入习惯同步驱动的一步，输入沿用旧宿主的 `{start,keystore?,device_name?,domain?}` 或 `{resume,response,domain?}`，输出为 `{request,state,keystore}`、`{done,keystore}` 或 `{error,keystore}`。domain 缺省为 clipboard，也接受 learning；不联网、不读写文件。输入最多 16 MiB，容纳 2 MiB HTTP 正文经 JSON 转义后的最坏六倍膨胀和驱动状态；宿主仍须单独遵守 HTTP 正文上限。非法请求为 INVALID_ARGUMENT，随机源失败为 FAILED，未编入 clipboard-codec 为 UNSUPPORTED。输出含私钥状态，仅可在受信进程内存中持有，用 msime_engine_string_free 释放；失败不改输出。
//
// # Safety
// request 指向 len 个可读字节；json 可写一个指针。
int32_t msime_engine_e2e_drive(const char *request,
                               size_t len,
                               char **json);

// ABI 1.3 起。检查不透明密钥串：`{op:"valid",domain?,value}` 返回布尔值，`{op:"other_identity",domain?,value,stored?}` 返回冲突的原 stored 字符串或 null，与 Rust 驱动的身份比较共用实现。domain 缺省为 clipboard，也接受 learning；输入最多 64 KiB，不生成密钥、不返回解码私钥、不做 I/O。非法结构为 INVALID_ARGUMENT，未编入 clipboard-codec 为 UNSUPPORTED；输出用 msime_engine_string_free 释放，失败不改输出。
//
// # Safety
// request 指向 len 个可读字节；json 可写一个指针。
int32_t msime_engine_e2e_keystore(const char *request,
                                  size_t len,
                                  char **json);

// ABI 1.6 起。读取 Engine 资源目录中的本地表情、颜文字和符号目录。请求沿用 `emoji_catalog_request` 的 JSON 形状，插件组请求返回 UNSUPPORTED，由宿主读取插件目录。输出是未包 envelope 的 JSON value，由 `msime_engine_string_free` 释放。
//
// # Safety
// `query` 与 `resources` 指向各自长度的可读 UTF-8 字节，`output` 可写一个指针。
int32_t msime_engine_emoji_catalog(const char *query,
                                   size_t query_length,
                                   const char *resources,
                                   size_t resources_length,
                                   char **output);

// ABI 1.7 起。读取 Engine 的英文补全与纠错词库。请求沿用 `english_completions_request` 的 JSON 形状，输出是未包 envelope 的 JSON value。
//
// # Safety
// `request` 与 `resources` 指向各自长度的可读 UTF-8 字节，`output` 可写一个指针。
int32_t msime_engine_english_completions(const char *request,
                                         size_t request_length,
                                         const char *resources,
                                         size_t resources_length,
                                         char **output);

// ABI 1.10 起。读取资源旁的中英文拆词表并生成候选的英文逐词释义。
//
// # Safety
// 非空的 `request`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
int32_t msime_engine_gloss_breakdown(const char *request,
                                     size_t request_length,
                                     const char *resources,
                                     size_t resources_length,
                                     char **output);

// ABI 1.27 起。只读查询资源旁的英文释义片段，供 Go 完成拆词和结果编排。
// Engine 仍是两张释义 SQLite 表的唯一所有者，输入是已去重的片段列表。
//
// # Safety
// 非空的 `request`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
int32_t msime_engine_gloss_lookup(const char *request,
                                  size_t request_length,
                                  const char *resources,
                                  size_t resources_length,
                                  char **output);

// ABI 1.9 起。对一组 420×420 画布上的笔画执行单字识别。多字分格由宿主保留。
//
// # Safety
// 两个输入指针分别指向对应长度的可读 UTF-8 字节，`output` 可写一个指针。
int32_t msime_engine_handwriting_local(const char *request,
                                       size_t request_length,
                                       const char *model,
                                       size_t model_length,
                                       char **output);

// ABI 1.2 起。`builtin_table {name}` 返回内置双拼表（`custom` 为 null），`custom_check {profile}` 返回第一个结构化问题（可用为 null）。其余 op 返回 UNSUPPORTED。请求顶层拒绝多余字段，结构字段重复按 serde 拒绝，表内单位重复按 BTreeMap 末值语义处理；JSON 值与设置宿主相同，输出用 `msime_engine_string_free` 释放。
//
// # Safety
// request 指向 len 个可读字节；json 可写一个指针。失败时不改输出。
int32_t msime_engine_shuangpin_tables(const char *request_json,
                                      size_t len,
                                      char **json);

// ABI 1.2 起。按 `{user_data, dictionaries}` 的两个绝对目录取引擎的词库访问租约。SESSION/SESSION_READ_ONLY 为共享，MAINTENANCE 为独占；0 毫秒只试一次，忙时至多等 timeout_ms，之后返回 BUSY。只读模式只打开已存在的锁文件，不创建目录或锁文件。锁文件由引擎维护，释放时不删除。
//
// 租约不绑定创建线程，任意线程均可释放。路径非绝对、模式/JSON 不合法为 INVALID_ARGUMENT，引擎返回的文件系统失败为 STORAGE，NULL 输入/输出为 NULL，panic 为 PANIC；失败时不改输出。
//
// # Safety
// paths_json 指向 len 个可读字节；lease 可写一个指针。成功交回的句柄只释放一次，不得在释放后继续使用。
int32_t msime_engine_lease_acquire(const char *paths_json,
                                   size_t len,
                                   uint32_t mode,
                                   uint32_t timeout_ms,
                                   struct msime_engine_lease **lease);

// 释放进程级词库访问租约，任意线程可调用；NULL 返回 NULL。释放后句柄失效，锁文件仍保留。
//
// # Safety
// lease 是本库 acquire 成功交回且尚未释放的句柄，调用期间没有别的线程释放同一份句柄。
int32_t msime_engine_lease_release(struct msime_engine_lease *lease);

// 从版本化宿主文档创建绑定当前线程的输入句柄。
//
// # Safety
// `host_json` 指向 `len` 个可读字节，`input` 非空时可写一个句柄指针。
int32_t msime_engine_input_new(const char *host_json,
                               size_t len,
                               struct msime_engine_input **input);

// 从独立的宿主文档与已解析 G5 表构造 owner 句柄。初始表在 Runtime 创建前安装，首帧 generation 为 0；之后的 tables_set 仍刷新并递增代次。两个 UTF-8 缓冲独立校验：host_json 保留原字节上限，tables_json 与 live 表解码相同，不套用偏好文档总上限，必须是对象。初始表里的 typing_effect 覆盖宿主文档同名设置。
//
// # Safety
// 两个非空输入指针各有对应长度的可读字节；input 非空时可写一个句柄指针。失败时先清空输出，成功句柄属于调用线程。
int32_t msime_engine_input_new_with_tables(const char *host_json,
                                           size_t len,
                                           const char *tables_json,
                                           size_t tables_len,
                                           struct msime_engine_input **input);

// 只在创建线程释放句柄；NULL 是空操作，忙的句柄保持有效，panic 过的句柄仍可释放。首次释放先撤销落定任务并一次性发送 destroy 生命周期；脚本写回失败返回 `STORAGE`，句柄进入 closing，只允许显式 owner flush 和重试 free，普通入口返回 `STORAGE`。失败后旧存储上下文及 owner worker 必须保留，成功返回 `OK` 后才能销毁；重试不重复 destroy 或统计结算。
//
// # Safety
// `input` 是 NULL 或尚未释放的输入句柄。
int32_t msime_engine_input_free(struct msime_engine_input *input);

// 当前线程立即刷新空闲句柄及 owner 脚本存储；其余线程和忙句柄只登记统计刷新，在自己的下一次调用入口处理统计，不在按键入口调用 C 存储。closing 句柄可显式重试存储写回，存储回调内重入返回 `BUSY`；最后刷新 spool 和调用线程的个人学习。
int32_t msime_engine_flush_all(void);

// 更新偏好；NULL 且长度为零时重读创建时指定的偏好目录。
//
// # Safety
// 句柄有效，非空的 `doc` 至少有 `len` 个可读字节。
int32_t msime_engine_input_reload(struct msime_engine_input *input, const char *doc, size_t len);

// 按冻结的种类派发一个键；CHAR/TOUCH 的非 ASCII Unicode 标量在 P1 返回 UNSUPPORTED。
//
// # Safety
// 句柄有效，`key` 和可选 `result` 满足其 `struct_size` 声明的读写范围。
int32_t msime_engine_input_key(struct msime_engine_input *input,
                               const struct msime_engine_key_event *key,
                               struct msime_engine_input_result *result);

// 派发宿主命令编号；它与 v1 核心层命令编号是两套编号。
//
// # Safety
// 句柄有效，可选输出满足结构体布局约定。
int32_t msime_engine_input_command(struct msime_engine_input *input,
                                   uint32_t command,
                                   struct msime_engine_input_result *result);

// 在指定候选代次上选择、编辑或固定排位。
//
// # Safety
// 句柄有效，可选输出满足结构体布局约定。
int32_t msime_engine_input_select(struct msime_engine_input *input,
                                  uint64_t generation,
                                  uint32_t index,
                                  uint32_t op,
                                  int32_t position,
                                  struct msime_engine_input_result *result);

// 以词定字，选择指定候选的首字或尾字。
//
// # Safety
// 句柄有效，可选输出满足结构体布局约定。
int32_t msime_engine_input_select_edge(struct msime_engine_input *input,
                                       uint64_t generation,
                                       uint32_t index,
                                       uint32_t edge,
                                       struct msime_engine_input_result *result);

// 借出当前热路径视图；下一次 owner 调用作废其中的字符串。
//
// # Safety
// 句柄有效，输出结构体满足布局约定。
int32_t msime_engine_input_view(struct msime_engine_input *input,
                                struct msime_engine_input_view_data *view);

// 按页内行号借出候选，seat 才是选择函数所需的整代座位。
//
// # Safety
// 句柄有效，输出结构体满足布局约定。
int32_t msime_engine_input_candidate(struct msime_engine_input *input,
                                     uint64_t generation,
                                     uint32_t row,
                                     struct msime_engine_input_candidate_data *candidate);

// 序列化 runtime 的 view_value，与 msime_client_view 使用相同的 Value 和 serde_json 序列化器。
//
// # Safety
// 句柄有效，`json` 非空时可写一个字符串指针。
int32_t msime_engine_input_view_json(struct msime_engine_input *input,
                                     char **json);

// count=0 取完整候选，否则取指定范围；范围操作可能释放暂扣尾部并更换代次。
//
// # Safety
// 句柄有效，`json` 非空时可写一个字符串指针。
int32_t msime_engine_input_candidates_json(struct msime_engine_input *input,
                                           uint32_t start,
                                           uint32_t count,
                                           char **json);

// 设置临时会话模式；applied 可为 NULL，否则接收实际启用的位或数值。
//
// # Safety
// 句柄有效，非空的 applied 可写一个 i64。
int32_t msime_engine_input_set_mode(struct msime_engine_input *input,
                                    uint32_t mode,
                                    int64_t value,
                                    int64_t *applied);

// 聚焦、激活或更新字段属性；不派发虚构的按键。
//
// # Safety
// 句柄有效，输入及可选输出满足结构体布局约定。
int32_t msime_engine_input_focus(struct msime_engine_input *input,
                                 const struct msime_engine_field *field,
                                 struct msime_engine_input_result *result);

// 经相同派发链清掉会话缓存。
//
// # Safety
// 句柄有效。
int32_t msime_engine_input_reset_cache(struct msime_engine_input *input);

// 取走自上次以来 runtime 已推导的生命周期事件。
//
// # Safety
// 句柄有效，非空 json 可写一个字符串指针。
int32_t msime_engine_input_take_events(struct msime_engine_input *input, char **json);

// 按本会话特效设置推进连击，包含不走 PRESS 的 COMMIT 和 DELETE 事件。
//
// # Safety
// 句柄有效，非空 answer 可写一个 u32。
int32_t msime_engine_input_typing_effect(struct msime_engine_input *input,
                                         uint32_t event,
                                         uint32_t *answer);

// 注册或清掉触点几何。
//
// # Safety
// 句柄有效，非空 json 指向 len 个可读字节。
int32_t msime_engine_input_set_key_geometry(struct msime_engine_input *input,
                                            const char *json,
                                            size_t len);

// 派发网格键或网格辅助码操作。
//
// # Safety
// 句柄有效，可选输出满足结构体布局约定。
int32_t msime_engine_input_grid_key(struct msime_engine_input *input,
                                    uint32_t key,
                                    uint32_t op,
                                    struct msime_engine_input_result *result);

// 按候选代次选择九键拼写；SET_FILTER 在 P1 保留为 UNSUPPORTED。
//
// # Safety
// 句柄有效，arg 非空时有 len 个可读字节，可选输出满足布局约定。
int32_t msime_engine_input_nine_key(struct msime_engine_input *input,
                                    uint32_t op,
                                    uint64_t generation,
                                    uint32_t index,
                                    const char *_arg,
                                    size_t _len,
                                    struct msime_engine_input_result *result);

// 派发一笔滑行输入。请求 JSON 与旧 `msime_client_glide` 相同。
//
// # Safety
// 句柄有效，非空 `request` 指向 `len` 个可读字节，可选输出满足结构体布局约定。
int32_t msime_engine_input_glide(struct msime_engine_input *input,
                                 const char *request,
                                 size_t len,
                                 struct msime_engine_input_result *result);

// 宿主自动补全了闭标点后，通知引擎平衡对应的 ASCII 开标点。
//
// # Safety
// 句柄有效，opening 有 len 个可读字节，可选输出满足布局约定。
int32_t msime_engine_input_balance_paired(struct msime_engine_input *input,
                                          const char *opening,
                                          size_t len,
                                          struct msime_engine_input_result *result);

// ABI 1.11 起。查询或写入 Engine 所有的私有已学习释义。
//
// # Safety
// 非空的 `request` 指向 `length` 个可读 UTF-8 字节，非空的 `output` 可写一个指针。
int32_t msime_engine_learned_translation(const char *request,
                                         size_t length,
                                         char **output);

// 运行时这份库的 ABI 版本：`(major << 16) | minor`。主版本与编译时的 `MSIME_ENGINE_ABI_MAJOR` 不同就不要用它；次版本比编译时小时，后加的函数不可用。
uint32_t msime_engine_abi_version(void);

// 库的发布版本，静态的 NUL 结尾字符串，不要释放。
const char *msime_engine_version(void);

// 本线程上一次调用失败的说明（英文，NUL 结尾），没有失败时是空串。有效到本线程下一次调用这个库为止（调它自己除外），不要释放。
const char *msime_engine_last_error(void);

// 释放库交出的字符串（选项以外的 JSON、路径）。NULL 什么也不做。不要用 `free()`，库和调用方可能用不同的分配器。
//
// # Safety
// `text` 是 NULL 或这个库交出、还没释放过的字符串。
void msime_engine_string_free(char *text);

// ABI 1.1 起。把引擎的警告日志交给 `callback`，`callback` 为 NULL 时回到缺省：写到标准错误，每行前缀 `msime: `。日志是进程级的：所有会话和库的后台线程记的都交给它，再注册一次就换掉上一个。
//
// 回调可能在任何线程上被调用，也可能在几个线程上同时被调用，要自己处理并发；要尽快返回，不要在里面调这个库的任何函数（在回调里调本函数返回 `MSIME_ENGINE_BUSY`，回调期间同一线程上再记的日志被丢掉）。回调不能抛出 C++ 异常或 `longjmp` 出去。
//
// 本函数返回之后，旧回调没有还在执行的调用，以后也不会再被调用，旧的 `user_data` 可以释放；新回调在注册期间要一直可调，`user_data` 一直有效，直到用别的回调或 NULL 换掉它。进程退出前不必换回缺省。
//
// # Safety
// `callback` 是 NULL，或者在它被换掉之前一直可以在任何线程上以 `user_data` 调用的函数。
int32_t msime_engine_set_log_callback(msime_engine_log_callback callback,
                                      void *user_data);

// 准备运行时：在 `user_data/dictionaries/<content_id>` 原子地准备一个代次（从 `resources` 复制工作词库并回放学习日志），已就绪的代次只补回放。`content_id` 是 1 到 128 个 `[0-9A-Za-z_-]`，随包数据变了就换一个；带点的版本号要先换掉点（`dict-v2_0_39`）。三个根目录必须是绝对路径、互不重叠。`paths.dictionaries` 不读。按全部方案准备：`resources` 里必须有 `msime-pinyin.db` 和 `msime-english.db`；只用其中几个方案时用 `msime_engine_prepare_runtime_for`，只带那几个方案的数据。成功时把代次目录写进 `*dictionaries`（可以是 NULL），用 `msime_engine_string_free` 释放；建会话时它就是 `paths.dictionaries`。
//
// # Safety
// `paths` 按 `struct_size` 约定可读；`content_id` 指向 `content_id_len` 个可读字节；`dictionaries` 是 NULL 或可写一个指针。
int32_t msime_engine_prepare_runtime(const struct msime_engine_paths *paths,
                                     const char *content_id,
                                     size_t content_id_len,
                                     char **dictionaries);

// ABI 1.1 起。同 `msime_engine_prepare_runtime`，只为 `schemes` 里的方案准备：`resources` 只要有这些方案读的词库。`schemes` 的第 n 位是序号为 n 的方案（`1u << MSIME_ENGINE_SCHEME_KOREAN`），要与会话选项的 `enabled_schemes` 相同，不能是 0，不认识的位是 `MSIME_ENGINE_INVALID_ARGUMENT`。有全拼、双拼或五笔时与 `msime_engine_prepare_runtime` 相同，要 `msime-pinyin.db` 和 `msime-english.db`；没有时两者都不要求，`resources` 带了 `msime-english.db` 就照样复制进代次（专用英文的补全与回车学词用它），没带时代次里没有它。日文的 `msime-japanese.dat` 和粤语、注音、笔画的语言库不经过代次，会话从 `resources` 或选项给的路径直接读。
//
// # Safety
// 同 `msime_engine_prepare_runtime`。
int32_t msime_engine_prepare_runtime_for(const struct msime_engine_paths *paths,
                                         const char *content_id,
                                         size_t content_id_len,
                                         uint32_t schemes,
                                         char **dictionaries);

// 立刻写下所有排着的个人上下文学习（平时延迟约 2 秒写）。`flags` 带 `MSIME_ENGINE_FLUSH_STOP_THREAD` 时再停掉后台写线程并等它结束：卸载库、退出进程前用。
int32_t msime_engine_flush_learning(uint32_t flags);

// 内存告警时调：放掉进程级缓存里没有会话在用的日文模型和个人学习模型。正在用的会话不受影响。
int32_t msime_engine_release_caches(void);

// 关掉所有线程上缓存着的空闲数据库连接。删除或替换数据目录之前调；正被某次调用用着的连接在那次调用结束时关。
int32_t msime_engine_close_databases(void);

// 把模型的字节直接交给引擎，给没有文件系统或想自己读文件的宿主。`kind` 是 `MSIME_ENGINE_MODEL_*`，`path` 是会话读这个模型的位置（日文是 `resources/msime-japanese.dat` 或选项 `language_dictionaries.japanese`）。`bytes` 为 NULL 且 `bytes_len` 为 0 时撤掉之前交的那份。字节不是合法模型时 `MSIME_ENGINE_INVALID_ARGUMENT`，什么也不改。库复制一份，调用返回后 `bytes` 可以释放。
//
// # Safety
// `path` 指向 `path_len` 个可读字节；`bytes` 是 NULL 或指向 `bytes_len` 个可读字节。
int32_t msime_engine_preload_model(uint32_t kind,
                                   const char *path,
                                   size_t path_len,
                                   const uint8_t *bytes,
                                   size_t bytes_len);

// 列出个人词典（用户自己加的词，含自动造的词），按种类、编码、词排序，从第 `offset` 条起最多 `limit` 条（`limit` 为 0 时取 100）。`flags` 是 `MSIME_ENGINE_USER_DICT_*`。结果是 JSON：`{"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":100000}],"has_more":false}`，用 `msime_engine_string_free` 释放。
//
// # Safety
// `paths` 按 `struct_size` 约定可读；`json` 可写一个指针。
int32_t msime_engine_user_dict_list(const struct msime_engine_paths *paths,
                                    uint32_t offset,
                                    uint32_t limit,
                                    uint32_t flags,
                                    char **json);

// ABI 1.1 起。按 `msime_engine_user_dict_edit` 收新词条（`replacement`）的同一套规则检查一条词条，不碰任何文件，也不需要路径：输入是一条 `{"kind": "pinyin", "key": "NI HAO", "value": "你好", "weight": 100000}`（`weight` 可以省略），合法时把规范化后的词条写进 `*normalized_json`（编码换成小写，拼音编码里的空格换成 `'`：`NI HAO` 成为 `ni'hao`），用 `msime_engine_string_free` 释放。词条不合法时返回 `MSIME_ENGINE_INVALID_ARGUMENT`，`msime_engine_last_error` 是引擎给的英文原因（例如 `Use complete pinyin syllables separated by apostrophes or spaces`），可以直接显示给用户；`*normalized_json` 不写。给前端在用户填编辑框时就提示，不必等到真的写入。
//
// # Safety
// `entry_json` 指向 `entry_len` 个可读字节；`normalized_json` 可写一个指针。
int32_t msime_engine_user_dict_validate(const char *entry_json,
                                        size_t entry_len,
                                        char **normalized_json);

// 改个人词典：`{"previous": 条目或 null, "replacement": 条目或 null, "request_id": "..."}`，previous 为 null 是新增，replacement 为 null 是删除，都有是替换（previous 必须与列表里的那条完全相同）。`request_id`（1 到 128 个 `[A-Za-z0-9_-]`，可以省略）让同一次编辑重试时不重复生效。还有会话开着（本进程或别的进程，包括 msime 自己的输入法）时返回 `MSIME_ENGINE_BUSY`，什么也不写：先释放这些路径上的会话。
//
// # Safety
// `paths` 按 `struct_size` 约定可读；`edit_json` 指向 `edit_len` 个可读字节。
int32_t msime_engine_user_dict_edit(const struct msime_engine_paths *paths,
                                    const char *edit_json,
                                    size_t edit_len);

// 清空学到的一切：换回随包的工作词库、清空学习日志。和 `msime_engine_prepare_runtime` 一样要求 `resources` 里有 `msime-pinyin.db` 和 `msime-english.db`；代次是用 `msime_engine_prepare_runtime_for` 准备的，就用 `msime_engine_reset_learning_for` 传同一个方案集合。还有会话开着时返回 `MSIME_ENGINE_BUSY`，什么也不换。
//
// # Safety
// `paths` 按 `struct_size` 约定可读。
int32_t msime_engine_reset_learning(const struct msime_engine_paths *paths);

// ABI 1.1 起。同 `msime_engine_reset_learning`，只换回 `schemes` 读的词库，规则与 `msime_engine_prepare_runtime_for` 相同：没有全拼、双拼、五笔时不要求 `msime-pinyin.db`，`msime-english.db` 在 `resources` 里有才换回，都没有时只清空日志。`schemes` 的写法同 `msime_engine_prepare_runtime_for`。
//
// # Safety
// `paths` 按 `struct_size` 约定可读。
int32_t msime_engine_reset_learning_for(const struct msime_engine_paths *paths,
                                        uint32_t schemes);

// 安装或清除只驻留本会话内存的 AI 凭据，并绑定当前请求的 endpoint。空文本清除凭据；变化时撤销旧 AI 候选与查询，同值调用不改变组字。凭据不写回偏好，也不进入待发查询 JSON。
//
// # Safety
// `input` 是 owner 线程持有的有效句柄；`token` 在非空时指向 `len` 个可读字节。
int32_t msime_engine_input_set_ai_credential(struct msime_engine_input *input,
                                             const char *token,
                                             size_t len);

// 复制待发查询；CLOUD/AI 不含地址、凭据或 provider 配置，只带业务查询与不透明配置摘要。对外云请求描述符和 provider codec 接口留到 P1D-02；VOICE 开始一轮识别并返回 `{generation}`。字符串用 `msime_engine_string_free` 释放。
//
// # Safety
// 句柄有效，`query_json` 非空且可写一个指针；输入句柄仍须由 owner 线程调用。
int32_t msime_engine_input_pending_query(struct msime_engine_input *input,
                                         uint32_t online_kind,
                                         char **query_json);

// 应用一份回包。CLOUD/AI 使用 `{op,query,source?,candidate?|candidates?|body?}`，op 为 candidate、candidates、cloud_response 或 resolve；cloud_response 还必须提供调用方原有的 `provider_json` 配置对象，摘要须与复制的查询一致，其余 op 禁止带该字段。TRANSLATION/GLOSS 使用旧宿主的 `{text,translation,gloss?}` 对象数组，GLOSS 缺省标为释义；VOICE 使用 `{text}` 对象。`result.answer` 表示是否应用，过时的 runtime 回包不改视图。
//
// `generation` 原样取对应 `pending_query` 的字段：CLOUD/AI 是核心在线查询代次，TRANSLATION/GLOSS 是候选页代次，VOICE 是独立语音 token；不能用统一的 View 或 result.generation 代替。
//
// # Safety
// 句柄有效，`json` 有 `len` 个可读字节，可选 result 满足 `struct_size` 约定。
int32_t msime_engine_input_apply_online(struct msime_engine_input *input,
                                        uint64_t generation,
                                        uint32_t online_kind,
                                        const char *json,
                                        size_t len,
                                        struct msime_engine_input_result *result);

// 清除来源 0/1 的在线行、取消语音，或按旧空翻译数组语义清掉全部翻译和释义。
//
// # Safety
// 句柄有效，可选 result 满足 `struct_size` 约定。
int32_t msime_engine_input_clear_online(struct msime_engine_input *input,
                                        uint32_t online_kind,
                                        struct msime_engine_input_result *result);

// ABI 1.8 起。读取 Engine 资源目录旁的英文与多语言读音表，查询请求沿用 `pronunciation_request` 的 JSON 形状。
//
// # Safety
// `request` 与 `resources` 指向各自长度的可读 UTF-8 字节，`output` 可写一个指针。
int32_t msime_engine_pronunciation(const char *request,
                                   size_t request_length,
                                   const char *resources,
                                   size_t resources_length,
                                   char **output);

// ABI 1.27 起。只读查询 Engine 所有的读音数据库，供 Go 完成释义解析和结果编排。
//
// # Safety
// 非空的 `request`、`resources` 分别指向指定长度的可读 UTF-8 字节，非空的 `output` 可写一个指针。
int32_t msime_engine_pronunciation_lookup(const char *request,
                                          size_t request_length,
                                          const char *resources,
                                          size_t resources_length,
                                          char **output);

// 为随后创建、且没有显式模型路径的独立会话登记 `{rerank_models?, settled_model?}`。ONNX 目录由宿主核验，120 MiB 门槛仍在模型加载时读取本进程实际内存；JSON 不接受内存预算参数。
//
// # Safety
// `spec_json` 指向 `len` 个可读字节。
int32_t msime_engine_rerank_mount(const char *spec_json,
                                  size_t len);

// 清空模型缺省位置并释放全部 ONNX 进程缓存，包括显式路径加载的模型；现存会话持有的模型仍可使用。重复调用成功。
int32_t msime_engine_rerank_unmount(void);

// 启动当前会话的落定重排；同一会话的重复启动沿用原令牌。
//
// # Safety
// 句柄有效，`result` 非空且满足其 `struct_size` 声明的可写范围。
int32_t msime_engine_input_settled_start(struct msime_engine_input *input,
                                         struct msime_engine_settled_result *result);

// 收取本会话令牌；`accept` 只接受 0/1，拒绝时归还模型且不改候选，未知或旧令牌返回 DONE/current=0。
//
// # Safety
// 句柄有效，`result` 非空且满足其 `struct_size` 声明的可写范围。
int32_t msime_engine_input_settled_poll(struct msime_engine_input *input,
                                        uint64_t token,
                                        int32_t accept,
                                        struct msime_engine_settled_result *result);

// 在调用线程按与 `msime_client_rerank_settled` 相同的路径重排，返回 DONE 及候选是否移动。
//
// # Safety
// 句柄有效，`result` 非空且满足其 `struct_size` 声明的可写范围。
int32_t msime_engine_input_settled_rerank(struct msime_engine_input *input,
                                          struct msime_engine_settled_result *result);

// ABI 1.18 起。首次运行时报告旧健康文件是否存在（0 或 1）；存在则下一次显式发布清除上一进程的旧记录。不访问文件，不立即调用写回；未挂 owner 计划、未选择生命周期或脚本开关关闭时不接管。
//
// # Safety
// `input` 是当前线程持有的有效输入句柄。
int32_t msime_engine_input_scripts_health_adopt(struct msime_engine_input *input,
                                                uint32_t existing);

// ABI 1.18 起。在失焦、显式重载或关闭前的安全点发布停用记录；没有变化不回调。只含四类停用，不含失败次数、具体原因或文本。写失败或同域仍在发布时返回 STORAGE，下次重试；回调期间的新变化保留，同一配置域的并发发布不覆盖在途快照。未挂 owner 计划、未选择生命周期或从未启用和接管时不发布；已接管的待发布变化关闭开关后仍写回。此调用不释放句柄，关闭写回失败后也可重试。
//
// # Safety
// `input` 有效；非空 `write` 和 `context` 仅在本次同步调用期间有效，回调不得展开，不能重入同一会话。
int32_t msime_engine_input_scripts_health_flush(struct msime_engine_input *input,
                                                msime_engine_script_health_write write,
                                                void *context);

// ABI 1.18 起。只执行一次 destroy，写回存储并发布其间产生的停用记录，全部成功后才释放 owner 句柄。任一写回失败返回 STORAGE，保留已关闭的句柄；仅可重试本函数或显式安全点写回，不能重新输入，也不能改用旧 free 丢弃诊断。
//
// # Safety
// `input` 为空或属于当前线程；非空 `write` 及上下文仅在本次同步调用期间有效，回调不得展开或重入同一会话。
int32_t msime_engine_input_free_with_script_health(struct msime_engine_input *input,
                                                   msime_engine_script_health_write write,
                                                   void *context);

// ABI 1.15 起。按运行时相同的 ABI、提案和资源规则只校验 Wasm，不实例化、不执行、不读写文件。声明是 `{permissions:[...],hooks:[...],memory_pages?:16}` 对象，限 16 KiB，拒绝未知或重复字段、未知或重复枚举项；模块限 256 KiB。成功校验写出 JSON `null`，模块不合规写出 `{reason,detail}`；两者状态码均为 OK，`reason` 为封闭诊断码，`detail` 仅供作者展示、可能包含模块名称，不应记录日志。参数错误、panic 或不支持脚本时返回非零状态且保持输出指针不变。结果用 `msime_engine_string_free` 释放。可在任意线程调用，不受进程脚本启停开关影响。
//
// # Safety
// 非空输入指向指定长度的可读字节，非空 `output` 可写一个指针；函数不保留输入借用。
int32_t msime_engine_script_validate(const uint8_t *module,
                                     size_t module_length,
                                     const char *declaration_json,
                                     size_t declaration_length,
                                     char **output);

// 原子替换 owner 的已解析脚本绑定。ABI 1.17 起每个包可带 `pending:true`，保留等待项的授权位置、声明与同哈希缓存，不把空模块提交编译；此时 module/data 必须为空。顶层可带 `grants_revision:{epoch,value}`，两字段小于 2^53；整份计划成功后才观察代次，仅更大代次恢复该配置域的熔断。输入是 `{packs:[{id,hash,module,declaration:{permissions,hooks,memory_pages?},granted,commands?,settings?,data?}]}`，`module` 和 `data` 仅接受二进制字节数组，不接受 WAT。先解析整份输入，再释放旧实例并写回旧缓冲；旧写回失败返回 STORAGE，旧句柄和旧回调上下文仍唯一有效，宿主须保留它们以显式重试。只有返回 OK 后才能销毁旧上下文。绑定不会隐式选择加入生命周期，没有桌面解释器时返回 UNSUPPORTED。
//
// # Safety
// 句柄有效；`packs_json` 指向 `len` 个可读字节；非空 `storage` 指向有效布局，回调和上下文持续有效直到成功替换或成功释放。
int32_t msime_engine_input_scripts_set(struct msime_engine_input *input,
                                       const char *packs_json,
                                       size_t len,
                                       const struct msime_engine_script_storage *storage);

// 原子切换进程内唯一的脚本开关，并写出切换前的值；没有桌面脚本解释器时返回 `UNSUPPORTED`。
//
// # Safety
// `previous` 指向一个可写的 `u32`。
int32_t msime_engine_scripts_enable(uint32_t enabled,
                                    uint32_t *previous);

// 按选项 JSON（版本 1，键表见 README）建一个会话，成功时把句柄写进 `*session`，失败时写 NULL。会话持有这两个目录上的共享词库租约，直到释放：租约在维护（`msime_engine_user_dict_edit`、`msime_engine_reset_learning`）进行时拿不到，这时返回 `MSIME_ENGINE_BUSY`。
//
// # Safety
// `options_json` 指向 `options_len` 个可读字节；`session` 可写一个指针。
int32_t msime_engine_session_new(const char *options_json,
                                 size_t options_len,
                                 struct msime_engine_session **session);

// 结束并释放会话：写下最近的学习，交还日志连接和词库租约。NULL 什么也不做。另一个线程正在调这个会话时返回 `MSIME_ENGINE_BUSY`、不释放；已作废的会话照样可以释放。释放之后句柄不能再用。
//
// # Safety
// `session` 是 NULL 或 `msime_engine_session_new` 交出、还没释放过的句柄。
int32_t msime_engine_session_free(struct msime_engine_session *session);

// 换方案（`MSIME_ENGINE_SCHEME_*`），丢弃组字。方案必须在选项的 `enabled_schemes` 里；新方案的词库打不开时失败，留在原方案、组字不动。
//
// # Safety
// `session` 是有效的句柄。
int32_t msime_engine_switch_scheme(struct msime_engine_session *session,
                                   uint32_t scheme);

// 设一个整数选项（`MSIME_ENGINE_OPTION_*` 里标着「整数」的）。不认识的编号是 `MSIME_ENGINE_UNSUPPORTED`，字符串选项或越界的值是 `MSIME_ENGINE_INVALID_ARGUMENT`。
//
// # Safety
// `session` 是有效的句柄。
int32_t msime_engine_set_int(struct msime_engine_session *session,
                             uint32_t option,
                             int64_t value);

// 设一个字符串选项（`MSIME_ENGINE_OPTION_*` 里标着「字符串」的），`value` 是 `value_len` 个字节的 UTF-8。不认识的编号是 `MSIME_ENGINE_UNSUPPORTED`，整数选项是 `MSIME_ENGINE_INVALID_ARGUMENT`。
//
// # Safety
// `session` 是有效的句柄；`value` 指向 `value_len` 个可读字节。
int32_t msime_engine_set_string(struct msime_engine_session *session,
                                uint32_t option,
                                const char *value,
                                size_t value_len);

// 忘掉上屏的上下文（焦点或应用变了、宿主自己插入了文字），清掉上屏后联想。
//
// # Safety
// `session` 是有效的句柄。
int32_t msime_engine_reset_context(struct msime_engine_session *session);

// 一个 ASCII 字符（0x20 到 0x7E，另收 Tab 0x09）：字母、拼写用的数字，以及 `spelling_symbols` 里列出的符号。`flags` 是 `MSIME_ENGINE_KEY_*`。结果写进 `result`（可以是 NULL）。按键路由见 README。
//
// # Safety
// `session` 是有效的句柄；`result` 是 NULL 或按 `struct_size` 约定可写。
int32_t msime_engine_key_char(struct msime_engine_session *session,
                              uint8_t character,
                              uint32_t flags,
                              struct msime_engine_result *result);

// ABI 1.1 起。数字键当选择键，引擎自己的数字选词入口：有组字时 `1`–`9` 上屏整张候选表的第 `digit - 1` 行（也就是第一页，`msime_engine_select` 的那套学习照常）；越南文 VNI 和注音此刻拼写用的数字交给拼写；没有组字时不处理（`handled` 为 0），并且忘掉上屏的上下文，因为这个数字由宿主自己交给应用；上屏后联想的候选不接数字，按下时被清掉。`digit` 只收 ASCII 数字 `0`–`9`，其余是 `MSIME_ENGINE_INVALID_ARGUMENT`。不带修订号：它选的是调用时的候选。Unicode、日期、计算这些用数字拼写的本地模式里它照样选词，所以按键路由仍是先 `msime_engine_key_char`，没被处理时再用它（只显示第一页的前端）或 `msime_engine_select`（翻过页的前端），见 README 按键路由第 4 条。
//
// # Safety
// 同 `msime_engine_key_char`。
int32_t msime_engine_candidate_key(struct msime_engine_session *session,
                                   uint8_t digit,
                                   struct msime_engine_result *result);

// 一个 ASCII 标点：有组字时以首选结束组字，再接上中文标点；中文标点关着、锁成 ASCII 或这个键没有中文标点时不处理（`handled` 为 0），宿主自己输出这个键。宿主高亮了首选以外的行时，先用 `msime_engine_finish` 以那一行结束，再调这个函数。
//
// # Safety
// 同 `msime_engine_key_char`。
int32_t msime_engine_key_punct(struct msime_engine_session *session,
                               uint8_t character,
                               struct msime_engine_result *result);

// 一个编辑命令（`MSIME_ENGINE_COMMAND_*`）。
//
// # Safety
// 同 `msime_engine_key_char`。
int32_t msime_engine_command(struct msime_engine_session *session,
                             uint32_t command,
                             struct msime_engine_result *result);

// 把组字光标放到 `editing_text` 的第 `caret_byte` 个字节前；负数（`MSIME_ENGINE_CARET_END`）回到末尾。位置限制在可编辑的范围内，九键组码时什么也不做。
//
// # Safety
// `session` 是有效的句柄。
int32_t msime_engine_set_caret(struct msime_engine_session *session,
                               int64_t caret_byte);

// 读组字状态。只读：不改变会话，之前借出的字符串照样有效。
//
// # Safety
// `session` 是有效的句柄；`state` 按 `struct_size` 约定可写。
int32_t msime_engine_state_get(struct msime_engine_session *session,
                               struct msime_engine_state *state);

// 读第 `index` 行候选。`revision` 必须是当前的候选修订号，否则 `MSIME_ENGINE_STALE`；越界是 `MSIME_ENGINE_INVALID_ARGUMENT`。只读，可以先取状态再逐个取一页候选。
//
// # Safety
// `session` 是有效的句柄；`candidate` 按 `struct_size` 约定可写。
int32_t msime_engine_candidate_get(struct msime_engine_session *session,
                                   uint64_t revision,
                                   uint32_t index,
                                   struct msime_engine_candidate *candidate);

// 单字母全拼只先给出一部分候选；宿主翻过第一页时调它要回其余的。`*grew` 写 1 表示列表变长了（修订号随之改变），否则写 0。会改变状态。
//
// # Safety
// `session` 是有效的句柄；`grew` 是 NULL 或可写。
int32_t msime_engine_expand_candidates(struct msime_engine_session *session,
                                       uint32_t *grew);

// 整个状态和全部候选的 JSON，给调试和日志用；格式不属于 ABI，随版本变化。返回的字符串用 `msime_engine_string_free` 释放。只读。
//
// # Safety
// `session` 是有效的句柄；`json` 可写一个指针。
int32_t msime_engine_state_json(struct msime_engine_session *session,
                                char **json);

// 选第 `index` 行上屏（或消耗它覆盖的那段编码，剩下的接着组字），并照常学习。
//
// # Safety
// `session` 是有效的句柄；`result` 是 NULL 或按 `struct_size` 约定可写。
int32_t msime_engine_select(struct msime_engine_session *session,
                            uint64_t revision,
                            uint32_t index,
                            struct msime_engine_result *result);

// 以词定字：上屏第 `index` 行的第一个或最后一个汉字（`MSIME_ENGINE_EDGE_*`），丢掉其余组字。
//
// # Safety
// 同 `msime_engine_select`。
int32_t msime_engine_select_edge(struct msime_engine_session *session,
                                 uint64_t revision,
                                 uint32_t index,
                                 uint32_t edge,
                                 struct msime_engine_result *result);

// 结束组字：从第 `first_index` 行（宿主高亮的那一行）起上屏，用于失焦、标点前或宿主自己的结束键。
//
// # Safety
// 同 `msime_engine_select`。
int32_t msime_engine_finish(struct msime_engine_session *session,
                            uint64_t revision,
                            uint32_t first_index,
                            struct msime_engine_result *result);

// 把第 `index` 行（词库里的词）提到前面，不上屏。不支持的行不处理（`handled` 为 0）。
//
// # Safety
// 同 `msime_engine_select`。
int32_t msime_engine_pin(struct msime_engine_session *session,
                         uint64_t revision,
                         uint32_t index,
                         struct msime_engine_result *result);

// 删掉第 `index` 行：用户自己的词从个人词典删除，随包的词不再出现。
//
// # Safety
// 同 `msime_engine_select`。
int32_t msime_engine_remove(struct msime_engine_session *session,
                            uint64_t revision,
                            uint32_t index,
                            struct msime_engine_result *result);

// 把第 `index` 行固定在第 `position` 位（1..=5）。
//
// # Safety
// 同 `msime_engine_select`。
int32_t msime_engine_fix_position(struct msime_engine_session *session,
                                  uint64_t revision,
                                  uint32_t index,
                                  int32_t position,
                                  struct msime_engine_result *result);

// 取消第 `index` 行的固定位置。
//
// # Safety
// 同 `msime_engine_select`。
int32_t msime_engine_clear_position(struct msime_engine_session *session,
                                    uint64_t revision,
                                    uint32_t index,
                                    struct msime_engine_result *result);

// ABI 1.2 起。打开进程唯一的事件 spool。`config_json` 是 UTF-8 的 JSON 对象 `{dir, preferences_dir?, statistics?}`：`dir` 是 spool 目录（绝对路径），段写在 `<dir>/v1/tmp` 再改名进 `<dir>/v1/ready`，两级目录不在时建出来（Unix 上只给本用户），路径上任何一级是符号链接（受信任的系统别名除外）都拒绝；`preferences_dir` 是读遥测同意的偏好目录（绝对路径，里面的 `preferences.json`），省略或为 `null` 时一行遥测都不写；`statistics` 是打字统计的两种记录写不写，省略或为 `null` 时写。没有别的键。`ready/` 里的段合计不超过 1 MiB，写新段之前从最旧的删起，丢掉的记在下一段的第一行 `spool_dropped`。
//
// 已经按同一份 `dir` 与 `preferences_dir` 打开时不换写线程，只更新 `statistics`；目录不同时先把旧的写完（尽力而为），再换成新的。多个进程（每个 TIP 实例）可以共用一个目录，各自的段互不混写。
//
// 状态码：`config_json` 是 NULL 为 `MSIME_ENGINE_NULL`；不是 UTF-8 的 JSON 对象、有未知的键、取值类型不对、路径不是绝对路径或是符号链接为 `MSIME_ENGINE_INVALID_ARGUMENT`；目录建不了、开不了写线程为 `MSIME_ENGINE_STORAGE`。失败时进程原来打开的 spool 不变。
//
// # Safety
// `config_json` 指向 `len` 个可读字节。
int32_t msime_engine_spool_open(const char *config_json,
                                size_t len);

// ABI 1.2 起。经进程的 spool 记下一条：`kind` 是 `shared/contracts/event-spool/v1` 的种类号（1 `typing_selections` `{ranks}`、2 `typing_efficiency` `{commits}`、3 `telemetry_active` `{platform, version}`、4 `telemetry_crash` `{platform, version, component, message, stack}`），`json` 是它的 payload（UTF-8 的 JSON，照 `schema.json` 校验）。不碰磁盘、不等写线程：记录排进有界队列，写线程攒满一段或过两秒写出，`msime_engine_spool_flush` 立即写出。
//
// 统计类（1、2）在配置的 `statistics` 关着时不记，照样返回 `MSIME_ENGINE_OK`。遥测类（3、4）只在写出那一段时偏好目录里 `usage_reporting` 开着并且有合法的 `usage_reporting_consent` 时写，每行带同意的代次，早于同意开始时刻的不写；没有同意时同样返回 `MSIME_ENGINE_OK`，记录在写线程上丢掉（设计 10.1 节问题 12）。
//
// 状态码：`json` 是 NULL 为 `MSIME_ENGINE_NULL`；`kind` 不是上面四个为 `MSIME_ENGINE_UNSUPPORTED`；`json` 不是 UTF-8 的 JSON、不符合这个种类的格式或一行超过 32 KiB 为 `MSIME_ENGINE_INVALID_ARGUMENT`；进程还没有打开 spool、写线程不在，或队列满了（这条丢掉，计进下一段的 `spool_dropped`，不要重试）为 `MSIME_ENGINE_FAILED`。
//
// # Safety
// `json` 指向 `len` 个可读字节。
int32_t msime_engine_spool_record(uint32_t kind,
                                  const char *json,
                                  size_t len);

// ABI 1.2 起。等进程的 spool 把此刻之前收下的记录都写成段（fsync 之后改名进 `<dir>/v1/ready`）再返回，最多等 5 秒；失焦、销毁会话和退出前调用。还没打开 spool 时什么都不做。
//
// 状态码：写线程不在或 5 秒内没写完为 `MSIME_ENGINE_FAILED`；文件系统出错为 `MSIME_ENGINE_STORAGE`。
int32_t msime_engine_spool_flush(void);

// ABI 1.2 起。读状态目录 `dir`（绝对路径）里的 `preferences.json`，把 `{format_version, revision, preferences, typing}` 写进 `*doc_json`，用 `msime_engine_string_free` 释放：`preferences` 是盘上原样的偏好对象（读时迁移不改它），`typing` 是读时迁移之后的打字子集（缺的键取 serde 缺省值，版本取 `<dir>/edition` 的记录，没有时是 full）。文件不在时是 `{format_version: 1, revision: 0, preferences: {}}` 与本版本在本平台上的出厂打字子集。目录可写时在 `<dir>/preferences.lock` 上取共享锁；目录只读（锁文件建不了、打不开）时不取锁照读。
//
// 与 `msime_client_load_preferences`、`msime_client_try_load_preferences` 不同，这里不交回规范化之后的完整偏好快照：调用方把整份文档交给 `msime_engine_input_reload`，由打字子集的读法补缺省值和迁移；完整 schema 只在 Go 里。
//
// 状态码：`dir` 或 `doc_json` 是 NULL 为 `MSIME_ENGINE_NULL`；`dir` 不是 UTF-8 或不是绝对路径为 `MSIME_ENGINE_INVALID_ARGUMENT`；文件系统出错为 `MSIME_ENGINE_STORAGE`；盘上的文档读不了为 `MSIME_ENGINE_FAILED`。
//
// # Safety
// `dir` 指向 `dir_len` 个可读字节；`doc_json` 可写一个指针。
int32_t msime_engine_preferences_read(const char *dir,
                                      size_t dir_len,
                                      char **doc_json);

// ABI 1.2 起。在状态目录 `dir`（绝对路径）的偏好文档上应用 `patch`（UTF-8 的 JSON 对象，不超过 1 MiB），盘上的修订号必须是 `expected_revision`。补丁作用于信封里的 `preferences`：`null` 删除成员，对象递归合并，其他值（包括数组）整体替换；顶层不能有 `format_version`、`revision`、`usage_reporting_consent`。打字字段随意改，合并结果的打字字段要读得通；其余的键只能改成与盘上同形的值。整个过程在 `<dir>/preferences.lock` 的独占锁里做比较并交换，写法是暂存文件 fsync 后改名，与 client-core 的 `PreferencesStore` 互斥。成功时把补丁之后的修订号写进 `*new_revision`：合并结果与盘上相同时什么也不写，交回原来的修订号，否则是原来的加一。不补缺省值，不迁移，不规范化。
//
// 状态码：修订号不是 `expected_revision` 为 `MSIME_ENGINE_STALE`，调用方重读之后再试；`dir`、`patch` 或 `new_revision` 是 NULL 为 `MSIME_ENGINE_NULL`；`dir` 不是绝对路径、补丁不是 UTF-8 的 JSON 对象、违反上面的规则或合并结果读不通为 `MSIME_ENGINE_INVALID_ARGUMENT`；还没有偏好文档、盘上的文档读不了或修订号用尽为 `MSIME_ENGINE_FAILED`；文件系统出错（包括目录只读）为 `MSIME_ENGINE_STORAGE`。任何失败都什么也不写，`*new_revision` 不动。
//
// # Safety
// `dir` 指向 `dir_len` 个可读字节，`patch` 指向 `patch_len` 个可读字节；`new_revision` 可写一个 `uint64_t`。
int32_t msime_engine_preferences_patch(const char *dir,
                                       size_t dir_len,
                                       const char *patch,
                                       size_t patch_len,
                                       uint64_t expected_revision,
                                       uint64_t *new_revision);

// ABI 1.2 起。用户数据目录 `dir`（绝对路径）现在是否有有效的词库静默租约（`<dir>/.msime-dictionary-quiesce`，两行协议，第一行是 Unix 毫秒的过期时间，最多 30 秒以后）：有时 `*quiesced` 写 1，否则写 0。租约读不了、格式不对、过期或远得不像真实租约都当作没有，写 0，不是错误；读法与 C++ 宿主的 `dictionary_quiesced` 相同。
//
// 状态码：`dir` 或 `quiesced` 是 NULL 为 `MSIME_ENGINE_NULL`；`dir` 不是 UTF-8 或不是绝对路径为 `MSIME_ENGINE_INVALID_ARGUMENT`。
//
// # Safety
// `dir` 指向 `dir_len` 个可读字节；`quiesced` 可写一个 `int32_t`。
int32_t msime_engine_quiesce_state(const char *dir,
                                   size_t dir_len,
                                   int32_t *quiesced);

// ABI 1.2 起。把编进库里的打字字段表（`shared/contracts/preferences/typing-fields.json`，`{version, fields}`）原样写进 `*fields_json`，用 `msime_engine_string_free` 释放。Go 的 parity 测试用它核对自己的打字子集与库的一致。
//
// 状态码：`fields_json` 是 NULL 为 `MSIME_ENGINE_NULL`。
//
// # Safety
// `fields_json` 可写一个指针。
int32_t msime_engine_typing_fields(char **fields_json);

// 替换请求中出现的插件表；省略的键保持原值，空数组清空表，`helpcode_table: null` 回到方案自己的表。刷新失败只报告诊断，不改变返回成功的契约；JSON 形状错误在任何替换之前拒绝。符号集属于宿主的符号目录查询，不是这里的表。
//
// # Safety
// `input` 是有效输入句柄，`json` 指向 `len` 个调用期间不变的可读字节。
int32_t msime_engine_input_tables_set(struct msime_engine_input *input,
                                      const char *json,
                                      size_t len);

// ABI 1.13 起。使用 Engine 当前资源和代次读取五笔码表，返回 `wubi_codes` 的结果 JSON。
//
// # Safety
// `paths` 按 `struct_size` 约定可读，`text` 指向 `text_length` 个 UTF-8 字节，`output` 可写一个指针。
int32_t msime_engine_wubi_codes(const struct msime_engine_paths *paths,
                                const char *text,
                                size_t text_length,
                                char **output);

#ifdef __cplusplus
}  // extern "C"
#endif  // __cplusplus

#endif  /* MSIME_ENGINE_H */
