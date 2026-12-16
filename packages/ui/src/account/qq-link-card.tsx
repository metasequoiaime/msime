import { useEffect, useState } from "react";
import { ActionButton } from "../core/action-button";
import { errorCode } from "../core/error-code";
import { formatDateTime } from "../core/format-date";
import { StatusMessage } from "../core/status-message";
import { InfoTip } from "../core/info-tip";
import { useSettingsText, type SettingsText } from "../settings/settings-language";
import { accountMessage } from "./account-errors";
import type { AccountQqLink, QqLinksClient } from "./account-model";
import { useAccountAction } from "./account-operation";
import * as account from "./account-style";
import { MeSubpageHeader } from "./mobile-download-page";

/** 绑定失败时的说法；其余错误沿用账号页的通用说法。 */
export function qqLinkMessage(error: unknown, text: SettingsText = (chinese) => chinese): string {
  switch (errorCode(error)) {
    case "account_invalid":
      return text("绑定码是 8 位数字，请检查后重试。", "Enter an 8-digit linking code.");
    case "account_qq_link_code_not_found":
      return text(
        "绑定码不对或已过期（10 分钟内有效，只能用一次）。请在 QQ 群里重新发 /bind 拿一个新的。",
        "The code is invalid or expired. Send /bind again in the QQ group. Codes expire after 10 minutes and work once.",
      );
    case "account_qq_link_limit":
      return text(
        "这个账号已经绑定了 10 个 QQ 群友，先解绑一个再试。",
        "This account already has 10 QQ links. Unlink one and try again.",
      );
    case "account_rate_limited":
      return text("尝试次数太多，请一小时后再试。", "Too many attempts. Try again in an hour.");
  }
  return accountMessage(error, text);
}

type QqLinkFeedback = "linked" | "unlinked" | { error: unknown };

/**
 * 账号页的「绑定 QQ 群助手」：输入机器人给的绑定码，列出已有的绑定，可以解绑。绑定后在 QQ 群里 @机器人 发 /stats 能看到打字数据，数据来自打字统计页的「上传到云端」。
 */
export function QqLinkCard({
  client,
  userId,
  showHeading = true,
}: {
  client: QqLinksClient;
  userId: string;
  showHeading?: boolean;
}) {
  const text = useSettingsText();
  const [links, setLinks] = useState<AccountQqLink[] | null>(null);
  const [code, setCode] = useState("");
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState<QqLinkFeedback | null>(null);
  const { busy, mounted, clientGeneration, perform } = useAccountAction(
    client,
    setError,
    () => setFeedback(null),
    userId,
  );

  const isCurrent = (generation: number) =>
    mounted.current && clientGeneration.current === generation;

  const clearMessage = () => {
    setError("");
    setFeedback(null);
  };

  // 后续刷新沿用绑定或解绑开始时的代次，不能替旧操作认领当前账号。
  const reload = async (current = clientGeneration.current) => {
    if (!isCurrent(current)) return;
    const next = await client.list();
    if (isCurrent(current)) setLinks(next);
  };

  useEffect(() => {
    setLinks(null);
    setCode("");
    setAdding(false);
    clearMessage();
    void perform(reload, { allowBusy: true });
  }, [client, userId]);

  const digits = code.replace(/[\s-]/g, "");
  const redeem = () => {
    if (busy) return;
    void perform(async () => {
      const current = clientGeneration.current;
      try {
        await client.redeem(digits);
      } catch (error) {
        // 绑定码的几种失败各有说法，不交给通用的账号错误。
        if (isCurrent(current)) setFeedback({ error });
        return;
      }
      if (!isCurrent(current)) return;
      setCode("");
      await reload(current);
      if (isCurrent(current)) {
        setAdding(false);
        setFeedback("linked");
      }
    });
  };
  const hasLinks = Boolean(links?.length);
  const showForm = links !== null && (!hasLinks || adding);
  const heading = hasLinks
    ? text("QQ 群助手", "QQ group assistant")
    : text("绑定 QQ 群助手", "Link QQ group assistant");
  const help = showForm
    ? text(
        "在水杉输入法的 QQ 群里 @机器人 发 /bind，把收到的 8 位绑定码填在这里。绑定后发 /stats 能看到你的打字数据（先在「打字统计」页打开「上传到云端」）；机器人在群里的回复所有人都看得到。",
        "Mention the bot with /bind in the Metasequoia IME QQ group, then enter its 8-digit code. After linking, turn on cloud uploads in Typing Stats and send /stats to see your stats. Everyone in the group can see the bot’s reply.",
      )
    : hasLinks
      ? text(
          "已绑定。在 QQ 群里 @机器人 发 /stats 就能看到你的打字数据（先在「打字统计」页打开「上传到云端」）；机器人在群里的回复所有人都看得到。",
          "Turn on cloud uploads in Typing Stats, then mention the bot with /stats in the QQ group. Everyone in the group can see the bot’s reply.",
        )
      : undefined;
  const notices = {
    linked: text("绑定成功。", "QQ account linked."),
    unlinked: text("已解绑。", "QQ account unlinked."),
  };
  const message =
    error ||
    (typeof feedback === "string"
      ? notices[feedback]
      : feedback && qqLinkMessage(feedback.error, text));

  return (
    <section className={`${account.section} ${account.stack}`}>
      {showHeading ? (
        // 怎么绑定、绑定后能做什么：收进标题旁的「?」，不常驻卡片；没有标题时（页面标题已经是它）照旧画在原处。
        <div className="flex items-center gap-1.5">
          <h2 className={account.heading}>{heading}</h2>
          {help && <InfoTip subject={heading}>{help}</InfoTip>}
        </div>
      ) : (
        help && <p className={account.note}>{help}</p>
      )}
      {showForm && (
        <>
          <label className={account.field}>
            {text("绑定码", "Linking code")}
            <input
              className={account.input}
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={10}
              placeholder={text("8 位数字", "8 digits")}
              value={code}
              disabled={busy}
              onChange={(event) => setCode(event.target.value)}
            />
          </label>
          <div className={account.actionRow}>
            <ActionButton
              action={redeem}
              ariaBusy={busy}
              className={account.primary}
              disabled={busy || !/^[0-9]{8}$/.test(digits)}
              label={text("绑定", "Link")}
            />
            {hasLinks && (
              <button
                type="button"
                className="secondary"
                disabled={busy}
                onClick={() => {
                  setAdding(false);
                  setCode("");
                  clearMessage();
                }}
              >
                {text("取消", "Cancel")}
              </button>
            )}
          </div>
        </>
      )}
      {hasLinks && (
        <ul
          className="m-0 flex list-none flex-col gap-2 p-0"
          aria-label={text("已绑定的 QQ 群友", "Linked QQ accounts")}
        >
          {links?.map((link) => (
            <li key={link.id} className="flex items-center justify-between gap-3">
              <span className={account.muted}>
                {text(
                  `绑定于 ${formatDateTime(link.createdAt)}`,
                  `Linked on ${formatDateTime(link.createdAt, "en")}`,
                )}
              </span>
              <ActionButton
                action={() =>
                  void perform(async () => {
                    const current = clientGeneration.current;
                    await client.remove(link.id);
                    if (!isCurrent(current)) return;
                    await reload(current);
                    if (isCurrent(current)) setFeedback("unlinked");
                  })
                }
                className="secondary"
                disabled={busy}
                label={text("解绑", "Unlink")}
              />
            </li>
          ))}
        </ul>
      )}
      {hasLinks && !adding && (
        <div className={account.actionRow}>
          <button
            type="button"
            className="secondary"
            disabled={busy}
            onClick={() => {
              setAdding(true);
              clearMessage();
            }}
          >
            {text("绑定其他 QQ", "Link another QQ account")}
          </button>
        </div>
      )}
      {links === null && !busy && message && (
        <ActionButton
          action={() => perform(reload)}
          className="secondary"
          label={text("重试", "Retry")}
        />
      )}
      {busy && <StatusMessage role="status">{text("正在处理…", "Working…")}</StatusMessage>}
      {message && <StatusMessage role="status">{message}</StatusMessage>}
    </section>
  );
}

/** 触屏「我的 → 同步 → 绑定 QQ 群助手」二级页，与 Android 的独立页面保持同一导航层级。 */
export function MobileQqLinksPage({
  client,
  userId,
  onBack,
}: {
  client: QqLinksClient;
  userId: string;
  onBack: () => void;
}) {
  const text = useSettingsText();
  return (
    <div className={account.subpage}>
      <MeSubpageHeader title={text("绑定 QQ 群助手", "QQ group assistant")} onBack={onBack} />
      <QqLinkCard client={client} userId={userId} showHeading={false} />
    </div>
  );
}
