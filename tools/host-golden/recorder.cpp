// Host-level golden recorder and latency probe over the public C ABI of libmsime_host_api (crates/host-api/include/msime_client.h).
//
//   host_golden_recorder scenario <scenario.json> <expected.json>
//   host_golden_recorder latency <resources> <state-root> <set.tsv> [--warmup N]
//
// `scenario` replays one scenario the way a native host drives a session and writes its normalised record; crates/host-api/tests/golden_replay_host.rs replays the same scenarios in-process and must produce the same records. Both follow tools/host-golden/README.md, which is the specification: change the three together.
//
// `latency` types the latency-3 corpus (resources/eval/sentences-nine-key-v1.tsv on the nine-key grid) through msime_client_character on a session prepared by msime_client_prepare_host, and prints per-keystroke percentiles for two sessions: the keyboard sentence model switched off and switched on.
#include "msime_client.h"

#include <nlohmann/json.hpp>
#include <sqlite3.h>

#include <algorithm>
#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <iostream>
#include <limits>
#include <map>
#include <sstream>
#include <stdexcept>
#include <string>
#include <vector>

#include <climits>
#include <unistd.h>

using json = nlohmann::json;
namespace fs = std::filesystem;

namespace {

[[noreturn]] void fail(const std::string &message) { throw std::runtime_error(message); }

json take(char *raw) {
    if (raw == nullptr) fail("the C ABI returned NULL");
    json value = json::parse(raw);
    msime_client_string_free(raw);
    return value;
}

const uint8_t *bytes(const std::string &text) { return reinterpret_cast<const uint8_t *>(text.data()); }

json read_json(const fs::path &path) {
    std::ifstream in(path, std::ios::binary);
    if (!in) fail("cannot read " + path.string());
    return json::parse(in);
}

void write_text(const fs::path &path, const std::string &text) {
    fs::create_directories(path.parent_path());
    std::ofstream out(path, std::ios::binary | std::ios::trunc);
    if (!out) fail("cannot write " + path.string());
    out << text;
}

// Deep merge: objects merge key by key, every other value replaces.
void merge(json &base, const json &patch) {
    if (base.is_object() && patch.is_object()) {
        for (auto it = patch.begin(); it != patch.end(); ++it) {
            auto slot = base.find(it.key());
            if (slot != base.end() && slot->is_object() && it->is_object()) {
                merge(*slot, *it);
            } else {
                base[it.key()] = *it;
            }
        }
    } else {
        base = patch;
    }
}

bool is_nonnegative_integer(const json &value) {
    return value.is_number_unsigned() || (value.is_number_integer() && value.get<int64_t>() >= 0);
}

std::string replace_all(std::string text, const std::string &from, const std::string &to) {
    for (size_t at = text.find(from); at != std::string::npos; at = text.find(from, at + to.size())) {
        text.replace(at, from.size(), to);
    }
    return text;
}

// Replaces the scenario root in every string and zeroes the per-process session counters (README, "Normalisation").
void normalize(json &value, const std::vector<std::string> &roots) {
    if (value.is_string()) {
        std::string text = value.get<std::string>();
        for (const auto &root : roots) text = replace_all(text, root, "$ROOT");
        value = text;
    } else if (value.is_array()) {
        for (auto &item : value) normalize(item, roots);
    } else if (value.is_object()) {
        for (auto it = value.begin(); it != value.end(); ++it) {
            if ((it.key() == "session" || it.key() == "session_id") && is_nonnegative_integer(*it)) {
                *it = 0;
            } else {
                normalize(*it, roots);
            }
        }
    }
}

// Drops a response's copy of the view when it equals the view recorded after the step (README, "Records").
void strip_view(json &response, const json &view) {
    auto value = response.find("value");
    if (value == response.end()) return;
    if (*value == view) {
        *value = "$VIEW";
    } else if (value->is_object()) {
        auto inner = value->find("view");
        if (inner != value->end() && *inner == view) value->erase(inner);
    }
}

void strip_inner_view(json &response) {
    auto value = response.find("value");
    if (value != response.end() && value->is_object()) value->erase("view");
}

uint8_t byte_of(const json &arg) {
    const std::string text = arg.get<std::string>();
    if (text.size() != 1) fail("expected one ASCII character, got " + arg.dump());
    return static_cast<uint8_t>(text[0]);
}

bool is_upper(uint8_t byte) { return byte >= 'A' && byte <= 'Z'; }

std::pair<uint8_t, bool> character_arg(const json &arg) {
    if (arg.is_string()) {
        uint8_t byte = byte_of(arg);
        return {byte, is_upper(byte)};
    }
    if (arg.is_object()) return {byte_of(arg.at("char")), arg.value("shift", false)};
    fail("bad character argument " + arg.dump());
}

uint64_t number(const json &arg) {
    if (!is_nonnegative_integer(arg)) fail("expected a number, got " + arg.dump());
    return arg.get<uint64_t>();
}

bool flag(const json &arg) {
    if (!arg.is_boolean()) fail("expected a boolean, got " + arg.dump());
    return arg.get<bool>();
}

float to_float(const json &arg) {
    if (arg.is_string()) {
        const std::string text = arg.get<std::string>();
        if (text == "nan") return std::numeric_limits<float>::quiet_NaN();
        if (text == "inf") return std::numeric_limits<float>::infinity();
        if (text == "-inf") return -std::numeric_limits<float>::infinity();
        fail("bad float " + text);
    }
    return static_cast<float>(arg.get<double>());
}

uint8_t source(const json &arg) {
    if (arg.is_string()) {
        if (arg == "cloud") return 0;
        if (arg == "ai") return 1;
    }
    return static_cast<uint8_t>(number(arg));
}

const std::map<std::string, uint32_t> &commands() {
    static const std::map<std::string, uint32_t> table = {
        {"backspace", 0},
        {"commit_candidate", 1},
        {"commit_raw", 2},
        {"cancel", 3},
        {"move_left", 4},
        {"move_right", 5},
        {"move_home", 6},
        {"move_end", 7},
        {"delete_forward", 8},
        {"finish_composition", 9},
        {"cycle_kana_variant", 10},
        {"commit_reading", 11},
        {"backspace_segment", 12},
        {"move_left_segment", 13},
        {"move_right_segment", 14},
        {"commit_raw_without_learning", 15},
        {"convert_hanja", 16},
        {"open_candidate_list", 16},
        {"conversion_left", 17},
        {"conversion_right", 18},
        {"cancel_after_host_commit", 19},
        {"finish_on_focus_loss", 20},
        {"next_page", 100},
        {"previous_page", 101},
        {"next_candidate", 102},
        {"previous_candidate", 103},
        {"first_candidate", 104},
        {"last_candidate", 105},
        {"first_candidate_or_home", 106},
        {"page_down", 100},
        {"page_up", 101},
        {"down", 102},
        {"up", 103},
    };
    return table;
}

uint32_t command(const json &arg) {
    if (arg.is_string()) {
        auto found = commands().find(arg.get<std::string>());
        if (found == commands().end()) fail("unknown command " + arg.dump());
        return found->second;
    }
    return static_cast<uint32_t>(number(arg));
}

std::string expand_root(const std::string &text, const std::string &root) { return replace_all(text, "$ROOT", root); }

json expand_root(const json &value, const std::string &root) {
    if (value.is_string()) return expand_root(value.get<std::string>(), root);
    if (value.is_array()) {
        json out = json::array();
        for (const auto &item : value) out.push_back(expand_root(item, root));
        return out;
    }
    if (value.is_object()) {
        json out = json::object();
        for (auto it = value.begin(); it != value.end(); ++it) out[it.key()] = expand_root(*it, root);
        return out;
    }
    return value;
}

void execute_sql(const fs::path &path, const std::string &sql) {
    sqlite3 *db = nullptr;
    if (sqlite3_open(path.c_str(), &db) != SQLITE_OK) fail("cannot open " + path.string());
    char *error = nullptr;
    int status = sqlite3_exec(db, sql.c_str(), nullptr, nullptr, &error);
    std::string message = error != nullptr ? error : "";
    sqlite3_free(error);
    sqlite3_close(db);
    if (status != SQLITE_OK) fail(path.filename().string() + ": " + message);
}

fs::path make_temporary_root() {
    const char *base = std::getenv("TMPDIR");
    std::string pattern = std::string(base != nullptr ? base : "/tmp") + "/host-golden.XXXXXX";
    std::vector<char> buffer(pattern.begin(), pattern.end());
    buffer.push_back('\0');
    if (mkdtemp(buffer.data()) == nullptr) fail("mkdtemp failed");
    return fs::path(buffer.data());
}

class Replay {
  public:
    explicit Replay(const json &scenario) : root_(make_temporary_root()) {
        const std::string base = root_.string();
        char resolved[PATH_MAX];
        if (realpath(base.c_str(), resolved) == nullptr) fail("realpath failed");
        const std::string canonical = resolved;
        if (canonical == base) {
            roots_ = {base};
        } else {
            roots_ = {canonical, base};
        }
        for (const char *name : {"resources", "dictionaries", "user", "cache"}) fs::create_directories(root_ / name);
        const json fixture = scenario.value("fixture", json::object());
        if (fixture.contains("databases")) {
            for (auto it = fixture["databases"].begin(); it != fixture["databases"].end(); ++it) {
                for (const char *directory : {"resources", "dictionaries"}) {
                    execute_sql(root_ / directory / it.key(), it->get<std::string>());
                }
            }
        }
        if (fixture.contains("files")) {
            for (auto it = fixture["files"].begin(); it != fixture["files"].end(); ++it) {
                write_text(root_ / it.key(), it->get<std::string>());
            }
        }
        preferences_ = take(msime_client_default_preferences())["value"];
        const json options_patch = scenario.value("options", json::object());
        if (options_patch.contains("preferences")) merge(preferences_, options_patch["preferences"]);
        json options = {
            {"api_version", 1},
            {"resources", (root_ / "resources").string()},
            {"user_data", (root_ / "user").string()},
            {"cache", (root_ / "cache").string()},
            {"dictionaries", (root_ / "dictionaries").string()},
            {"preferences", preferences_},
        };
        if (options_patch.contains("host")) {
            for (auto it = options_patch["host"].begin(); it != options_patch["host"].end(); ++it) {
                options[it.key()] = expand_root(*it, base);
            }
        }
        const std::string document = options.dump();
        created_ = take(msime_client_create(bytes(document), document.size()));
        if (created_["ok"] != true) fail(scenario["name"].get<std::string>() + ": create failed: " + created_.dump());
        handle_ = created_["value"]["session"].get<uint64_t>();
    }

    ~Replay() {
        std::error_code ignored;
        fs::remove_all(root_, ignored);
    }

    Replay(const Replay &) = delete;
    Replay &operator=(const Replay &) = delete;

    json first_step() {
        json response = created_;
        normalize(response, roots_);
        json current = view();
        strip_view(response, current);
        return {{"op", "create"}, {"response", response}, {"view", current}};
    }

    json step(const std::string &op, const json &arg) {
        json response = run(op, arg);
        normalize(response, roots_);
        json current = view();
        if (response.is_array()) {
            if (!response.empty()) strip_view(response.back(), current);
        } else {
            strip_view(response, current);
        }
        return {{"op", op}, {"response", response}, {"view", current}};
    }

    json destroy() {
        json destroyed = take(msime_client_destroy(handle_));
        normalize(destroyed, roots_);
        return {{"op", "destroy"}, {"response", destroyed}, {"view", nullptr}};
    }

  private:
    json view() const {
        json current = take(msime_client_view(handle_));
        normalize(current, roots_);
        if (current.value("ok", false) == true) return current["value"];
        return current;
    }

    json raw_view() const { return take(msime_client_view(handle_))["value"]; }

    static uint64_t generation(const json &current, const json &arg) {
        uint64_t value = is_nonnegative_integer(current) ? current.get<uint64_t>() : 0;
        if (arg.is_object() && arg.value("stale", false)) return value == 0 ? value + 1 : value - 1;
        return value;
    }

    // The generation and global candidate index a select-like argument names (README, "Candidate arguments").
    std::pair<uint64_t, size_t> candidate(const json &arg, bool all) const {
        json list = all ? take(msime_client_all_candidates(handle_))["value"] : raw_view();
        json candidates = list.contains("candidates") && list["candidates"].is_array() ? list["candidates"] : json::array();
        size_t index = 0;
        if (arg.contains("text")) {
            bool found = false;
            for (const auto &row : candidates) {
                if (row["text"] == arg["text"]) {
                    index = row["id"]["index"].get<size_t>();
                    found = true;
                    break;
                }
            }
            if (!found) fail("no candidate " + arg["text"].dump() + " in " + list.dump());
        } else if (arg.contains("global")) {
            index = static_cast<size_t>(number(arg["global"]));
        } else {
            size_t position = static_cast<size_t>(number(arg.at("index")));
            index = (all || position >= candidates.size()) ? position : candidates[position]["id"]["index"].get<size_t>();
        }
        return {generation(list.value("generation", json(0)), arg), index};
    }

    std::string query(const json &arg) const {
        std::string name = arg.is_object() && arg.contains("query") ? arg["query"].get<std::string>() : "current";
        auto found = queries_.find(name);
        return found != queries_.end() ? found->second : name;
    }

    json run(const std::string &op, const json &arg) {
        const uint64_t h = handle_;
        auto ret = [](const json &value) { return json{{"return", value}}; };
        if (op == "type" || op == "grid_key") {
            json responses = json::array();
            for (char c : arg.get<std::string>()) {
                const uint8_t byte = static_cast<uint8_t>(c);
                responses.push_back(take(op == "type" ? msime_client_character(h, byte, is_upper(byte)) : msime_client_grid_key(h, byte)));
            }
            for (size_t i = 0; i + 1 < responses.size(); ++i) strip_inner_view(responses[i]);
            return responses;
        }
        if (op == "char") {
            auto [byte, shift] = character_arg(arg);
            return take(msime_client_character(h, byte, shift));
        }
        if (op == "touch") {
            auto [byte, shift] = character_arg(arg);
            return take(msime_client_touch_character(h, byte, shift, static_cast<uint32_t>(number(arg["geometry"])), to_float(arg["x"]), to_float(arg["y"])));
        }
        if (op == "set_key_geometry") {
            const std::string text = arg.is_null() ? std::string() : arg.dump();
            return take(msime_client_set_key_geometry(h, bytes(text), text.size()));
        }
        if (op == "glide") {
            const std::string text = arg.dump();
            return take(msime_client_glide(h, bytes(text), text.size()));
        }
        if (op == "punctuation") return take(msime_client_punctuation(h, byte_of(arg)));
        if (op == "punctuation_ascii") return take(msime_client_punctuation_ascii(h, byte_of(arg)));
        if (op == "punctuation_with_context") {
            return take(msime_client_punctuation_with_context(h, byte_of(arg["char"]), static_cast<uint32_t>(number(arg["preceding"]))));
        }
        if (op == "balance_paired_punctuation") return take(msime_client_balance_paired_punctuation_after_auto_close(h, byte_of(arg)));
        if (op == "command") return take(msime_client_command(h, command(arg)));
        if (op == "select") {
            auto [g, i] = candidate(arg, false);
            return take(msime_client_select(h, g, i));
        }
        if (op == "select_any") {
            auto [g, i] = candidate(arg, true);
            return take(msime_client_select_any_candidate(h, g, i));
        }
        if (op == "pin") {
            auto [g, i] = candidate(arg, false);
            return take(msime_client_pin_candidate(h, g, i));
        }
        if (op == "remove") {
            auto [g, i] = candidate(arg, false);
            return take(msime_client_remove_candidate(h, g, i));
        }
        if (op == "fix_position") {
            auto [g, i] = candidate(arg, false);
            return take(msime_client_fix_candidate_position(h, g, i, static_cast<uint8_t>(number(arg["position"]))));
        }
        if (op == "clear_position") {
            auto [g, i] = candidate(arg, false);
            return take(msime_client_clear_candidate_position(h, g, i));
        }
        if (op == "select_edge") {
            auto [g, i] = candidate(arg, false);
            uint8_t edge = arg["edge"] == "first" ? 0 : arg["edge"] == "last" ? 1 : static_cast<uint8_t>(number(arg["edge"]));
            return take(msime_client_select_edge(h, g, i, edge));
        }
        if (op == "choose_nine_key_spelling") {
            json current = raw_view();
            json spellings = current.contains("nine_key_spellings") ? current["nine_key_spellings"] : json::array();
            size_t index = 0;
            if (arg.contains("spelling")) {
                auto found = std::find(spellings.begin(), spellings.end(), arg["spelling"]);
                if (found == spellings.end()) fail("no spelling " + arg["spelling"].dump() + " in " + current.dump());
                index = static_cast<size_t>(std::distance(spellings.begin(), found));
            } else {
                index = static_cast<size_t>(number(arg["index"]));
            }
            return take(msime_client_choose_nine_key_spelling(h, generation(current.value("generation", json(0)), arg), index));
        }
        if (op == "set_nine_key_filter") {
            const std::string strokes = arg.value("strokes", std::string());
            return take(msime_client_set_nine_key_filter(h, arg.value("single_character", false), bytes(strokes), strokes.size()));
        }
        if (op == "grid_helpcode") {
            uint8_t letter = arg.contains("letter") ? byte_of(arg["letter"]) : 0;
            return take(msime_client_grid_helpcode(h, static_cast<uint8_t>(number(arg["op"])), letter));
        }
        if (op == "online_query") {
            json response = take(msime_client_online_query(h));
            if (response["ok"] == true && !response["value"].is_null()) {
                queries_[arg.is_string() ? arg.get<std::string>() : "current"] = response["value"].dump();
            }
            return response;
        }
        if (op == "apply_online_candidates") {
            const std::string q = query(arg);
            const std::string candidates = arg["candidates"].dump();
            return take(msime_client_apply_online_candidates(h, bytes(q), q.size(), bytes(candidates), candidates.size(), source(arg["source"])));
        }
        if (op == "apply_online_candidate") {
            const std::string q = query(arg);
            json candidates = json::array();
            candidates.push_back(arg["candidate"]);
            const std::string encoded = candidates.dump();
            return take(msime_client_apply_online_candidates(h, bytes(q), q.size(), bytes(encoded), encoded.size(), source(arg["source"])));
        }
        if (op == "apply_cloud_response") {
            const std::string q = query(arg);
            const std::string body = arg["body"].get<std::string>();
            return take(msime_client_apply_cloud_response(h, bytes(q), q.size(), bytes(body), body.size()));
        }
        if (op == "clear_online_candidates") return take(msime_client_clear_online_candidates(h, source(arg["source"])));
        if (op == "resolve_online_candidates") {
            const std::string q = query(arg);
            return take(msime_client_resolve_online_candidates(h, bytes(q), q.size(), source(arg["source"])));
        }
        if (op == "set_ai_credential") {
            const std::string token = arg.get<std::string>();
            return take(msime_client_set_ai_credential(h, bytes(token), token.size()));
        }
        if (op == "update_preferences") {
            if (arg.contains("patch")) merge(preferences_, arg["patch"]);
            const std::string snapshot = json{{"format_version", 1}, {"revision", number(arg["revision"])}, {"preferences", preferences_}}.dump();
            return take(msime_client_update_preferences(h, bytes(snapshot), snapshot.size()));
        }
        if (op == "focus") return take(msime_client_focus(h, flag(arg)));
        if (op == "set_chinese_punctuation") return take(msime_client_set_chinese_punctuation(h, flag(arg)));
        if (op == "set_multilingual_output") return take(msime_client_set_multilingual_output(h, flag(arg)));
        if (op == "set_character_width") return take(msime_client_set_character_width(h, flag(arg)));
        if (op == "set_english_mode") return take(msime_client_set_english_mode(h, flag(arg)));
        if (op == "set_nine_key_mode") return take(msime_client_set_nine_key_mode(h, flag(arg)));
        if (op == "set_private_session") return take(msime_client_set_private_session(h, flag(arg)));
        if (op == "set_caps_lock") return take(msime_client_set_caps_lock(h, flag(arg)));
        if (op == "set_paired_punctuation") return take(msime_client_set_paired_punctuation(h, flag(arg)));
        if (op == "set_key_grid") return take(msime_client_set_key_grid(h, static_cast<uint8_t>(number(arg))));
        if (op == "set_punctuation_lock") return take(msime_client_set_punctuation_lock(h, static_cast<uint8_t>(number(arg))));
        if (op == "set_candidate_page_size") return take(msime_client_set_candidate_page_size(h, static_cast<uint8_t>(number(arg))));
        if (op == "set_lifecycle") return ret(msime_client_set_lifecycle(h, static_cast<uint32_t>(number(arg))));
        if (op == "key") return ret(msime_client_key(h, static_cast<uint32_t>(number(arg))));
        if (op == "set_field_traits") return ret(msime_client_set_field_traits(h, static_cast<uint32_t>(number(arg))));
        if (op == "set_active") return ret(msime_client_set_active(h, flag(arg)));
        if (op == "view") return take(msime_client_view(h));
        if (op == "all_candidates") return take(msime_client_all_candidates(h));
        if (op == "candidate_range") {
            return take(msime_client_candidate_range(h, static_cast<size_t>(number(arg["start"])), static_cast<size_t>(number(arg["count"]))));
        }
        if (op == "set_display_page") {
            json current = raw_view();
            std::vector<size_t> indices;
            for (const auto &index : arg.at("indices")) indices.push_back(static_cast<size_t>(number(index)));
            return take(msime_client_set_display_page(h, generation(current.value("generation", json(0)), arg), indices.data(), indices.size()));
        }
        if (op == "english_completions") {
            const std::string prefix = arg["prefix"].get<std::string>();
            return take(msime_client_english_completions(h, bytes(prefix), prefix.size(), static_cast<size_t>(number(arg["limit"]))));
        }
        if (op == "reset_cache") return take(msime_client_reset_cache(h));
        fail("unknown op " + op);
    }

    fs::path root_;
    std::vector<std::string> roots_;
    json preferences_;
    json created_;
    uint64_t handle_ = 0;
    std::map<std::string, std::string> queries_;
};

int record_scenario(const fs::path &scenario_path, const fs::path &expected_path) {
    const json scenario = read_json(scenario_path);
    if (scenario["name"] != scenario_path.stem().string()) fail(scenario_path.string() + ": name does not match the file name");
    json steps = json::array();
    {
        Replay replay(scenario);
        steps.push_back(replay.first_step());
        for (const auto &step : scenario.at("steps")) {
            steps.push_back(replay.step(step.at("op").get<std::string>(), step.value("arg", json())));
        }
        steps.push_back(replay.destroy());
    }
    const json record = {{"name", scenario["name"]}, {"steps", steps}};
    write_text(expected_path, record.dump(1) + "\n");
    return 0;
}

// ---- latency ----

struct Case {
    std::string id;
    std::string input;
    std::string keys;
};

char nine_key_digit(char letter) {
    static const char *const groups[] = {"abc", "def", "ghi", "jkl", "mno", "pqrs", "tuv", "wxyz"};
    for (int digit = 0; digit < 8; ++digit) {
        if (std::strchr(groups[digit], letter) != nullptr) return static_cast<char>('2' + digit);
    }
    fail(std::string("not a lowercase letter: ") + letter);
}

std::vector<Case> load_cases(const fs::path &path) {
    std::ifstream in(path);
    if (!in) fail("cannot read " + path.string());
    std::vector<Case> cases;
    std::string line;
    while (std::getline(in, line)) {
        if (line.empty() || line[0] == '#' || line.rfind("id\t", 0) == 0) continue;
        std::vector<std::string> fields;
        std::stringstream stream(line);
        std::string field;
        while (std::getline(stream, field, '\t')) fields.push_back(field);
        if (fields.size() < 4) fail(path.string() + ": malformed row: " + line);
        Case item{fields[0], fields[1], ""};
        for (char letter : item.input) item.keys.push_back(nine_key_digit(letter));
        cases.push_back(item);
    }
    return cases;
}

double percentile(const std::vector<double> &sorted, double p) {
    if (sorted.empty()) return 0.0;
    size_t rank = static_cast<size_t>(std::max(1.0, std::ceil(p / 100.0 * static_cast<double>(sorted.size()))));
    return sorted[std::min(rank, sorted.size()) - 1];
}

void row(const char *label, std::vector<double> samples) {
    std::sort(samples.begin(), samples.end());
    double sum = 0.0;
    for (double sample : samples) sum += sample;
    double mean = samples.empty() ? 0.0 : sum / static_cast<double>(samples.size());
    std::printf("  %-20s mean %7.2f  p50 %7.2f  p95 %7.2f  p99 %7.2f  max %7.2f\n", label, mean, percentile(samples, 50), percentile(samples, 95), percentile(samples, 99), percentile(samples, 100));
}

uint64_t open_session(json options, bool keyboard_model) {
    options["preferences"]["default_ime_mode"] = "chinese";
    options["preferences"]["scheme"] = "quanpin";
    options["preferences"]["learning"] = false;
    options["preferences"]["sentence_association"]["neural_keyboard"] = keyboard_model;
    const std::string document = options.dump();
    json created = take(msime_client_create(bytes(document), document.size()));
    if (created["ok"] != true) fail("create failed: " + created.dump());
    uint64_t handle = created["value"]["session"].get<uint64_t>();
    if (take(msime_client_focus(handle, true))["ok"] != true) fail("focus failed");
    json grid = take(msime_client_set_key_grid(handle, 1));
    if (grid["ok"] != true || grid["value"]["key_grid"] != "nine_key") fail("nine-key grid refused: " + grid.dump());
    return handle;
}

void type_case(uint64_t handle, const Case &item, std::vector<double> *into) {
    json cancelled = take(msime_client_command(handle, 3));
    if (cancelled["ok"] != true) fail("cancel failed: " + cancelled.dump());
    for (char key : item.keys) {
        auto started = std::chrono::steady_clock::now();
        char *raw = msime_client_character(handle, static_cast<uint8_t>(key), false);
        msime_client_string_free(raw);
        auto elapsed = std::chrono::steady_clock::now() - started;
        if (into != nullptr) into->push_back(std::chrono::duration<double, std::milli>(elapsed).count());
    }
}

int latency(const fs::path &resources, const fs::path &state, const fs::path &set, size_t warmup) {
    const std::string request = json{{"resources", resources.string()}, {"state_root", state.string()}}.dump();
    json prepared = take(msime_client_prepare_host(bytes(request), request.size()));
    if (prepared["ok"] != true) fail("prepare_host failed: " + prepared.dump());
    const json options = prepared["value"];
    std::vector<Case> cases = load_cases(set);
    uint64_t off = open_session(options, false);
    uint64_t on = open_session(options, true);
    for (size_t i = 0; i < std::min(warmup, cases.size()); ++i) {
        type_case(on, cases[i], nullptr);
        type_case(off, cases[i], nullptr);
    }
    std::vector<double> off_samples, on_samples;
    std::vector<std::pair<double, std::string>> worst;
    for (size_t i = 0; i < cases.size(); ++i) {
        size_t before = on_samples.size();
        if (i % 2 == 0) {
            type_case(off, cases[i], &off_samples);
            type_case(on, cases[i], &on_samples);
        } else {
            type_case(on, cases[i], &on_samples);
            type_case(off, cases[i], &off_samples);
        }
        double case_max = 0.0;
        for (size_t j = before; j < on_samples.size(); ++j) case_max = std::max(case_max, on_samples[j]);
        worst.emplace_back(case_max, cases[i].id + " (" + cases[i].input + ")");
    }
    take(msime_client_destroy(off));
    take(msime_client_destroy(on));
    std::printf("%zu cases, %zu keystrokes per arm, %zu warm-up cases discarded\n", cases.size(), on_samples.size(), std::min(warmup, cases.size()));
    std::printf("milliseconds per keystroke (msime_client_character + msime_client_string_free, nine-key grid):\n");
    row("keyboard model off", off_samples);
    row("keyboard model on", on_samples);
    std::sort(worst.begin(), worst.end(), [](const auto &a, const auto &b) { return a.first > b.first; });
    std::printf("slowest keystroke by case (keyboard model on):\n");
    for (size_t i = 0; i < std::min<size_t>(5, worst.size()); ++i) std::printf("  %8.2f  %s\n", worst[i].first, worst[i].second.c_str());
    return 0;
}

}  // namespace

int main(int argc, char **argv) {
    try {
        const std::string mode = argc > 1 ? argv[1] : "";
        if (mode == "scenario" && argc == 4) return record_scenario(argv[2], argv[3]);
        if (mode == "latency" && (argc == 5 || argc == 7)) {
            size_t warmup = 5;
            if (argc == 7) {
                if (std::string(argv[5]) != "--warmup") fail("unknown argument " + std::string(argv[5]));
                warmup = static_cast<size_t>(std::stoul(argv[6]));
            }
            return latency(argv[2], argv[3], argv[4], warmup);
        }
        std::cerr << "usage: host_golden_recorder scenario <scenario.json> <expected.json>\n"
                     "       host_golden_recorder latency <resources> <state-root> <set.tsv> [--warmup N]\n";
        return 2;
    } catch (const std::exception &error) {
        std::cerr << "host_golden_recorder: " << error.what() << "\n";
        return 1;
    }
}
