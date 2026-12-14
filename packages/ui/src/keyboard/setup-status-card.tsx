import { useContext, useLayoutEffect, useState } from "react";
import { SettingsLanguageContext, useSettingsText } from "../settings/settings-language";
import type { Preferences } from "../core/preferences-model";
import type { ImeSetupClient, ImeSetupState, OobeClient, OobeState } from "../core/host-contracts";
import { MsimeMark } from "../core/brand-logo";
import { CheckGlyph } from "../core/check-glyph";
import { FluentIcon } from "../core/fluent-icons";
import { touchKeyboardSchemeTitle } from "../settings/touch-keyboard-scheme-helpers";
import { useHostAction } from "../core/use-host-action";

/** 设置引导界面调用的宿主操作：两个设置步骤，以及宿主自己的设置状态。 */
export interface SetupActions {
  /** 完成共享 OOBE 契约中的资源准备步骤。 */
  prepareResources?: () => Promise<void>;
  openSystemKeyboardSettings?: () => Promise<void>;
  showInputMethodPicker?: () => Promise<void>;
  setup?: ImeSetupClient;
  oobe?: OobeClient;
}

/**
 * 宿主的设置状态：界面挂载时读一次，之后通过宿主的变更通知保持最新（比如从系统设置返回时）。宿主能回答之前为 null，没有设置客户端的宿主始终为 null。
 *
 * 先订阅再读取，两者之间发生的变化不会丢；两步都放在 layout effect 里，已经知道答案的宿主一帧也不会显示「检查中」。
 */
export function useImeSetupState(setup: ImeSetupClient | undefined): ImeSetupState | null {
  const [state, setState] = useState<{ client: ImeSetupClient; value: ImeSetupState | null }>();
  useLayoutEffect(() => {
    if (!setup) return;
    const unsubscribe = setup.subscribe((value) => setState({ client: setup, value }));
    setState({ client: setup, value: setup.read() });
    return unsubscribe;
  }, [setup]);
  // 从界面已不再持有的客户端读到的状态，不是这个宿主的答案。
  return state && state.client === setup ? state.value : null;
}

/** 读取跨平台 OOBE 快照；与输入法系统状态一样，先订阅再读取避免漏掉变化。 */
export function useOobeState(oobe: OobeClient | undefined): OobeState | null {
  const [state, setState] = useState<{ client: OobeClient; value: OobeState | null }>();
  useLayoutEffect(() => {
    if (!oobe) return;
    const unsubscribe = oobe.subscribe((value) => setState({ client: oobe, value }));
    setState({ client: oobe, value: oobe.read() });
    const refresh = () => oobe.refresh?.();
    const visible = () => {
      if (document.visibilityState === "visible") refresh();
    };
    window.addEventListener("focus", refresh);
    window.addEventListener("pageshow", refresh);
    document.addEventListener("visibilitychange", visible);
    refresh();
    return () => {
      unsubscribe();
      window.removeEventListener("focus", refresh);
      window.removeEventListener("pageshow", refresh);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [oobe]);
  return state && state.client === oobe ? state.value : null;
}

/** 桌面设置页没有移动端首页卡片，未完成的准备仍需有持续可达的处理入口。 */
export function OobeStatusNotice({ client }: { client?: OobeClient }) {
  const state = useOobeState(client);
  const run = useHostAction();
  const message =
    state?.resourcesReady === false
      ? "运行资源尚未准备好"
      : state?.preferencesSaved === false
        ? "无法读取偏好设置，请重新打开设置并按提示恢复"
        : state?.systemEnabled === false
          ? "水杉输入法尚未加入系统输入法列表"
          : state?.systemCurrent === false
            ? "当前使用的是其他输入法，可在系统输入法菜单中切换到水杉"
            : null;
  const repair = state?.resourcesReady === false;
  // 偏好读不出来时宿主没有能恢复它的入口：openSetup 打开的是系统的输入法配置，与偏好无关，按了只会让用户以为在修复，所以只留「重新检查」。
  const unreadablePreferences = !repair && state?.preferencesSaved === false;
  const action = repair
    ? client?.prepareResources
    : unreadablePreferences
      ? undefined
      : client?.openSetup;
  const actionLabel = repair
    ? "修复运行资源"
    : state?.systemEnabled === false
      ? "去添加"
      : "检查设置";
  if (!message) return null;
  return (
    <div
      role="status"
      className="mb-4 flex flex-wrap items-center gap-3 rounded-lg border border-[var(--p-sep)] bg-[var(--p-card)] p-3 text-sm"
    >
      <span className="flex-1">{message}</span>
      {action && (
        <button type="button" onClick={() => run(action)}>
          {actionLabel}
        </button>
      )}
      {client?.refresh && (
        <button type="button" onClick={() => client.refresh?.()}>
          重新检查
        </button>
      )}
    </div>
  );
}

/** 把本输入法设为默认的操作。系统选择器只列出已启用的输入法，所以第一步完成前改为打开系统的输入法列表，与 Android 的 `ImeSetup.makeDefault` 一致。 */
export function makeDefaultAction(
  actions: SetupActions | undefined,
  state: ImeSetupState | null,
): (() => Promise<void>) | undefined {
  if (state?.enabled === false) return actions?.openSystemKeyboardSettings;
  return actions?.showInputMethodPicker;
}

const pendingBadge =
  "flex size-5 shrink-0 items-center justify-center rounded-full bg-[#FF9500] text-[12px] font-bold text-white";

/** 检查项前的 20px 标记：完成时是强调色对勾，待处理时是橙色的 !，宿主还没回答时是空圆环。 */
function CheckBadge({ done }: { done: boolean | null }) {
  if (done === true)
    return (
      <span
        className="flex size-5 shrink-0 items-center justify-center rounded-full bg-[var(--accent-color)] [color:var(--p-on-accent,#FFFFFF)]"
        aria-hidden="true"
      >
        <CheckGlyph size={12} />
      </span>
    );
  if (done === false)
    return (
      <span className={pendingBadge} aria-hidden="true">
        !
      </span>
    );
  return (
    <span
      className="size-5 shrink-0 rounded-full [box-shadow:inset_0_0_0_1.5px_var(--p-hair,rgba(127,127,127,0.3))]"
      aria-hidden="true"
    />
  );
}

function SetupCheck({
  label,
  done,
  actionLabel,
  onAction,
}: {
  label: string;
  done: boolean | null;
  actionLabel: string;
  onAction?: () => void;
}) {
  const text = useSettingsText();
  return (
    <div className="flex min-h-5 items-center gap-2.5 text-[14px]">
      <CheckBadge done={done} />
      <span className="min-w-0 flex-1">
        {label}
        <span className="sr-only">
          {done === true
            ? text("，已完成", ", done")
            : done === false
              ? text("，未完成", ", pending")
              : ""}
        </span>
      </span>
      {onAction && (
        <button
          type="button"
          className="m-0 shrink-0 cursor-pointer border-0 bg-transparent p-0 text-[14px] [font-family:inherit] [color:var(--p-accent-text,var(--accent-color))] active:opacity-70"
          onClick={onAction}
        >
          {actionLabel}
        </button>
      )}
    </div>
  );
}

/**
 * 「首页」根页的状态卡片：水杉标志、设置是否已完成（下一行是当前方案）、两项设置检查及每项还需的步骤，以及「试用键盘」。应用名已经是页面的大标题，卡片不再写一遍。
 *
 * 宿主还没报告状态时首行显示「检查中」，检查项画空圆环、不提供步骤。完全没有设置客户端的宿主永远不会报告，所以那里的检查项两个步骤都提供，首行只显示方案，而不声称正在检查。
 */
export function SetupStatusCard({
  actions,
  preferences,
  onTry,
}: {
  actions?: SetupActions;
  preferences: Preferences;
  onTry: () => void;
}) {
  const state = useImeSetupState(actions?.setup);
  const oobe = useOobeState(actions?.oobe);
  const run = useHostAction();
  const reporting = Boolean(actions?.setup || actions?.oobe);
  const enabled = oobe ? oobe.systemEnabled : (state?.enabled ?? null);
  const current = oobe ? oobe.systemCurrent : (state?.current ?? null);
  const resources = oobe?.resourcesReady ?? null;
  const language = useContext(SettingsLanguageContext);
  const text = useSettingsText();
  const scheme = touchKeyboardSchemeTitle(preferences, language);
  const status =
    resources === false
      ? text("需要准备运行资源", "Resources need to be prepared")
      : enabled === true && current === true
        ? text("已启用", "Enabled")
        : enabled === false || current === false
          ? text("尚未完成设置", "Setup incomplete")
          : oobe
            ? text("请在系统设置中确认", "Check system settings")
            : reporting
              ? text("检查中", "Checking…")
              : null;
  // 检查待处理时提供对应步骤；宿主无法回答时始终提供。
  const offered = (done: boolean | null) =>
    done === false || (done === null && (!reporting || Boolean(oobe)));
  const enable = actions?.openSystemKeyboardSettings;
  const makeDefault = makeDefaultAction(actions, { enabled, current });
  const prepareResources = actions?.prepareResources ?? actions?.oobe?.prepareResources;

  return (
    <div
      className="flex flex-col gap-3.5 rounded-[20px] bg-[var(--p-group-bg)] p-4 [color:var(--p-text)]"
      role="group"
      aria-label={text("水杉输入法状态", "Metasequoia IME status")}
    >
      <div className="flex items-center gap-3">
        <span className="flex size-[52px] shrink-0 items-center justify-center" aria-hidden="true">
          <MsimeMark size={44} />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="text-[17px] font-semibold" role="status">
            {status ?? scheme}
          </span>
          {status && <span className="text-[13px] [color:var(--p-sub)]">{scheme}</span>}
        </div>
      </div>
      <div className="flex flex-col gap-2">
        {actions?.oobe && (
          <SetupCheck
            label={text("运行资源已准备", "Resources ready")}
            done={resources}
            actionLabel={text("立即准备", "Prepare")}
            onAction={
              resources === false && prepareResources ? () => run(prepareResources) : undefined
            }
          />
        )}
        <SetupCheck
          label={text("已在系统中启用", "Enabled in system settings")}
          done={enabled}
          actionLabel={text("去开启", "Enable")}
          onAction={offered(enabled) && enable ? () => run(enable) : undefined}
        />
        <SetupCheck
          label={text("设为默认输入法", "Default input method")}
          done={current}
          actionLabel={text("设为默认", "Set as Default")}
          onAction={offered(current) && makeDefault ? () => run(makeDefault) : undefined}
        />
      </div>
      <button
        type="button"
        className="mt-1 flex h-10 w-full cursor-pointer items-center justify-center gap-1.5 rounded-[24px] border-0 bg-[var(--accent-soft)] p-0 text-[15px] font-semibold [font-family:inherit] [color:var(--accent-color)] active:opacity-70"
        onClick={onTry}
      >
        <FluentIcon name="keyboard" size={16} />
        {text("试用键盘", "Try Keyboard")}
      </button>
    </div>
  );
}

/**
 * 鸿蒙 2in1 的设置警告，由外壳画在「输入」和「关于」顶部：一个橙色的 !，说明还缺什么以及修复它的那一步。两项检查都通过时不渲染，任一项未知时也不渲染，所以无法判断的宿主不会误报。
 */
export function SetupWarningStrip({ actions }: { actions?: SetupActions }) {
  const text = useSettingsText();
  const state = useImeSetupState(actions?.setup);
  const run = useHostAction();
  if (!state || state.enabled === null || state.current === null) return null;
  if (state.enabled && state.current) return null;
  const step = state.enabled
    ? {
        text: text("水杉输入法还不是默认输入法", "Metasequoia IME is not the default input method"),
        label: text("设为默认", "Set as Default"),
        action: actions?.showInputMethodPicker,
      }
    : {
        text: text(
          "水杉输入法尚未在「系统 → 输入法」中添加",
          "Metasequoia IME is not enabled in system settings",
        ),
        label: text("去添加", "Enable"),
        action: actions?.openSystemKeyboardSettings,
      };
  const { action } = step;
  return (
    <div
      className="mb-2 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-[20px] border border-solid border-[rgba(255,149,0,0.3)] bg-[rgba(255,149,0,0.12)] px-3.5 py-2.5 text-[13px] light-theme:border-[#FFD8A8] light-theme:bg-[#FFF4E5]"
      role="status"
    >
      <span
        className="flex size-[18px] shrink-0 items-center justify-center rounded-full bg-[#FF9500] text-[12px] font-bold text-white"
        aria-hidden="true"
      >
        !
      </span>
      <span className="min-w-[200px] flex-1">{step.text}</span>
      {action && (
        <button
          type="button"
          className="m-0 cursor-pointer whitespace-nowrap rounded-[20px] border-0 bg-[var(--accent-color)] px-3 py-1 text-[12px] [font-family:inherit] [color:var(--p-on-accent,#FFFFFF)] active:opacity-70"
          onClick={() => run(action)}
        >
          {step.label}
        </button>
      )}
    </div>
  );
}
