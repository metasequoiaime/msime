import type { ReactNode } from "react";
import type { CustomSkinLibraryClient } from "../keyboard/touch-keyboard-skin-design";
import { CommunityHomePage } from "./community-home-page";
import type {
  CommunityLocalDictionaryClient,
  CommunityResourceClient,
  CommunityResourceKind,
  CommunityResourceScope,
} from "./community-resource-model";
import { CommunitySkinsPage } from "./community-skins";
import { type CommunitySkinClient } from "./community-skin-model";
import { CommunityCandidateSkinsPage } from "./community-candidate-skins";
import { type CandidateSkinCommunityClient } from "./community-candidate-skin-model";
import type { SkinCatalog } from "../skin/external-skins";
import type { SkinImageReader } from "../skin/skin-image";
import type { Preferences } from "../core/preferences-model";

export interface CommunityPageProps {
  skins?: CommunitySkinClient;
  resources?: CommunityResourceClient;
  /** 见 `CommunityCategoryTabsProps.hasReplies`。 */
  hasReplies?: boolean;
  /** 宿主提供社区投稿类功能（`HostCapabilities.community_contribution`），转交给键盘皮肤和资源图库；候选窗皮肤图库只在桌面上有，不看它。缺省为提供。 */
  contributions?: boolean;
  /** Desktop community commands for candidate-window skin packages. */
  candidateSkins?: CandidateSkinCommunityClient;
  /** The installed external skins, which the candidate gallery publishes from and checks before replacing one. */
  localSkins?: () => Promise<SkinCatalog>;
  openSkinDirectory?: () => Promise<void | boolean>;
  /** Reads an installed package's images, so publishing can draw a preview for a package without one. */
  readSkinImage?: SkinImageReader;
  /** 回到主题页的本地皮肤标签，启用已安装的候选窗口皮肤。 */
  onOpenSkinPage?: () => void;
  theme: "light" | "dark";
  initialMine?: boolean;
  initialCategory?: "skin" | CommunityResourceKind;
  initialScope?: CommunityResourceScope;
  localDictionary?: CommunityLocalDictionaryClient;
  localSkinLibrary?: CustomSkinLibraryClient;
  mobile?: boolean;
  onLogin?: () => void;
  /** Resets the stateful gallery when the account destination changes. */
  destinationKey?: string;
  /** HarmonyOS 手机的「社区」标签页，绘制重新设计的图库：胶囊分段、带「获取 / 使用」胶囊的双列皮肤卡片，以及带「添加」胶囊的行。其他宿主不设置它，图库保持原样。 */
  look?: "harmony";
  /** 正在编辑的偏好设置；皮肤图库读取它们，把键盘上正在用的设计标为「使用中」。 */
  preferences?: Preferences;
  /** 应用一项偏好设置变更。皮肤图库的「使用」通过它把库里的设计用到键盘上，与皮肤页选中已保存设计的方式相同。 */
  onApplyPreferences?: (next: Preferences) => void | Promise<void>;
  /** 「使用」刚应用某个皮肤后，以该皮肤的社区 id 调用，供宿主统计皮肤更换。 */
  onSkinApplied?: (id: string) => void;
}

/** 按宿主能力选择社区图库；候选皮肤在主题页的「社区皮肤」中浏览，插件包在插件页分享。 */
export function CommunityPage(props: CommunityPageProps): ReactNode {
  const { skins, resources, candidateSkins } = props;
  if (!skins && !resources && !candidateSkins) return null;
  return <CommunityGallery {...props} />;
}

/** Selects the community surface supported by the host while preserving its destination state. */
function CommunityGallery({
  skins,
  resources,
  hasReplies = true,
  contributions = true,
  candidateSkins,
  localSkins,
  openSkinDirectory,
  readSkinImage,
  onOpenSkinPage,
  theme,
  initialMine = false,
  initialCategory = "skin",
  initialScope = "",
  localDictionary,
  localSkinLibrary,
  mobile = false,
  onLogin,
  destinationKey,
  look,
  preferences,
  onApplyPreferences,
  onSkinApplied,
}: CommunityPageProps): ReactNode {
  if (skins && resources) {
    return (
      <CommunityHomePage
        key={destinationKey}
        skins={skins}
        resources={resources}
        hasReplies={hasReplies}
        contributions={contributions}
        theme={theme}
        initialMine={initialMine}
        initialCategory={initialCategory}
        initialScope={initialScope}
        localDictionary={localDictionary}
        localSkinLibrary={localSkinLibrary}
        mobile={mobile}
        onLogin={onLogin}
        look={look}
        preferences={preferences}
        onApplyPreferences={onApplyPreferences}
        onSkinApplied={onSkinApplied}
      />
    );
  }

  if (skins) {
    return (
      <CommunitySkinsPage
        key={destinationKey}
        client={skins}
        theme={theme}
        initialMine={initialMine}
        localSkinLibrary={localSkinLibrary}
        mobile={mobile}
        onLogin={onLogin}
        look={look}
        preferences={preferences}
        onApplyPreferences={onApplyPreferences}
        onSkinApplied={onSkinApplied}
        contributions={contributions}
      />
    );
  }

  // 只有词包与回复模板、没有皮肤画廊的宿主（Windows）：同一个首页，只是没有「皮肤」分类。
  if (resources) {
    return (
      <CommunityHomePage
        key={destinationKey}
        resources={resources}
        hasReplies={hasReplies}
        contributions={contributions}
        theme={theme}
        initialCategory={initialCategory}
        initialScope={initialScope}
        localDictionary={localDictionary}
        mobile={mobile}
        onLogin={onLogin}
        look={look}
      />
    );
  }

  if (candidateSkins) {
    return (
      <CommunityCandidateSkinsPage
        key={destinationKey}
        client={candidateSkins}
        localSkins={localSkins}
        openSkinDirectory={openSkinDirectory}
        readSkinImage={readSkinImage}
        onOpenSkinPage={onOpenSkinPage}
        onLogin={onLogin}
      />
    );
  }

  return null;
}
