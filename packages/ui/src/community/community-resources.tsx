import {
  useCommunityResourceGallery,
  type CommunityResourceGalleryOptions,
} from "./use-community-resource-gallery";
import { CommunityResourceDetail } from "./community-resource-detail";
import { CommunityResourceEditor } from "./community-resource-editor";
import { CommunitySearchForm } from "./community-search-form";
import { resourceKindTitle, resourceScopeTitle } from "./community-helpers";
import * as style from "./community-style";
import { CommunityResourceCard } from "./community-resource-card";
import { CommunityHarmonyResourceRow } from "./community-harmony-resource-row";
import { CommunityGalleryHeader } from "./community-gallery-header";
import { CommunityResourceScopeButtons } from "./community-resource-scope-buttons";
import { CommunityNotice } from "./community-notice";
import { CommunityActionNotice } from "./community-action-notice";
import { CommunityGalleryLoadMore } from "./community-gallery-load-more";
import { CommunityGalleryFeedback } from "./community-gallery-feedback";
import { ActionButton } from "../core/action-button";
import { CommunityGalleryGrid } from "./community-gallery-grid";
import { CommunityPageShell } from "./community-page-shell";
import { useSettingsText } from "../settings/settings-language";
import {
  type CommunityResourceScope,
  type CommunityResourceClient,
} from "./community-resource-model";
export { addCommunityReply } from "./community-resource-actions";
export { communityResourceSubtitle } from "./community-resource-model";
export type {
  CommunityResourceKind,
  CommunityResourceScope,
  CommunitySharedWord,
  CommunityResourceContent,
  CommunityResource,
  CommunityResourcePage,
  CommunityResourceApplication,
  CommunityLocalDictionaryClient,
  CommunityResourceClient,
} from "./community-resource-model";

export interface CommunityResourcesPageProps extends CommunityResourceGalleryOptions {
  client: CommunityResourceClient;
  /** HarmonyOS 手机上的图库：胶囊搜索框、范围筛选 chip，以及一张由多行组成、每行带「添加」胶囊按钮的分组卡片。其他宿主不设置。 */
  look?: "harmony";
  /** 宿主提供社区投稿类功能（`HostCapabilities.community_contribution`）。为 false 时没有「发布作品」，详情里也没有发布新版本、评分和举报。缺省为提供。 */
  contributions?: boolean;
}

export function CommunityResourcesPage({
  client,
  kind,
  initialScope,
  localDictionary,
  mobile,
  look,
  historyPage,
  contributions = true,
}: CommunityResourcesPageProps) {
  const text = useSettingsText();
  const category = kind === "dictionary" ? "dictionaries" : "reply templates";
  const searchLabel = text(`搜索${resourceKindTitle(kind)}`, `Search ${category}`);
  const emptyMessage = text(`这里还没有${resourceKindTitle(kind)}作品。`, `No ${category} found.`);
  const loadingText = text("正在读取社区…", "Loading community posts…");
  const {
    scope,
    search,
    items,
    more,
    busy,
    error,
    notice,
    selected,
    editing,
    added,
    adding,
    onScopeChange,
    onSearchChange,
    load,
    openDetail,
    closeDetail,
    add,
    openEditor,
    closeEditor,
    onPublished,
    blocked,
  } = useCommunityResourceGallery({
    client,
    kind,
    initialScope,
    localDictionary,
    mobile,
    historyPage,
  });
  if (selected)
    return (
      <CommunityResourceDetail
        client={client}
        initial={selected}
        onClose={closeDetail}
        localDictionary={localDictionary}
        contributions={contributions}
        onBlocked={(message) => void blocked(message)}
      />
    );
  if (look === "harmony") {
    const scopes: CommunityResourceScope[] = ["", "saved", "mine"];
    return (
      <div className={style.harmonyPage}>
        <CommunitySearchForm
          look="harmony"
          label={searchLabel}
          value={search}
          onChange={onSearchChange}
          onSubmit={() => void load(false, search)}
        />
        <div className={style.harmonyChips}>
          <div
            className="contents"
            role="group"
            aria-label={text(`${resourceKindTitle(kind)}范围`, `Filter ${category}`)}
          >
            {scopes.map((option) => (
              <button
                key={option || "all"}
                type="button"
                className={style.harmonyChip}
                aria-pressed={scope === option}
                onClick={() => onScopeChange(option)}
              >
                {resourceScopeTitle(option, text)}
              </button>
            ))}
          </div>
          {contributions && (
            <>
              <span className={style.harmonyChipDivider} aria-hidden="true" />
              <button type="button" className={style.harmonyChipAction} onClick={openEditor}>
                {text("发布作品", "Publish")}
              </button>
            </>
          )}
        </div>
        <CommunityGalleryFeedback
          error={error}
          empty={
            !busy && items.length === 0 ? (
              <p className={style.harmonyNotice}>{emptyMessage}</p>
            ) : undefined
          }
        />
        {items.length > 0 && (
          <div className="flex min-w-0 flex-col">
            {kind === "reply" && (
              <h3 className={style.harmonySectionTitle}>
                {text("AI 回复模板", "AI reply templates")}
              </h3>
            )}
            <div className={style.harmonyList}>
              {items.map((item) => (
                <CommunityHarmonyResourceRow
                  key={item.id}
                  item={item}
                  pill={adding.has(item.id) ? "adding" : added.has(item.id) ? "added" : "add"}
                  open={() => openDetail(item)}
                  add={() => void add(item)}
                />
              ))}
            </div>
          </div>
        )}
        <CommunityGalleryLoadMore
          look="harmony"
          hasMore={more}
          busy={busy}
          loadingText={loadingText}
          onLoadMore={() => void load(true)}
        />
        {editing && contributions && (
          <CommunityResourceEditor
            client={client}
            kind={kind}
            localDictionary={localDictionary}
            onClose={closeEditor}
            onPublished={onPublished}
          />
        )}
      </div>
    );
  }
  return (
    <CommunityPageShell>
      <CommunityGalleryHeader
        searchLabel={searchLabel}
        search={search}
        onSearchChange={onSearchChange}
        onSearchSubmit={() => void load(false, search)}
        title={
          scope === "mine"
            ? text(`我的${resourceKindTitle(kind)}作品`, `My ${category}`)
            : scope === "saved"
              ? text(`收藏的${resourceKindTitle(kind)}`, `Saved ${category}`)
              : kind === "dictionary"
                ? text("好词，随手可得", "Community dictionaries")
                : text("找到舒服的表达", "Community reply templates")
        }
        note={
          kind === "dictionary"
            ? text(
                "把常用词带进云词库，让输入更顺手",
                "Find and add dictionaries shared by other users.",
              )
            : text(
                "收藏喜欢的语气，给每次回应一点灵感",
                "Find and save reply templates shared by other users.",
              )
        }
      >
        <CommunityResourceScopeButtons
          resourceLabel={text(resourceKindTitle(kind), category)}
          scope={scope}
          onScopeChange={onScopeChange}
        />
        {contributions && (
          <ActionButton
            action={openEditor}
            className="primary"
            label={text("发布作品", "Publish")}
          />
        )}
      </CommunityGalleryHeader>
      <CommunityGalleryFeedback
        error={error}
        notice={notice && <CommunityActionNotice>{notice}</CommunityActionNotice>}
        empty={
          !busy && items.length === 0 ? (
            <CommunityNotice>{emptyMessage}</CommunityNotice>
          ) : undefined
        }
      />
      <CommunityGalleryGrid>
        {items.map((item) => (
          <CommunityResourceCard key={item.id} item={item} open={() => openDetail(item)} />
        ))}
      </CommunityGalleryGrid>
      <CommunityGalleryLoadMore
        hasMore={more}
        busy={busy}
        loadingText={loadingText}
        onLoadMore={() => void load(true)}
      />
      {editing && contributions && (
        <CommunityResourceEditor
          client={client}
          kind={kind}
          localDictionary={localDictionary}
          onClose={closeEditor}
          onPublished={onPublished}
        />
      )}
    </CommunityPageShell>
  );
}
