import { useEffect, useRef, useState } from "react";
import { useDebouncedCallback } from "../core/use-debounced-callback";
import { useLatestRef } from "../core/use-latest-ref";
import { useAsyncGeneration } from "../settings/use-async-generation";
import { useSettingsText } from "../settings/settings-language";
import {
  normalizeCantoneseCode,
  normalizePinyinCode,
  validCantoneseCode,
  validPinyinCode,
} from "./dictionary-collections";
import type { DictionaryClient } from "./dictionary-contracts";
import type { DictionaryEntry } from "./dictionary-file";

/** 内置词库详情页一次读的词条数，与 Android 的词库详情页相同。 */
const ENTRY_PAGE_SIZE = 100;

export interface BuiltinDictionaryEntriesOptions {
  dictionary: Pick<DictionaryClient, "list">;
  /** 拼音词库，或只有自己加的词的粤语词库。缺省是拼音。 */
  kind?: "pinyin" | "cantonese";
  onNotice?: (message: string) => void;
}

/** 持有内置拼音词条（或个人粤语词条）的搜索、分页和请求归属，不依赖详情界面或提示容器。 */
export function useBuiltinDictionaryEntries({
  dictionary,
  kind = "pinyin",
  onNotice,
}: BuiltinDictionaryEntriesOptions) {
  const [query, setQuery] = useState("");
  const [entries, setEntries] = useState<DictionaryEntry[]>([]);
  const [more, setMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const generation = useAsyncGeneration(dictionary, query, kind);
  const nextOffset = useRef(0);
  const notice = useLatestRef(onNotice);
  const text = useLatestRef(useSettingsText());

  useEffect(() => {
    nextOffset.current = 0;
  }, [dictionary, query, kind]);

  const load = async (offset: number) => {
    const current = ++generation.current;
    setLoading(true);
    const cantonese = kind === "cantonese";
    const code = cantonese ? normalizeCantoneseCode(query) : normalizePinyinCode(query);
    const byCode =
      query.trim() !== "" && (cantonese ? validCantoneseCode(code) : validPinyinCode(code));
    try {
      const page = await dictionary.list(offset, ENTRY_PAGE_SIZE, kind, byCode ? code : undefined);
      if (current !== generation.current) return;
      // 不像拼音的搜索词按词语过滤已读出的词条，与 Android 的词库详情页相同。
      const found =
        query.trim() !== "" && !byCode
          ? page.entries.filter((entry) => entry.value.includes(query.trim()))
          : page.entries;
      nextOffset.current = offset + page.entries.length;
      setEntries((value) => (offset === 0 ? found : [...value, ...found]));
      setMore(page.has_more);
    } catch {
      if (current === generation.current) {
        notice.current?.(
          text.current("读取词条失败，请稍后重试。", "Could not load entries. Try again."),
        );
      }
    } finally {
      if (current === generation.current) setLoading(false);
    }
  };
  const { schedule: loadLater } = useDebouncedCallback(() => void load(0), query ? 250 : 0);
  useEffect(() => {
    loadLater();
  }, [loadLater, query, dictionary, kind]);

  return {
    query,
    setQuery,
    entries,
    more,
    loading,
    reload: () => load(0),
    loadMore: () => load(nextOffset.current),
  };
}
