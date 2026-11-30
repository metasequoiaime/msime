#!/usr/bin/env python3
"""Writes crates/host-api/tests/golden/scenarios/*.json and the op coverage table in tools/host-golden/README.md.

Usage, from the repository root: timeout 60 python3 tools/host-golden/gen_scenarios.py

Every scenario is self-contained (fixture SQL and files inline) so it can be replayed after host-api is gone. Each one names the test it was seeded from in `source`; the key sequences follow those tests, the asserted values are whatever today's host-api records. Scenarios that this script no longer produces are deleted from scenarios/ (their expected/ files must then be removed by re-recording)."""

import json
import math
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.normpath(os.path.join(HERE, "..", ".."))
SCENARIOS = os.path.join(REPO, "crates", "host-api", "tests", "golden", "scenarios")
README = os.path.join(HERE, "README.md")
HOST_TESTS = "crates/host-api/src/tests.rs"
RUNTIME_TESTS = "crates/engine-runtime/src/tests.rs"

# ---- fixtures (SQL copied from the cited tests) ----

QUICK = "CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);CREATE INDEX idx_quick_parases_key_weight ON quick_parases(key,weight DESC);"

# pinyin_fixture_host (crates/host-api/src/tests.rs)
PINYIN = (
    "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);"
    "INSERT INTO tbl_2_n VALUES('ni''hao','nh','本地',100),('ni''hao','nh','拟好',80);"
    "CREATE TABLE tbl_2_z(key TEXT,jp TEXT,value TEXT,weight INTEGER);"
    "INSERT INTO tbl_2_z VALUES('zheng''fu','zf','政府',100),('zheng''fu','zf','正负',80);"
    "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);" + QUICK
)

# caret_edit_host
CARET = (
    "CREATE TABLE tbl_1_w(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_w VALUES('wo','w','我',1000);"
    "CREATE TABLE tbl_1_h(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_h VALUES('hao','h','好',1000),('huo','h','火',300);"
    "CREATE TABLE tbl_1_x(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_x VALUES('xian','x','现',1000);"
    "CREATE TABLE tbl_1_c(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_c VALUES('chi','c','吃',1000);"
    "CREATE TABLE tbl_2_c(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_2_c VALUES('chi''huo','ch','吃货',500);"
    "CREATE TABLE tbl_1_g(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_g VALUES('guo','g','锅',1000);"
    "CREATE TABLE tbl_2_h(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_2_h VALUES('huo''guo','hg','火锅',5000);"
    "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);"
)

# A wider list for paging, selection and learning: single characters under ni / hao plus the words.
RICH = (
    "CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);"
    "INSERT INTO tbl_1_n VALUES('ni','n','你',1000),('ni','n','呢',900),('ni','n','尼',800),('ni','n','泥',700),('ni','n','逆',600),('ni','n','拟',500),('ni','n','腻',400),('ni','n','妮',300),('ni','n','倪',200),('ni','n','霓',100);"
    "CREATE TABLE tbl_1_h(key TEXT,jp TEXT,value TEXT,weight INTEGER);"
    "INSERT INTO tbl_1_h VALUES('hao','h','好',1000),('hao','h','号',800),('hao','h','毫',600),('hao','h','豪',400);"
    "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);"
    "INSERT INTO tbl_2_n VALUES('ni''hao','nh','你好',2000),('ni''hao','nh','拟好',800);"
    "CREATE TABLE tbl_1_w(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_w VALUES('wo','w','我',1000);"
    "CREATE TABLE tbl_1_m(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_m VALUES('men','m','们',800);"
    "CREATE TABLE tbl_2_w(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_2_w VALUES('wo''men','wm','我们',1500);"
    "CREATE TABLE tbl_1_z(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_z VALUES('zhong','z','中',1000);"
    "CREATE TABLE tbl_1_g(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_g VALUES('guo','g','国',1000);"
    "CREATE TABLE tbl_1_r(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_r VALUES('ren','r','人',1000);"
    "CREATE TABLE tbl_2_z(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_2_z VALUES('zhong''guo','zg','中国',3000);"
    "CREATE TABLE tbl_3_z(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_3_z VALUES('zhong''guo''ren','zgr','中国人',2500);"
    "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);" + QUICK
)

# eighteen_key.rs
EIGHTEEN = (
    "CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_n VALUES('ni','n','你',100);"
    "CREATE TABLE tbl_1_b(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_b VALUES('bo','b','波',90);"
    "CREATE TABLE tbl_1_h(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_h VALUES('hao','h','好',100);"
    "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_2_n VALUES('ni''hao','nh','你好',200);"
    "CREATE TABLE tbl_2_b(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_2_b VALUES('bo''hao','bh','波好',150);"
)

# fourteen_key_wubi_grid_decodes_through_the_c_abi, plus a unique four-code word and an ambiguous one for auto-commit.
WUBI = (
    "CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_n VALUES('ni','n','你',3000000);"
    "CREATE TABLE tbl_1_d(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_d VALUES('duo','d','多',1500000);"
    "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);"
    "INSERT INTO wubi86 VALUES('qq','多',20),('wq','你',10),('w','人',20),('wqiy','你们',30),('aaaa','工',50),('aaaa','式',10),('aa','式',40),('a','工',60);"
    "CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);"
)

# test_host_with_multilingual_fixture
MULTI = (
    "CREATE TABLE tbl_2_w(key TEXT,jp TEXT,value TEXT,weight INTEGER);"
    "INSERT INTO tbl_2_w VALUES('wang''luo','wl','网络',100);"
)
ENGLISH_HELLO = "CREATE TABLE english_words(word TEXT,display TEXT,weight INTEGER);INSERT INTO english_words VALUES('hello','hello',100);"
# initial_session_preserves_first_page_english_count_when_cloud_arrives
ENGLISH_NIHAO = "CREATE TABLE english_words(word TEXT,display TEXT,weight INTEGER);INSERT INTO english_words VALUES('nihao','nihao',100),('nihaos','nihaos',90),('nihaoly','nihaoly',80);"
ENGLISH_WORDS = "CREATE TABLE english_words(word TEXT,display TEXT,weight INTEGER);INSERT INTO english_words VALUES('hello','hello',1000),('help','help',900),('helmet','helmet',500),('world','world',800),('word','word',700);"

WUBI_FILE = {"resources/msime-wubi.db": ""}


def fixture(databases=None, files=None, wubi_file=True):
    out = {"databases": dict(databases or {}), "files": dict(WUBI_FILE if wubi_file else {})}
    out["files"].update(files or {})
    return out


def phrase_table(identifier, phrases):
    rows = "".join("[[phrases]]\nkey = %s\ntext = %s\n" % (json.dumps(key, ensure_ascii=False), json.dumps(text, ensure_ascii=False)) for key, text in phrases)
    return {"state/plugins/phrase_table/%s/plugin.toml" % identifier: 'schema_version = 1\nkind = "phrase_table"\nid = "%s"\nname = "%s"\nversion = "1"\nlicense = "CC0-1.0"\n%s' % (identifier, identifier, rows)}


CHINESE = {"default_ime_mode": "chinese"}


def prefs(**extra):
    out = dict(CHINESE)
    out.update(extra)
    return out


# ---- steps ----


def step(op, arg=None):
    return {"op": op} if arg is None else {"op": op, "arg": arg}


def T(text):
    return step("type", text)


def C(name):
    return step("command", name)


def CH(char, shift=None):
    return step("char", char if shift is None else {"char": char, "shift": shift})


def SEL(index=None, text=None, stale=False, op="select", **extra):
    arg = {"text": text} if text is not None else {"index": index}
    if stale:
        arg["stale"] = True
    arg.update(extra)
    return step(op, arg)


def P(char):
    return step("punctuation", char)


FOCUS = step("focus", True)
BLUR = step("focus", False)


def UP(revision, **patch):
    return step("update_preferences", {"revision": revision, "patch": patch})


def glide_request(word, bilingual=None):
    """glide_request in crates/host-api/src/tests.rs: 80 x 120 keys, a point every 8 px and 8 ms."""
    rows = [("qwertyuiop", 0.0), ("asdfghjkl", 0.5), ("zxcvbnm", 1.5)]
    keys = [[0.0, 0.0] for _ in range(26)]
    for row, (letters, indent) in enumerate(rows):
        for column, letter in enumerate(letters):
            keys[ord(letter) - 97] = [(column + indent + 0.5) * 80.0, (row + 0.5) * 120.0]
    points = []
    for a, b in zip(word, word[1:]):
        ax, ay = keys[ord(a) - 97]
        bx, by = keys[ord(b) - 97]
        steps = max(1.0, math.ceil(math.sqrt((bx - ax) ** 2 + (by - ay) ** 2) / 8.0))
        for i in range(int(steps)):
            t = i / steps
            points.append([round(ax + (bx - ax) * t, 3), round(ay + (by - ay) * t, 3), len(points) * 8.0])
    x, y = keys[ord(word[-1]) - 97]
    points.append([x, y, len(points) * 8.0])
    request = {"keys": keys, "key_width": 80.0, "key_height": 120.0, "points": points}
    if bilingual is not None:
        request["bilingual"] = bilingual
    return request


def geometry(identifier):
    """touch_geometry_json: 26 keys in one row, 10 x 10."""
    return {"id": identifier, "keys": [[index * 10.0, 0.0, 10.0, 10.0] for index in range(26)], "semicolon": None, "duplicates": []}


def touch(letter, geometry_id, x, y=1.0):
    return step("touch", {"char": letter, "shift": False, "geometry": geometry_id, "x": x, "y": y})


# ---- scenario registry ----

ALL = []


def scenario(name, source, surface, fix, steps, preferences=None, host=None):
    assert re.fullmatch(r"[a-z0-9_]+", name), name
    assert surface in ("desktop", "touch"), surface
    options = {"preferences": preferences if preferences is not None else dict(CHINESE)}
    if host:
        options["host"] = host
    ALL.append({"name": name, "source": source, "surface": surface, "fixture": fix, "options": options, "steps": steps})


def src(test, file=HOST_TESTS):
    return "%s:%s" % (file, test)


STATE = {"preferences_directory": "$ROOT/state"}

# ---- desktop: quanpin composition, selection and commit ----

F_PINYIN = fixture({"msime-pinyin.db": PINYIN})
F_RICH = fixture({"msime-pinyin.db": RICH})

scenario("qp_nihao_space_commits_first", src("a_glide_stroke_composes_through_the_host_boundary"), "desktop", F_PINYIN, [FOCUS, T("nihao"), C("commit_candidate")])
scenario("qp_nihao_select_second", src("cloud_response_boundary_guards_identity_permission_and_buffers"), "desktop", F_PINYIN, [FOCUS, T("nihao"), SEL(1)])
scenario("qp_nihao_select_by_text", src("a_bilingual_glide_request_preserves_default_requests_and_rejects_invalid_flags"), "desktop", F_PINYIN, [FOCUS, T("nihao"), SEL(text="拟好")])
scenario("qp_nihao_commit_raw", src("raw_commit_without_learning_crosses_the_host_boundary"), "desktop", F_PINYIN, [FOCUS, T("nihao"), C("commit_raw")])
scenario("qp_nihao_commit_raw_without_learning", src("raw_commit_without_learning_crosses_the_host_boundary"), "desktop", F_PINYIN, [FOCUS, T("nihao"), C("commit_raw_without_learning"), T("nihao"), C("commit_candidate")])
scenario("qp_nihao_cancel", src("candidate_page_edge_commands_reach_runtime"), "desktop", F_PINYIN, [FOCUS, T("nihao"), C("cancel"), C("cancel")])
scenario("qp_backspace_to_empty", src("backspace_selection_preference_reaches_real_sessions_and_live_updates"), "desktop", F_PINYIN, [FOCUS, T("nihao")] + [C("backspace")] * 6)
scenario("qp_backspace_segment", src("backspace_selection_preference_reaches_real_sessions_and_live_updates"), "desktop", F_RICH, [FOCUS, T("nihaowomen"), C("backspace_segment"), C("backspace_segment"), C("commit_candidate")])
scenario("qp_caret_moves_and_delete_forward", src("left_right_navigation_preference_reaches_real_sessions_and_live_updates"), "desktop", F_RICH, [FOCUS, T("nihao"), C("move_left"), C("move_left"), C("move_home"), C("delete_forward"), C("move_end"), T("o"), C("commit_candidate")])
scenario("qp_segment_moves", src("left_right_navigation_preference_reaches_real_sessions_and_live_updates"), "desktop", F_RICH, [FOCUS, T("zhongguoren"), C("move_left_segment"), C("move_left_segment"), C("move_right_segment"), C("commit_candidate")])
scenario("qp_finish_composition", src("handwriting_layout_is_exposed_only_after_pending_composition_finishes"), "desktop", F_PINYIN, [FOCUS, T("ni"), C("finish_composition")])
scenario("qp_finish_on_focus_loss_command", src("handwriting_layout_is_exposed_only_after_pending_composition_finishes"), "desktop", F_PINYIN, [FOCUS, T("nihao"), C("finish_on_focus_loss")])
scenario("qp_cancel_after_host_commit", src("candidate_page_edge_commands_reach_runtime"), "desktop", F_PINYIN, [FOCUS, T("nihao"), C("cancel_after_host_commit"), C("cancel_after_host_commit")])
scenario("qp_focus_out_commits_and_focus_in_resets", src("multilingual_preferences_reach_host_session_and_rebuild"), "desktop", F_PINYIN, [FOCUS, T("nihao"), BLUR, FOCUS, T("zhengfu"), FOCUS, T("ni")])
scenario("qp_unfocused_typing", src("handwriting_layout_is_exposed_only_after_pending_composition_finishes"), "desktop", F_PINYIN, [T("nihao"), C("commit_candidate")])
scenario("qp_zhengfu_symbols_on", src("symbol_candidates_follow_the_mixed_input_preference"), "desktop", F_PINYIN, [FOCUS, T("zhengfu"), C("cancel")])
scenario("qp_zhengfu_symbols_off", src("symbol_candidates_follow_the_mixed_input_preference"), "desktop", F_PINYIN, [FOCUS, T("zhengfu"), C("cancel"), UP(1, mixed_input={"symbols": False}), T("zhengfu"), SEL(2)])
scenario("qp_stale_generation_select_is_rejected", src("nine_key_mode_and_spelling_identity_cross_the_host_boundary"), "desktop", F_PINYIN, [FOCUS, T("nihao"), SEL(0, stale=True), SEL(0)])
scenario("qp_select_out_of_page_is_rejected", src("complete_candidate_abi_keeps_view_paged_and_selects_a_later_entry"), "desktop", F_RICH, [FOCUS, T("ni"), step("select", {"global": 8}), SEL(0)], preferences=prefs(candidate_page_size=3))
scenario("qp_all_candidates_and_select_any", src("complete_candidate_abi_keeps_view_paged_and_selects_a_later_entry"), "desktop", F_RICH, [FOCUS, T("ni"), step("all_candidates"), SEL(7, op="select_any"), T("ni"), SEL(3, op="select_any", stale=True)], preferences=prefs(candidate_page_size=3))
scenario("qp_candidate_range", src("complete_candidate_abi_keeps_view_paged_and_selects_a_later_entry"), "desktop", F_RICH, [FOCUS, T("ni"), step("candidate_range", {"start": 0, "count": 4}), step("candidate_range", {"start": 4, "count": 4}), step("candidate_range", {"start": 20, "count": 4})], preferences=prefs(candidate_page_size=3))
scenario("qp_display_page", src("display_page_routes_second_third_shortcut_and_translation_query_through_the_abi"), "desktop", F_RICH, [FOCUS, T("ni"), step("set_display_page", {"indices": [0, 2, 4]}), CH(";"), T("ni"), step("set_display_page", {"indices": [1, 3], "stale": True}), step("set_display_page", {"indices": [99]}), step("set_display_page", {"indices": []}), C("cancel")], preferences=prefs(candidate_page_size=3))
scenario("qp_reset_cache", src("candidate_page_edge_commands_reach_runtime"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("reset_cache"), C("commit_candidate"), step("reset_cache")])
scenario("qp_explicit_view", src("a_malformed_glide_request_fails_without_touching_the_session"), "desktop", F_PINYIN, [FOCUS, step("view"), T("zhengfu"), step("view")])
scenario("qp_empty_dictionary", src("nine_key_filters_cross_the_host_boundary"), "desktop", fixture(), [FOCUS, T("nihao"), C("commit_candidate"), T("abc"), C("commit_raw")])
scenario("qp_digit_selects_on_page", src("display_page_routes_second_third_shortcut_and_translation_query_through_the_abi"), "desktop", F_RICH, [FOCUS, T("ni"), CH("3"), T("ni"), CH("9")], preferences=prefs(candidate_page_size=5))
scenario("qp_word_then_tail_selection", src("caret_edit_suffix_reaches_the_engine_after_composition_and_the_view"), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), C("commit_candidate")])
scenario("qp_phrase_preedit_holds_pieces", src("shuangpin_manual_tab_survives_held_phrase_prefix"), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), C("backspace"), SEL(0), C("commit_candidate")], host={"phrase_preedit": True})
scenario("qp_phrase_preedit_finish", src("shuangpin_manual_tab_survives_held_phrase_prefix"), "desktop", F_RICH, [FOCUS, T("zhongguoren"), SEL(text="中国"), C("finish_composition")], host={"phrase_preedit": True})
scenario("qp_phrase_preedit_focus_out", src("shuangpin_manual_tab_survives_held_phrase_prefix"), "desktop", F_RICH, [FOCUS, T("zhongguoren"), SEL(text="中国"), BLUR], host={"phrase_preedit": True})

# paging and highlight
for size in (1, 2, 3, 4, 5, 9):
    scenario("page_size_%d_walk" % size, src("sentence_pool_follows_the_measured_page"), "desktop", F_RICH, [FOCUS, T("ni"), C("next_page"), C("next_page"), C("previous_page"), C("commit_candidate")], preferences=prefs(candidate_page_size=size))
scenario("page_highlight_moves", src("candidate_page_edge_commands_reach_runtime"), "desktop", F_RICH, [FOCUS, T("ni"), C("next_candidate"), C("next_candidate"), C("previous_candidate"), C("last_candidate"), C("first_candidate"), C("next_candidate"), C("first_candidate_or_home"), C("first_candidate_or_home"), C("commit_candidate")], preferences=prefs(candidate_page_size=4))
scenario("page_edges_without_candidates", src("candidate_page_edge_commands_reach_runtime"), "desktop", fixture(), [FOCUS, T("nihao"), C("first_candidate"), C("last_candidate"), C("next_page")])
scenario("page_session_override", src("sentence_pool_follows_the_measured_page"), "desktop", F_RICH, [FOCUS, step("set_candidate_page_size", 2), T("ni"), C("next_page"), step("set_candidate_page_size", 7), C("cancel"), T("ni"), step("set_candidate_page_size", 0), step("set_candidate_page_size", 11)])
scenario("page_highlight_then_space", src("candidate_page_edge_commands_reach_runtime"), "desktop", F_RICH, [FOCUS, T("ni"), C("next_page"), C("next_candidate"), CH(" ")], preferences=prefs(candidate_page_size=3))

# learning and candidate editing
scenario("learn_selection_promotes", src("selection_statistics_use_the_candidate_id_absolute_index"), "desktop", F_RICH, [FOCUS, T("ni"), SEL(3), T("ni"), C("cancel")], preferences=prefs(learning=True))
scenario("learn_off_keeps_order", src("selection_statistics_use_the_candidate_id_absolute_index"), "desktop", F_RICH, [FOCUS, T("ni"), SEL(3), T("ni"), C("cancel")], preferences=prefs(learning=False))
scenario("edit_pin_candidate", src("cloud_seat_survives_idle_preference_rebuild"), "desktop", F_RICH, [FOCUS, T("ni"), SEL(4, op="pin"), C("cancel"), T("ni"), C("cancel")])
scenario("edit_remove_candidate", src("cloud_seat_survives_idle_preference_rebuild"), "desktop", F_RICH, [FOCUS, T("nihao"), SEL(text="拟好", op="remove"), C("cancel"), T("nihao"), C("cancel")])
scenario("edit_fix_and_clear_position", src("cloud_seat_survives_idle_preference_rebuild"), "desktop", F_RICH, [FOCUS, T("ni"), SEL(5, op="fix_position", position=1), C("cancel"), T("ni"), SEL(0, op="clear_position"), C("cancel"), T("ni"), C("cancel")])
scenario("edit_fix_position_out_of_range", src("cloud_seat_survives_idle_preference_rebuild"), "desktop", F_RICH, [FOCUS, T("ni"), SEL(1, op="fix_position", position=0), SEL(1, op="fix_position", position=6), SEL(1, op="pin", stale=True)])
scenario("edit_select_edge_first_and_last", src("cloud_seat_survives_idle_preference_rebuild"), "desktop", F_RICH, [FOCUS, T("nihao"), SEL(0, op="select_edge", edge="first"), T("nihao"), SEL(0, op="select_edge", edge="last"), T("nihao"), SEL(0, op="select_edge", edge=2)])
scenario("edit_select_edge_without_han", src("cloud_seat_survives_idle_preference_rebuild"), "desktop", fixture(), [FOCUS, T("abc"), SEL(0, op="select_edge", edge="first")])

# preferences updates while composing
scenario("prefs_deferred_until_commit", src("preferences_wait_for_commit_keep_handle_and_reject_old_revisions"), "desktop", F_RICH, [FOCUS, T("ni"), UP(1, candidate_page_size=2), C("commit_candidate"), T("ni")])
scenario("prefs_old_revision_rejected", src("preferences_wait_for_commit_keep_handle_and_reject_old_revisions"), "desktop", F_RICH, [FOCUS, UP(2, candidate_page_size=3), UP(1, candidate_page_size=4), UP(2, candidate_page_size=3), T("ni")])
scenario("prefs_scheme_switch_to_shuangpin", src("shuangpin_profile_creation_and_deferred_replacement_use_real_engine"), "desktop", F_PINYIN, [FOCUS, T("ni"), UP(1, scheme="shuangpin"), C("cancel"), T("nihc"), C("commit_candidate")])
scenario("prefs_handwriting_layout_after_finish", src("handwriting_layout_is_exposed_only_after_pending_composition_finishes"), "desktop", F_PINYIN, [FOCUS, T("ni"), UP(1, touch_keyboard_layout="handwriting"), C("finish_composition")])
scenario("prefs_identical_resend", src("an_identical_preferences_resend_answers_like_the_first_update"), "desktop", F_PINYIN, [FOCUS, UP(1, learning=False), UP(1)])
scenario("prefs_wubi_auto_commit_toggle_mid_composition", src("wubi_auto_commit_unique_reaches_the_runtime_without_waiting_for_the_engine"), "desktop", fixture({"msime-pinyin.db": WUBI}), [FOCUS, CH("a"), UP(1, scheme="wubi", wubi_auto_commit_unique=False), UP(2, wubi_auto_commit_unique=True), C("cancel"), T("wqiy")])

# english mode, dedicated english, private session
F_MULTI = fixture({"msime-pinyin.db": MULTI, "msime-english.db": ENGLISH_HELLO})
F_ENGLISH = fixture({"msime-pinyin.db": PINYIN, "msime-english.db": ENGLISH_WORDS})
scenario("english_mode_passes_letters", src("dedicated_english_mode_switches_through_host_api"), "desktop", F_PINYIN, [FOCUS, step("set_english_mode", True), T("nihao"), step("set_english_mode", False), T("nihao"), C("commit_candidate")])
scenario("english_mode_cancels_composition", src("enabling_dedicated_english_cancels_active_composition"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("set_english_mode", True), T("ab")])
scenario("english_default_mode", src("english_default_ime_mode_leaves_dedicated_english_off"), "desktop", F_PINYIN, [FOCUS, T("nihao")], preferences={"default_ime_mode": "english"})
scenario("english_mixed_candidates", src("english_minimum_prefix_is_fixed_where_the_host_does_not_read_it"), "desktop", F_ENGLISH, [FOCUS, T("hello"), SEL(text="hello"), T("help"), C("commit_raw")])
scenario("english_completions_read_only", src("english_completion_boundary_is_read_only_and_case_insensitive"), "desktop", F_ENGLISH, [FOCUS, step("english_completions", {"prefix": "he", "limit": 5}), step("english_completions", {"prefix": "HEL", "limit": 2}), step("english_completions", {"prefix": "wor", "limit": 0}), step("english_completions", {"prefix": "zz", "limit": 3})])
scenario("english_first_page_count", src("initial_session_preserves_first_page_english_count_when_cloud_arrives"), "desktop", fixture({"msime-pinyin.db": PINYIN, "msime-english.db": ENGLISH_NIHAO}), [FOCUS, T("nihao"), C("next_page")], preferences=prefs(candidate_page_size=6, mixed_input={"english": True, "first_page_count": 3}))
scenario("private_session_toggle", src("only_a_private_session_counts_no_selection_statistics"), "desktop", F_RICH, [FOCUS, step("set_private_session", True), T("ni"), SEL(2), step("set_private_session", False), T("ni"), C("cancel")], preferences=prefs(learning=True))

# multilingual
scenario("multilingual_mixed_candidate", src("multilingual_preferences_reach_host_session_and_rebuild"), "desktop", F_MULTI, [FOCUS, T("hellowangluo"), C("commit_candidate")], preferences=prefs(traditional_chinese_output=True, multilingual_input={"enabled": True, "languages": ["chinese", "english"]}))
scenario("multilingual_output_toggle", src("multilingual_preferences_reach_host_session_and_rebuild"), "desktop", F_MULTI, [FOCUS, T("hellowangluo"), step("set_multilingual_output", False), step("set_multilingual_output", True), C("cancel")], preferences=prefs(multilingual_input={"enabled": True, "languages": ["chinese", "english"]}))
scenario("multilingual_disabled", src("multilingual_preferences_reach_host_session_and_rebuild"), "desktop", F_MULTI, [FOCUS, T("hellowangluo"), C("cancel")], preferences=prefs(multilingual_input={"enabled": False, "languages": ["chinese", "english"]}))

# Chinese/English spacing
scenario("spacing_multilingual_commit_on", src("chinese_english_spacing_follows_the_switch_and_the_commit_mode"), "desktop", F_MULTI, [FOCUS, T("hellowangluo"), C("commit_candidate")], preferences=prefs(chinese_english_spacing=True, multilingual_input={"enabled": True, "languages": ["chinese", "english"]}))
scenario("spacing_multilingual_commit_off", src("chinese_english_spacing_follows_the_switch_and_the_commit_mode"), "desktop", F_MULTI, [FOCUS, T("hellowangluo"), C("commit_candidate")], preferences=prefs(chinese_english_spacing=False, multilingual_input={"enabled": True, "languages": ["chinese", "english"]}))
F_PHRASE = fixture({"msime-pinyin.db": QUICK}, phrase_table("spacing", [("yrx", "用Rust写")]), wubi_file=False)
scenario("spacing_quick_phrase_on", src("chinese_english_spacing_reaches_a_quick_phrase_commit"), "desktop", F_PHRASE, [FOCUS, CH("K", True), T("yrx"), C("commit_candidate")], preferences=prefs(chinese_english_spacing=True, plugins={"phrase_tables": ["spacing"]}), host=STATE)
scenario("spacing_quick_phrase_toggled_off", src("chinese_english_spacing_reaches_a_quick_phrase_commit"), "desktop", F_PHRASE, [FOCUS, CH("K", True), T("yrx"), C("commit_candidate"), UP(1, chinese_english_spacing=False), CH("K", True), T("yrx"), C("commit_candidate")], preferences=prefs(chinese_english_spacing=True, plugins={"phrase_tables": ["spacing"]}), host=STATE)
scenario("spacing_full_width_quick_phrase", src("chinese_english_spacing_follows_the_switch_and_the_commit_mode"), "desktop", F_PHRASE, [FOCUS, step("set_character_width", True), CH("K", True), T("yrx"), C("commit_candidate")], preferences=prefs(chinese_english_spacing=True, plugins={"phrase_tables": ["spacing"]}), host=STATE)
scenario("quick_phrase_mode_cancel", src("chinese_english_spacing_reaches_a_quick_phrase_commit"), "desktop", F_PHRASE, [FOCUS, CH("K", True), T("yr"), C("backspace"), C("cancel"), C("cancel")], preferences=prefs(plugins={"phrase_tables": ["spacing"]}), host=STATE)

# full width and punctuation
scenario("width_full_letters_in_english_mode", src("plugin_rows_commit_half_width_in_full_width_mode"), "desktop", F_PINYIN, [FOCUS, step("set_character_width", True), step("set_english_mode", True), T("ab"), CH("1"), P(",")])
scenario("width_full_raw_commit", src("url_commits_stay_half_width_in_full_width_mode"), "desktop", F_PINYIN, [FOCUS, step("set_character_width", True), T("nihao"), C("commit_raw"), T("nihao"), C("commit_candidate")])
scenario("width_full_preference", src("currency_punctuation_follows_character_width_on_all_key_routes"), "desktop", F_PINYIN, [FOCUS, T("nihao"), CH("1"), CH(" ")], preferences=prefs(character_width="fullwidth"))
scenario("width_toggle_back", src("currency_punctuation_follows_character_width_on_all_key_routes"), "desktop", F_PINYIN, [FOCUS, step("set_character_width", True), CH("$", True), step("set_character_width", False), CH("$", True)])
scenario("width_url_stays_half", src("url_commits_stay_half_width_in_full_width_mode"), "desktop", F_PINYIN, [FOCUS, step("set_character_width", True), T("www"), CH("."), T("abc"), C("commit_candidate")])
scenario("punct_after_composition", src("explicit_punctuation_finishes_unicode_and_rejects_invalid_bytes"), "desktop", F_PINYIN, [FOCUS, T("nihao"), CH(","), T("zhengfu"), CH("."), CH("?", True)])
scenario("punct_explicit_routes", src("explicit_punctuation_finishes_unicode_and_rejects_invalid_bytes"), "desktop", F_PINYIN, [FOCUS, T("nihao"), P(","), P(";"), step("punctuation_ascii", "."), P("a")])
scenario("punct_with_context", src("contextual_punctuation_respects_editor_context_preferences_and_composition"), "desktop", F_PINYIN, [FOCUS, step("punctuation_with_context", {"char": ".", "preceding": 0x31}), step("punctuation_with_context", {"char": ".", "preceding": 0x597D}), step("punctuation_with_context", {"char": ",", "preceding": 0x61}), step("punctuation_with_context", {"char": ",", "preceding": 0})])
scenario("punct_chinese_off", src("chinese_punctuation_lock_overrides_a_switched_off_punctuation_mode"), "desktop", F_PINYIN, [FOCUS, step("set_chinese_punctuation", False), CH(","), CH("."), step("set_chinese_punctuation", True), CH(",")])
scenario("punct_lock_chinese_over_off", src("chinese_punctuation_lock_overrides_a_switched_off_punctuation_mode"), "desktop", F_PINYIN, [FOCUS, step("set_chinese_punctuation", False), step("set_punctuation_lock", 1), CH(","), step("set_punctuation_lock", 2), CH(","), step("set_punctuation_lock", 0), CH(","), step("set_punctuation_lock", 3)])
scenario("punct_lock_in_english_mode", src("chinese_punctuation_lock_holds_in_english_mode"), "desktop", F_PINYIN, [FOCUS, step("set_english_mode", True), CH(","), step("set_punctuation_lock", 1), CH(","), CH(".")])
scenario("punct_caps_lock_ascii", src("caps_lock_sends_idle_punctuation_to_ascii_when_the_switch_is_on"), "desktop", F_PINYIN, [FOCUS, step("set_caps_lock", True), CH(","), P("."), step("set_caps_lock", False), CH(",")], preferences=prefs(caps_lock_ascii_punctuation=True))
scenario("punct_caps_lock_switch_off", src("caps_lock_sends_idle_punctuation_to_ascii_when_the_switch_is_on"), "desktop", F_PINYIN, [FOCUS, step("set_caps_lock", True), CH(","), P(".")], preferences=prefs(caps_lock_ascii_punctuation=False))
scenario("punct_quote_alternation", src("unpaired_punctuation_keeps_quote_alternation_and_book_title_nesting"), "desktop", F_PINYIN, [FOCUS, CH("'"), CH("'"), CH('"', True), CH('"', True), CH("<", True), CH("<", True), CH(">", True), CH(">", True)])
scenario("punct_paired_toggle", src("unpaired_punctuation_keeps_quote_alternation_and_book_title_nesting"), "desktop", F_PINYIN, [FOCUS, step("set_paired_punctuation", False), CH("("), CH("["), step("set_paired_punctuation", True), CH("("), CH("[")])
scenario("punct_balance_after_auto_close", src("unpaired_punctuation_keeps_quote_alternation_and_book_title_nesting"), "desktop", F_PINYIN, [FOCUS, CH("<", True), step("balance_paired_punctuation", "<"), CH("<", True), CH(">", True), step("balance_paired_punctuation", "(")])
scenario("punct_live_switch_keeps_composition", src("live_punctuation_preserves_composition_and_survives_preferences"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("set_chinese_punctuation", False), CH(","), T("ni"), UP(1, learning=False), CH(".")])
scenario("punct_currency_full_width", src("currency_punctuation_follows_character_width_on_all_key_routes"), "desktop", F_PINYIN, [FOCUS, step("set_character_width", True), CH("$", True), P("$"), step("punctuation_ascii", "$")])
scenario("punct_currency_in_phrase", src("currency_punctuation_preserves_currency_symbols_in_a_selected_phrase"), "desktop", F_PINYIN, [FOCUS, T("nihao"), CH("$", True), CH("^", True), CH("_", True)])
scenario("punct_quote_styles", src("unpaired_punctuation_keeps_quote_alternation_and_book_title_nesting"), "desktop", F_PINYIN, [FOCUS, CH("'"), CH("["), CH("]")], preferences=prefs(quote_style="corner", bracket_style="hollow"))

# lifecycle core, through what the C ABI exposes
scenario("lifecycle_feedback_flags", src("record", "crates/host-api/src/tests/lifecycle_traces.rs"), "desktop", F_PINYIN, [step("set_lifecycle", 1), step("set_lifecycle", 0xFFFF), step("set_lifecycle", 13), FOCUS, step("key", 0), T("ni"), step("key", 1), C("commit_candidate"), step("key", 3), C("backspace")])
scenario("lifecycle_observe_only_and_pieces", src("record", "crates/host-api/src/tests/lifecycle_traces.rs"), "desktop", F_RICH, [step("set_lifecycle", 13), FOCUS, step("key", 0), T("nihaowomen"), step("key", 1), SEL(text="你好"), step("key", 2), C("commit_candidate")], host={"phrase_preedit": True})
scenario("lifecycle_traits_and_activation", src("record", "crates/host-api/src/tests/lifecycle_traces.rs"), "desktop", F_PINYIN, [step("set_field_traits", 0x80000001), step("set_active", True), step("set_lifecycle", 1), step("set_field_traits", 0x80000001), step("set_field_traits", 0x80000088), step("set_active", True), step("set_active", False), FOCUS, step("key", 0x80), T("nihao"), step("key", 0x100), C("commit_candidate")])
scenario("lifecycle_unenrolled_returns_zero", src("record", "crates/host-api/src/tests/lifecycle_traces.rs"), "desktop", F_PINYIN, [FOCUS, step("key", 0), step("set_field_traits", 0x80000000), step("set_active", True), T("ni"), C("commit_candidate")])
scenario("lifecycle_focus_loss_commit", src("record", "crates/host-api/src/tests/lifecycle_traces.rs"), "desktop", F_PINYIN, [step("set_lifecycle", 1), FOCUS, step("key", 0), T("nihao"), BLUR, FOCUS, step("key", 0), T("ni"), C("finish_on_focus_loss")])

# caret edit and whole-sentence conversion
F_CARET = fixture({"msime-pinyin.db": CARET})
CARET_KEYS = [FOCUS, T("wohaoxianchihuoguo")] + [C("move_left")] * 9
scenario("caret_edit_suffix_on", src("caret_edit_suffix_reaches_the_engine_after_composition_and_the_view"), "desktop", F_CARET, CARET_KEYS + [SEL(0)], preferences=prefs(caret_edit_suffix=True), host={"phrase_preedit": True})
scenario("caret_edit_suffix_off", src("caret_edit_suffix_reaches_the_engine_after_composition_and_the_view"), "desktop", F_CARET, CARET_KEYS + [C("commit_candidate")], preferences=prefs(caret_edit_suffix=False))
scenario("caret_edit_suffix_deferred", src("caret_edit_suffix_reaches_the_engine_after_composition_and_the_view"), "desktop", F_CARET, [FOCUS, T("wo"), UP(1, caret_edit_suffix=True), C("cancel")] + CARET_KEYS[1:] + [C("cancel")])
scenario("conversion_left_right", src("left_right_navigation_preference_reaches_real_sessions_and_live_updates"), "desktop", F_CARET, [FOCUS, T("wohaochihuoguo"), step("command", "conversion_left"), step("command", "conversion_left"), step("command", "conversion_right"), SEL(0), C("commit_raw")])
scenario("conversion_cancel_returns_to_pinyin", src("left_right_navigation_preference_reaches_real_sessions_and_live_updates"), "desktop", F_CARET, [FOCUS, T("chihuoguo"), step("command", "conversion_left"), C("cancel"), C("cancel")])
scenario("caret_move_then_type", src("caret_edit_view", HOST_TESTS), "desktop", F_CARET, [FOCUS, T("woxian"), C("move_left"), C("move_left"), C("move_left"), C("move_left"), T("hao"), C("commit_candidate")])

# local modes that do not read the clock
scenario("local_unicode_mode", src("explicit_punctuation_finishes_unicode_and_rejects_invalid_bytes"), "desktop", F_PINYIN, [FOCUS, CH("U", True), T("4f60"), P(","), CH("U", True), T("59"), C("commit_candidate")])
scenario("local_temporary_english", src("incomplete_local_mode_input_shows_the_raw_text_as_a_fallback_space_commits"), "desktop", F_PINYIN, [FOCUS, CH("E", True), T("hello"), C("commit_raw"), CH("E", True), C("commit_raw")])
scenario("local_url_mode", src("url_commits_stay_half_width_in_full_width_mode"), "desktop", F_PINYIN, [FOCUS, T("http"), CH(":", True), CH("/"), CH("/"), T("example"), CH("."), T("com"), C("commit_candidate")])
scenario("local_incomplete_space_commits", src("incomplete_local_mode_input_shows_the_raw_text_as_a_fallback_space_commits"), "desktop", F_PINYIN, [FOCUS, CH("U", True), T("zz"), CH(" ")])

# ---- desktop: shuangpin ----

for profile, keys in (("xiaohe", "nihc"), ("ziranma", "nihk"), ("microsoft", "nihk"), ("shoudao", "nihd"), ("smart_abc", "nihk")):
    scenario("sp_%s_nihao" % profile, src("shuangpin_profile_creation_and_deferred_replacement_use_real_engine"), "desktop", F_PINYIN, [FOCUS, T(keys), C("commit_candidate"), T(keys), SEL(1)], preferences=prefs(scheme="shuangpin", shuangpin_profile=profile))
scenario("sp_profile_switch_deferred", src("smart_abc_profile_commits_and_defers_switching_until_composition_finishes"), "desktop", F_PINYIN, [FOCUS, T("ni"), UP(1, shuangpin_profile="ziranma"), C("commit_raw"), T("nihk"), C("commit_candidate")], preferences=prefs(scheme="shuangpin"))
scenario("sp_preedit_raw_off", src("shuangpin_preedit_mode_is_applied_after_composition"), "desktop", F_PINYIN, [FOCUS, T("nihc"), C("move_left"), C("cancel")], preferences=prefs(scheme="shuangpin", shuangpin_preedit_uses_raw=False))
scenario("sp_backspace_and_caret", src("shuangpin_preedit_mode_is_applied_after_composition"), "desktop", F_PINYIN, [FOCUS, T("nihc"), C("backspace"), C("move_left"), C("move_end"), T("c"), C("commit_candidate")], preferences=prefs(scheme="shuangpin"))
scenario("sp_microsoft_semicolon", src("shuangpin_key_hint_boundary_publishes_the_engine_face"), "desktop", F_PINYIN, [FOCUS, T("zgfu"), CH(";"), C("cancel")], preferences=prefs(scheme="shuangpin", shuangpin_profile="microsoft"))

# ---- desktop: wubi ----

F_WUBI = fixture({"msime-pinyin.db": WUBI})
WP = prefs(scheme="wubi")
scenario("wubi_two_codes", src("fourteen_key_wubi_grid_decodes_through_the_c_abi"), "desktop", F_WUBI, [FOCUS, T("wq"), C("commit_candidate"), T("qq"), CH(" ")], preferences=WP)
scenario("wubi_auto_commit_unique_on", src("wubi_auto_commit_unique_reaches_the_runtime_without_waiting_for_the_engine"), "desktop", F_WUBI, [FOCUS, T("wqiy"), T("aaaa"), C("commit_candidate")], preferences=prefs(scheme="wubi", wubi_auto_commit_unique=True))
scenario("wubi_auto_commit_unique_off", src("wubi_auto_commit_unique_reaches_the_runtime_without_waiting_for_the_engine"), "desktop", F_WUBI, [FOCUS, T("wqiy"), C("commit_candidate")], preferences=prefs(scheme="wubi", wubi_auto_commit_unique=False))
scenario("wubi_fifth_code_top_commit", src("wubi_candidate_selection_updates_while_engine_preferences_are_deferred"), "desktop", F_WUBI, [FOCUS, T("aaaaw"), C("commit_candidate")], preferences=prefs(scheme="wubi", wubi_auto_commit_unique=False, wubi_fifth_code_top_commit=True))
scenario("wubi_fifth_code_off", src("wubi_candidate_selection_updates_while_engine_preferences_are_deferred"), "desktop", F_WUBI, [FOCUS, T("aaaaw"), C("cancel")], preferences=prefs(scheme="wubi", wubi_auto_commit_unique=False, wubi_fifth_code_top_commit=False))
scenario("wubi_select_second_and_digits", src("wubi_candidate_selection_updates_while_engine_preferences_are_deferred"), "desktop", F_WUBI, [FOCUS, T("aaaa"), SEL(1), T("a"), CH("2"), T("aa"), CH(";")], preferences=prefs(scheme="wubi", wubi_auto_commit_unique=False))
scenario("wubi_mixed_pinyin", src("wubi_mixed_pinyin_reaches_engine_and_applies_after_composition"), "desktop", F_WUBI, [FOCUS, T("ni"), C("commit_candidate"), T("duo"), C("cancel")], preferences=prefs(scheme="wubi", wubi_mixed_pinyin=True))
scenario("wubi_mixed_pinyin_deferred", src("wubi_mixed_pinyin_reaches_engine_and_applies_after_composition"), "desktop", F_WUBI, [FOCUS, T("w"), UP(1, wubi_mixed_pinyin=True), C("cancel"), T("ni"), C("cancel")], preferences=WP)
scenario("wubi_backspace_and_punctuation", src("fourteen_key_wubi_grid_decodes_through_the_c_abi"), "desktop", F_WUBI, [FOCUS, T("wqi"), C("backspace"), CH(","), T("w"), CH(".")], preferences=WP)
scenario("wubi_code_hint_off", src("wubi_code_hint_reaches_engine_options"), "desktop", F_WUBI, [FOCUS, T("a"), C("cancel")], preferences=prefs(scheme="wubi", wubi_code_hint=False))
scenario("wubi_profile_98_falls_back", src("wubi_profile_reaches_engine_options"), "desktop", F_WUBI, [FOCUS, T("wq"), C("cancel")], preferences=prefs(scheme="wubi", wubi_profile="wubi98"))
scenario("wubi_missing_table_falls_back", src("wubi_reads_the_bundled_table_then_the_downloaded_pack_and_falls_back_without_either"), "desktop", fixture({"msime-pinyin.db": PINYIN}, wubi_file=False), [FOCUS, T("nihao"), C("cancel")], preferences=WP)

# ---- desktop: online candidates ----

CLOUD = prefs(cloud_candidates=True)
AI = {"enabled": True, "provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "synthetic-model"}
scenario("online_no_query_when_idle", src("cloud_response_boundary_guards_identity_permission_and_buffers"), "desktop", F_PINYIN, [FOCUS, step("online_query"), T("nihao"), step("online_query")], preferences=CLOUD)
scenario("online_cloud_merge", src("initial_session_preserves_first_page_english_count_when_cloud_arrives"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["合成云候选"]}), SEL(text="合成云候选")], preferences=CLOUD)
scenario("online_cloud_stale_after_typing", src("cloud_response_boundary_guards_identity_permission_and_buffers"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), CH("a"), step("apply_online_candidates", {"source": "cloud", "candidates": ["迟到"]}), step("online_query", "fresh"), step("apply_online_candidates", {"source": "cloud", "candidates": ["准时"], "query": "fresh"})], preferences=CLOUD)
scenario("online_cloud_stale_generation_after_backspace", src("cloud_response_boundary_guards_identity_permission_and_buffers"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query", "first"), C("backspace"), CH("o"), step("apply_online_candidates", {"source": "cloud", "candidates": ["旧代次"], "query": "first"}), step("online_query", "second"), step("apply_online_candidates", {"source": "cloud", "candidates": ["新代次"], "query": "second"})], preferences=CLOUD)
scenario("online_cloud_disabled_mid_composition", src("cloud_response_boundary_guards_identity_permission_and_buffers"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), UP(1, cloud_candidates=False), step("online_query", "after"), step("apply_online_candidates", {"source": "cloud", "candidates": ["关掉以后"], "query": "after"})], preferences=CLOUD)
scenario("online_cloud_disable_removes_row", src("cloud_disable_removes_visible_row_and_invalidates_old_query_after_reenable"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["云行"]}), UP(1, cloud_candidates=False), UP(2, cloud_candidates=True), step("apply_online_candidates", {"source": "cloud", "candidates": ["云行"]})], preferences=CLOUD)
scenario("online_single_candidate", src("single_online_candidate_rejects_unknown_source"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidate", {"source": "cloud", "candidate": ""}), step("apply_online_candidate", {"source": "cloud", "candidate": "bad\nvalue"}), step("apply_online_candidate", {"source": 2, "candidate": "未知来源"}), step("apply_online_candidate", {"source": "cloud", "candidate": "单条云"})], preferences=CLOUD)
scenario("online_cloud_response_body", src("cloud_response_boundary_guards_identity_permission_and_buffers"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_cloud_response", {"body": "not json"}), step("apply_cloud_response", {"body": '["SUCCESS", [["nihao", ["你好"]]]]'}), step("apply_cloud_response", {"body": '["SUCCESS", [["nihao", ["你好"]]]]', "query": "invalid"})], preferences=prefs(cloud_candidates=True, cloud_candidate_provider={"cache_enabled": False}))
scenario("online_cloud_and_ai_then_clear", src("clearing_online_source_removes_its_rows_without_empty_batch_protocol"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["云候选"]}), step("apply_online_candidates", {"source": "ai", "candidates": ["AI候选"]}), step("clear_online_candidates", {"source": "cloud"}), step("clear_online_candidates", {"source": "ai"}), step("clear_online_candidates", {"source": 2})], preferences=prefs(cloud_candidates=True, ai_assistant={"enabled": True}))
scenario("online_ai_last_slot_and_resolve", src("an_ai_answer_takes_the_last_slot_of_the_first_page_and_resolve_changes_nothing"), "desktop", F_PINYIN, [FOCUS, step("set_ai_credential", "synthetic-session-key"), T("nihao"), step("online_query"), step("resolve_online_candidates", {"source": "cloud"}), step("resolve_online_candidates", {"source": "ai"}), step("resolve_online_candidates", {"source": 2}), step("resolve_online_candidates", {"source": "ai", "query": "not a query"}), step("apply_online_candidates", {"source": "ai", "candidates": ["合成一", "合成二"]}), C("last_candidate"), C("commit_candidate")], preferences=prefs(candidate_page_size=5, ai_assistant=AI))
scenario("online_english_first_page_with_cloud", src("initial_session_preserves_first_page_english_count_when_cloud_arrives"), "desktop", fixture({"msime-pinyin.db": PINYIN, "msime-english.db": ENGLISH_NIHAO}), [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["合成云候选"]})], preferences=prefs(candidate_page_size=6, cloud_candidates=True, mixed_input={"english": True, "first_page_count": 3}))
scenario("online_cloud_seat_survives_rebuild", src("cloud_seat_survives_idle_preference_rebuild"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["云座位"]}), UP(1, learning=False), C("commit_candidate")], preferences=CLOUD)
scenario("online_cloud_duplicate_of_local", src("cloud_candidate_requires_an_existing_local_candidate_page"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["本地", "拟好", "新的"]})], preferences=CLOUD)
scenario("online_cloud_empty_and_oversized_batch", src("clearing_online_source_removes_its_rows_without_empty_batch_protocol"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": []}), step("apply_online_candidates", {"source": "cloud", "candidates": ["一", "二", "三", "四", "五", "六", "七", "八", "九", "十"]})], preferences=CLOUD)
scenario("online_ai_disabled_ignores_ai", src("clearing_online_source_removes_its_rows_without_empty_batch_protocol"), "desktop", F_PINYIN, [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "ai", "candidates": ["不该出现"]})], preferences=CLOUD)

# ---- touch: nine-key ----

NINE = prefs(touch_keyboard_layout="nine_key")
scenario("nk_layout_starts_nine_key", src("nine_key_mode_and_spelling_identity_cross_the_host_boundary"), "touch", F_PINYIN, [FOCUS, step("view"), T("64426"), C("commit_candidate")], preferences=NINE)
scenario("nk_mistyped_runs_keep_letters", src("a_mistyped_nine_key_run_still_reads_as_letters_across_the_host_boundary"), "touch", F_PINYIN, [FOCUS, T("6442677"), C("cancel"), T("64742664426"), C("cancel"), T("7764426644267"), C("cancel")], preferences=NINE)
scenario("nk_per_key_views", src("a_mistyped_nine_key_run_still_reads_as_letters_across_the_host_boundary"), "touch", F_PINYIN, [FOCUS] + [CH(d) for d in "64426"] + [C("backspace"), C("backspace"), C("commit_candidate")], preferences=NINE)
scenario("nk_choose_spelling", src("nine_key_mode_and_spelling_identity_cross_the_host_boundary"), "touch", fixture(), [FOCUS, step("set_nine_key_mode", True), CH("6"), step("choose_nine_key_spelling", {"index": 0, "stale": True}), step("choose_nine_key_spelling", {"index": 0}), step("set_nine_key_mode", False), C("cancel"), step("set_nine_key_mode", False)])
scenario("nk_choose_spelling_then_select", src("nine_key_mode_and_spelling_identity_cross_the_host_boundary"), "touch", F_RICH, [FOCUS, T("64426"), step("choose_nine_key_spelling", {"index": 0}), SEL(0), C("commit_candidate")], preferences=NINE)
scenario("nk_choose_letter_and_digit", src("nine_key_mode_and_spelling_identity_cross_the_host_boundary"), "touch", F_RICH, [FOCUS, T("64"), step("view"), step("choose_nine_key_spelling", {"spelling": "6"}), T("6"), C("backspace"), C("cancel")], preferences=NINE)
scenario("nk_filters", src("nine_key_filters_cross_the_host_boundary"), "touch", fixture(), [FOCUS, step("set_nine_key_mode", True), step("set_nine_key_filter", {"single_character": True}), CH("6"), step("set_nine_key_filter", {"single_character": True}), step("set_nine_key_filter", {"single_character": False, "strokes": "q"}), step("set_nine_key_filter", {"single_character": False, "strokes": "h" * 65}), C("cancel")])
scenario("nk_stroke_filter", src("nine_key_filters_cross_the_host_boundary"), "touch", F_RICH, [FOCUS, T("64"), step("set_nine_key_filter", {"single_character": True, "strokes": "p"}), step("set_nine_key_filter", {"single_character": False, "strokes": ""}), C("cancel")], preferences=NINE)
scenario("nk_mode_follows_preferences", src("nine_key_mode_and_spelling_identity_cross_the_host_boundary"), "touch", fixture(), [FOCUS, UP(1, candidate_page_size=4, touch_keyboard_layout="nine_key"), UP(2, learning=False), UP(3, touch_keyboard_layout="twenty_six_key"), UP(4, touch_keyboard_layout="handwriting"), step("set_nine_key_mode", True), UP(5, candidate_page_size=3), UP(6, scheme="wubi"), step("set_nine_key_mode", True)])
scenario("nk_hardware_letters_still_quanpin", src("fourteen_key_grid_crosses_the_host_boundary"), "touch", F_PINYIN, [FOCUS, T("nihao"), C("commit_candidate"), T("64426"), C("cancel")], preferences=NINE)
scenario("nk_digits_rank_english", src("nine_key_digits_offer_ranked_english_across_the_host_boundary"), "touch", fixture({"msime-pinyin.db": PINYIN, "msime-english.db": ENGLISH_HELLO}), [FOCUS, T("43556"), C("cancel")], preferences=NINE)
scenario("nk_separator_and_space", src("a_mistyped_nine_key_run_still_reads_as_letters_across_the_host_boundary"), "touch", F_RICH, [FOCUS, T("64"), CH("'"), T("426"), CH(" ")], preferences=NINE)
scenario("nk_punctuation_finishes", src("a_mistyped_nine_key_run_still_reads_as_letters_across_the_host_boundary"), "touch", F_RICH, [FOCUS, T("64426"), CH(","), T("94"), P(".")], preferences=NINE)
scenario("nk_page_through", src("a_mistyped_nine_key_run_still_reads_as_letters_across_the_host_boundary"), "touch", F_RICH, [FOCUS, T("64"), C("next_page"), C("next_page"), C("previous_page"), SEL(1)], preferences=prefs(touch_keyboard_layout="nine_key", candidate_page_size=3))
scenario("nk_wubi_refuses_grid", src("nine_key_mode_follows_only_the_scheme_the_grid_spells"), "touch", F_WUBI, [FOCUS, step("set_nine_key_mode", True), step("set_key_grid", 1), step("set_key_grid", 3), T("wq"), C("cancel")], preferences=prefs(scheme="wubi", touch_keyboard_layout="nine_key"))
scenario("nk_toggle_during_composition_refused", src("nine_key_mode_and_spelling_identity_cross_the_host_boundary"), "touch", F_RICH, [FOCUS, T("64"), step("set_nine_key_mode", False), step("set_key_grid", 0), C("cancel"), step("set_key_grid", 0), T("64")], preferences=NINE)

# ---- touch: 14-key and 18-key grids ----

scenario("grid14_crosses_the_boundary", src("fourteen_key_grid_crosses_the_host_boundary"), "touch", fixture(), [FOCUS, step("set_key_grid", 255), step("set_key_grid", 2), CH("q"), step("grid_key", "n"), C("cancel"), step("grid_key", "n"), step("choose_nine_key_spelling", {"index": 0}), step("set_key_grid", 0), C("cancel"), step("set_key_grid", 0), step("set_nine_key_mode", True), CH("n"), C("cancel"), CH("6"), C("cancel"), step("grid_key", "n"), step("set_key_grid", 2), step("set_nine_key_mode", False)])
scenario("grid14_types_nihao", src("fourteen_key_grid_crosses_the_host_boundary"), "touch", F_RICH, [FOCUS, step("set_key_grid", 2), step("grid_key", "nihao"), C("commit_candidate")])
scenario("grid14_choose_and_select", src("retreating_a_fourteen_key_selection_keeps_composing_on_the_grid"), "touch", F_RICH, [FOCUS, step("set_key_grid", 2), step("grid_key", "nihaowomen"), step("choose_nine_key_spelling", {"index": 0}), SEL(0), C("commit_candidate")], host={"phrase_preedit": True})
scenario("grid14_selection_retreat", src("retreating_a_fourteen_key_selection_keeps_composing_on_the_grid"), "touch", F_RICH, [FOCUS, step("set_key_grid", 2), step("grid_key", "nihaowomen"), SEL(text="你好"), C("backspace"), C("backspace"), C("backspace"), step("grid_key", "o"), C("cancel")], host={"phrase_preedit": True})
scenario("grid14_layout_preference", src("a_fourteen_key_layout_starts_and_keeps_the_fourteen_key_grid"), "touch", F_RICH, [FOCUS, step("view"), step("grid_key", "zhongguo"), C("commit_candidate"), UP(1, learning=False), step("view")], preferences=prefs(touch_keyboard_layout="fourteen_key"))
scenario("grid14_shuangpin", src("fourteen_key_shuangpin_layout_tracks_profile_changes_and_preserves_hardware_input"), "touch", F_PINYIN, [FOCUS, step("set_key_grid", 2), step("grid_key", "nihc"), C("commit_candidate"), CH("n"), C("cancel")], preferences=prefs(scheme="shuangpin"))
scenario("grid14_wubi", src("fourteen_key_wubi_grid_decodes_through_the_c_abi"), "touch", F_WUBI, [FOCUS, step("view"), step("grid_key", "q"), step("set_key_grid", 2), step("grid_key", "qw"), CH("w"), C("cancel"), T("w"), step("grid_key", "q"), C("cancel"), step("set_key_grid", 4)], preferences=WP)
scenario("grid14_wubi_four_codes", src("fourteen_key_wubi_grid_decodes_through_the_c_abi"), "touch", F_WUBI, [FOCUS, step("set_key_grid", 2), step("grid_key", "wqiy"), step("grid_key", "aaaaq"), C("cancel")], preferences=WP)
F_EIGHTEEN = fixture({"msime-pinyin.db": EIGHTEEN})
scenario("grid18_quanpin", src("eighteen_key_ffi_keeps_the_native_session_and_exact_key_boundary", "crates/host-api/tests/eighteen_key.rs"), "touch", F_EIGHTEEN, [FOCUS, step("set_key_grid", 4), CH("n"), step("grid_key", "n"), C("cancel"), step("grid_key", "nihao"), C("commit_candidate")], preferences=prefs(learning=False))
scenario("grid18_quanpin_exact_letters", src("eighteen_key_exact_selection_retreat_preserves_letter_constraints"), "touch", F_EIGHTEEN, [FOCUS, step("set_key_grid", 4), step("grid_key", "NIHAO"), step("choose_nine_key_spelling", {"index": 0}), C("cancel"), step("grid_key", "bohao"), C("commit_candidate")], preferences=prefs(learning=False))
scenario("grid18_selection_retreat", src("eighteen_key_shuangpin_selection_retreat_keeps_composing_on_the_grid"), "touch", F_EIGHTEEN, [FOCUS, step("set_key_grid", 4), step("grid_key", "nihao"), SEL(text="你"), C("backspace"), C("cancel")], preferences=prefs(learning=False), host={"phrase_preedit": True})
scenario("grid18_shuangpin", src("eighteen_key_shuangpin_grid_commits_without_replacing_hardware_letters"), "touch", F_EIGHTEEN, [FOCUS, step("set_key_grid", 5), step("grid_key", "nihc"), C("commit_candidate"), step("set_key_grid", 4)], preferences=prefs(scheme="shuangpin", learning=False))
scenario("grid18_abi_numbers", src("eighteen_key_grid_abi_numbers_keep_scheme_and_composition"), "touch", F_EIGHTEEN, [FOCUS, step("set_key_grid", 5), step("set_key_grid", 4), step("grid_key", "ni"), step("set_key_grid", 2), C("cancel"), step("set_key_grid", 3), step("set_key_grid", 6)], preferences=prefs(learning=False))
scenario("grid_helpcode_rejected_without_table", src("eighteen_key_grid_abi_numbers_keep_scheme_and_composition"), "touch", F_EIGHTEEN, [FOCUS, step("set_key_grid", 4), step("grid_key", "ni"), step("grid_helpcode", {"op": 0}), step("grid_helpcode", {"op": 3, "letter": "q"}), step("grid_helpcode", {"op": 1, "letter": "Q"}), step("grid_helpcode", {"op": 2}), step("grid_helpcode", {"op": 9}), C("cancel")], preferences=prefs(learning=False, quanpin_helpcode={"grid": True}))

# ---- touch: 26-key with touch points (shuangpin) ----

SP = prefs(scheme="shuangpin")
scenario("touch_geometry_validation", src("key_geometry_is_validated_at_the_host_boundary"), "touch", F_PINYIN, [FOCUS, step("set_key_geometry", geometry(4)), step("set_key_geometry", dict(geometry(4), scale=2)), step("set_key_geometry", dict(geometry(4), keys=geometry(4)["keys"][:25])), step("set_key_geometry", []), touch("n", 4, 131.0), step("set_key_geometry", None), step("set_key_geometry", geometry(0)), touch("i", 4, 81.0)], preferences=SP)
scenario("touch_mismatched_geometry_falls_back", src("touch_characters_without_usable_touches_match_plain_characters"), "touch", F_PINYIN, [FOCUS, step("set_key_geometry", geometry(4)), touch("n", 5, 130.0), touch("i", 4, "nan"), touch("h", 4, "inf"), touch("c", 3, 20.0)], preferences=SP)
scenario("touch_points_compose", src("touched_views_carry_no_confident_correction_by_default"), "touch", F_PINYIN, [FOCUS, step("set_key_geometry", geometry(4))] + [touch(c, 4, (ord(c) - 97) * 10.0 + 1.0) for c in "nihc"] + [C("commit_candidate")], preferences=SP)
scenario("touch_points_near_neighbors", src("touched_views_carry_no_confident_correction_by_default"), "touch", F_PINYIN, [FOCUS, step("set_key_geometry", geometry(9))] + [touch(c, 9, (ord(c) - 97) * 10.0 + 8.5, 4.0) for c in "nihc"] + [C("cancel")], preferences=SP)
scenario("touch_on_quanpin_is_plain", src("touch_characters_without_usable_touches_match_plain_characters"), "touch", F_PINYIN, [FOCUS, step("set_key_geometry", geometry(4))] + [touch(c, 4, (ord(c) - 97) * 10.0 + 1.0) for c in "nihao"] + [C("commit_candidate")])

# ---- touch: glide ----

scenario("glide_nihao", src("a_glide_stroke_composes_through_the_host_boundary"), "touch", F_PINYIN, [FOCUS, step("glide", glide_request("nihao")), C("commit_candidate")])
scenario("glide_then_letters", src("a_glide_stroke_composes_through_the_host_boundary"), "touch", F_RICH, [FOCUS, step("glide", glide_request("nihao")), step("glide", glide_request("women")), SEL(0), C("commit_candidate")])
scenario("glide_bilingual", src("a_bilingual_glide_request_preserves_default_requests_and_rejects_invalid_flags"), "touch", fixture({"msime-pinyin.db": PINYIN, "msime-english.db": "CREATE TABLE english_words(word TEXT,display TEXT,weight INTEGER); INSERT INTO english_words VALUES('hello','hello',1000);"}), [FOCUS, step("glide", glide_request("nihao", True)), step("glide", glide_request("nihao", "true")), SEL(text="本地"), step("glide", glide_request("hello", True)), SEL(text="hello")])
scenario("glide_requires_selection", src("a_bilingual_glide_request_preserves_default_requests_and_rejects_invalid_flags"), "touch", fixture({"msime-pinyin.db": PINYIN, "msime-english.db": ENGLISH_HELLO}), [FOCUS, step("glide", glide_request("hello", True)), C("commit_candidate")])
MALFORMED = glide_request("nihao")
scenario("glide_malformed_requests", src("a_malformed_glide_request_fails_without_touching_the_session"), "touch", F_PINYIN, [FOCUS, step("glide", dict(MALFORMED, keys=MALFORMED["keys"][:25])), step("glide", dict(MALFORMED, key_width=0.0)), step("glide", dict(MALFORMED, points=[[1.0, 2.0]])), step("glide", dict(MALFORMED, points=[MALFORMED["points"][0], [1.0]] + MALFORMED["points"][2:])), step("glide", dict(MALFORMED, pressure=1))])
scenario("glide_refused_in_wubi", src("a_glide_stroke_composes_through_the_host_boundary"), "touch", F_WUBI, [FOCUS, step("glide", glide_request("nihao"))], preferences=WP)
scenario("glide_refused_in_english_mode", src("a_glide_stroke_composes_through_the_host_boundary"), "touch", F_PINYIN, [FOCUS, step("set_english_mode", True), step("glide", glide_request("nihao"))])
scenario("glide_refused_during_nine_key", src("a_glide_stroke_composes_through_the_host_boundary"), "touch", F_PINYIN, [FOCUS, T("64"), step("glide", glide_request("nihao")), C("cancel")], preferences=NINE)
scenario("glide_unknown_stroke", src("a_glide_stroke_composes_through_the_host_boundary"), "touch", F_PINYIN, [FOCUS, step("glide", glide_request("qpzm")), step("glide", glide_request("zh"))])

# ---- runtime seeds: key sequences from crates/engine-runtime/src/tests.rs typed through the host ----

R = RUNTIME_TESTS
PHRASE = {"phrase_preedit": True}
scenario("rt_wubi_unique_code_auto_commits", src("unique_complete_wubi_code_auto_commits_unless_a_phrase_is_being_built", R), "desktop", F_WUBI, [FOCUS, T("wqiy"), T("wq"), T("aa"), C("commit_candidate")], preferences=WP)
scenario("rt_wubi_unique_code_with_phrase_preedit", src("unique_complete_wubi_code_auto_commits_unless_a_phrase_is_being_built", R), "desktop", F_WUBI, [FOCUS, T("wqiy"), T("aaaa"), SEL(0), C("finish_composition")], preferences=WP, host=PHRASE)
scenario("rt_phrase_piece_waits_for_the_rest", src("a_chosen_phrase_piece_waits_for_the_rest_of_the_phrase", R), "desktop", F_RICH, [FOCUS, T("zhongguoren"), SEL(text="中国"), SEL(0)], host=PHRASE)
scenario("rt_phrase_piece_survives_deleted_reading", src("a_phrase_piece_survives_the_reading_being_deleted", R), "desktop", F_RICH, [FOCUS, T("zhongguoren"), SEL(text="中国"), C("backspace"), C("backspace"), C("backspace"), C("backspace"), C("commit_candidate")], host=PHRASE)
scenario("rt_mode_symbol_behind_held_phrase", src("a_mode_symbol_behind_a_held_phrase_ends_the_phrase", R), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), CH("/"), C("cancel")], host=PHRASE)
scenario("rt_left_right_edits_only_on_first_candidate", src("left_right_edits_only_on_the_first_candidate", R), "desktop", F_RICH, [FOCUS, T("nihao"), C("move_right"), C("next_candidate"), C("move_right"), C("move_left"), C("cancel")], preferences=prefs(candidate_page_size=2, navigation={"left_right": True}))
scenario("rt_home_keeps_sentence_conversion", src("home_key_keeps_sentence_conversion", R), "desktop", F_CARET, [FOCUS, T("wohaochihuoguo"), C("conversion_left"), C("first_candidate_or_home"), C("cancel")])
scenario("rt_taking_focus_discards_held_phrase", src("taking_focus_discards_held_phrase_even_if_refresh_fails", R), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), FOCUS, T("ni")], host=PHRASE)
scenario("rt_segment_backspace_empties_reading", src("a_segment_backspace_that_empties_the_reading_keeps_the_phrase", R), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), C("backspace_segment"), C("commit_candidate")], host=PHRASE)
scenario("rt_last_selection_taken_back", src("the_last_selection_of_a_phrase_can_be_taken_back", R), "desktop", F_RICH, [FOCUS, T("nihaow"), SEL(text="你好"), C("backspace"), SEL(1)], host=PHRASE)
scenario("rt_segment_backspace_at_start_drops_selection", src("a_segment_backspace_with_nothing_before_the_caret_drops_the_selection", R), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), C("move_home"), C("backspace_segment"), C("cancel")], host=PHRASE)
scenario("rt_backspace_keeps_every_piece", src("backspace_can_keep_every_selected_piece_until_spelling_is_deleted", R), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), C("backspace"), C("backspace"), C("backspace"), C("backspace"), C("backspace"), C("backspace")], preferences=prefs(backspace_selection=True), host=PHRASE)
scenario("rt_backspace_selection_live_toggle", src("backspace_selection_preference_changes_live_without_losing_history", R), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), UP(1, backspace_selection=True), C("backspace"), C("backspace"), C("backspace"), C("backspace")], host=PHRASE)
scenario("rt_nine_key_digits_and_spelling_generations", src("nine_key_mode_owns_digits_and_spelling_choices_are_generation_scoped", R), "touch", F_RICH, [FOCUS, T("64"), step("choose_nine_key_spelling", {"index": 0}), CH("4"), step("choose_nine_key_spelling", {"index": 0, "stale": True}), CH("1"), C("cancel")], preferences=NINE)
scenario("rt_fourteen_key_strip_and_separator", src("fourteen_key_shares_the_spelling_strip_and_separator_while_digits_still_pick", R), "touch", F_RICH, [FOCUS, step("set_key_grid", 2), step("grid_key", "ni"), CH("'"), step("grid_key", "hao"), CH("1")])
scenario("rt_nine_key_shuangpin_is_quanpin_only", src("nine_key_shuangpin_grid_is_quanpin_only_and_its_digits_never_pick", R), "touch", F_RICH, [FOCUS, step("set_key_grid", 3), T("64"), CH("1"), C("cancel"), UP(1, scheme="shuangpin"), step("set_key_grid", 3)])
scenario("rt_dedicated_english_resets_highlight", src("dedicated_english_state_resets_highlight_without_guessing_from_text", R), "desktop", F_ENGLISH, [FOCUS, T("ni"), C("next_candidate"), step("set_english_mode", True), step("set_english_mode", False), T("hel"), C("next_candidate"), C("cancel")])
scenario("rt_switching_language_clears_held_phrase", src("switching_language_clears_held_phrase_even_if_refresh_fails", R), "desktop", F_RICH, [FOCUS, T("nihaowomen"), SEL(text="你好"), step("set_english_mode", True), step("set_english_mode", False), T("ni")], host=PHRASE)
scenario("rt_invalid_fixed_position_keeps_selectable", src("invalid_fixed_position_keeps_the_current_candidate_selectable", R), "desktop", F_RICH, [FOCUS, T("ni"), SEL(2, op="fix_position", position=9), SEL(2)])
scenario("rt_long_sentence_first_page", src("a_long_sentence_keeps_three_readings_together_on_the_first_page", R), "desktop", F_RICH, [FOCUS, T("zhongguorennihaowomen"), C("next_page"), C("previous_page"), C("commit_candidate")])
scenario("rt_super_jianpin_capital_word", src("super_jianpin_capital_word_uses_literal_candidates_and_space_commit", R), "desktop", F_RICH, [FOCUS, CH("J"), CH("I"), CH("T"), CH(" "), CH("J"), CH("S"), CH("O"), CH("N"), C("commit_candidate")])
scenario("rt_super_jianpin_shuangpin", src("super_jianpin_capital_word_uses_literal_candidates_and_space_commit", R), "desktop", F_RICH, [FOCUS, CH("J"), CH("I"), CH("T"), CH(" ")], preferences=prefs(scheme="shuangpin"))
scenario("rt_helpcode_trigger_view", src("helpcode_trigger_reaches_the_view_json", R), "desktop", F_RICH, [FOCUS, T("ni"), CH(";"), T("r"), C("cancel")], preferences=prefs(quanpin_helpcode={"enabled": True, "trigger_key": ";"}))
scenario("rt_unicode_digits_compose", src("unicode_mode_digits_compose_a_code_point_rather_than_picking_a_candidate", R), "desktop", F_RICH, [FOCUS, CH("U", True), T("4e2d"), C("commit_candidate")])
scenario("rt_digit_that_committed_is_not_a_selection", src("a_digit_that_already_committed_is_not_also_a_selection", R), "desktop", F_RICH, [FOCUS, T("ni"), CH("1"), CH("1")])
scenario("rt_literal_capitals_space", src("literal_capitals_survive_runtime_space_selection_with_lowercase_chinese", R), "desktop", F_RICH, [FOCUS, T("niHao"), CH(" "), T("Ni"), CH(" ")])
scenario("rt_apostrophe_after_unit", src("an_apostrophe_after_a_unit_separates_the_target_on_every_route", R), "desktop", F_RICH, [FOCUS, CH("V", True), T("3jin"), CH("'"), T("g"), C("cancel"), CH("V", True), T("3jin"), P("'"), T("g"), C("cancel")])
scenario("rt_url_digits_are_input", src("url_digit_is_input_not_a_pick", R), "desktop", F_RICH, [FOCUS, T("www"), P("."), T("1234567890"), C("commit_candidate")])
scenario("rt_url_backspace_past_trigger", src("url_backspace_past_the_trigger_returns_to_the_composition", R), "desktop", F_RICH, [FOCUS, T("www"), P("."), T("a"), C("backspace"), C("backspace"), C("backspace"), C("cancel")])
scenario("rt_url_space_and_escape", src("url_space_commits_the_url_alone_and_escape_discards_it", R), "desktop", F_RICH, [FOCUS, T("www"), P("."), T("a"), CH(" "), T("www"), P("."), T("a"), C("cancel")])
scenario("rt_paging_reaches_withheld", src("paging_reaches_candidates_the_engine_withheld", R), "desktop", F_RICH, [FOCUS, T("ni"), C("next_page"), C("next_page"), C("next_page"), C("next_page")], preferences=prefs(candidate_page_size=3))
scenario("rt_highlight_walks_off_the_end", src("walking_the_highlight_off_the_end_reaches_candidates_the_engine_withheld", R), "desktop", F_RICH, [FOCUS, T("ni")] + [C("next_candidate")] * 12 + [C("commit_candidate")], preferences=prefs(candidate_page_size=3))
scenario("rt_highlight_stops_at_last", src("the_highlight_stops_at_the_last_candidate_once_nothing_is_withheld", R), "desktop", F_RICH, [FOCUS, T("nihao")] + [C("next_candidate")] * 6 + [C("last_candidate"), C("commit_candidate")], preferences=prefs(candidate_page_size=2))
scenario("rt_candidate_range_one_batch", src("candidate_range_copies_one_batch_without_releasing_the_held_tail", R), "desktop", F_RICH, [FOCUS, T("ni"), step("candidate_range", {"start": 0, "count": 2}), step("candidate_range", {"start": 2, "count": 100}), step("all_candidates")], preferences=prefs(candidate_page_size=2))
scenario("rt_cloud_mixing_reserves_first_page", src("cloud_mixing_reserves_first_page_space_before_extra_english_rows", R), "desktop", fixture({"msime-pinyin.db": PINYIN, "msime-english.db": ENGLISH_NIHAO}), [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["云一", "云二"]}), C("next_page")], preferences=prefs(candidate_page_size=4, cloud_candidates=True, mixed_input={"english": True, "first_page_count": 2}))
scenario("rt_promoted_english_keeps_first_seat", src("promoted_english_candidate_keeps_the_first_seat_with_cloud_and_ai", R), "desktop", fixture({"msime-pinyin.db": PINYIN, "msime-english.db": ENGLISH_NIHAO}), [FOCUS, T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["云"]}), step("apply_online_candidates", {"source": "ai", "candidates": ["智"]})], preferences=prefs(candidate_page_size=5, cloud_candidates=True, ai_assistant={"enabled": True}, mixed_input={"english": True}))
scenario("rt_fixed_english_keeps_seat", src("fixed_english_candidate_keeps_its_seat_when_online_candidates_arrive", R), "desktop", fixture({"msime-pinyin.db": PINYIN, "msime-english.db": ENGLISH_NIHAO}), [FOCUS, T("nihao"), SEL(text="nihao", op="fix_position", position=1), C("cancel"), T("nihao"), step("online_query"), step("apply_online_candidates", {"source": "cloud", "candidates": ["云"]})], preferences=prefs(cloud_candidates=True, mixed_input={"english": True}))
scenario("rt_next_word_prediction", src("next_word_prediction_space_and_digits_pick_like_ordinary_candidates", R), "desktop", F_RICH, [FOCUS, T("zhongguo"), C("commit_candidate"), CH(" "), T("ni"), C("commit_candidate"), CH("1")], preferences=prefs(next_word_prediction=True))
scenario("rt_fifth_letter_after_wqiy", src("a_fifth_letter_after_wqiy_commits_the_topped_word_even_with_phrase_preedit", R), "desktop", F_WUBI, [FOCUS, T("wqiya"), C("cancel")], preferences=prefs(scheme="wubi", wubi_mixed_pinyin=True, wubi_auto_commit_unique=False, wubi_fifth_code_top_commit=True), host=PHRASE)
scenario("rt_wubi_fifth_letter_stays_with_mixed", src("wubi_fifth_letter_stays_in_the_composition_only_when_top_commit_is_off_and_mixed_is_on", R), "desktop", F_WUBI, [FOCUS, T("aaaan"), C("cancel")], preferences=prefs(scheme="wubi", wubi_mixed_pinyin=True, wubi_auto_commit_unique=False, wubi_fifth_code_top_commit=False))
scenario("rt_wubi_literal_marks", src("wubi_literal_marks_do_not_open_table_modes", R), "desktop", F_WUBI, [FOCUS, CH("/"), C("cancel"), CH("@", True), C("cancel"), T("w"), CH("/")], preferences=WP)
scenario("rt_traditional_output", src("traditional_variant_conversion_boundary_selects_the_configuration"), "desktop", F_RICH, [FOCUS, T("zhongguoren"), C("commit_candidate")], preferences=prefs(traditional_chinese_output=True))
scenario("rt_single_character_only", src("single_character_only_reaches_engine_after_composition"), "desktop", F_RICH, [FOCUS, T("nihao"), C("cancel")], preferences=prefs(single_character_only=True))
scenario("rt_single_character_only_deferred", src("single_character_only_reaches_engine_after_composition"), "desktop", F_RICH, [FOCUS, T("ni"), UP(1, single_character_only=True), C("cancel"), T("nihao"), C("cancel")])
scenario("rt_fuzzy_pinyin", src("fuzzy_pinyin_changes_wait_for_composition_and_disabled_rules_are_retained"), "desktop", F_RICH, [FOCUS, T("zongguo"), C("cancel"), UP(1, fuzzy_pinyin={"enabled": True, "rules": ["z_zh"]}), T("zongguo"), C("commit_candidate")])
scenario("rt_frequency_disabled", src("frequency_changes_wait_for_composition_and_reject_invalid_updates"), "desktop", F_RICH, [FOCUS, T("ni"), SEL(5), T("ni"), C("cancel")], preferences=prefs(frequency={"mode": "disabled"}))
scenario("rt_minus_equal_paging", src("left_right_navigation_preference_reaches_real_sessions_and_live_updates"), "desktop", F_RICH, [FOCUS, T("ni"), CH("="), CH("="), CH("-"), CH("2")], preferences=prefs(candidate_page_size=3))
scenario("rt_mixed_input_disabled", src("symbol_candidates_follow_the_mixed_input_preference"), "desktop", F_ENGLISH, [FOCUS, T("hello"), C("commit_candidate")], preferences=prefs(mixed_input={"enabled": False}))


def coverage():
    ops = {}
    for item in ALL:
        for each in sorted({s["op"] for s in item["steps"]}):
            ops.setdefault(each, {"desktop": 0, "touch": 0})[item["surface"]] += 1
    lines = ["| op | desktop scenarios | touch scenarios |", "| --- | --- | --- |"]
    for op in sorted(ops):
        lines.append("| `%s` | %d | %d |" % (op, ops[op]["desktop"], ops[op]["touch"]))
    totals = {s: sum(1 for i in ALL if i["surface"] == s) for s in ("desktop", "touch")}
    lines.append("")
    lines.append("%d scenarios: %d desktop, %d touch. Every scenario also records `create` (step 0) and `destroy` (last step)." % (len(ALL), totals["desktop"], totals["touch"]))
    return "\n".join(lines)


def check_sources():
    cache = {}
    for item in ALL:
        path, _, test = item["source"].partition(":")
        if path not in cache:
            with open(os.path.join(REPO, path), encoding="utf-8") as handle:
                cache[path] = handle.read()
        if not re.search(r"\bfn %s\b" % re.escape(test), cache[path]):
            sys.exit("%s: source %s not found" % (item["name"], item["source"]))


def main():
    check_sources()
    names = [item["name"] for item in ALL]
    duplicates = sorted({n for n in names if names.count(n) > 1})
    if duplicates:
        sys.exit("duplicate scenario names: %s" % duplicates)
    os.makedirs(SCENARIOS, exist_ok=True)
    for item in ALL:
        with open(os.path.join(SCENARIOS, item["name"] + ".json"), "w", encoding="utf-8") as out:
            json.dump(item, out, ensure_ascii=False, indent=1)
            out.write("\n")
    for existing in os.listdir(SCENARIOS):
        if existing.endswith(".json") and existing[:-5] not in names:
            os.remove(os.path.join(SCENARIOS, existing))
    with open(README, encoding="utf-8") as handle:
        text = handle.read()
    start, end = "<!-- coverage:start -->", "<!-- coverage:end -->"
    if start in text and end in text:
        head, rest = text.split(start, 1)
        _, tail = rest.split(end, 1)
        text = head + start + "\n" + coverage() + "\n" + end + tail
        with open(README, "w", encoding="utf-8") as handle:
            handle.write(text)
    print("%d scenarios" % len(ALL))


if __name__ == "__main__":
    main()
