import { useSettingsText } from "./settings-language";
import type { HostPlatform } from "../core/host-capabilities";

import { SwitchRow } from "./switch-row";

export interface CandidatePageNumberSectionProps {
  value?: boolean;
  /** macOS、Windows 和 Linux（Fcitx5 的候选窗）的开关连同 ‹ › 一起隐藏，标题和说明要讲清这一点；其他宿主（Android 候选栏）只藏页码文字。Linux 不说滚轮默认关闭：Fcitx5 经典界面的滚轮翻页沿用 Fcitx5 自己的设置（上游默认开启），见 `linuxWheelPagingNote`。 */
  platform?: HostPlatform;
  onChange: (value: boolean) => void;
}

/** 「显示页码」开关，供会绘制页码的宿主使用（`HostCapabilities::candidate_page_number`）：「候选窗口」页「更多选项」里的一行。 */
export function CandidatePageNumberSection({
  value,
  platform,
  onChange,
}: CandidatePageNumberSectionProps) {
  const text = useSettingsText();
  const withArrows = platform === "macos" || platform === "windows" || platform === "linux";
  return (
    <SwitchRow
      title={
        withArrows
          ? text("显示页码和翻页按钮", "Show page number and paging buttons")
          : text("显示页码", "Show page number")
      }
      description={
        platform === "linux"
          ? text(
              "关闭后候选窗不再显示页码和 ‹ ›（IBus 面板自带的翻页箭头不受影响），仍可用键盘翻页；鼠标滚轮是否翻页见「输入 › 选词与翻页」。",
              "Hide the page number and Metasequoia’s paging buttons. The IBus arrows and keyboard paging still work. Configure mouse wheel paging under Input › Candidate Selection & Paging.",
            )
          : withArrows
            ? text(
                "关闭后候选窗不再显示「1 / 3」和 ‹ ›，仍可用键盘翻页；鼠标滚轮翻页默认关闭，需要时在「输入 › 选词与翻页」里打开。",
                "Hide the page number and paging buttons. Keyboard paging still works. Enable mouse wheel paging under Input › Candidate Selection & Paging.",
              )
            : text(
                "显示候选列表的当前页与总页数；关闭后仍可正常翻页。",
                "Show the current page and total number of pages. You can still change pages when this is off.",
              )
      }
      checked={value !== false}
      onChange={onChange}
    />
  );
}
