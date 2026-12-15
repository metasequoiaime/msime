import { useLayoutEffect, type ReactNode } from "react";
import type { SettingsClient } from "../../../../packages/ui/src/core/settings-client";
import { subscribeMediaQuery } from "../../../../packages/ui/src/core/media-query";
import { usePreferencesSnapshot } from "../../../../packages/ui/src/settings/use-preferences-snapshot";
import { useCandidatePreviewTheme } from "../../../../packages/ui/src/candidate/candidate-preview-theme";
import { panelSurfaceTheme, usePanelHost } from "./panel-host";

/** 三种桌面面板共用偏好订阅与宿主主题投影，入口只负责装配面板。 */
export function DesktopPanelTheme({
  preferences,
  surface,
  children,
}: {
  preferences: Pick<SettingsClient, "load" | "onPreferencesChanged" | "host">;
  surface: "handwriting" | "voice" | "emoji";
  children: (theme: "dark" | "light") => ReactNode;
}) {
  const snapshot = usePreferencesSnapshot(preferences);
  const host = usePanelHost(preferences.host);
  const surfaceTheme =
    surface === "handwriting"
      ? snapshot?.preferences.handwriting_theme
      : surface === "voice"
        ? snapshot?.preferences.voice_theme
        : snapshot?.preferences.emoji_theme;
  return children(
    useCandidatePreviewTheme(snapshot?.preferences.theme, panelSurfaceTheme(host, surfaceTheme)),
  );
}

/** 独立云面板的页面和传送到文档根部的对话框共用系统配色。 */
export function DesktopCloudPanelTheme({ children }: { children: ReactNode }) {
  useLayoutEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const media = window.matchMedia("(prefers-color-scheme: light)");
    const root = document.documentElement;
    const previous = root.getAttribute("data-theme");
    const apply = () => {
      root.dataset.theme = media.matches ? "light" : "dark";
    };
    apply();
    const unsubscribe = subscribeMediaQuery(media, apply);
    return () => {
      unsubscribe();
      if (previous === null) root.removeAttribute("data-theme");
      else root.setAttribute("data-theme", previous);
    };
  }, []);
  return children;
}
