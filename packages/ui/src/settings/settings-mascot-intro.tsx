import type { ReactNode } from "react";
import { MascotIllustration, type MascotScene } from "../core/mascot";
import type { SettingsPageId } from "./settings-page-registry";
import type { SettingsIntroTabs } from "./use-settings-intro-tabs";
import { useSettingsText } from "./settings-language";

interface SettingsMascotIntro {
  scene: MascotScene;
  description: string;
  englishDescription?: string;
}

const introductions: Partial<Record<SettingsPageId, SettingsMascotIntro>> = {
  input: {
    scene: "input",
    description: "选择输入方案，调整选词与输出习惯。",
    englishDescription: "Choose input schemes and customize candidate selection and output.",
  },
  dictionary: {
    scene: "downloading",
    description: "管理词库、词条与常用表达。",
    englishDescription: "Manage dictionaries, personal entries, and quick phrases.",
  },
  shortcuts: {
    scene: "input",
    description: "查看按键速查，设置常用快捷键。",
    englishDescription: "Look up key combinations and change commonly used shortcuts.",
  },
  expression: {
    scene: "input",
    description: "设置标点、候选释义与翻译服务。",
    englishDescription: "Configure punctuation, candidate definitions, and translation services.",
  },
  handwriting: {
    scene: "notes",
    description: "设置手写识别与输入方式。",
    englishDescription: "Set up handwriting recognition and input.",
  },
  skin: {
    scene: "welcome",
    description: "选择皮肤与配色；候选窗口的布局、字体和显示方式在「候选窗口」中设置。",
    englishDescription:
      "Choose skins and colors. Layout, fonts, and display options are under Candidate Window.",
  },
  appearance: {
    scene: "welcome",
    description: "调整候选窗口的布局、字体和显示方式；皮肤与配色在「主题」中设置。",
  },
  "floating-toolbar": { scene: "settings", description: "设置工具栏的显示与常用功能。" },
  "typing-statistics": {
    scene: "notes",
    description: "查看输入统计与使用习惯。",
    englishDescription: "View typing activity and habits.",
  },
  plugins: {
    scene: "settings",
    description: "管理插件与功能扩展。",
    englishDescription: "Manage plugins and extensions.",
  },
  ai: { scene: "notes", description: "配置候选辅助与文本处理服务。" },
  account: {
    scene: "sync",
    description: "管理账号与跨设备设置同步。",
    englishDescription: "Manage your account and sync settings across devices.",
  },
  community: {
    scene: "welcome",
    description: "发现主题、词库与社区作品。",
    englishDescription: "Explore themes, dictionaries, and other community creations.",
  },
  developer: { scene: "settings", description: "检查输入法状态与维护工具。" },
  mcp: { scene: "settings", description: "配置 AI 助手与输入法的连接。" },
  "usage-reporting": { scene: "privacy", description: "了解匿名使用统计发送哪些内容。" },
  privacy: { scene: "privacy", description: "查看数据处理方式与隐私设置。" },
};

const tabIntroductions: {
  [Page in keyof SettingsIntroTabs]: Record<SettingsIntroTabs[Page], SettingsMascotIntro>;
} = {
  voice: {
    input: { scene: "notes", description: "配置语音识别、服务与输入快捷键。" },
    recording: { scene: "settings", description: "调整录音提示音与录音期间的静音行为。" },
  },
  "screen-keyboard": {
    keyboard: {
      scene: "input",
      description: "调整屏幕键盘布局与外观。",
      englishDescription: "Adjust the on-screen keyboard layout and appearance.",
    },
    handwriting: {
      scene: "notes",
      description: "设置手写识别与输入方式。",
      englishDescription: "Set up handwriting recognition and input.",
    },
  },
  tools: {
    clipboard: {
      scene: "sync",
      description: "设置剪贴板历史的保存与云端同步。",
      englishDescription: "Manage clipboard history and cloud sync.",
    },
    history: {
      scene: "notes",
      description: "查看、复制和管理已保存的剪贴板记录。",
      englishDescription: "View, copy, and manage saved clipboard entries.",
    },
  },
};

/** 桌面常用设置页的场景插画与简短引导；关于页已有品牌卡，对话等工具页保留完整操作空间。 */
export function settingsMascotIntro(page: SettingsPageId, tabs: SettingsIntroTabs) {
  if (page === "voice") return tabIntroductions.voice[tabs.voice];
  if (page === "screen-keyboard")
    return tabIntroductions["screen-keyboard"][tabs["screen-keyboard"]];
  if (page === "tools") return tabIntroductions.tools[tabs.tools];
  return introductions[page];
}

/** 内容区页首保留原标题与返回操作，插画只占自己的列，不遮挡表单或导航。 */
export function SettingsMascotIntro({
  scene,
  description,
  englishDescription,
  children,
}: SettingsMascotIntro & { children?: ReactNode }) {
  const text = useSettingsText();
  return (
    <div
      data-settings-mascot-intro=""
      className="mb-5 flex min-h-20 items-center justify-between gap-5 px-1 max-phone:mb-3 max-phone:min-h-14 max-phone:gap-3 [@media(max-height:700px)]:mb-3 [@media(max-height:700px)]:min-h-14 [@media(max-height:700px)]:gap-3 [&_header]:mb-1.5"
    >
      <div className="min-w-0 flex-1">
        {children}
        <p className="m-0 text-[13px] leading-relaxed text-secondary">
          {text(description, englishDescription ?? description)}
        </p>
      </div>
      <MascotIllustration
        scene={scene}
        size={80}
        className="shrink-0 max-phone:size-14 [@media(max-height:700px)]:size-14"
      />
    </div>
  );
}
