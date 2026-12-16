import { useSettingsText } from "../settings/settings-language";

/** 完整云词库目录与候选排序共用的编码方案。 */
export function CloudPinyinSchemeOptions() {
  const text = useSettingsText();
  return (
    <>
      <option value="pinyin">{text("全拼", "Full Pinyin")}</option>
      <option value="shuangpin">{text("双拼", "Double Pinyin")}</option>
    </>
  );
}

/** 完整云词库目录与候选排序共用的双拼方案。取值必须与 `crates/client-core/src/cloud/dictionary.rs` 中 `valid_candidate_query` 接受的方案一致。 */
export function CloudShuangpinProfileOptions() {
  const text = useSettingsText();
  return (
    <>
      <option value="xiaohe">{text("小鹤", "Xiaohe")}</option>
      <option value="ziranma">{text("自然码", "Ziranma")}</option>
      <option value="microsoft">{text("微软", "Microsoft")}</option>
      <option value="shoudao">{text("首道", "Shoudao")}</option>
      <option value="smart_abc">{text("智能 ABC", "Smart ABC")}</option>
    </>
  );
}
