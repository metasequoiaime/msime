import type { SettingsPageId } from "./settings-page-registry";
import { desktopSkinTabs, type DesktopSkinTab } from "./desktop-skin-tabs";
import { skinGridTabs, type SkinGridTab } from "./skin-grid";
import { useSettingsText } from "./settings-language";
import type { SettingsShellView } from "./use-settings-shell-state";
import { useSettingsTabs } from "./use-settings-tabs";

const englishSkinTabTitles: Record<SkinGridTab, string> = {
  builtin: "Built-in",
  mine: "My Skins",
  community: "Community",
};

const englishDesktopSkinTabTitles: Record<DesktopSkinTab, string> = {
  mine: "Local Skins",
  create: "Create Skin",
  community: "Community Skins",
};

export interface UseSettingsCommunityViewsOptions {
  page: SettingsPageId;
  mobile: boolean;
  harmony: boolean;
  skinView: DesktopSkinTab;
  onSkinViewChange: (view: DesktopSkinTab) => void;
  pluginView: SettingsShellView;
  hasCommunitySkins: boolean;
  hasCommunityCandidateSkins: boolean;
  hasCommunityPlugins: boolean;
  /** 宿主能装编辑器做的皮肤（`HostCapabilities.candidate_skin_editor` 且客户端有 `candidateSkinEditor`）：桌面皮肤页才有「制作皮肤」标签。 */
  hasCandidateSkinEditor?: boolean;
}

/** 管理设置外壳中的皮肤分类标签，以及皮肤和插件社区图库对表单的覆盖状态。 */
export function useSettingsCommunityViews({
  page,
  mobile,
  harmony,
  skinView,
  onSkinViewChange,
  pluginView,
  hasCommunitySkins,
  hasCommunityCandidateSkins,
  hasCommunityPlugins,
  hasCandidateSkinEditor = false,
}: UseSettingsCommunityViewsOptions) {
  const text = useSettingsText();
  const desktopTabs = useSettingsTabs(
    desktopSkinTabs
      .filter(
        (tab) =>
          (tab.id !== "community" || hasCommunityCandidateSkins) &&
          (tab.id !== "create" || hasCandidateSkinEditor),
      )
      .map((tab) => ({ ...tab, title: text(tab.title, englishDesktopSkinTabTitles[tab.id]) })),
    text("皮肤来源", "Skin sources"),
    !mobile,
    skinView,
    onSkinViewChange,
  );
  const skinTabs = useSettingsTabs(
    skinGridTabs
      .filter((tab) => tab.id !== "community" || hasCommunitySkins)
      .map((tab) => ({ ...tab, title: text(tab.title, englishSkinTabTitles[tab.id]) })),
    text("皮肤分类", "Skin categories"),
    harmony && mobile,
  );
  const phoneSkinCommunityShown =
    page === "skin" && hasCommunitySkins && skinTabs.selected === "community";
  const skinCommunityShown =
    (page === "skin" && hasCommunityCandidateSkins && skinView === "community") ||
    phoneSkinCommunityShown;
  // 编辑器和社区图库一样画在偏好表单之外，选中它时表单里的皮肤页隐藏。
  const skinEditorShown =
    page === "skin" && !mobile && hasCandidateSkinEditor && desktopTabs.selected === "create";
  const pluginCommunityShown =
    page === "plugins" && hasCommunityPlugins && pluginView === "community";

  return {
    skinTabs,
    desktopTabs,
    phoneSkinCommunityShown,
    skinCommunityShown,
    skinEditorShown,
    pluginCommunityShown,
  } as const;
}
