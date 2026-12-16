import { useSettingsText } from "./settings-language";
import { SettingsGroupNote } from "./settings-group-note";
import type { ReactNode } from "react";
import { candidateTextColor } from "../candidate/candidate-text-color";
import { Row } from "../core/platform-controls";
import type { CustomCandidateColors } from "../theme/global-theme";
import { ActionButton } from "../core/action-button";

/** A colour slot of the custom theme's candidate palette (`custom_theme.candidate_colors`). */
export type CandidateColorKey = keyof CustomCandidateColors;

/** The custom theme's candidate colours; an unset or null slot follows the theme underneath. */
export type CandidateColorPreferences = CustomCandidateColors;

export interface CandidateColorsSectionProps {
  preferences: CandidateColorPreferences;
  previewTheme: "light" | "dark";
  showRowColors: boolean;
  showSelectionAppearance: boolean;
  showBorderColor: boolean;
  /** 宿主读用户选的编号色时显示「候选编号颜色」（`HostCapabilities.candidate_number_color`，缺省为显示）。桌面宿主的编号色固定跟随主题，不给这一行。 */
  showNumberColor?: boolean;
  linux: boolean;
  /** Sets or clears one slot. The settings model's `onCandidateColorChange` also selects the custom theme when a colour is chosen (see THEME_CONTRACT). */
  onChange: (key: CandidateColorKey, value: string | null) => void;
}

// Fcitx5 经典界面的主题格式没有编号色和强调色（platforms/linux/src/candidates/CandidateFcitxTheme.h），所以 Linux 上编号和强调色取色器只对 IBus 面板生效。X11 上的 Fcitx5 原生画布两者都画，宿主经 `candidate_selection_appearance`（`HostCapabilities::apply_linux_native_canvas`）报告它，那时不显示这条说明。
const linuxFcitxClassicColorNote =
  "Fcitx5 经典界面中编号跟随正文颜色、固定候选不单独着色，此项仅对 IBus 生效";

/** 自定义主题的一个颜色选择器：色块，以及一个把该颜色槽交还给底层主题的按钮。 */
export function CandidateColorRow({
  title,
  slot,
  value,
  fallback,
  onChange,
  description,
  resetLabel,
  pressed = true,
}: {
  title: string;
  slot: CandidateColorKey;
  value: string | null | undefined;
  fallback: string;
  onChange: (slot: CandidateColorKey, value: string | null) => void;
  description?: ReactNode;
  /** The reset button's own name; the text picker's is the bare 跟随主题, the name it has always had. */
  resetLabel?: string;
  /** The surface and border resets have never reported a pressed state, and a test of each pins that. */
  pressed?: boolean;
}) {
  const text = useSettingsText();
  const set = candidateTextColor(value);
  return (
    <Row title={title} description={description}>
      <span className="candidate-color-control">
        <input
          aria-label={title}
          type="color"
          value={set ?? fallback}
          onChange={(event) => onChange(slot, event.target.value)}
        />
        <ActionButton
          action={() => {
            if (set || !pressed) onChange(slot, null);
          }}
          ariaLabel={resetLabel}
          ariaPressed={pressed ? !set : undefined}
          className={`candidate-color-reset${set ? "" : " is-active"}`}
          label={text("跟随主题", "Follow theme")}
        />
      </span>
    </Row>
  );
}

/** The custom theme's candidate colour pickers on the 主题 page, shared by every settings host; rows of its 自定义主题 group. */
export function CandidateColorsSection({
  preferences,
  previewTheme,
  showRowColors,
  showSelectionAppearance,
  showBorderColor,
  showNumberColor = true,
  linux,
  onChange,
}: CandidateColorsSectionProps) {
  const text = useSettingsText();
  const light = previewTheme === "light";
  // Linux 上只有原生画布给出选中外观；没有它时候选窗由 classicui 或 IBus 面板画，编号和强调色只有 IBus 读。
  const classicColorNote =
    linux && !showSelectionAppearance
      ? text(
          linuxFcitxClassicColorNote,
          "Only IBus uses this color. The Fcitx5 classic interface uses the same color for candidate numbers and text, and does not color pinned candidates separately.",
        )
      : undefined;
  return (
    <>
      {/* 先是背景，然后是写在背景上的内容，再是一行可能处于的各种状态，最后是边框。 */}
      <CandidateColorRow
        title={text("候选表面色", "Candidate background color")}
        slot="surface"
        value={preferences.surface}
        fallback={light ? "#ffffff" : "#202020"}
        onChange={onChange}
        resetLabel={text("候选表面色跟随主题", "Reset candidate background color to theme")}
        pressed={false}
      />
      <CandidateColorRow
        title={text("候选文字颜色", "Candidate text color")}
        slot="text"
        value={preferences.text}
        fallback={light ? "#1a1a1a" : "#e9e8e8"}
        onChange={onChange}
      />
      {showNumberColor && (
        <CandidateColorRow
          title={text("候选编号颜色", "Candidate number color")}
          slot="number"
          value={preferences.number}
          fallback={light ? "#5f6368" : "#bdc1c6"}
          onChange={onChange}
          resetLabel={text("候选编号颜色跟随主题", "Reset candidate number color to theme")}
          description={classicColorNote}
        />
      )}
      {showRowColors ? (
        <>
          <CandidateColorRow
            title={text("候选强调色", "Candidate accent color")}
            slot="accent"
            value={preferences.accent}
            fallback={light ? "#1a73e8" : "#8ab4f8"}
            onChange={onChange}
            resetLabel={text("候选强调色跟随主题", "Reset candidate accent color to theme")}
            description={classicColorNote}
          />
          <CandidateColorRow
            title={text("候选选中色", "Candidate selection color")}
            slot="selected"
            value={preferences.selected}
            fallback={light ? "#e8e8e8" : "#3e3e3e"}
            onChange={onChange}
            resetLabel={text("候选选中色跟随主题", "Reset candidate selection color to theme")}
          />
          {/* #10740 维护者特许：迁移期 packages/ui 不加新设置，这一行是例外。没设时选中行文字照旧由选中色、皮肤和强调色推出。 */}
          <CandidateColorRow
            title={text("候选选中文字色", "Selected candidate text color")}
            slot="selected_text"
            value={preferences.selected_text}
            fallback="#ffffff"
            onChange={onChange}
            resetLabel={text(
              "候选选中文字色跟随主题",
              "Reset selected candidate text color to theme",
            )}
          />
        </>
      ) : (
        <SettingsGroupNote inline>
          {text(
            "当前宿主的候选窗口不支持强调或选中行颜色。",
            "This platform's candidate window does not support accent or selection colors.",
          )}
        </SettingsGroupNote>
      )}
      {showSelectionAppearance ? (
        <CandidateColorRow
          title={text("候选悬停色", "Candidate hover color")}
          slot="hover"
          value={preferences.hover}
          fallback={light ? "#ececec" : "#414141"}
          onChange={onChange}
          resetLabel={text("候选悬停色跟随主题", "Reset candidate hover color to theme")}
        />
      ) : (
        <SettingsGroupNote inline>
          {/* Linux 的边框色跟随主题（`candidate_border_color` 为假）时没有边框取色器，说明只讲悬停。 */}
          {linux
            ? showBorderColor
              ? text(
                  "悬停颜色不支持；边框仅在 Fcitx5 经典界面绘制，IBus 候选窗口无边框。",
                  "Hover colors are unavailable. Only the Fcitx5 classic interface draws the border.",
                )
              : text(
                  "悬停颜色不支持：Linux 的候选面板没有悬停状态。",
                  "The Linux candidate window does not use hover colors.",
                )
            : text(
                "当前宿主的候选窗口不支持悬停或边框颜色。",
                "This platform's candidate window does not support hover or border colors.",
              )}
        </SettingsGroupNote>
      )}
      {showBorderColor && (
        <CandidateColorRow
          title={text("候选边框色", "Candidate border color")}
          slot="border"
          value={preferences.border}
          fallback={light ? "#dedede" : "#303030"}
          onChange={onChange}
          resetLabel={text("候选边框色跟随主题", "Reset candidate border color to theme")}
          pressed={false}
        />
      )}
    </>
  );
}
