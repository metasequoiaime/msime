import { SettingsGroupNote } from "./settings-group-note";
import { SettingsManagerNote } from "./settings-manager-note";
import { SettingsManagerActions } from "./settings-manager-actions";
import { GroupList, Row } from "../core/platform-controls";
import * as settings from "./settings-style";
import { SettingsEmptyMessage } from "./settings-empty-message";
import { SettingsManagerBlock } from "./settings-manager-block";
import {
  MAX_COMMAND_TABLES,
  MAX_PHRASE_TABLES,
  orderedPluginKeys,
  pluginKey,
  type PluginPreferences,
} from "./plugin-preferences";
import {
  kindOrder,
  missingReason,
  missingSelectionUses,
  missingTitle,
  packKindLabel,
  packMarker,
  pluginKindTitle,
  touchLocalModeEntry,
  type MissingSelection,
  type PluginTableModes,
} from "./plugin-catalog-helpers";
import type {
  PluginCatalogResult,
  PluginKind,
  PluginPackage,
  ScriptGrantsResult,
  TouchPluginRules,
} from "./plugin-types";
import { ActionButton } from "./action-button";
import { scriptMarker } from "./plugin-script-model";
import { PluginNavRow } from "./plugin-nav-row";
import { PluginListRow } from "./plugin-list-row";
import { PluginLibraryView, type PluginLibraryFilter } from "./plugin-library-view";
import { CREATE_DESCRIPTION } from "./plugin-editor-model";
import { useSettingsText } from "./settings-language";

/** 「脚本插件（实验）」分组要的东西：宿主运行脚本插件时才有。 */
export type PluginListScripts = {
  packages: readonly PluginPackage[];
  /** 还没读到时为 null，行尾按未授权标记。 */
  grants: ScriptGrantsResult | null;
  /** 宿主会运行的插件 id，按执行顺序。 */
  running: readonly string[];
  /** 同一用户下的程序能伪造授权的残余风险说明（`scriptResidualRisk`），不认识的平台为 null。 */
  risk: string | null;
};

export interface PluginListViewProps {
  /** macOS 插件库的临时筛选由父级保留，返回详情时仍能恢复焦点。 */
  library?: { filter: PluginLibraryFilter; onFilter: (filter: PluginLibraryFilter) => void };
  /** Absent on a host with no pack store: nothing is listed or imported, but the 声音与效果 entry still opens. */
  hasClient: boolean;
  catalog: PluginCatalogResult;
  /** 触屏插件页不列出的已安装包（这台设备用不上的类型和按键旋律），列表末尾只说有几个。 */
  unlisted?: readonly PluginPackage[];
  /** 触屏设置的插件页（`HostCapabilities.touch_plugin_packs`）：按键音效包按触屏「按键音」开关标记，指令表的说明按触屏键盘的入口写，导入只收 .zip。 */
  touch?: TouchPluginRules;
  /** Where the first read of the catalog stands. Until it has loaded, an empty catalog says nothing about what is installed, so no empty note is shown. */
  catalogState: "loading" | "loaded" | "failed";
  missing: readonly MissingSelection[];
  /** The pack kinds the host acts on; a pack of another kind is listed but never marked as in use. */
  kinds: ReadonlySet<PluginKind>;
  preferences: PluginPreferences;
  /** K 模式、/ 指令是否打开，以及当前方案能否打开它们（`schemeOpens`）：方案打不开时已启用的短语表、指令表先标「当前方案打不开」，开关关着时标未开，否则标排位。 */
  modes: PluginTableModes;
  triggers: boolean;
  /** Whether the 声音与效果 entry has anything to open. */
  soundEffects: boolean;
  soundEffectsDescription: string;
  mentionsEditable: boolean;
  mentionsDescription: string;
  working: boolean;
  notice: string;
  onImport: (source: "folder" | "archive") => void;
  /** 打开设置页插件编辑器新建一个包；宿主没有编辑器时为空，不显示「新建插件」。 */
  onCreate?: () => void;
  onOpen: (target: "sound-effects" | "mentions") => void;
  onOpenPack: (kind: PluginKind, id: string) => void;
  onOpenMissing: (kind: PluginKind, id: string) => void;
  /** 直接切换列表中有明确启用语义的插件。 */
  onTogglePack?: (pack: PluginPackage, enabled: boolean) => void;
  /** 只改变设置页展示顺序，不改变插件运行顺序。 */
  onReorderPlugin?: (source: string, target: string) => void;
  /** 宿主运行脚本插件时的「脚本插件（实验）」分组；不运行时为 null，脚本包和它们的问题行都不列出。 */
  scripts?: PluginListScripts | null;
}

/** 我的插件：macOS 使用可筛选的卡片库，其他宿主保留按类型分组的导航列表。 */
export function PluginListView(props: PluginListViewProps) {
  if (props.library) return <PluginLibraryView {...props} library={props.library} />;
  return <GroupedPluginListView {...props} />;
}

/** 指令表、短语表各自已启用的 id，按启用顺序。 */
function enabledTables(
  kind: "command_table" | "phrase_table",
  preferences: PluginPreferences,
): readonly string[] {
  return kind === "command_table" ? preferences.command_tables : preferences.phrase_tables;
}

function GroupedPluginListView({
  hasClient,
  catalog,
  unlisted = [],
  touch,
  catalogState,
  missing,
  kinds,
  preferences,
  modes,
  triggers,
  soundEffects,
  soundEffectsDescription,
  mentionsEditable,
  mentionsDescription,
  working,
  notice,
  onImport,
  onCreate,
  onOpen,
  onOpenPack,
  onOpenMissing,
  onTogglePack,
  onReorderPlugin,
  scripts = null,
}: PluginListViewProps) {
  const text = useSettingsText();
  // 组内按保存的展示顺序排；没提到的包保持目录里的先后（`orderedPluginKeys`）。
  const position = new Map(
    orderedPluginKeys(catalog.packages, preferences.plugin_order).map((key, index) => [key, index]),
  );
  const rank = (pack: PluginPackage) => position.get(pluginKey(pack.kind, pack.id)) ?? 0;
  const groups = kindOrder.flatMap((kind) => {
    const packs = catalog.packages
      .filter((pack) => pack.kind === kind)
      .sort((left, right) => rank(left) - rank(right));
    const gone = missing.filter((entry) => entry.kind === kind);
    // The command-table group carries the notes about the / mode, so it stays while the host routes it even when empty.
    const shown = packs.length > 0 || gone.length > 0 || (kind === "command_table" && triggers);
    return shown ? [{ kind, packs, gone }] : [];
  });
  const scriptPacks = scripts?.packages ?? [];
  // 宿主不运行脚本插件时，脚本文件夹的问题行也不列出：那里根本用不上它们。
  const issues = scripts
    ? catalog.issues
    : catalog.issues.filter((issue) => issue.kind !== "script");
  // 不列出的包按类型说一句，例如「特效包、音效包·旋律」。
  const unlistedKinds = [...new Set(unlisted.map((pack) => packKindLabel(pack, text)))].join(
    text("、", ", "),
  );
  const loadFailure = text("无法载入的插件", "Plugins that could not load");
  return (
    <>
      {(soundEffects || mentionsEditable) && (
        <GroupList>
          {soundEffects && (
            <PluginNavRow
              title={text("声音与效果", "Sound & effects")}
              description={soundEffectsDescription}
              rowKey="sound-effects"
              onOpen={() => onOpen("sound-effects")}
            />
          )}
          {mentionsEditable && (
            <PluginNavRow
              title={text("@ 名单", "Mention list")}
              description={mentionsDescription}
              rowKey="mentions"
              onOpen={() => onOpen("mentions")}
            />
          )}
        </GroupList>
      )}
      <div className={settings.subViewStack} aria-label={text("已安装的插件", "Installed plugins")}>
        {hasClient && catalogState === "loading" && (
          <SettingsEmptyMessage role="status">
            {text("正在读取插件…", "Loading plugins…")}
          </SettingsEmptyMessage>
        )}
        {hasClient && catalogState === "failed" && (
          <SettingsEmptyMessage>
            {text(
              "插件列表没有读取成功，重新打开这个页面会再试一次。",
              "Could not load the plugin list. Reopen this page to try again.",
            )}
          </SettingsEmptyMessage>
        )}
        {hasClient &&
          catalogState === "loaded" &&
          groups.length === 0 &&
          scriptPacks.length === 0 && (
            <SettingsEmptyMessage>{text("没有插件", "No plugins installed")}</SettingsEmptyMessage>
          )}
        {groups.map(({ kind, packs, gone }) => (
          // 排序把手只在同一组里找落点，这一层标出组的范围，不参与布局。
          <div key={kind} className="contents" data-plugin-order-group={kind}>
            <GroupList title={pluginKindTitle(kind, text)}>
              {kind === "command_table" && triggers && (
                <SettingsGroupNote>
                  {text(
                    touch
                      ? `在「输入 → 快捷模式」打开 / 指令后，${touchLocalModeEntry("指令")}再输入指令字母即可使用。`
                      : "在「输入 → 快捷模式」打开 / 指令后，按 / 再输入指令字母即可使用。",
                    touch
                      ? "Enable / commands under Input → Quick Modes. In the keyboard’s function panel, choose Commands under Local Input and type the command letters. "
                      : "Enable / commands under Input → Quick Modes, then press / and type the command letters. ",
                  )}
                  {text(
                    `启用的指令表按启用顺序排列，同一指令以靠前的表为准；最多启用 ${MAX_COMMAND_TABLES} 个。`,
                    `Enable up to ${MAX_COMMAND_TABLES} tables. For duplicate commands, the first enabled table takes priority.`,
                  )}
                </SettingsGroupNote>
              )}
              {kind === "command_table" &&
                triggers &&
                packs.length === 0 &&
                gone.length === 0 &&
                (!hasClient || catalogState === "loaded") && (
                  <SettingsGroupNote inline>
                    {hasClient
                      ? text("还没有导入指令表。", "No command tables imported yet.")
                      : text(
                          "这台设备还不能导入指令表，内置的 rq、sj、xq 指令照常可用。",
                          "This device supports the built-in rq, sj, and xq commands; importing tables is unavailable.",
                        )}
                  </SettingsGroupNote>
                )}
              {packs.map((pack, index) => (
                <PluginListRow
                  key={pack.id}
                  toggle={
                    onTogglePack && (pack.kind === "command_table" || pack.kind === "phrase_table")
                      ? {
                          enabled: enabledTables(pack.kind, preferences).includes(pack.id),
                          disabled:
                            !enabledTables(pack.kind, preferences).includes(pack.id) &&
                            enabledTables(pack.kind, preferences).length >=
                              (pack.kind === "command_table"
                                ? MAX_COMMAND_TABLES
                                : MAX_PHRASE_TABLES),
                          onChange: (enabled) => onTogglePack(pack, enabled),
                        }
                      : undefined
                  }
                  reorder={
                    onReorderPlugin && packs.length > 1
                      ? {
                          key: pluginKey(pack.kind, pack.id),
                          previous: index > 0 ? pluginKey(kind, packs[index - 1].id) : undefined,
                          next:
                            index < packs.length - 1
                              ? pluginKey(kind, packs[index + 1].id)
                              : undefined,
                          onMove: onReorderPlugin,
                        }
                      : undefined
                  }
                  title={pack.name}
                  // 内置插件的版本和作者都一样，所以这一行只留能把它们区分开的内容；详情页仍然显示全部信息。
                  description={
                    [
                      pack.builtin ? null : pack.version,
                      pack.kind === "sound" && pack.mode === "sequence"
                        ? text("按键旋律", "Typing melody")
                        : null,
                      !pack.builtin && pack.author
                        ? text(`作者 ${pack.author}`, `By ${pack.author}`)
                        : null,
                    ]
                      .filter(Boolean)
                      .join(" · ") || undefined
                  }
                  marker={packMarker(pack, preferences, kinds, modes, touch, text)}
                  rowKey={`pack/${pack.kind}/${pack.id}`}
                  onOpen={() => onOpenPack(pack.kind, pack.id)}
                />
              ))}
              {gone.map((entry) => (
                <PluginNavRow
                  key={`missing/${entry.id}`}
                  title={missingTitle(entry, text)}
                  description={`${missingSelectionUses(entry, text)}${text("，", ": ")}${missingReason(entry, text)}`}
                  rowKey={`missing/${entry.kind}/${entry.id}`}
                  onOpen={() => onOpenMissing(entry.kind, entry.id)}
                />
              ))}
            </GroupList>
          </div>
        ))}
        {scripts && scriptPacks.length > 0 && (
          <GroupList title="脚本插件（实验）">
            <SettingsGroupNote>
              脚本插件会在输入法里运行第三方代码，只做你在授权时允许的事；导入后默认不运行，打开它的详情授权后才启用。
            </SettingsGroupNote>
            {scripts.risk && <SettingsGroupNote inline>{scripts.risk}</SettingsGroupNote>}
            {scriptPacks.map((pack) => (
              <PluginNavRow
                key={pack.id}
                title={pack.name}
                description={
                  [pack.version, pack.author ? `作者 ${pack.author}` : null]
                    .filter(Boolean)
                    .join(" · ") || undefined
                }
                marker={scriptMarker(pack, scripts.grants, scripts.running)}
                rowKey={`pack/script/${pack.id}`}
                onOpen={() => onOpenPack("script", pack.id)}
              />
            ))}
          </GroupList>
        )}
        {unlisted.length > 0 && (
          <SettingsEmptyMessage>
            {text(
              `另有 ${unlisted.length} 个已安装的插件（${unlistedKinds}）在这台设备上用不到，没有列出。`,
              `${unlisted.length} other installed ${unlisted.length === 1 ? "plugin is" : "plugins are"} unavailable on this device (${unlistedKinds}).`,
            )}
          </SettingsEmptyMessage>
        )}
      </div>
      {hasClient && onCreate && (
        <GroupList title={text("制作插件", "Create plugins")}>
          <Row
            title={text("自己制作", "Make your own")}
            description={text(
              CREATE_DESCRIPTION,
              "Create plugins from phrases, commands, symbols, or vocabulary. You can publish them to the community.",
            )}
          >
            <SettingsManagerActions as="span" className="shrink-0">
              <ActionButton
                action={onCreate}
                disabled={working}
                label={text("新建插件", "New plugin")}
              />
            </SettingsManagerActions>
          </Row>
        </GroupList>
      )}
      {hasClient && (
        <GroupList title={text("导入插件", "Import plugins")}>
          <Row
            title={text("从文件导入", "Import from file")}
            description={
              scripts
                ? "数据插件只含音频、指令模板等数据；脚本插件（实验）带可执行代码，导入后要经授权才会运行。每个包须声明许可证"
                : touch
                  ? text(
                      "选一个插件的 .zip 压缩包。只含音频、指令模板等数据，不含可执行内容，每个包须声明许可证",
                      "Choose a plugin ZIP file containing data such as audio or command templates. Each package must declare a license.",
                    )
                  : text(
                      "只含音频、指令模板等数据，不含可执行内容，每个包须声明许可证",
                      "Packages may contain data such as audio and command templates. Each package must declare a license.",
                    )
            }
          >
            <SettingsManagerActions as="span" className="shrink-0">
              {/* 手机和平板的系统文件选择器不能选文件夹，触屏插件页只收 .zip。 */}
              {!touch && (
                <ActionButton
                  action={() => onImport("folder")}
                  disabled={working}
                  label={text("导入文件夹", "Import folder")}
                />
              )}
              <ActionButton
                action={() => onImport("archive")}
                disabled={working}
                label={text("导入 .zip", "Import ZIP")}
              />
            </SettingsManagerActions>
          </Row>
          {notice && <SettingsGroupNote role="status">{notice}</SettingsGroupNote>}
        </GroupList>
      )}
      {issues.length > 0 && (
        <GroupList title={loadFailure}>
          <SettingsManagerBlock role="list" aria-label={loadFailure}>
            {issues.map((issue) => (
              <SettingsManagerNote role="listitem" key={`${issue.kind}/${issue.folder}`}>
                {text(
                  `${pluginKindTitle(issue.kind, text)} ${issue.folder || "目录"} 无法载入：${issue.reason}`,
                  `Could not load ${issue.folder || "folder"} (${pluginKindTitle(issue.kind, text)}): ${issue.reason}`,
                )}
              </SettingsManagerNote>
            ))}
          </SettingsManagerBlock>
        </GroupList>
      )}
    </>
  );
}
