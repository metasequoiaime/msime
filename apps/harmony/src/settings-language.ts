import { settingsLanguage, type SettingsLanguage } from "@msime/ui";
import { useEffect, useState } from "react";

interface LanguageBridge {
  settingsLanguage(): string;
}

/** 从原生应用配置读取语言。重新聚焦时更新显示，不重建页面，也不重新读取输入偏好。 */
export function useHarmonySettingsLanguage(native: LanguageBridge): SettingsLanguage {
  const read = () => {
    try {
      return settingsLanguage(native.settingsLanguage());
    } catch {
      return "zh-CN";
    }
  };
  const [language, setLanguage] = useState<SettingsLanguage>(read);
  useEffect(() => {
    const refresh = () => setLanguage(read());
    const visible = () => {
      if (document.visibilityState === "visible") refresh();
    };
    refresh();
    window.addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", visible);
    return () => {
      window.removeEventListener("focus", refresh);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [native]);
  useEffect(() => {
    document.documentElement.lang = language;
    document.title = language === "en" ? "Metasequoia IME Settings" : "水杉输入法 · 设置";
  }, [language]);
  return language;
}
