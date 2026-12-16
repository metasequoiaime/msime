import { LinkRow } from "../../core/platform-controls";
import { useSettingsForm } from "../settings-form-context";
import { useSettingsText } from "../settings-language";

/**
 * 原「其他平台下载」页的两行，现在放在关于页的「版本与更新」组里。设计稿按平台列出七个下载入口，这个客户端只知道一个下载页和发布记录，所以只链到这两处，不编造各平台的地址。触屏宿主在「我的」里有同样的链接，不显示这两行。
 */
export function OtherPlatformDownloadRows() {
  const text = useSettingsText();
  const { mobilePlatform, openExternalUrl, desktopDownloadUrl, platformReleasesPageUrl } =
    useSettingsForm();
  if (mobilePlatform) return null;
  return (
    <>
      <LinkRow
        title={text("其他平台下载", "Downloads for other platforms")}
        description={text(
          "在水杉输入法官网的下载页获取其他平台的版本。",
          "Get builds for other platforms from the Metasequoia IME website.",
        )}
        external
        onClick={() => void openExternalUrl(desktopDownloadUrl)}
      />
      <LinkRow
        title={text("历史版本", "Past releases")}
        description={text(
          "各版本的更新说明与安装包。",
          "View release notes and installers for previous versions.",
        )}
        external
        onClick={() => void openExternalUrl(platformReleasesPageUrl)}
      />
    </>
  );
}
