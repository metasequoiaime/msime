// Source: MSIME-Apple@9ca823ab40018ced3cb71812503dbc3b94615ac0
// (`SkinCommunityView.swift`, `CommunityGalleryStyle.swift`).
import { communityPublishLoginAction } from "./community-helpers";
import { CommunitySkinDetail } from "./community-skin-detail";
import * as style from "./community-style";
import { CommunitySearchForm } from "./community-search-form";
export { CommunityHarmonySearch } from "./community-search-form";
export { CommunityHarmonyLoadMore } from "./community-gallery-load-more";
import { CommunityScopeButtons } from "./community-scope-buttons";
import { CommunityNotice } from "./community-notice";
import { CommunityActionNotice } from "./community-action-notice";
import { CommunitySkinPublishDialog } from "./community-skin-publish-dialog";
import { CommunitySkinCard } from "./community-skin-card";
import { CommunityHarmonySkinCard } from "./community-harmony-skin-card";
import { CommunityGalleryLoadMore } from "./community-gallery-load-more";
import { CommunityGalleryFeedback } from "./community-gallery-feedback";
import { CommunityGalleryHeader } from "./community-gallery-header";
import { CommunityGalleryGrid } from "./community-gallery-grid";
import { CommunityPageShell } from "./community-page-shell";
import { ActionButton } from "../core/action-button";
import { useToast } from "../core/toast";
import { useSettingsText } from "../settings/settings-language";
import type { Preferences } from "../core/preferences-model";
import { CommunitySkinCategoryFilter } from "./community-skin-category";
import {
  communitySkinCategories,
  communitySkinCategoryLabel,
} from "./community-skin-category-model";
import { useCommunitySkinLibrary } from "./use-community-skin-library";
import { useCommunitySkinGallery } from "./use-community-skin-gallery";
import type { CustomSkinLibraryClient } from "../keyboard/touch-keyboard-skin-design";
import { harmonyTouchRowsForPreferences } from "../settings/touch-key-layout-settings";

import { type CommunitySkinClient } from "./community-skin-model";
export {
  type CommunitySkin,
  type CommunitySkinPage,
  type CommunitySkinTrial,
  type CommunitySkinDownload,
  type CommunitySkinClient,
} from "./community-skin-model";

export function CommunitySkinsPage({
  client,
  theme,
  localSkinLibrary,
  initialMine = false,
  mobile = false,
  onLogin,
  look,
  preferences,
  onApplyPreferences,
  onSkinApplied,
  historyPage = "community",
  contributions = true,
}: {
  client: CommunitySkinClient;
  theme: "light" | "dark";
  localSkinLibrary?: CustomSkinLibraryClient;
  initialMine?: boolean;
  mobile?: boolean;
  /** Where the account page is, for a publish that failed only because nobody is signed in. */
  onLogin?: () => void;
  /** HarmonyOS 手机的「社区」标签页：胶囊搜索框、一行筛选标签、带「获取 / 使用」胶囊按钮的双列卡片。其他宿主不设置它，保持原来的社区列表。 */
  look?: "harmony";
  /** 正在编辑的偏好，用来判断库里的某个设计是否正用在键盘上（使用中）。 */
  preferences?: Preferences;
  /** 应用一项偏好修改；「使用」和在皮肤页选设计一样经由它生效。 */
  onApplyPreferences?: (next: Preferences) => void | Promise<void>;
  /** 「使用」刚把某个皮肤用到键盘上时，以该皮肤的社区 id 调用。 */
  onSkinApplied?: (id: string) => void;
  /** 手机上打开详情时压入的历史记录所属的设置页。触屏宿主在「皮肤」页里打开这个图库，记录要留在那一页，返回手势才会先关详情、再关图库；缺省是桌面的「社区」页。 */
  historyPage?: string;
  /** 宿主提供社区投稿类功能（`HostCapabilities.community_contribution`）。为 false 时（HarmonyOS 在实名认证到位之前）没有「发布设计」，详情里也没有评分、改分类和举报；浏览、获取、试用和下架自己的作品照常。缺省为提供。 */
  contributions?: boolean;
}) {
  const text = useSettingsText();
  const {
    categoryFilter,
    items: skins,
    hasMore,
    listBusy,
    detailBusy,
    error,
    selected,
    actionBusy,
    actionNotice,
    mineOnly,
    signInRequired,
    confirmUnpublish,
    activeSearch,
    search,
    setSearch,
    trial,
    publishOpen,
    setPublishOpen,
    changeMineOnly,
    setConfirmUnpublish,
    requestList,
    open,
    closeDetail,
    rateSelected,
    unpublish,
    reportSelected,
    blocked,
    download,
    finishTrial,
    changeCategory,
    changeOwnCategory,
    publishDone,
  } = useCommunitySkinGallery({
    client,
    initialMine,
    mobile,
    historyPage,
    harmony: look === "harmony",
  });

  const harmony = look === "harmony";
  // 鸿蒙手机上卡片、详情和发布对话框的键盘预览按读卡人自己的偏好画（中文键盘、底行样式、数字行，`harmonyTouchRowsForPreferences`）：社区皮肤只带配色不带键位，作者用什么排法无从得知，读卡人想看的是这款皮肤装到自己键盘上的样子。拿不到偏好时画标准的全拼 26 键。
  const toast = useToast();
  const { pillState, take, apply } = useCommunitySkinLibrary({
    client,
    localSkinLibrary,
    harmony,
    browsing: selected === null,
    preferences,
    onApplyPreferences,
    onSkinApplied,
    toast,
  });

  if (selected)
    return (
      <CommunitySkinDetail
        skin={selected}
        theme={theme}
        phonePreview={mobile}
        touchRows={harmony ? harmonyTouchRowsForPreferences(preferences) : undefined}
        actionBusy={actionBusy}
        detailBusy={detailBusy}
        actionNotice={actionNotice}
        confirmUnpublish={confirmUnpublish}
        trial={trial}
        error={error}
        signInRequired={signInRequired}
        onLogin={onLogin}
        onBack={() => void closeDetail()}
        onDownload={() => void download()}
        onFinishTrial={(keep) => void finishTrial(keep)}
        onChangeCategory={contributions ? (next) => void changeOwnCategory(next) : undefined}
        onRate={contributions ? (stars) => void rateSelected(stars) : undefined}
        onRequestUnpublish={() => setConfirmUnpublish(true)}
        onUnpublish={() => void unpublish()}
        onCancelUnpublish={() => setConfirmUnpublish(false)}
        onReport={contributions && client.report ? reportSelected : undefined}
        onBlocked={(notice) => void blocked(notice)}
      />
    );

  // 能发布的前提：宿主提供投稿类功能，并且有已保存的设计可选。
  const publishable = contributions && Boolean(localSkinLibrary);
  const publishDialog = publishOpen && publishable && localSkinLibrary && (
    <CommunitySkinPublishDialog
      client={client}
      library={localSkinLibrary}
      phonePreview={mobile}
      touchRows={harmony ? harmonyTouchRowsForPreferences(preferences) : undefined}
      onClose={() => setPublishOpen(false)}
      onPublished={publishDone}
      onLogin={communityPublishLoginAction(() => setPublishOpen(false), onLogin)}
    />
  );

  const shown = skins.filter((skin) => !mineOnly || skin.owned);
  const searchLabel = text("搜索皮肤设计", "Search keyboard skins");
  const mineLabel = text("我的作品", "My posts");
  const loadingText = text("正在读取社区皮肤…", "Loading community skins…");
  const emptyText = mineOnly
    ? hasMore
      ? text(
          "当前页没有你的作品，请继续加载查看更多。",
          "No posts of yours on this page. Load more to keep looking.",
        )
      : text("还没有已发布的皮肤。", "You have no published skins yet.")
    : text("暂时没有匹配的皮肤。", "No matching skins.");

  if (harmony) {
    return (
      <div className={style.harmonyPage}>
        <CommunitySearchForm
          look="harmony"
          label={searchLabel}
          value={search}
          onChange={setSearch}
          onSubmit={() => void requestList(search, false)}
        />
        {/* 设计去掉了桌面版的标题。分类标签在一行内滚动，范围切换和「发布」以纯文字留在这一行末尾，仍可点到。 */}
        <div className={style.harmonyChips}>
          <div
            className="contents"
            role="group"
            aria-label={text("键盘皮肤分类", "Keyboard skin categories")}
          >
            <button
              type="button"
              className={style.harmonyChip}
              aria-pressed={categoryFilter.category === null}
              onClick={() => void changeCategory(null)}
            >
              {text("全部", "All")}
            </button>
            {communitySkinCategories.map((item) => (
              <button
                key={item}
                type="button"
                className={style.harmonyChip}
                aria-pressed={categoryFilter.category === item}
                onClick={() => void changeCategory(item)}
              >
                {communitySkinCategoryLabel(item, text)}
              </button>
            ))}
          </div>
          <span className={style.harmonyChipDivider} aria-hidden="true" />
          <button
            type="button"
            className={style.harmonyChipAction}
            aria-pressed={mineOnly}
            onClick={() => {
              changeMineOnly(!mineOnly);
            }}
          >
            {mineLabel}
          </button>
          {publishable && (
            <button
              type="button"
              className={style.harmonyChipAction}
              onClick={() => setPublishOpen(true)}
            >
              {text("发布设计", "Publish skin")}
            </button>
          )}
        </div>
        <CommunityGalleryFeedback
          error={error}
          signInRequired={signInRequired}
          onLogin={onLogin}
          empty={
            !listBusy && shown.length === 0 ? (
              <p className={style.harmonyNotice}>{emptyText}</p>
            ) : undefined
          }
        />
        {shown.length > 0 && (
          <div className={style.harmonyGrid}>
            {shown.map((skin) => {
              const pill = pillState(skin);
              return (
                <CommunityHarmonySkinCard
                  key={skin.id}
                  skin={skin}
                  theme={theme}
                  touchRows={harmonyTouchRowsForPreferences(preferences)}
                  pill={pill}
                  open={() => open(skin)}
                  act={() => void (pill === "use" ? apply(skin) : take(skin))}
                />
              );
            })}
          </div>
        )}
        <CommunityGalleryLoadMore
          look="harmony"
          hasMore={hasMore}
          busy={listBusy}
          loadingText={loadingText}
          onLoadMore={() => void requestList(activeSearch, true)}
        />
        {publishDialog}
      </div>
    );
  }

  return (
    <CommunityPageShell>
      <CommunityGalleryHeader
        searchLabel={searchLabel}
        search={search}
        onSearchChange={setSearch}
        onSearchSubmit={() => void requestList(search, false)}
        title={
          mineOnly
            ? text("你的公开设计", "Your published skins")
            : text("换个心情，从键盘开始", "Keyboard skins")
        }
        note={
          mineOnly
            ? text("管理你发布到社区的皮肤", "Manage the skins you shared with the community")
            : text(
                "发现创作者的配色与巧思，找到你的那一款",
                "Discover palettes and designs from community creators",
              )
        }
      >
        <CommunityScopeButtons
          ariaLabel={text("社区皮肤范围", "Filter keyboard skins")}
          mineOnly={mineOnly}
          allLabel={text("全部皮肤", "All skins")}
          mineLabel={mineLabel}
          onMineOnlyChange={changeMineOnly}
        />
        {publishable && (
          <ActionButton
            action={() => setPublishOpen(true)}
            className="primary"
            label={text("发布我的设计", "Publish skin")}
          />
        )}
      </CommunityGalleryHeader>
      <CommunitySkinCategoryFilter
        ariaLabel={text("键盘皮肤分类", "Keyboard skin categories")}
        value={categoryFilter.category}
        onChange={(next) => void changeCategory(next)}
      />
      <CommunityGalleryFeedback
        error={error}
        signInRequired={signInRequired}
        onLogin={onLogin}
        notice={actionNotice && <CommunityActionNotice>{actionNotice}</CommunityActionNotice>}
        empty={
          !listBusy && shown.length === 0 ? (
            <CommunityNotice>{emptyText}</CommunityNotice>
          ) : undefined
        }
      />
      <CommunityGalleryGrid>
        {shown.map((skin) => (
          <CommunitySkinCard
            key={skin.id}
            skin={skin}
            theme={theme}
            phonePreview={mobile}
            open={() => open(skin)}
          />
        ))}
      </CommunityGalleryGrid>
      <CommunityGalleryLoadMore
        hasMore={hasMore}
        busy={listBusy}
        loadingText={loadingText}
        onLoadMore={() => void requestList(activeSearch, true)}
      />
      {publishDialog}
    </CommunityPageShell>
  );
}
