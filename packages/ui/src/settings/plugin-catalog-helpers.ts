import type { InputScheme } from "../core/input-scheme";

import { schemeTitle } from "./label-helpers";
import type { EffectStyle, PluginPreferences } from "./plugin-preferences";
import type { PluginKind, PluginPackage, TouchPluginRules } from "./plugin-types";
import type { SettingsText } from "./settings-language";

const chineseText: SettingsText = (chinese) => chinese;

/** 各类插件统一的显示名。设置页、社区页和管理后台、官网都用这一套；旋律音效包另写作 `melodyKindLabel`。 */
export const kindLabels: Record<PluginKind, string> = {
  sound: "音效包",
  music: "音乐包",
  command_table: "指令表",
  effect: "特效包",
  phrase_table: "短语表",
  helpcode: "辅助码表",
  wordbook: "单词本",
  symbol_set: "符号集",
  script: "脚本插件",
};

const englishKindLabels: Record<PluginKind, string> = {
  sound: "Sound packs",
  music: "Music packs",
  command_table: "Command tables",
  effect: "Effect packs",
  phrase_table: "Phrase tables",
  helpcode: "Auxiliary code tables",
  wordbook: "Vocabulary books",
  symbol_set: "Symbol sets",
  script: "Script plugins",
};

export function pluginKindTitle(kind: PluginKind, text: SettingsText): string {
  return text(kindLabels[kind] ?? "插件", englishKindLabels[kind] ?? "Plugins");
}

/** 按键旋律（`mode = "sequence"` 的音效包）的类型显示名。 */
export const melodyKindLabel = "音效包·旋律";

/** 一个包的类型显示名：旋律音效包显示为「音效包·旋律」，其余用 `kindLabels`。`PluginKind` 之外的类型（开发构建的设置页能导入、但页面不列出的脚本插件）显示为「插件」。 */
export function packKindLabel(
  pack: Pick<PluginPackage, "kind" | "mode">,
  text = chineseText,
): string {
  return pack.kind === "sound" && pack.mode === "sequence"
    ? text(melodyKindLabel, "Typing melodies")
    : pluginKindTitle(pack.kind, text);
}

/** 我的插件列表给已安装插件分组的顺序。脚本插件不在其中：它们有自己的「脚本插件（实验）」分组，只在宿主运行脚本插件时显示。 */
export const kindOrder: readonly PluginKind[] = [
  "sound",
  "effect",
  "music",
  "command_table",
  "phrase_table",
  "helpcode",
  "wordbook",
  "symbol_set",
];

/** 触屏设置的插件页列出、社区插件只给的类型：触屏键盘用得上的那几种，按宿主的能力收窄。按键音效包总在其中（旋律包另由调用方按 `mode` 排除）；指令表和短语表要宿主路由 / 和 K 模式（`triggers`）；辅助码表要设置里有辅助码；单词本和符号集要背单词、符号面板读插件。特效包、音乐包和脚本插件在触屏上不起作用，不在其中。 */
export function touchPluginKinds({
  triggers,
  helpcode,
  wordbookPacks,
  symbolSetPacks,
}: {
  triggers: boolean;
  helpcode: boolean;
  wordbookPacks: boolean;
  symbolSetPacks: boolean;
}): PluginKind[] {
  return kindOrder.filter((kind) => {
    switch (kind) {
      case "sound":
        return true;
      case "command_table":
      case "phrase_table":
        return triggers;
      case "helpcode":
        return helpcode;
      case "wordbook":
        return wordbookPacks;
      case "symbol_set":
        return symbolSetPacks;
      default:
        return false;
    }
  });
}

export const effectStyleOptions: readonly { value: EffectStyle; label: string }[] = [
  { value: "off", label: "关闭" },
  { value: "flash", label: "闪光" },
  { value: "sparks", label: "火花" },
  { value: "power_mode", label: "Power Mode" },
];

export function effectStyleLabel(style: EffectStyle): string {
  return effectStyleOptions.find((option) => option.value === style)?.label ?? style;
}

/** 宿主调用失败时 `{code, detail}` 里的 `code`；不是这个形状时为空串。 */
export function pluginErrorCode(error: unknown): string {
  return typeof error === "object" && error !== null && "code" in error
    ? String((error as { code: unknown }).code)
    : "";
}

/** 宿主调用失败时显示的句子。桌面外壳的命令和 HarmonyOS 桥都以 `{code, detail}` 拒绝，其中 code 是 client-services 的 `PluginFailure`；`detail` 存在时是 client-services 报告的规则。 */
export function pluginErrorMessage(error: unknown, fallback: string, text = chineseText): string {
  const code = pluginErrorCode(error);
  const detail =
    typeof error === "object" && error !== null && "detail" in error
      ? (error as { detail: unknown }).detail
      : null;
  const reason = typeof detail === "string" && detail ? `（${detail}）` : "";
  const englishReason = typeof detail === "string" && detail ? `: ${detail}` : ".";
  switch (code) {
    case "plugin_invalid":
      return text(
        `插件不符合要求${reason}。`,
        `The plugin does not meet the import requirements${englishReason}`,
      );
    case "plugin_archive":
      return text(`压缩包无法读取${reason}。`, `Could not read the archive${englishReason}`);
    case "plugin_unsupported_source":
      return text("只能导入插件文件夹或 .zip 文件。", "Choose a plugin folder or a ZIP file.");
    case "plugin_reserved":
      return text(
        "这个 id 属于内置插件，不能覆盖或删除。",
        "This ID belongs to a built-in plugin and is protected from changes.",
      );
    case "plugin_storage":
      return text(
        "插件目录不可用，请检查数据目录的权限。",
        "The plugin folder is unavailable. Check permissions for the data folder.",
      );
    case "plugin_exists":
      return text(
        "本机已经有一个同样 id 的插件，没有覆盖它。",
        "A plugin with this ID is already installed. The existing copy was kept.",
      );
    case "plugin_not_editable":
      return text(
        `这个插件不能在设置页编辑${reason}。`,
        `This plugin cannot be edited in Settings${englishReason}`,
      );
    case "plugin_script_memory":
      return "启用后会超出输入法留给脚本插件的内存（64 MiB），先停用别的脚本插件再试。";
    case "plugin_script_limit":
      return "最多同时启用 8 个脚本插件，先停用一个再试。";
    case "plugin_script_changed":
      return "这个插件的内容在你打开之后变了，页面已经重新读取，请看过现在的内容再试。";
    case "plugin_script_grants_format":
      return "授权文件是更新版本的水杉输入法写的，这个版本不能修改它。";
    case "plugin_script_grant_invalid":
      return `授权不符合要求${reason}。`;
    case "plugin_script_missing":
      return `找不到这个脚本插件${reason}。`;
    case "plugin_script_setting_invalid":
      return `设置没有保存：值不符合插件的要求${reason}。`;
    case "plugin_script_settings_format":
      return "设置文件是更新版本的水杉输入法写的，这个版本不能修改它。";
    case "storage":
      return text(
        "插件的数据读写失败，请检查数据目录的权限。",
        "Could not read or write plugin data. Check permissions for the data folder.",
      );
    case "mention_invalid":
      return text(`名单有误${reason}。`, `The mention list is invalid${englishReason}`);
    case "mention_format":
      return text(
        "名单文件无法读取；保存会用新的名单替换它。",
        "Could not read the mention list file. Saving will replace it with the new list.",
      );
    case "mention_storage":
      return text(
        "名单文件不可用，请检查数据目录的权限。",
        "The mention list file is unavailable. Check permissions for the data folder.",
      );
    default:
      return fallback;
  }
}

export function packLabel(pack: PluginPackage): string {
  return pack.builtin ? `${pack.name}（内置）` : pack.name;
}

/** 短语表详情最多预览的行数。 */
export const PHRASE_PREVIEW_ROWS = 20;

export function commandSummary(pack: PluginPackage): string {
  const commands = pack.commands ?? [];
  const shown = commands
    .slice(0, 3)
    .map((command) => `/${command.trigger} ${command.title}`)
    .join("、");
  return `${commands.length} 条指令${shown ? `：${shown}${commands.length > 3 ? " 等" : ""}` : ""}`;
}

/** Which sound-pack mode a sound selection can play: `key_sound.pack` names a pack of key samples, `melody.pack` a sequence. A pack without a mode is a key pack, as the host reads it. */
export type SoundUse = "keys" | "sequence";

export function soundPackUse(pack: PluginPackage): SoundUse {
  return pack.mode === "sequence" ? "sequence" : "keys";
}

/** The installed pack a selection names: the same kind and id, and for a sound selection the mode it is played in, so a melody named as the key-sound pack (or the reverse) is not taken for a usable one. */
export function selectedPack(
  packages: readonly PluginPackage[],
  kind: PluginKind,
  id: string,
  soundUse?: SoundUse,
): PluginPackage | undefined {
  return packages.find(
    (pack) =>
      pack.kind === kind &&
      pack.id === id &&
      (kind !== "sound" || soundUse === undefined || soundPackUse(pack) === soundUse),
  );
}

/** Whether anything plays from the key-sound pack: its key samples, its commit sample (the commit sound and the combo's tier-up) or its achievement jingle. Mirrors `host-api::key_sound::SoundSettings::uses_key_pack`. */
export function keySoundPackPlays(preferences: PluginPreferences): boolean {
  const { key_sound, commit_sound, achievements } = preferences;
  return (
    (key_sound.enabled && key_sound.mode === "keys") ||
    commit_sound.enabled ||
    achievements.enabled ||
    (preferences.combo_counter && preferences.combo_tier_sound)
  );
}

/** Whether keys play the selected melody: key sounds on, in melody mode. */
export function melodyPlays(preferences: PluginPreferences): boolean {
  return preferences.key_sound.enabled && preferences.key_sound.mode === "melody";
}

/** 决定短语表和指令表是否被读取的条件：输入页「快捷模式」里的两个开关 `local_modes.quick_phrase`（K 模式）和 `local_modes.command`（/ 指令），以及 `schemeOpens`，即当前输入方案能否打开这些模式（`schemeOpensTableModes`；不知道方案时为 true）。 */
export type PluginTableModes = { quickPhrase: boolean; command: boolean; schemeOpens: boolean };

/** 能打开 K、/ 和 @ 模式的输入方案，即 `engine::SchemeType::opens_table_modes`：全拼、双拼和五笔。其他方案下短语表、指令表和 @ 名单都用不上。 */
export function schemeOpensTableModes(scheme: InputScheme): boolean {
  return scheme === "quanpin" || scheme === "shuangpin" || scheme === "wubi";
}

/** 当前方案打不开某个模式时，短语表、指令表和 @ 名单详情里的说明；方案能打开它或不知道方案时为 null。`mode` 是模式的名字，例如「指令（/ 模式）」。 */
export function schemeTableModeNote(scheme: InputScheme | undefined, mode: string): string | null {
  if (!scheme || schemeOpensTableModes(scheme)) return null;
  return `当前输入方案「${schemeTitle(scheme)}」打不开${mode}，切换到全拼、双拼或五笔后才能用。`;
}

/** 触屏键盘上怎样进入一个本地输入模式：功能面板「本地输入」里的那一项。接在句首，后面再写进入后输入什么。 */
export function touchLocalModeEntry(title: string): string {
  return `在键盘功能面板的「本地输入」里选「${title}」，`;
}

/** 插件列表按照实际使用状态标记已选音效、旋律和已启用的表。如果开关关闭或当前方案打不开该模式，标记说明原因；宿主不用的插件类型不带标记。 */
export function packMarker(
  pack: PluginPackage,
  preferences: PluginPreferences,
  kinds: ReadonlySet<PluginKind>,
  modes: PluginTableModes,
  /** 触屏插件页：按键音效包按触屏键盘的「按键音」开关标记，旋律不标。 */
  touch?: TouchPluginRules,
  text = chineseText,
): string | null {
  if (!kinds.has(pack.kind)) return null;
  const inUse = text("使用中", "In use");
  const keySoundsOff = text("已选 · 按键音未开", "Selected · Key sounds are off");
  switch (pack.kind) {
    case "sound":
      if (touch) {
        if (soundPackUse(pack) === "sequence" || preferences.key_sound.pack !== pack.id)
          return null;
        return touch.keySoundEnabled === false ? keySoundsOff : inUse;
      }
      if (soundPackUse(pack) === "sequence") {
        if (preferences.melody.pack !== pack.id) return null;
        return melodyPlays(preferences)
          ? text("当前旋律", "Current melody")
          : text("已选 · 按键旋律未开", "Selected · Typing melody is off");
      }
      if (preferences.key_sound.pack !== pack.id) return null;
      if (keySoundPackPlays(preferences)) return inUse;
      return preferences.key_sound.enabled
        ? text("已选 · 发声方式是按键旋律", "Selected · Using a typing melody")
        : keySoundsOff;
    case "effect":
      return preferences.effect_pack === pack.id ? inUse : null;
    case "music":
      if (preferences.music.pack !== pack.id) return null;
      return preferences.music.enabled
        ? inUse
        : text("已选 · 背景音乐未开", "Selected · Background music is off");
    case "command_table": {
      const position = preferences.command_tables.indexOf(pack.id);
      if (position < 0) return null;
      if (!modes.schemeOpens)
        return text(
          "已启用 · 当前方案打不开 / 指令",
          "Enabled · Input scheme does not support / commands",
        );
      return modes.command
        ? text(`已启用 · 第 ${position + 1} 位`, `Enabled · Priority ${position + 1}`)
        : text("已启用 · / 指令未开", "Enabled · / commands are off");
    }
    case "phrase_table": {
      const position = preferences.phrase_tables.indexOf(pack.id);
      if (position < 0) return null;
      if (!modes.schemeOpens)
        return text(
          "已启用 · 当前方案打不开 K 模式",
          "Enabled · Input scheme does not support K mode",
        );
      return modes.quickPhrase
        ? text(`已启用 · 第 ${position + 1} 位`, `Enabled · Priority ${position + 1}`)
        : text("已启用 · K 模式未开", "Enabled · K mode is off");
    }
    case "helpcode":
      return helpcodePackUses(preferences, pack.id, text);
    // 单词本没有偏好：选中哪本书在背单词里；符号集装上就显示。
    case "wordbook":
    case "symbol_set":
      return null;
    // 脚本插件的标记由「脚本插件（实验）」分组按授权状态给出。
    case "script":
      return null;
  }
}

/** 单词本插件在背单词里的词书 id：`client-services::plugins::wordbook_pack::book_id`。 */
export function wordbookPackBookId(id: string): string {
  return `pack-${id}`;
}

/** 单词本详情预览的单词数。 */
export const WORDBOOK_PREVIEW_WORDS = 5;

/** 符号集详情每组预览的项数。 */
export const SYMBOL_PREVIEW_ITEMS = 16;

/** 辅助码表包用在哪个方案上：「用于全拼」「用于双拼」「用于全拼和双拼」，都没用时为 null。 */
export function helpcodePackUses(
  preferences: PluginPreferences,
  id: string,
  text = chineseText,
): string | null {
  const quanpin = preferences.helpcode_pack_quanpin === id;
  const shuangpin = preferences.helpcode_pack_shuangpin === id;
  if (quanpin && shuangpin) return text("用于全拼和双拼", "Used by Full Pinyin and Double Pinyin");
  if (quanpin) return text("用于全拼", "Used by Full Pinyin");
  return shuangpin ? text("用于双拼", "Used by Double Pinyin") : null;
}

/** A selection naming a pack the catalog does not have, and what it is selected as. `mismatched` is set when a sound pack by that id is installed but in the other mode (a melody named as the key-sound pack, or the reverse), so it cannot be played the way it is selected. */
export type MissingSelection = {
  kind: PluginKind;
  id: string;
  uses: string[];
  mismatched?: boolean;
};

/** The selections that name a pack no longer installed, or a sound pack of the wrong mode, one entry per pack, in list order. Only meaningful once a catalog has been read from a host with a pack store; `kinds` limits it to the selections the host acts on. */
export function missingSelections(
  preferences: PluginPreferences,
  packages: readonly PluginPackage[],
  kinds: ReadonlySet<PluginKind>,
  /** 宿主播放按键旋律；触屏键盘只播按键音，不报告旋律的选择。 */
  melody = true,
): MissingSelection[] {
  const missing: MissingSelection[] = [];
  const add = (kind: PluginKind, id: string, use: string, soundUse?: SoundUse) => {
    if (!id || !kinds.has(kind)) return;
    if (selectedPack(packages, kind, id, soundUse)) return;
    const mismatched = packages.some((pack) => pack.kind === kind && pack.id === id);
    const existing = missing.find((entry) => entry.kind === kind && entry.id === id);
    if (existing) existing.uses.push(use);
    else missing.push({ kind, id, uses: [use], ...(mismatched ? { mismatched } : {}) });
  };
  add("sound", preferences.key_sound.pack, "当前音效包", "keys");
  if (melody) add("sound", preferences.melody.pack, "当前旋律", "sequence");
  add("effect", preferences.effect_pack, "当前特效包");
  add("music", preferences.music.pack, "当前音乐包");
  for (const id of preferences.command_tables) add("command_table", id, "已启用的指令表");
  for (const id of preferences.phrase_tables) add("phrase_table", id, "已启用的短语表");
  add("helpcode", preferences.helpcode_pack_quanpin, "全拼辅助码");
  add("helpcode", preferences.helpcode_pack_shuangpin, "双拼辅助码");
  return missing;
}

/** The name a missing selection is listed and headed under: 未找到 for a pack that is gone, 不可用 for a sound pack that is installed in the other mode. */
export function missingTitle(entry: MissingSelection, text = chineseText): string {
  return entry.mismatched
    ? text(`${entry.id}（不可用）`, `${entry.id} (unavailable)`)
    : text(`${entry.id}（未找到）`, `${entry.id} (not found)`);
}

/** Why a missing selection cannot be used, after what it is selected as. */
export function missingReason(entry: MissingSelection, text = chineseText): string {
  if (!entry.mismatched) return text("已不在本机", "no longer on this device");
  return entry.uses.includes("当前音效包")
    ? text("但它是按键旋律，不能用作按键音效", "a typing melody cannot be used for key sounds")
    : text("但它不是按键旋律", "this pack is not a typing melody");
}

const englishMissingUses: Record<string, string> = {
  当前音效包: "Current sound pack",
  当前旋律: "Current melody",
  当前特效包: "Current effect pack",
  当前音乐包: "Current music pack",
  已启用的指令表: "Enabled command table",
  已启用的短语表: "Enabled phrase table",
  全拼辅助码: "Full Pinyin auxiliary codes",
  双拼辅助码: "Double Pinyin auxiliary codes",
};

export function missingSelectionUses(entry: MissingSelection, text: SettingsText): string {
  return entry.uses.map((use) => text(use, englishMissingUses[use] ?? use)).join(text("、", ", "));
}
