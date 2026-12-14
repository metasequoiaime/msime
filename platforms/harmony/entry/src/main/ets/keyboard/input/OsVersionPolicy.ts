/** 设置应用报告用户可核对的软件版本，账号诊断仍读底层系统版本。 */
const MAX_VERSION_CHARACTERS = 64;

export class OsVersionPolicy {
  /** 设置页和反馈报告用系统「软件更新」展示的产品版本，取不到才退回底层系统构建版本。 */
  static settingsVersion(
    displayVersion: string | undefined,
    osFullName: string | undefined,
  ): string | null {
    const value = OsVersionPolicy.versionField(displayVersion);
    if (value === null) return OsVersionPolicy.release(osFullName);
    // 产品版本可以带机型前缀、括号中的构建信息或末尾的 SP 标记，只取四段软件版本号。
    const product = /^(?:[A-Z0-9-]+\s+)?(\d+\.\d+\.\d+\.\d+)(?:\s*(?:\([^()]+\)|SP\d+))?$/i.exec(
      value,
    );
    return product === null ? OsVersionPolicy.release(osFullName) : product[1];
  }

  /** 从系统版本字段读出构建版本，没有有效数值时返回 null。 */
  static release(osFullName: string | undefined): string | null {
    const trimmed = OsVersionPolicy.versionField(osFullName);
    if (trimmed === null) return null;
    // 页面会加上平台名称；这里去掉系统版本字段中首个连字符之前的名称。
    const separator = trimmed.indexOf("-");
    const version = separator < 0 ? trimmed : trimmed.slice(separator + 1).trim();
    if (version.length === 0) return null;
    return /[0-9]/.test(version) ? version : null;
  }

  private static versionField(value: string | undefined): string | null {
    if (typeof value !== "string" || value.length > MAX_VERSION_CHARACTERS) return null;
    // eslint-disable-next-line no-control-regex
    if (/[\u0000-\u001f\u007f]/.test(value)) return null;
    const trimmed = value.trim();
    return trimmed.length === 0 ? null : trimmed;
  }
}
