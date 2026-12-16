import { AddDictionarySheet } from "../dictionary/add-dictionary-sheet";
import { DiscoverDictionaries } from "../dictionary/dictionary-discovery";
import { BuiltinDictionaryDetail, CollectionDetail } from "../dictionary/dictionary-details";
import { Badge, PlusGlyph } from "../dictionary/dictionary-detail-parts";
import { useState } from "react";
import { formatZhNumber } from "../core/format-number";
import { GroupList, NavRow } from "../core/platform-controls";
import { SettingsGroupNote } from "./settings-group-note";
import { useToast } from "../core/toast";
import { useLatestRef } from "../core/use-latest-ref";
import {
  binaryCollectionFormat,
  collectionImportSources,
  collectionSubtitle,
} from "../dictionary/dictionary-collections";
import { DictionaryNameDialog } from "../dictionary/dictionary-edit-dialogs";
import { exportPersonalPinyinDictionary } from "../dictionary/dictionary-export-action";
import { importDictionaryCollectionFile } from "../dictionary/dictionary-collection-import-action";
import { useMobileSettingsSubview } from "./use-mobile-settings-subview";
import { useSettingsForm } from "./settings-form-context";
import { useDictionaryCollectionsState } from "../dictionary/use-dictionary-collections-state";
import { SwitchRow } from "./switch-row";
import { useSettingsText, type SettingsText } from "./settings-language";

const BUILTIN = "builtin:pinyin";
/** 粤语词库：只有自己加的粤语词，不是命名词库，和拼音词库一样常开。 */
const BUILTIN_CANTONESE = "builtin:cantonese";

/**
 * HarmonyOS 手机的「词库」页，按 Android 的 `LexiconPage` 布局：「已安装」列出拼音词库、粤语词库和用户自己的词库，点进去启用、停用和编辑；「管理」里新建、导入、导出和刷新；「发现词库」是社区词库，「添加」后成为一个可以停用或删除的词库，末尾的「浏览更多词库」切到底部「社区」标签的「词库」分类；然后是学习开关和「更多」。
 *
 * 词库详情在本页内打开，推入一条历史记录，系统返回键和左上角的返回都回到列表。
 */
export function HarmonyPhoneDictionary() {
  const text = useSettingsText();
  const currentText = useLatestRef(text);
  const {
    client,
    draft,
    setDraft,
    openPanel,
    pageEntry,
    selectPage,
    communityGallery,
    openCommunityGallery,
  } = useSettingsForm();
  const collections = client.dictionaryCollections;
  const dictionary = client.dictionary;
  const exportDictionary = dictionary?.export
    ? (kind: "pinyin" | "cantonese") =>
        exportPersonalPinyinDictionary(dictionary, client.saveExport, kind, (chinese, translated) =>
          currentText.current(chinese, translated),
        )
    : undefined;
  // 粤语词库只给粤语方案用：宿主或本版本没有粤语方案时不列出，与方案选择的过滤一致。
  const cantoneseOffered =
    !client.host ||
    (client.host.input_schemes.includes("cantonese") &&
      (!client.host.edition || client.host.edition.input_schemes.includes("cantonese")));
  const toast = useToast();
  const {
    value: detail,
    open: openDictionaryDetail,
    close: closeDictionaryDetail,
  } = useMobileSettingsSubview<string>({
    mobile: true,
    stateKey: "dictionaryDetail",
    decode: (state, currentDetail) =>
      typeof state?.dictionaryDetail === "string" &&
      (currentDetail === null || state.dictionaryDetail === currentDetail)
        ? state.dictionaryDetail
        : null,
    encode: (id) => ({ page: "dictionary", dictionaryDetail: id }),
    isActiveState: (state) => Boolean(state?.dictionaryDetail),
  });
  const [creating, setCreating] = useState(false);
  const [addingDictionary, setAddingDictionary] = useState(false);
  const { view, loadFailure, builtinCount, cantoneseCount, busy, run, captureOwner } =
    useDictionaryCollectionsState({
      collections,
      dictionary,
      community: client.communityResources,
      galleryOpen: communityGallery?.category === "dictionary",
      onNotice: toast,
    });

  const openDetail = (id: string) => {
    openDictionaryDetail(id);
  };
  const closeDetail = () => {
    closeDictionaryDetail();
  };

  if (detail === BUILTIN && dictionary) {
    return (
      <BuiltinDictionaryDetail
        dictionary={dictionary}
        count={builtinCount}
        onExport={exportDictionary ? () => exportDictionary("pinyin") : undefined}
      />
    );
  }
  if (detail === BUILTIN_CANTONESE && dictionary) {
    return (
      <BuiltinDictionaryDetail
        kind="cantonese"
        dictionary={dictionary}
        count={cantoneseCount}
        onExport={exportDictionary ? () => exportDictionary("cantonese") : undefined}
      />
    );
  }
  const opened = detail ? view?.collections.find((item) => item.id === detail) : undefined;
  if (detail && opened && collections) {
    return (
      <CollectionDetail
        collection={opened}
        busy={busy}
        onEnabled={(enabled) =>
          void run(
            () => collections.setEnabled(opened.id, enabled),
            () =>
              enabled
                ? currentText.current("已启用", "Enabled")
                : currentText.current("已停用", "Disabled"),
          )
        }
        onAddWord={(word, code) =>
          run(
            () =>
              collections.addWords(opened.id, [
                { kind: "pinyin", key: code, value: word, weight: 10 },
              ]),
            () => currentText.current("已添加", "Entry added"),
          )
        }
        onDelete={async () => {
          const next = await run(
            () => collections.delete(opened.id),
            () => currentText.current(`已删除「${opened.name}」`, `Deleted “${opened.name}”`),
          );
          if (next) closeDetail();
        }}
      />
    );
  }

  // 细胞词库按字节导入，宿主不能传字节时不列它。
  const importSources = collectionImportSources(
    (view?.formats ?? []).filter(
      (format) => !binaryCollectionFormat(format) || Boolean(collections?.importBytes),
    ),
    text,
  );
  const learning = draft?.learning ?? true;
  const vocabulary = pageEntry("vocabulary");
  return (
    <>
      <div className="flex flex-col gap-2">
        <GroupList title={text("已安装", "Installed dictionaries")}>
          <SettingsGroupNote>
            {text(
              "点进词库可以启用、停用和编辑词条。已启用的词库会一起参与候选。",
              "Open a dictionary to manage it or add entries. Enabled dictionaries contribute to suggestions.",
            )}
          </SettingsGroupNote>
          {dictionary && (
            <NavRow
              variant="me"
              icon={<Badge>汉</Badge>}
              title={text("拼音词库", "Pinyin dictionary")}
              description={builtinDescription(builtinCount, text)}
              value={text("已启用", "Enabled")}
              onClick={() => openDetail(BUILTIN)}
            />
          )}
          {dictionary && cantoneseOffered && (
            <NavRow
              variant="me"
              icon={<Badge>粤</Badge>}
              title={text("粤语词库", "Cantonese dictionary")}
              description={
                cantoneseCount
                  ? text(
                      `${formatZhNumber(cantoneseCount)} 条自己的词`,
                      `Personal entries: ${formatZhNumber(cantoneseCount)}`,
                    )
                  : text("自己加的粤语词", "Personal Cantonese entries")
              }
              value={text("已启用", "Enabled")}
              onClick={() => openDetail(BUILTIN_CANTONESE)}
            />
          )}
          {view?.collections.map((item) => (
            <NavRow
              key={item.id}
              variant="me"
              icon={<Badge>{Array.from(item.name)[0] ?? "词"}</Badge>}
              title={item.name}
              description={collectionSubtitle(item, text)}
              value={item.enabled ? text("已启用", "Enabled") : text("已停用", "Disabled")}
              onClick={() => openDetail(item.id)}
            />
          ))}
          {collections && (
            <NavRow
              variant="me"
              icon={
                <Badge>
                  <PlusGlyph />
                </Badge>
              }
              title={text("添加词库", "Add dictionary")}
              description={text(
                "新建一个空词库，或从文件导入",
                "Create an empty dictionary or import a file",
              )}
              disabled={busy}
              onClick={() => setAddingDictionary(true)}
            />
          )}
        </GroupList>
        {/* 怎么用是解释，收进「已安装」组名旁的「?」；读取失败是错误，照旧画在原处。 */}
        {loadFailure && (
          <p className={footnote} role="alert">
            {loadFailure}
          </p>
        )}
      </div>
      {collections && client.communityResources && (
        <DiscoverDictionaries
          community={client.communityResources}
          view={view}
          busy={busy}
          onInstall={(item) => {
            let resource = item;
            return run(
              async (isCurrent) => {
                // 列表里的副本可能比服务器上的旧，词条取自重新读的详情，与社区页的「添加」相同。
                resource = await client.communityResources!.detail(item.id);
                if (!isCurrent()) return undefined;
                return collections.installCommunity(resource);
              },
              () =>
                currentText.current(
                  `已添加「${resource.name}」，可以在已安装里停用或删除`,
                  `Added “${resource.name}”. Manage it under Installed dictionaries.`,
                ),
            );
          }}
          onBrowseMore={() =>
            openCommunityGallery({ category: "dictionary", scope: "", initialMine: false })
          }
        />
      )}
      {draft && (
        <GroupList title={text("学习", "Learning")}>
          <SwitchRow
            title={text("记忆新词", "Learn new words")}
            description={text(
              "把你选过的词排到前面；只在本机学习",
              "Prioritize words you select. Learning stays on this device.",
            )}
            checked={learning}
            onChange={(next) =>
              setDraft((current) => (current ? { ...current, learning: next } : current))
            }
          />
        </GroupList>
      )}
      {(vocabulary || client.openCloudDictionary) && (
        <GroupList title={text("更多", "More")}>
          {vocabulary && (
            <NavRow
              variant="me"
              title={vocabulary.title}
              description={text(
                "用输入过的英文单词复习词汇",
                "Review English words you have typed",
              )}
              onClick={() => selectPage("vocabulary")}
            />
          )}
          {client.openCloudDictionary && (
            <NavRow
              variant="me"
              title={text("云词库", "Cloud dictionary")}
              description={text(
                "管理同步到账号的词条和备份",
                "Manage entries and backups synced to your account",
              )}
              onClick={() => openPanel(client.openCloudDictionary)}
            />
          )}
        </GroupList>
      )}
      {creating && collections && (
        <DictionaryNameDialog
          onClose={() => setCreating(false)}
          onSubmit={async (name) => {
            const before = new Set(view?.collections.map((item) => item.id));
            const next = await run(
              () => collections.create(name),
              () => currentText.current(`已新建「${name}」`, `Created “${name}”`),
            );
            if (!next) return;
            setCreating(false);
            const created = next.collections.find((item) => !before.has(item.id));
            if (created) openDetail(created.id);
          }}
        />
      )}
      {collections && (
        <AddDictionarySheet
          open={addingDictionary}
          sources={importSources}
          onClose={() => setAddingDictionary(false)}
          onCreate={() => {
            setAddingDictionary(false);
            setCreating(true);
          }}
          onFile={async (source, file) => {
            const isCurrent = captureOwner();
            setAddingDictionary(false);
            const message = await importDictionaryCollectionFile({
              collections,
              source,
              file,
              text: (chinese, translated) => currentText.current(chinese, translated),
              isCurrent,
              run,
            });
            if (message && isCurrent()) toast(message);
          }}
        />
      )}
    </>
  );
}

/** 卡片下方的小字说明，与 Android 词库页「已安装」卡片的脚注一样放在卡片外面。 */
const footnote = "m-0 px-4 text-[13px] leading-relaxed [color:var(--p-sub)]";

/** 「拼音词库」行的副标题。`count` 数的是自己加的词和学习时调过权重的内置词，不是内置词条的总量，所以照实写成「自己的词」；一条都没有时只写「内置词库」。 */
function builtinDescription(count: number | null, text: SettingsText): string {
  return count
    ? text(
        `内置词库 · ${formatZhNumber(count)} 条自己的词`,
        `Built-in dictionary · Personal entries: ${formatZhNumber(count)}`,
      )
    : text("内置词库", "Built-in dictionary");
}
