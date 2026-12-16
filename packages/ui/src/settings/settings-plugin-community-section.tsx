import { CommunityPluginsPage } from "../community/community-plugins";
import * as communityStyle from "../community/community-style";
import type { SettingsPageModel } from "./use-settings-page-model";
import type { useSettingsCommunityViews } from "./use-settings-community-views";
import type { PluginPackage } from "./plugin-types";
import { touchPluginKinds } from "./plugin-catalog-helpers";
import type { SettingsShellView } from "./use-settings-shell-state";
import { useSettingsText } from "./settings-language";

export interface SettingsPluginCommunitySectionProps {
  model: Pick<SettingsPageModel, "client" | "page" | "openAccountLogin"> &
    Partial<Pick<SettingsPageModel, "showCommunityContribution">> &
    Partial<
      Pick<
        SettingsPageModel,
        | "host"
        | "showTouchPluginPacks"
        | "showPluginTriggers"
        | "showHelpcode"
        | "showWordbookPacks"
        | "showSymbolSetPacks"
      >
    >;
  views: Pick<ReturnType<typeof useSettingsCommunityViews>, "pluginCommunityShown">;
  pluginView: SettingsShellView;
  onPluginViewChange: (view: SettingsShellView) => void;
  /** 装好脚本插件后切回「我的插件」并打开它的授权页。 */
  onOpenPlugin?: (installed: PluginPackage) => void;
}

/** 插件来源受外壳控制，社区图库继续位于偏好表单之外。 */
export function SettingsPluginCommunitySection({
  model,
  views,
  pluginView,
  onPluginViewChange,
  onOpenPlugin,
}: SettingsPluginCommunitySectionProps) {
  const text = useSettingsText();
  const { client, page, openAccountLogin, host } = model;
  // 和「我的插件」显示脚本插件分组用同一个条件：宿主声明运行脚本插件，并且接了授权命令。
  const scriptPlugins = host?.script_plugins === true && Boolean(client.plugins?.scriptGrants);
  const { pluginCommunityShown } = views;
  // 触屏的插件页只给触屏键盘用得上的类型，和「我的插件」列出的一致。
  const touchKinds = model.showTouchPluginPacks
    ? touchPluginKinds({
        triggers: model.showPluginTriggers ?? false,
        helpcode: model.showHelpcode ?? false,
        wordbookPacks: model.showWordbookPacks ?? false,
        symbolSetPacks: model.showSymbolSetPacks ?? false,
      })
    : undefined;
  return (
    <>
      {page === "plugins" && client.communityPlugins && (
        <div
          className={communityStyle.categoryTabsPair}
          role="tablist"
          aria-label={text("插件来源", "Plugin sources")}
        >
          <button
            type="button"
            role="tab"
            aria-selected={pluginView === "mine"}
            onClick={() => onPluginViewChange("mine")}
          >
            {text("我的插件", "My plugins")}
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={pluginView === "community"}
            onClick={() => onPluginViewChange("community")}
          >
            {text("社区插件", "Community plugins")}
          </button>
        </div>
      )}
      {client.communityPlugins && pluginCommunityShown && (
        <div className="mt-4">
          <CommunityPluginsPage
            client={client.communityPlugins}
            localPlugins={client.plugins?.catalog}
            scriptPlugins={scriptPlugins}
            kinds={touchKinds}
            mobile={Boolean(touchKinds)}
            onOpenScript={scriptPlugins ? onOpenPlugin : undefined}
            onLogin={openAccountLogin}
            contributions={model.showCommunityContribution !== false}
          />
        </div>
      )}
    </>
  );
}
