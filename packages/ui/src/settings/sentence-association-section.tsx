import { useSettingsText } from "./settings-language";
import {
  grammarModelPack,
  keyboardRerankLevel,
  sentenceAssociationControlState,
  sentenceAssociationLevel,
  sentenceAssociationWithLevel,
  type GrammarModel,
  type SentenceAssociationLevel,
  type SentenceAssociationPreferences,
} from "./sentence-association-preferences";
import {
  formatModelBytes,
  localModelProgressPercent,
  localModelStageLabel,
} from "../voice/local-model-helpers";
import {
  ResourcePackRow,
  resourcePackStatus,
  resourcePackTitles,
  type ResourcePackId,
  type ResourcePacks,
} from "./resource-packs";
import { SelectRow } from "./select-row";
import { ActionRow } from "./action-row";
import { SwitchRow } from "./switch-row";
import { useState } from "react";

export {
  sentenceAssociationLevel,
  sentenceAssociationWithLevel,
  type SentenceAssociationLevel,
} from "./sentence-association-preferences";

export interface SentenceAssociationSectionProps {
  value: SentenceAssociationPreferences | undefined;
  /** 触屏宿主写 `neural_keyboard`，桌面宿主写 `neural_desktop`，行名也随之改为「键盘」或「桌面」。 */
  mobile: boolean;
  /** 本版本带逐键重排的模型（`HostCapabilities.edition.neural_keyboard`）；为 false 时触屏宿主不列出神经联想开关，桌面宿主不列出「整句联想」。缺省为 true。 */
  neuralKeyboard?: boolean;
  /** 桌面宿主的资源包下载服务。桌面神经联想的模型（`settled-model`）不随包时由它下载：打开开关时开始下载，开关下面显示下载进度或失败原因。 */
  resourcePacks?: ResourcePacks;
  onChange: (value: SentenceAssociationPreferences) => void;
}

export interface SentenceWordLatticeRowProps {
  value: SentenceAssociationPreferences | undefined;
  onChange: (value: SentenceAssociationPreferences) => void;
}

/** 「本地整句联想」开关。关掉会去掉整句候选，几乎没人该动它，所以输入页把它收进「候选与联想」组的「更多选项」，不和神经联想排在一起。 */
export function SentenceWordLatticeRow({ value, onChange }: SentenceWordLatticeRowProps) {
  // 词网格开关的显示状态与宿主形态无关。
  const { wordLatticeChecked } = sentenceAssociationControlState(value, { mobile: false });
  return (
    <SwitchRow
      title="本地整句联想"
      description="把词库组合出的整句加入候选；关闭后仍保留单词候选。"
      checked={wordLatticeChecked}
      onChange={(checked) => onChange({ ...value, word_lattice: checked })}
    />
  );
}

/** 神经联想开关（桌面还带「整句联想」级别和模型下载行）：输入页「候选与联想」组里的几行；「本地整句联想」见 `SentenceWordLatticeRow`。 */
export function SentenceAssociationSection({
  value,
  mobile,
  neuralKeyboard = true,
  resourcePacks,
  onChange,
}: SentenceAssociationSectionProps) {
  // 宿主没列出 `settled-model` 时（随包带着模型，或者不提供下载服务）没有什么要下载。
  const settledPack =
    !mobile && resourcePacks ? resourcePackStatus(resourcePacks, "settled-model") : undefined;
  const state = sentenceAssociationControlState(value, { mobile, neuralKeyboard });
  const description = mobile
    ? "使用随包的神经模型重排整句候选；没有模型时保持现有候选。"
    : settledPack && settledPack.state !== "installed"
      ? `使用神经模型重排整句候选，需下载约 ${formatModelBytes(settledPack.size)} 模型；没有模型时保持现有候选。`
      : "使用神经模型重排整句候选；没有模型时保持现有候选。";
  return (
    <>
      {!mobile && neuralKeyboard && <KeyboardRerankRow value={value} onChange={onChange} />}
      {state.neuralVisible && (
        <SwitchRow
          title={mobile ? "键盘神经联想" : "桌面神经联想"}
          description={description}
          checked={state.neuralChecked}
          onChange={(checked) => {
            onChange({
              ...value,
              ...(mobile ? { neural_keyboard: checked } : { neural_desktop: checked }),
            });
            if (!mobile && checked) resourcePacks?.ensure("settled-model");
          }}
        />
      )}
      {!mobile && state.neuralChecked && resourcePacks && (
        <ResourcePackRow packs={resourcePacks} id="settled-model" note="桌面神经联想需要它" />
      )}
      {/* 只作用于模型重排过的整句，所以和神经联想同组；触屏宿主的「整句联想」级别里没有这一项，不显示。 */}
      {!mobile && (
        <SwitchRow
          title="去重后补充次选"
          description="某个模型的首选与已有候选重复时，显示该模型排名最高的下一条不同结果。"
          checked={value?.show_next_on_duplicate ?? false}
          onChange={(checked) => onChange({ ...value, show_next_on_duplicate: checked })}
        />
      )}
      {!mobile && (
        <GrammarModelRow value={value} resourcePacks={resourcePacks} onChange={onChange} />
      )}
    </>
  );
}

/** 语法模型单选及其下载/删除行，只有桌面宿主提供。选中但没装好时显示下载
 * 行（文件校验 SHA-256 后才发布），装好后提供删除入口；删除前先由宿主
 * 释放引擎的共享内存映射。 */
function GrammarModelRow({
  value,
  resourcePacks,
  onChange,
}: {
  value: SentenceAssociationPreferences | undefined;
  resourcePacks?: ResourcePacks;
  onChange: (value: SentenceAssociationPreferences) => void;
}) {
  const [checking, setChecking] = useState(false);
  const [updatePack, setUpdatePack] = useState<ResourcePackId>();
  const [updatedPack, setUpdatedPack] = useState<ResourcePackId>();
  const [checkError, setCheckError] = useState<string>();
  const model = value?.grammar_model ?? "none";
  const pack = model === "none" ? undefined : (grammarModelPack[model] as ResourcePackId);
  const status = pack ? resourcePackStatus({ statuses: resourcePacks?.statuses }, pack) : undefined;
  const progress = pack ? resourcePacks?.progress[pack] : undefined;
  const progressLabel = progress
    ? `${localModelStageLabel(progress.stage)}${progress.total > 0 ? ` ${localModelProgressPercent(progress)}%` : ""}`
    : undefined;
  const transferLabel =
    progress?.stage === "download" && progress.total > 0
      ? ` · ${progress.downloaded > 0 ? formatModelBytes(progress.downloaded) : "0 B"} / ${formatModelBytes(progress.total)}`
      : "";
  const checkUpdates = async () => {
    if (!resourcePacks?.checkGrammarUpdates || checking || progress) return;
    setChecking(true);
    setCheckError(undefined);
    setUpdatedPack(undefined);
    try {
      const updates = await resourcePacks.checkGrammarUpdates();
      setUpdatePack(pack && updates.some((update) => update.pack === pack) ? pack : undefined);
    } catch {
      setCheckError("无法读取官方模型目录，请稍后重试。");
    } finally {
      setChecking(false);
    }
  };
  return (
    <>
      <SelectRow
        title="语法模型"
        description="octagram 语法模型给整句候选加分；模型按需下载，不随安装包。选择后切换一次输入框生效。"
        value={model}
        onChange={(event) =>
          onChange({ ...value, grammar_model: event.target.value as GrammarModel })
        }
      >
        <option value="none">不使用</option>
        <option value="wanxiang">万象 LTS（约 380MB，CC-BY-4.0）</option>
        <option value="baguwen_word">八股文·词级（约 197MB，LGPL-3.0）</option>
        <option value="baguwen_compact">八股文·词级紧凑（约 39MB，LGPL-3.0）</option>
      </SelectRow>
      {pack && resourcePacks && <ResourcePackRow packs={resourcePacks} id={pack} />}
      {pack && resourcePacks?.checkGrammarUpdates && (
        <ActionRow
          title="模型更新"
          description="不会自动联网；点击后才检查官方模型目录。"
          detail={
            checkError ??
            (updatedPack === pack ? (
              <span role="status">模型已更新。</span>
            ) : updatePack === pack ? (
              "发现可选更新；当前模型仍可离线使用。"
            ) : undefined)
          }
          action={checkUpdates}
          label={checking ? "检查中…" : "检查更新"}
          disabled={checking || Boolean(progress)}
          ariaLabel={"检查" + resourcePackTitles[pack] + "更新"}
        />
      )}
      {pack &&
        (updatePack === pack || progress) &&
        status?.state === "installed" &&
        resourcePacks && (
          <ActionRow
            title="下载模型更新"
            description="下载并完整校验后替换当前模型；下载失败保留旧模型。"
            detail={progressLabel ? progressLabel + transferLabel : resourcePacks.errors[pack]}
            action={() =>
              resourcePacks.install(pack, () => {
                setUpdatePack((pending) => (pending === pack ? undefined : pending));
                setUpdatedPack(pack);
              })
            }
            label="下载更新"
            disabled={Boolean(progress)}
            ariaBusy={Boolean(progress)}
            ariaLabel={"下载" + resourcePackTitles[pack] + "更新"}
          />
        )}
      {pack && status?.state === "installed" && resourcePacks && (
        <ActionRow
          title={resourcePackTitles[pack]}
          description="删除后切换输入框即可退回无语法模型的候选行为。"
          detail={resourcePacks.errors[pack] ?? "已安装"}
          action={() => resourcePacks.remove(pack)}
          label="删除"
          ariaLabel={`删除${resourcePackTitles[pack]}`}
        />
      )}
    </>
  );
}

/** 桌面输入页的「整句联想」：与手机同名、同文案，只列标准和增强，写 `neural_keyboard`（逐键重排）。默认增强；这台电脑跑不进逐键预算时 host-api 不挂模型，增强与标准相同。词网格的开关是「更多选项」里的「本地整句联想」，所以这里没有「关闭」。 */
function KeyboardRerankRow({
  value,
  onChange,
}: {
  value: SentenceAssociationPreferences | undefined;
  onChange: (value: SentenceAssociationPreferences) => void;
}) {
  const text = useSettingsText();
  return (
    <SelectRow
      title={text("整句联想", "Sentence suggestions")}
      description={text(
        "更准确，但更耗电",
        "Enhanced mode is more accurate and uses more battery.",
      )}
      value={String(keyboardRerankLevel(value))}
      onChange={(event) => onChange({ ...value, neural_keyboard: event.target.value === "2" })}
    >
      {sentenceAssociationLevelLabels
        .filter(([option]) => option > 0)
        .map(([option, label, english]) => (
          <option key={option} value={String(option)}>
            {text(label, english)}
          </option>
        ))}
    </SelectRow>
  );
}

const sentenceAssociationLevelLabels: readonly [SentenceAssociationLevel, string, string][] = [
  [0, "关闭", "Off"],
  [1, "标准", "Standard"],
  [2, "增强", "Enhanced"],
];

export interface SentenceAssociationLevelRowProps {
  value: SentenceAssociationPreferences | undefined;
  /** 本版本是否附带键盘神经模型（`HostCapabilities.edition.neural_keyboard`）；为 false 时不提供「增强」级别。默认为 true。 */
  neuralKeyboard?: boolean;
  onChange: (value: SentenceAssociationPreferences) => void;
}

/** 「整句联想」级别选择：HarmonyOS 手机「表达」页「智能」分组中的一行，替代其他平台「输入」页上显示的两个开关。 */
export function SentenceAssociationLevelRow({
  value,
  neuralKeyboard = true,
  onChange,
}: SentenceAssociationLevelRowProps) {
  const text = useSettingsText();
  // 没有键盘模型的版本没有「增强」可显示；`host-api` 在那里保持 `neural_keyboard` 关闭，所以存储的「增强」显示为它实际运行的「标准」。
  const level = Math.min(sentenceAssociationLevel(value), neuralKeyboard ? 2 : 1);
  return (
    <SelectRow
      title={text("整句联想", "Sentence suggestions")}
      description={text(
        "更准确，但更耗电",
        "Enhanced mode is more accurate and uses more battery.",
      )}
      value={String(level)}
      onChange={(event) =>
        onChange(
          sentenceAssociationWithLevel(
            value,
            Number(event.target.value) as SentenceAssociationLevel,
          ),
        )
      }
    >
      {sentenceAssociationLevelLabels
        .filter(([option]) => neuralKeyboard || option < 2)
        .map(([option, label, english]) => (
          <option key={option} value={String(option)}>
            {text(label, english)}
          </option>
        ))}
    </SelectRow>
  );
}
