import { GroupList, MoreOptions } from "../core/platform-controls";
import { musicPackToSelect, type KeySoundMode, type PluginPreferences } from "./plugin-preferences";
import {
  effectStyleOptions,
  packLabel,
  selectedPack,
  type SoundUse,
} from "./plugin-catalog-helpers";
import { PluginViewHeader } from "./plugin-view-header";
import type { PluginKind, PluginPackage } from "./plugin-types";
import { SegmentedRow } from "./segmented-row";
import { SliderRow } from "./slider-row";
import { SummaryRow } from "./summary-row";
import { SwitchRow } from "./switch-row";
import { useSettingsText } from "./settings-language";

const keySoundModes: readonly { value: KeySoundMode; label: string }[] = [
  { value: "keys", label: "按键音效" },
  { value: "melody", label: "按键旋律" },
];

const englishEffectLabels: Record<PluginPreferences["effect_style"], string> = {
  off: "Off",
  flash: "Flash",
  sparks: "Sparks",
  power_mode: "Power Mode",
};

export interface PluginSoundEffectsViewProps {
  packages: readonly PluginPackage[];
  /** A catalog has been read from a pack store, so a selection it does not list is missing rather than merely unlisted. */
  listed: boolean;
  /** The host has a pack store, so other packs can be opened from 我的插件; without one only the built-in packs are played and nothing is listed to switch to. */
  hasClient: boolean;
  preferences: PluginPreferences;
  keySound: boolean;
  music: boolean;
  typingEffects: boolean;
  effectStyles: boolean;
  effectPacks: boolean;
  /** 宿主把每种样式都画成候选卡片闪一下，越强的样式闪得越亮，不画火花（HarmonyOS）。 */
  effectFlashOnly?: boolean;
  /** 宿主按 `plugins.effect_intensity` 画效果，所以给出「效果强度」；固定强度的宿主（macOS、Windows、鸿蒙，`HostCapabilities.fixed_effect_intensity`）不给。 */
  effectIntensity?: boolean;
  /** 打字统计是否打开（`typing-statistics.json` 的 `enabled`）。成就按打字统计计数，关着时「成就音效」不能打开；不知道时（还没读到，或宿主没有打字统计）按打开处理。 */
  statisticsEnabled?: boolean;
  onChange: (preferences: PluginPreferences) => void;
  onBack: () => void;
}

/** 声音与效果页包含各类开关、模式和音量。当前使用的包由插件详情选择，这里只显示名称。 */
export function PluginSoundEffectsView({
  packages,
  listed,
  hasClient,
  preferences,
  keySound,
  music,
  typingEffects,
  effectStyles,
  effectPacks,
  effectFlashOnly = false,
  effectIntensity = true,
  statisticsEnabled,
  onChange,
  onBack,
}: PluginSoundEffectsViewProps) {
  const text = useSettingsText();
  const { key_sound, commit_sound, melody, achievements } = preferences;
  // A selected pack replaces the style and intensity, so those two controls only describe what is drawn while no pack is selected.
  const effectPackSelected = effectPacks && preferences.effect_pack !== "";
  const selectedName = (kind: PluginKind, id: string, none: string, soundUse?: SoundUse) => {
    if (!id) return none;
    const pack = selectedPack(packages, kind, id, soundUse);
    if (pack) return pack.builtin ? text(packLabel(pack), `${pack.name} (built-in)`) : pack.name;
    // A host with no pack store lists nothing, so the selection is shown as it is rather than as missing.
    if (!listed) return id;
    // A sound pack installed in the other mode cannot be played the way it is selected.
    return packages.some((item) => item.kind === kind && item.id === id)
      ? text(`${id}（不可用）`, `${id} (unavailable)`)
      : text(`${id}（未找到）`, `${id} (not found)`);
  };
  const choose = hasClient
    ? text("在「我的插件」里打开一个包即可更换。", "Open a pack in My plugins to switch.")
    : text("这台设备只能使用内置的包。", "This device uses built-in packs only.");
  const soundOptions = keySoundModes.map(({ value, label }) => ({
    value,
    label: text(label, value === "keys" ? "Key sounds" : "Typing melody"),
  }));
  const effectOptions = effectStyleOptions.map(({ value, label }) => ({
    value,
    label: text(label, englishEffectLabels[value]),
  }));
  // 宿主只在开关打开并且选了音乐包时播放；还没选包时，打开开关顺手选一个随带的音乐包，而不是打开一个听不到声音的开关。一个音乐包都没有时开关不能打开。
  const musicPack = preferences.music.pack || musicPackToSelect(packages, listed);
  // 成就按打字统计计数，统计关着时打开它什么也不会响。已经打开的仍然可以关掉，不把用户锁在一个改不回来的状态里。
  const achievementsBlocked = statisticsEnabled === false && !achievements.enabled;
  // 升档音由 host-api 在连击升档时从音效包播放，不画任何样式的宿主（Linux）也会响，所以只看宿主有没有打字效果（连击计数）。
  const tierSound = typingEffects;
  return (
    <>
      <PluginViewHeader title={text("声音与效果", "Sound & effects")} onBack={onBack} />
      {keySound && (
        <GroupList title={text("按键音效", "Key sounds")}>
          <SwitchRow
            title={text("按键音", "Key sound")}
            description={text(
              "打字时按键发声。密码等安全输入框中不发声。",
              "Play sounds while typing. Secure fields such as passwords stay silent.",
            )}
            checked={key_sound.enabled}
            onChange={(enabled) =>
              onChange({ ...preferences, key_sound: { ...key_sound, enabled } })
            }
          />
          <SegmentedRow
            title={text("发声方式", "Sound mode")}
            description={text(
              "按键音效按普通键、空格、回车和退格各自发声；按键旋律每按一键弹出旋律的下一个音，停顿 3 秒后从头开始。",
              "Key sounds use separate sounds for regular keys, Space, Enter, and Backspace. Typing melody plays one note per keystroke and restarts after a 3-second pause.",
            )}
            options={soundOptions}
            value={key_sound.mode}
            disabled={!key_sound.enabled}
            onChange={(mode) => onChange({ ...preferences, key_sound: { ...key_sound, mode } })}
          />
          <SummaryRow
            title={text("音效包", "Sound pack")}
            description={text(
              `按键、上屏和成就音效都取自这个音效包。${choose}`,
              `This pack provides key, commit, and badge sounds. ${choose}`,
            )}
          >
            {selectedName("sound", key_sound.pack, key_sound.pack, "keys")}
          </SummaryRow>
          <SummaryRow
            title={text("旋律", "Melody")}
            description={choose}
            hidden={key_sound.mode !== "melody"}
          >
            {selectedName("sound", melody.pack, melody.pack, "sequence")}
          </SummaryRow>
          <SliderRow
            title={text("音效音量", "Sound volume")}
            description={text(
              "按键音、旋律、上屏音和成就音效共用。",
              "Shared by key sounds, typing melodies, commit sounds, and badge sounds.",
            )}
            value={key_sound.volume}
            valueText={`${key_sound.volume}%`}
            onChange={(volume) => onChange({ ...preferences, key_sound: { ...key_sound, volume } })}
          />
          <SwitchRow
            title={text("上屏音", "Commit sound")}
            description={text(
              "文字上屏时播放音效包的上屏音，与按键音各自开关。",
              "Play the pack’s commit sound when text is entered. Key sounds have a separate switch.",
            )}
            checked={commit_sound.enabled}
            onChange={(enabled) => onChange({ ...preferences, commit_sound: { enabled } })}
          />
          {/* 成就音效和升档音都是默认关闭的小玩法，收进「更多音效」，主列表只留常用的几项。 */}
          <MoreOptions title={text("更多音效", "More sounds")}>
            <SwitchRow
              title={text("成就音效", "Badge sounds")}
              description={
                achievementsBlocked
                  ? text(
                      "上屏字数累计达到 100、1000、1 万等里程碑时播放一段短音。按打字统计计数，请先在「打字统计」页打开记录。",
                      "Play a short sound at milestones such as 100, 1,000, and 10,000 characters. Enable recording in Typing Stats first.",
                    )
                  : text(
                      "上屏字数累计达到 100、1000、1 万等里程碑时播放一段短音。按打字统计计数，需要打开打字统计。",
                      "Play a short sound at milestones such as 100, 1,000, and 10,000 characters. Requires typing statistics.",
                    )
              }
              checked={achievements.enabled}
              disabled={achievementsBlocked}
              onChange={(enabled) => onChange({ ...preferences, achievements: { enabled } })}
            />
            {tierSound && (
              <SwitchRow
                title={text("升档音", "Combo milestone sound")}
                description={text(
                  "连击达到 10、25、50、100 时播放音效包的上屏音，每升一档音调更高，音量随音效音量。需要打开「打字效果」里的连击计数。",
                  "Play the pack’s commit sound at 10, 25, 50, and 100 hits, with a higher pitch at each milestone. Uses the sound volume and requires the combo counter under Typing Effects.",
                )}
                checked={preferences.combo_tier_sound}
                disabled={!preferences.combo_counter}
                onChange={(combo_tier_sound) => onChange({ ...preferences, combo_tier_sound })}
              />
            )}
          </MoreOptions>
        </GroupList>
      )}
      {typingEffects && (
        <GroupList title={text("打字效果", "Typing effects")}>
          {effectStyles && (
            <>
              {effectPacks && (
                <SummaryRow
                  title={text("特效包", "Effect pack")}
                  description={
                    effectPackSelected
                      ? text(
                          "特效包决定样式、强度、颜色和时长，下面的样式和强度不再生效。",
                          "The effect pack sets the style, intensity, colors, and duration, overriding the style and intensity below.",
                        )
                      : choose
                  }
                >
                  {selectedName("effect", preferences.effect_pack, text("不使用", "None"))}
                </SummaryRow>
              )}
              <SegmentedRow
                title={text("效果样式", "Effect style")}
                description={
                  effectFlashOnly
                    ? text(
                        "这台设备上各样式都只让候选栏闪一下，不迸出火花：闪光最淡，火花更亮，Power Mode 最亮，连击升档时再亮一些。",
                        "On this device the candidate bar flashes. Flash is dimmest, Sparks is brighter, and Power Mode is brightest. Combo milestones make the flash brighter.",
                      )
                    : text(
                        "闪光：按键时候选栏闪一下；火花：按键和上屏时迸出火花；Power Mode：火花随连击变大。",
                        "Flash lights the candidate bar on keystrokes. Sparks appear on keystrokes and text commits. Power Mode grows the sparks with the combo count.",
                      )
                }
                options={effectOptions}
                value={preferences.effect_style}
                disabled={effectPackSelected}
                onChange={(effect_style) => onChange({ ...preferences, effect_style })}
              />
              {effectIntensity && (
                <SliderRow
                  title={text("效果强度", "Effect intensity")}
                  description={text("效果的大小和持续时间。", "Size and duration of the effects.")}
                  value={preferences.effect_intensity}
                  valueText={`${preferences.effect_intensity}%`}
                  disabled={effectPackSelected || preferences.effect_style === "off"}
                  onChange={(effect_intensity) => onChange({ ...preferences, effect_intensity })}
                />
              )}
            </>
          )}
          <SwitchRow
            title={text("连击计数", "Combo counter")}
            description={text(
              "连续打字时在候选栏显示连击数，停顿 3 秒或按退格后重新计数。自动重复的按键不计数。",
              "Show a combo count in the candidate bar that resets after a 3-second pause or Backspace. Automatic key repeats are excluded.",
            )}
            checked={preferences.combo_counter}
            onChange={(combo_counter) => onChange({ ...preferences, combo_counter })}
          />
        </GroupList>
      )}
      {music && (
        <GroupList title={text("背景音乐", "Background music")}>
          <SwitchRow
            title={text("背景音乐", "Background music")}
            description={text(
              "默认关闭。只在输入法处于活动状态时播放，切换到其他输入法时暂停。",
              "Plays while this input method is active and pauses when you switch away. Off by default.",
            )}
            checked={preferences.music.enabled}
            disabled={!preferences.music.enabled && !musicPack}
            onChange={(enabled) =>
              onChange({
                ...preferences,
                music: {
                  ...preferences.music,
                  enabled,
                  pack: enabled ? musicPack : preferences.music.pack,
                },
              })
            }
          />
          <SummaryRow
            title={text("音乐包", "Music pack")}
            description={
              listed && !packages.some((pack) => pack.kind === "music")
                ? text("还没有导入音乐包。", "No music packs imported yet.")
                : choose
            }
          >
            {selectedName("music", preferences.music.pack, text("未选择", "None selected"))}
          </SummaryRow>
          <SliderRow
            title={text("音乐音量", "Music volume")}
            value={preferences.music.volume}
            valueText={`${preferences.music.volume}%`}
            onChange={(volume) =>
              onChange({ ...preferences, music: { ...preferences.music, volume } })
            }
          />
        </GroupList>
      )}
    </>
  );
}
