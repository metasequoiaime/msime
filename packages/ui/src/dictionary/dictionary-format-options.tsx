import { useSettingsText, type SettingsText } from "../settings/settings-language";

export interface DictionaryFormatOptionsProps {
  pinyin: boolean;
  rime?: boolean;
  /** 宿主能把搜狗细胞词库转成文本（`DictionaryClient.scelText`），而且当前是拼音词库。 */
  scel?: boolean;
}

/** 本地与云端词库导入共用的文件格式选项。写成返回 Fragment 的普通函数，鸿蒙手机的 `SelectRow` 才能从中读出面板选项。 */
export function dictionaryFormatOptions(
  { pinyin, rime = false, scel = false }: DictionaryFormatOptionsProps,
  text: SettingsText = (chinese) => chinese,
) {
  return (
    <>
      <option value="standard">{text("词在前（标准 TSV）", "Word first (standard TSV)")}</option>
      <option value="windows">{text("编码在前（Windows TSV）", "Code first (Windows TSV)")}</option>
      {rime && <option value="rime">Rime userdb / dict.yaml</option>}
      {pinyin && (
        <option value="hans">
          {text("汉字自动注音（仅导入）", "Chinese text with automatic Pinyin (import only)")}
        </option>
      )}
      {scel && (
        <option value="scel">
          {text("搜狗细胞词库 .scel（仅导入）", "Sogou .scel dictionary (import only)")}
        </option>
      )}
    </>
  );
}

/** 以组件形式提供同一组文件格式选项，供原生 select 使用。 */
export function DictionaryFormatOptions(props: DictionaryFormatOptionsProps) {
  return dictionaryFormatOptions(props, useSettingsText());
}
