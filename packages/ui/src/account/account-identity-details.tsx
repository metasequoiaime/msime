import { useId, type ReactNode } from "react";
import * as account from "./account-style";
import { ActionButton } from "../core/action-button";
import { ChevronGlyph } from "../core/chevron-glyph";
import { useSettingsText, type SettingsText } from "../settings/settings-language";

const englishProviderNames = new Map([
  ["apple", "Apple"],
  ["google", "Google"],
  ["huawei", "HUAWEI ID"],
  ["email", "Email"],
  ["phone", "Phone"],
  ["sms", "Phone"],
]);

export function accountProviderLabel(
  provider: string,
  label: string | undefined,
  text: SettingsText,
): string {
  const name = label ?? provider;
  return text(name, englishProviderNames.get(provider) ?? name);
}

export interface AccountIdentityDetailsProps {
  user: {
    id: string;
    createdAt: string;
    email?: string;
  };
  providers: string[];
  providerNames: Record<string, string>;
  copied?: boolean;
  onCopy: () => void;
}

/** 移动资料页和桌面对话框共用的账号信息列表。 */
export function AccountIdentityDetails({
  user,
  providers,
  providerNames,
  copied = false,
  onCopy,
}: AccountIdentityDetailsProps) {
  const text = useSettingsText();
  const createdAt = new Date(user.createdAt);
  const joined = Number.isNaN(createdAt.getTime())
    ? ""
    : createdAt.toLocaleDateString(text("zh-CN", "en"));
  return (
    <dl className={account.details}>
      <div>
        <dt>{text("账号 ID", "Account ID")}</dt>
        <dd>
          <ActionButton
            action={onCopy}
            className={account.copyId}
            label={copied ? text("已复制", "Copied") : `#${user.id.slice(0, 6).toUpperCase()}`}
          />
        </dd>
      </div>
      {user.email && (
        <div>
          <dt>{text("邮箱", "Email")}</dt>
          <dd>{user.email}</dd>
        </div>
      )}
      <div>
        <dt>{text("登录方式", "Sign-in methods")}</dt>
        <dd>
          {providers
            .map((provider) => accountProviderLabel(provider, providerNames[provider], text))
            .join(text("、", ", ")) || text("正在读取", "Loading")}
        </dd>
      </div>
      <div>
        <dt>{text("加入水杉", "Joined Metasequoia")}</dt>
        <dd>{joined}</dd>
      </div>
    </dl>
  );
}

/** 「个人资料」分组中的一行：标签、末端的值，点按有操作时还带一个箭头。 */
function ProfileRow({
  label,
  value,
  ariaLabel,
  disabled,
  onClick,
}: {
  label: string;
  value: string;
  ariaLabel?: string;
  disabled?: boolean;
  onClick?: () => void;
}) {
  const body = (
    <>
      <span className={account.profileRowLabel}>{label}</span>
      <span className={account.profileRowValue}>{value}</span>
      {onClick && <ChevronGlyph variant="profile" className={account.profileRowChevron} />}
    </>
  );
  if (!onClick) return <div className={account.profileRow}>{body}</div>;
  return (
    <button
      type="button"
      className={`${account.profileRow} ${account.profileRowButton}`}
      aria-label={ariaLabel}
      disabled={disabled}
      onClick={onClick}
    >
      {body}
    </button>
  );
}

/** HarmonyOS「个人资料」页中带标题的分组，卡片下可选附带脚注。 */
export function ProfileGroup({
  title,
  footer,
  children,
}: {
  title?: string;
  footer?: string;
  children: ReactNode;
}) {
  const titleId = useId();
  return (
    <section className={account.profileGroup} aria-labelledby={title ? titleId : undefined}>
      {title && (
        <h3 id={titleId} className={account.profileGroupTitle}>
          {title}
        </h3>
      )}
      <div className={account.profileRows}>{children}</div>
      {footer && <p className={account.profileGroupFooter}>{footer}</p>}
    </section>
  );
}

export interface AccountIdentityRowsProps {
  user: {
    id: string;
    email?: string;
  };
  /** 显示的昵称；用户未设置时回退为生成的昵称。 */
  name: string;
  /** 已关联的登录提供方；「登录方式」分组会等它们就绪，而不是去猜。 */
  providers: string[] | null;
  providerNames: Record<string, string>;
  disabled?: boolean;
  onRename: () => void;
  onCopyId: () => void;
}

/** HarmonyOS 手机「个人资料」页的「账号」和「登录方式」分组：「昵称」打开改名弹窗，「水杉 ID」点按复制自身，「邮箱」和每个已关联的提供方都是只读的。 */
export function AccountIdentityRows({
  user,
  name,
  providers,
  providerNames,
  disabled,
  onRename,
  onCopyId,
}: AccountIdentityRowsProps) {
  const text = useSettingsText();
  return (
    <>
      <ProfileGroup title={text("账号", "Account")}>
        <ProfileRow
          label={text("昵称", "Nickname")}
          value={name}
          ariaLabel={text(`昵称，${name}`, `Nickname, ${name}`)}
          disabled={disabled}
          onClick={onRename}
        />
        <ProfileRow
          label={text("水杉 ID", "Metasequoia ID")}
          value={user.id}
          ariaLabel={text(`复制水杉 ID，${user.id}`, `Copy Metasequoia ID, ${user.id}`)}
          onClick={onCopyId}
        />
        {user.email && <ProfileRow label={text("邮箱", "Email")} value={user.email} />}
      </ProfileGroup>
      {providers && providers.length > 0 && (
        <ProfileGroup
          title={text("登录方式", "Sign-in methods")}
          footer={text(
            "关联后可以用任意一种方式登录同一个账号",
            "Use any linked method to sign in to this account.",
          )}
        >
          {providers.map((provider) => (
            <ProfileRow
              key={provider}
              label={accountProviderLabel(provider, providerNames[provider], text)}
              value={text("已关联", "Linked")}
            />
          ))}
        </ProfileGroup>
      )}
    </>
  );
}
