import { SettingsGroupNote } from "./settings-group-note";
import { useEffect, useState } from "react";
import { GroupList } from "../core/platform-controls";
import { SummaryRow } from "./summary-row";
import { useAsyncGeneration } from "./use-async-generation";
import { useSettingsText } from "./settings-language";

import type { DictionaryManifest } from "../dictionary/dictionary-contracts";
export type { DictionaryManifest } from "../dictionary/dictionary-contracts";

export interface DictionaryManifestCardProps {
  read: () => Promise<DictionaryManifest>;
}

/** Shows the packaged dictionary's profile and source revision when available. */
export function DictionaryManifestCard({ read }: DictionaryManifestCardProps) {
  const text = useSettingsText();
  const [manifest, setManifest] = useState<DictionaryManifest | null>(null);
  const [failed, setFailed] = useState(false);
  const generation = useAsyncGeneration(read);

  useEffect(() => {
    const requestGeneration = generation.current;
    void read()
      .then((value) => {
        if (generation.current === requestGeneration) setManifest(value);
      })
      .catch(() => {
        if (generation.current === requestGeneration) setFailed(true);
      });
  }, [read, generation]);

  if (failed) {
    return (
      <GroupList title={text("词库信息", "Dictionary information")}>
        <SettingsGroupNote inline>
          {text(
            "无法读取随应用安装的词库清单，请重新安装后再试。",
            "Could not read the bundled dictionary manifest. Reinstall the app and try again.",
          )}
        </SettingsGroupNote>
      </GroupList>
    );
  }
  if (!manifest) return null;
  return (
    <GroupList title={text("词库信息", "Dictionary information")}>
      <SettingsGroupNote>
        {text(
          "词库保存在设备上，日常输入不需要联网。下方记录本机使用的词库清单。",
          "The dictionary is stored on this device and works offline. Its installed profile and version appear below.",
        )}
      </SettingsGroupNote>
      <SummaryRow title={text("规格", "Profile")}>
        <code>{manifest.profile}</code>
      </SummaryRow>
      {/* Twelve characters is what the source shows: enough to identify the build, short enough to read back over the phone. */}
      <SummaryRow title={text("词库版本", "Dictionary version")}>
        <code>{manifest.sourceCommit.slice(0, 12)}</code>
      </SummaryRow>
    </GroupList>
  );
}
