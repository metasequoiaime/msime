import { useEffect, useMemo, useState } from "react";
import { validFontFamily } from "./candidate-font-family";
import { useAsyncGeneration } from "../settings/use-async-generation";
export type FontChoice = string | { family: string; label: string; chinese: boolean };
export type FontCatalogReader = () => Promise<FontChoice[]>;
export function familyName(font: FontChoice) {
  return typeof font === "string" ? font : font.family;
}
export function fontLabel(font: FontChoice) {
  return typeof font === "string" ? font : font.label;
}
function isFontChoice(value: unknown): value is FontChoice {
  return (
    validFontFamily(value) ||
    (!!value &&
      typeof value === "object" &&
      "family" in value &&
      validFontFamily(value.family) &&
      "label" in value &&
      validFontFamily(value.label) &&
      "chinese" in value &&
      typeof value.chinese === "boolean")
  );
}
export function normalizeFontCatalog(value: unknown): FontChoice[] {
  if (!Array.isArray(value) || value.length > 16384 || !value.every(isFontChoice))
    throw new Error("invalid font catalog");
  // 本地化名称可能重名，去重与保存都只用原族名。旧宿主的字符串列表保留原排序。
  const unique = new Map(value.map((item) => [familyName(item), item]));
  const chinese = (font: FontChoice) => Number(typeof font !== "string" && font.chinese);
  const collator = new Intl.Collator("zh-Hans");
  return [...unique.values()].sort((a, b) => {
    if (typeof a === "string" && typeof b === "string") return a.localeCompare(b);
    return (
      chinese(b) - chinese(a) ||
      collator.compare(fontLabel(a), fontLabel(b)) ||
      familyName(a).localeCompare(familyName(b))
    );
  });
}
export function useFontCatalog(read?: FontCatalogReader) {
  const [requested, setRequested] = useState(false),
    [revision, setRevision] = useState(0);
  const key = useMemo(() => ({}), [read, revision]);
  const [result, setResult] = useState<{ key: object; fonts: FontChoice[]; failed?: boolean }>();
  const generation = useAsyncGeneration(read, revision, requested);
  useEffect(() => {
    const requestGeneration = generation.current;
    if (requested && read)
      void (async () => {
        try {
          const fonts = normalizeFontCatalog(await read());
          if (generation.current === requestGeneration) setResult({ key, fonts });
        } catch {
          if (generation.current === requestGeneration) setResult({ key, fonts: [], failed: true });
        }
      })();
  }, [read, key, requested, generation]);
  const current = result?.key === key ? result : undefined;
  const status = !read
    ? "unsupported"
    : !requested
      ? "idle"
      : !current
        ? "loading"
        : current.failed
          ? "failed"
          : "ready";
  return {
    fonts: current?.fonts ?? [],
    status,
    request: () => setRequested(true),
    refresh: () => {
      setRequested(true);
      setRevision((value) => value + 1);
    },
  };
}
