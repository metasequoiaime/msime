import { useEffect, useRef, useState } from "react";
import type { InputScheme } from "../core/input-scheme";
import type { ConfirmRequest } from "../core/confirm";
import { useAsyncActionRunner } from "../core/use-async-action";
import {
  orderedPluginKeys,
  withoutRemovedPack,
  type PluginPreferences,
} from "./plugin-preferences";
import {
  missingSelections,
  packKindLabel,
  soundPackUse,
  touchPluginKinds,
  pluginErrorCode,
  pluginErrorMessage,
  schemeOpensTableModes,
} from "./plugin-catalog-helpers";
import type {
  AuthoredPack,
  MentionEntry,
  PluginCatalogResult,
  PluginClient,
  PluginKind,
  PluginPackage,
  ScriptCapability,
  ScriptGrantsResult,
  TouchPluginRules,
} from "./plugin-types";
import type { PluginLibraryFilter } from "./plugin-library-view";
import { runningScriptIds } from "./plugin-script-model";
import { mentionListIssue } from "./plugin-mentions-view";
import { useAsyncGeneration } from "./use-async-generation";
import { usePluginNavigation } from "./use-plugin-navigation";
import { useSettingsText } from "./settings-language";

interface PluginsSectionOptions {
  client?: PluginClient;
  preferences: PluginPreferences;
  keySound: boolean;
  music: boolean;
  triggers: boolean;
  typingEffects: boolean;
  effectStyles: boolean;
  effectPacks: boolean;
  mentionMode: boolean;
  scheme?: InputScheme;
  helpcode: boolean;
  /** 触屏插件页才读：单词本和符号集装上就生效，宿主接了它们才列出。 */
  wordbookPacks?: boolean;
  symbolSetPacks?: boolean;
  scriptPlugins: boolean;
  touch?: TouchPluginRules;
  active: boolean;
  onChange: (preferences: PluginPreferences) => void;
  onError: (message: string) => void;
  confirm: (request: ConfirmRequest) => Promise<boolean>;
}

/** 管理插件目录、筛选、授权和名单操作，所有异步结果受当前宿主代次约束。 */
export function usePluginsSection({
  client,
  preferences,
  keySound,
  music,
  triggers,
  typingEffects,
  effectStyles,
  effectPacks,
  mentionMode,
  scheme,
  helpcode,
  wordbookPacks = false,
  symbolSetPacks = false,
  scriptPlugins,
  touch,
  active,
  onChange,
  onError,
  confirm,
}: PluginsSectionOptions) {
  const [catalog, setCatalog] = useState<PluginCatalogResult>({ packages: [], issues: [] });
  const text = useSettingsText();
  // 首次读取完成前，空目录不能说明插件缺失。
  const [catalogState, setCatalogState] = useState<"loading" | "loaded" | "failed">("loading");
  const [notice, setNotice] = useState("");
  const [libraryFilter, setLibraryFilter] = useState<PluginLibraryFilter>({
    kind: "all",
    query: "",
  });
  const [mentions, setMentions] = useState<MentionEntry[]>([]);
  const [savedMentions, setSavedMentions] = useState<MentionEntry[]>([]);
  const [scriptGrants, setScriptGrants] = useState<ScriptGrantsResult | null>(null);
  const mentionsEditable = triggers && Boolean(client);
  // 宿主提供编辑器的读写时，列表有「新建插件」，用户包的详情有「编辑」。
  const authoring = Boolean(client?.loadAuthoredPack && client?.saveAuthoredPack);
  // 刚在编辑器里保存的包：它的详情页顶上说明还差哪一步才能用上。
  const [justSaved, setJustSaved] = useState<{ kind: PluginKind; id: string } | null>(null);
  // 只有运行脚本插件的桌面宿主有授权方法。
  const scriptsShown = scriptPlugins && Boolean(client?.scriptGrants);
  // 方案不支持 K、/ 和 @ 时，列表优先说明方案限制。
  const schemeOpens = scheme ? schemeOpensTableModes(scheme) : true;
  const mentionModeGap = !schemeOpens
    ? text("；当前方案打不开 @ 模式", " · The input scheme does not support @ mode")
    : mentionMode
      ? ""
      : text("；@ 模式未开", " · @ mode is off");
  const clientGeneration = useAsyncGeneration(active, client, mentionsEditable, scriptsShown);
  const { busy: working, run: runAsyncPluginAction } = useAsyncActionRunner(
    onError,
    setNotice,
    active,
    client,
    mentionsEditable,
    scriptsShown,
  );
  // 页面隐藏时仍挂载，重访读取不能覆盖未保存的名单编辑。
  const mentionsDirtyRef = useRef(false);

  useEffect(() => {
    if (!client) {
      setCatalog({ packages: [], issues: [] });
      setCatalogState("loading");
      setScriptGrants(null);
      return;
    }
    if (!active) return;
    const generation = clientGeneration.current;
    // 首次失败后重读显示加载中；已经成功列出的目录在重读期间保留。
    setCatalogState((state) => (state === "loaded" ? state : "loading"));
    void client
      .catalog()
      .then((next) => {
        if (generation !== clientGeneration.current) return;
        setCatalog(next);
        setCatalogState("loaded");
      })
      .catch((error: unknown) => {
        if (generation !== clientGeneration.current) return;
        setCatalogState((state) => (state === "loaded" ? state : "failed"));
        onError(
          pluginErrorMessage(
            error,
            text("无法读取插件列表，请重试。", "Could not load the plugin list. Try again."),
            text,
          ),
        );
      });
    if (scriptsShown) {
      void client.scriptGrants!()
        .then((next) => {
          if (generation === clientGeneration.current) setScriptGrants(next);
        })
        .catch((error: unknown) => {
          if (generation === clientGeneration.current)
            onError(pluginErrorMessage(error, "无法读取脚本插件的授权，请重试。"));
        });
    }
    if (mentionsEditable) {
      void client
        .loadMentions()
        .then((next) => {
          if (generation !== clientGeneration.current) return;
          if (!mentionsDirtyRef.current) setMentions(next);
          setSavedMentions(next);
        })
        .catch((error: unknown) => {
          if (generation === clientGeneration.current)
            onError(
              pluginErrorMessage(
                error,
                text("无法读取 @ 名单，请重试。", "Could not read the mention list. Try again."),
                text,
              ),
            );
        });
    }
    // 只在重访或宿主能力变化时读取，普通重渲染及 `onError` 身份变化不触发重读。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active, client, mentionsEditable, scriptsShown]);

  const navigation = usePluginNavigation(active, Boolean(touch));

  const { command_tables, phrase_tables } = preferences;
  const effectPacksDrawn = typingEffects && effectStyles && effectPacks;
  const packsListed = Boolean(client) && catalogState === "loaded";
  // 仅对宿主实际使用的包类型报告缺失和标记使用中。
  const actedKinds = new Set<PluginKind>([
    ...(keySound || touch ? (["sound"] as const) : []),
    ...(music ? (["music"] as const) : []),
    ...(triggers ? (["command_table", "phrase_table"] as const) : []),
    ...(effectPacksDrawn ? (["effect"] as const) : []),
    ...(helpcode ? (["helpcode"] as const) : []),
  ]);
  // 列出宿主使用但目录中已不存在的选择，供用户恢复默认。
  const missing = packsListed
    ? missingSelections(preferences, catalog.packages, actedKinds, !touch)
    : [];
  // 触屏插件页只列触屏键盘用得上的包（`touchPluginKinds`），音效包里只列按键包；其余的只在列表里说一句有几个。桌面照旧全列。
  const listedKinds = touch
    ? new Set<PluginKind>(touchPluginKinds({ triggers, helpcode, wordbookPacks, symbolSetPacks }))
    : null;
  const listed = (pack: PluginPackage) =>
    !listedKinds ||
    (listedKinds.has(pack.kind) && (pack.kind !== "sound" || soundPackUse(pack) === "keys"));
  const listedCatalog: PluginCatalogResult = listedKinds
    ? {
        packages: catalog.packages.filter(listed),
        issues: catalog.issues.filter((issue) => listedKinds.has(issue.kind)),
      }
    : catalog;
  const unlisted = listedKinds ? catalog.packages.filter((pack) => !listed(pack)) : [];

  // 导入或删除已经成功后，重读失败单独报告读取错误。
  const refresh = async () => {
    if (!client) return;
    const generation = clientGeneration.current;
    try {
      const next = await client.catalog();
      if (generation !== clientGeneration.current) return;
      setCatalog(next);
      setCatalogState("loaded");
      // 导入或删除脚本包时宿主在同一把锁里改了授权条目，一起重读。
      if (scriptsShown) {
        const grants = await client.scriptGrants!();
        if (generation === clientGeneration.current) setScriptGrants(grants);
      }
    } catch (error) {
      if (generation === clientGeneration.current)
        onError(
          pluginErrorMessage(
            error,
            text("无法读取插件列表，请重试。", "Could not load the plugin list. Try again."),
            text,
          ),
        );
    }
  };

  async function runPluginAction(
    operation: (isCurrent: () => boolean) => Promise<void>,
    fallback: string,
  ) {
    if (!client) return;
    await runAsyncPluginAction(operation, {
      formatError: (error) => pluginErrorMessage(error, fallback, text),
    });
  }

  const importPack = async (source: "folder" | "archive") => {
    await runPluginAction(
      async (isCurrent) => {
        const imported = await client!.importPack(source);
        if (!isCurrent()) return;
        if (imported) {
          setNotice(
            text(
              `已导入${packKindLabel(imported)}「${imported.name}」${imported.version}。`,
              `Imported ${imported.name} ${imported.version}.`,
            ),
          );
          await refresh();
        }
      },
      text("导入失败，请重试。", "Could not import the plugin. Try again."),
    );
  };

  const removePack = async (pack: PluginPackage) => {
    const confirmed = await confirm({
      title: text(`删除${packKindLabel(pack)}`, `Delete ${pack.name}`),
      message: text(
        `删除「${pack.name}」？包里的文件会从本机移除。`,
        `The files for ${pack.name} will be removed from this device.`,
      ),
      confirmLabel: text("删除", "Delete"),
      cancelLabel: text("取消", "Cancel"),
      danger: true,
    });
    if (!confirmed) return;
    await runPluginAction(
      async (isCurrent) => {
        await client!.remove(pack.kind, pack.id);
        if (!isCurrent()) return;
        onChange(withoutRemovedPack(preferences, pack.kind, pack.id));
        await refresh();
        if (!isCurrent()) return;
        // 原包已被删除，由导航按原入口类型恢复列表焦点。
        navigation.backToList();
      },
      text("删除失败，请重试。", "Could not delete the plugin. Try again."),
    );
  };

  // 编辑器里的保存：失败时抛出，由编辑器就地说明。成功后重读目录，打开这个包的详情。
  const saveAuthored = async (pack: AuthoredPack, replace: boolean) => {
    const generation = clientGeneration.current;
    const saved = await client!.saveAuthoredPack!(pack, replace);
    if (generation !== clientGeneration.current) return;
    setNotice(text(`已保存${packKindLabel(saved)}「${saved.name}」。`, `Saved “${saved.name}”.`));
    await refresh();
    if (generation !== clientGeneration.current) return;
    setJustSaved({ kind: saved.kind, id: saved.id });
    const savedView = { kind: "pack", packKind: saved.kind, id: saved.id } as const;
    const savedRow = `pack/${saved.kind}/${saved.id}`;
    // 编辑保存后退回原来那层详情；新建保存后由详情顶替编辑器那层，返回时回到列表。
    if (navigation.view.kind === "edit") {
      navigation.goBack(() => navigation.openView(savedView, savedRow));
    } else {
      navigation.openView(savedView, savedRow, true);
    }
  };

  const scriptPacks = scriptsShown ? catalog.packages.filter((pack) => pack.kind === "script") : [];
  const runningScripts = runningScriptIds(scriptGrants, scriptPacks);

  // 写授权：包在页面读到之后被换过（`plugin_script_changed`）时重读目录和授权，页面换成现在的内容哈希，再把错误抛给调用方说明。
  const writeScriptGrant = async (
    pack: PluginPackage,
    enabled: boolean,
    granted: ScriptCapability[],
  ) => {
    try {
      return await client!.setScriptGrant!(pack.id, pack.content_hash ?? "", enabled, granted);
    } catch (error) {
      if (pluginErrorCode(error) === "plugin_script_changed") await refresh();
      throw error;
    }
  };

  // 授权对话框里的确认：失败时抛出，由对话框说明原因（例如超出内存总账）。
  const grantScript = async (pack: PluginPackage, granted: ScriptCapability[]) => {
    const generation = clientGeneration.current;
    const next = await writeScriptGrant(pack, true, granted);
    if (generation === clientGeneration.current) setScriptGrants(next);
  };

  const revokeScript = async (pack: PluginPackage) => {
    await runPluginAction(async (isCurrent) => {
      const next = await writeScriptGrant(pack, false, []);
      if (isCurrent()) setScriptGrants(next);
    }, "停用失败，请重试。");
  };

  const moveScript = async (id: string, offset: -1 | 1) => {
    const position = runningScripts.indexOf(id);
    const target = position + offset;
    if (position < 0 || target < 0 || target >= runningScripts.length) return;
    const order = [...runningScripts];
    [order[position], order[target]] = [order[target], order[position]];
    await runPluginAction(async (isCurrent) => {
      const next = await client!.reorderScripts!(order);
      if (isCurrent()) setScriptGrants(next);
    }, "执行顺序没有保存，请重试。");
  };

  const setCommandTable = (id: string, enabled: boolean) =>
    onChange({
      ...preferences,
      command_tables: enabled
        ? [...command_tables.filter((table) => table !== id), id]
        : command_tables.filter((table) => table !== id),
    });

  const setPhraseTable = (id: string, enabled: boolean) =>
    onChange({
      ...preferences,
      phrase_tables: enabled
        ? [...phrase_tables.filter((table) => table !== id), id]
        : phrase_tables.filter((table) => table !== id),
    });

  const reorderPlugin = (source: string, target: string) => {
    if (source === target) return;
    const keys = orderedPluginKeys(catalog.packages, preferences.plugin_order);
    const from = keys.indexOf(source);
    const to = keys.indexOf(target);
    if (from < 0 || to < 0) return;
    const next = [...keys];
    const [item] = next.splice(from, 1);
    next.splice(to, 0, item);
    onChange({ ...preferences, plugin_order: next });
  };

  const mentionIssue = mentionListIssue(mentions, text);
  const mentionsDirty = JSON.stringify(mentions) !== JSON.stringify(savedMentions);
  mentionsDirtyRef.current = mentionsDirty;
  const saveMentions = async () => {
    if (mentionIssue) return;
    await runPluginAction(
      async (isCurrent) => {
        const trimmed = mentions.map((entry) => ({ ...entry, text: entry.text.trim() }));
        await client!.saveMentions(trimmed);
        if (!isCurrent()) return;
        setMentions(trimmed);
        setSavedMentions(trimmed);
      },
      text("名单未能保存，请重试。", "Could not save the mention list. Try again."),
    );
  };

  const soundEffectParts = [
    keySound ? text("按键音效", "key sounds") : null,
    typingEffects ? text("打字效果", "typing effects") : null,
    music ? text("背景音乐", "background music") : null,
  ].filter(Boolean);
  const soundEffects = soundEffectParts.length > 0;

  return {
    ...navigation,
    catalog,
    listedCatalog,
    unlisted,
    catalogState,
    notice,
    libraryFilter,
    setLibraryFilter,
    mentions,
    setMentions,
    mentionsEditable,
    mentionsDirty,
    mentionIssue,
    mentionsDescription: mentionsDirty
      ? text("有未保存的修改", "Unsaved changes")
      : text(
          `${savedMentions.length} 条，只保存在本机${mentionModeGap}`,
          `${savedMentions.length} ${savedMentions.length === 1 ? "entry" : "entries"}, stored on this device${mentionModeGap}`,
        ),
    working,
    authoring,
    justSaved,
    clearJustSaved: () => setJustSaved(null),
    saveAuthored,
    scriptsShown,
    scriptPacks,
    scriptGrants,
    runningScripts,
    schemeOpens,
    effectPacksDrawn,
    packsListed,
    actedKinds,
    missing,
    soundEffects,
    soundEffectsDescription: text(
      `${soundEffectParts.join("、")}的开关与音量`,
      `Controls and volume for ${soundEffectParts.join(", ")}`,
    ),
    importPack,
    removePack,
    grantScript,
    revokeScript,
    moveScript,
    setCommandTable,
    setPhraseTable,
    reorderPlugin,
    saveMentions,
  };
}
