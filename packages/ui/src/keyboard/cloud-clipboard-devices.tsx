import * as cloud from "./cloud-panel-style";
import type { CloudClipboardDeviceShape } from "./cloud-response";
import { formatDateTime } from "../core/format-date";
import { useSettingsText, type SettingsText } from "../settings/settings-language";

/** 设备登记时间，读不出来时原样显示。 */
function registeredAt(value: string, text: SettingsText): string {
  const time = Date.parse(value);
  return Number.isNaN(time) ? value : formatDateTime(time, text("", "en") || undefined);
}

function deviceName(device: CloudClipboardDeviceShape, text: SettingsText): string {
  return device.name || text("未命名设备", "Unnamed device");
}

/** 本机还没有获准时代替条目列表显示：本机的核对码、去哪里允许，以及找不到可以允许的设备时的重置。 */
export function CloudClipboardPendingNotice({
  code,
  busy,
  onRefresh,
  onReset,
}: {
  code: string;
  busy: boolean;
  onRefresh: () => void;
  onReset: () => void;
}) {
  const text = useSettingsText();
  const codeLabel = text("本设备核对码", "Verification code for this device");
  return (
    <section
      className={cloud.clipboardSection}
      aria-label={text("本设备等待允许", "Device approval pending")}
    >
      <p className={cloud.clipboardSectionTitle}>
        {text("本设备还没有获准使用云剪贴板", "This device is waiting for approval")}
      </p>
      <p className={cloud.clipboardNote}>{codeLabel}</p>
      <p className={cloud.clipboardCode} aria-label={codeLabel}>
        {code}
      </p>
      <p className={cloud.clipboardNote}>
        {text(
          "在一台已在使用云剪贴板的设备上打开「云剪贴板」，确认那里显示的核对码与上面完全一致后点「允许」，再回到这里点「刷新」。",
          "Open Cloud Clipboard on an approved device. Confirm both verification codes match, choose Allow there, then Refresh here.",
        )}
      </p>
      <div className={cloud.clipboardActions}>
        <button type="button" className={cloud.clipboardButton} disabled={busy} onClick={onRefresh}>
          {text("刷新", "Refresh")}
        </button>
        <button type="button" className={cloud.clipboardDelete} disabled={busy} onClick={onReset}>
          {text("重置云剪贴板", "Reset Cloud Clipboard")}
        </button>
      </div>
      <p className={cloud.clipboardNote}>
        {text(
          "没有可以用来允许的设备时可以重置：云端的全部条目会被清空，其他设备都需要重新允许。",
          "If you have no approved device, you can reset Cloud Clipboard. Resetting clears all cloud entries and requires approving other devices again.",
        )}
      </p>
    </section>
  );
}

/** 等待本机允许的设备。允许之前要让用户对照两台设备上的核对码。 */
export function CloudClipboardWaitingDevices({
  devices,
  count,
  busy,
  onApprove,
  onReject,
  onShow,
}: {
  /** 已取到的待允许设备；还没取到时为 `null`，只显示数量。 */
  devices: CloudClipboardDeviceShape[] | null;
  count: number;
  busy: boolean;
  onApprove: (device: CloudClipboardDeviceShape) => void;
  onReject: (device: CloudClipboardDeviceShape) => void;
  onShow: () => void;
}) {
  const text = useSettingsText();
  const total = devices ? devices.length : count;
  return (
    <section
      className={cloud.clipboardAttention}
      aria-label={text("等待允许的设备", "Devices awaiting approval")}
    >
      <p className={cloud.clipboardSectionTitle}>
        {text(
          `有 ${total} 台设备请求使用云剪贴板`,
          `${total === 1 ? "1 device has" : `${total} devices have`} requested access to Cloud Clipboard`,
        )}
      </p>
      <p className={cloud.clipboardNote}>
        {text(
          "核对两台设备上的核对码一致再允许；不认识的设备请拒绝。允许后，这台设备就能读取和上传云剪贴板。",
          "Make sure the verification codes match before you approve a device. Deny devices you don’t recognize. Approved devices can read and upload cloud clipboard entries.",
        )}
      </p>
      {devices ? (
        devices.map((device) => (
          <article className={cloud.clipboardDevice} key={device.device_id}>
            <div className={cloud.clipboardDeviceInfo}>
              <span>{deviceName(device, text)}</span>
              <small>
                {text(
                  `${registeredAt(device.created_at, text)} 登记`,
                  `Registered ${registeredAt(device.created_at, text)}`,
                )}
              </small>
              <span
                className={cloud.clipboardCode}
                aria-label={text(
                  `${deviceName(device, text)} 的核对码`,
                  `Verification code for ${deviceName(device, text)}`,
                )}
              >
                {device.code}
              </span>
            </div>
            <div className={cloud.clipboardActions}>
              <button
                type="button"
                className={cloud.clipboardSubmit}
                aria-label={text(
                  `允许 ${deviceName(device, text)}`,
                  `Allow ${deviceName(device, text)}`,
                )}
                disabled={busy}
                onClick={() => onApprove(device)}
              >
                {text("允许", "Allow")}
              </button>
              <button
                type="button"
                className={cloud.clipboardDelete}
                aria-label={text(
                  `拒绝 ${deviceName(device, text)}`,
                  `Deny ${deviceName(device, text)}`,
                )}
                disabled={busy}
                onClick={() => onReject(device)}
              >
                {text("拒绝", "Deny")}
              </button>
            </div>
          </article>
        ))
      ) : (
        <div className={cloud.clipboardActions}>
          <button type="button" className={cloud.clipboardButton} disabled={busy} onClick={onShow}>
            {text("查看设备", "View devices")}
          </button>
        </div>
      )}
    </section>
  );
}

/** 已获准的设备，本机以外的可以移除；最后是重置云剪贴板。 */
export function CloudClipboardDeviceList({
  devices,
  busy,
  onRemove,
  onReset,
}: {
  devices: CloudClipboardDeviceShape[];
  busy: boolean;
  onRemove: (device: CloudClipboardDeviceShape) => void;
  onReset: () => void;
}) {
  const text = useSettingsText();
  const approved = devices.filter((device) => device.approved || device.current);
  return (
    <section
      className={cloud.clipboardSection}
      aria-label={text("云剪贴板设备", "Cloud Clipboard devices")}
    >
      <p className={cloud.clipboardSectionTitle}>{text("已允许的设备", "Approved devices")}</p>
      {approved.map((device) => (
        <article className={cloud.clipboardDevice} key={device.device_id}>
          <div className={cloud.clipboardDeviceInfo}>
            <span>
              {deviceName(device, text)}
              {device.current ? text("（本机）", " (this device)") : ""}
            </span>
            <small>
              {text(
                `${registeredAt(device.created_at, text)} 登记`,
                `Registered ${registeredAt(device.created_at, text)}`,
              )}
            </small>
          </div>
          {!device.current && (
            <button
              type="button"
              className={cloud.clipboardDelete}
              aria-label={text(
                `移除 ${deviceName(device, text)}`,
                `Remove ${deviceName(device, text)}`,
              )}
              disabled={busy}
              onClick={() => onRemove(device)}
            >
              {text("移除", "Remove")}
            </button>
          )}
        </article>
      ))}
      <p className={cloud.clipboardNote}>
        {text(
          "移除设备或重置云剪贴板都会清空云端条目并更换密钥，其他设备都需要在本设备上重新允许。",
          "Removing a device or resetting Cloud Clipboard clears all cloud entries and rotates the key. Approve your other devices again from this device.",
        )}
      </p>
      <div className={cloud.clipboardActions}>
        <button type="button" className={cloud.clipboardDelete} disabled={busy} onClick={onReset}>
          {text("重置云剪贴板", "Reset Cloud Clipboard")}
        </button>
      </div>
    </section>
  );
}
