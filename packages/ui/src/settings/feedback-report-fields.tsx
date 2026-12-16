import { useId, useState, type ReactNode } from "react";
import type { FeedbackClient, FeedbackType } from "../core/host-contracts";
import { errorCode } from "../core/error-code";
import { useLatestRef } from "../core/use-latest-ref";
import { GroupList } from "../core/platform-controls";
import * as controls from "../core/platform-controls-style";
import { useToast } from "../core/toast";
import * as doc from "./document-style";
import { feedbackKindOptions } from "./feedback-kind-options";
import { SelectRow } from "./select-row";
import { SettingsTextareaField } from "./settings-textarea-field";
import { SettingsManagerBlock } from "./settings-manager-block";
import { SwitchRow } from "./switch-row";
import { useSettingsText, type SettingsText } from "./settings-language";
export {
  feedbackDiagnostics,
  feedbackMaxText,
  feedbackTypes,
  type FeedbackDiagnosticsSource,
} from "./feedback-contracts";
import { feedbackMaxText, feedbackTypes } from "./feedback-contracts";

export interface FeedbackReportFieldsProps {
  kind: string;
  detail: string;
  onKindChange: (value: string) => void;
  onDetailChange: (value: string) => void;
  children?: ReactNode;
}

/** 共用的 GitHub 反馈类别及描述表单。 */
export function FeedbackReportFields({
  kind,
  detail,
  onKindChange,
  onDetailChange,
  children,
}: FeedbackReportFieldsProps) {
  const text = useSettingsText();
  return (
    <>
      <SelectRow
        title={text("类型", "Type")}
        aria-label={text("反馈类型", "Feedback type")}
        value={kind}
        onChange={(event) => onKindChange(event.target.value)}
      >
        {feedbackKindOptions(text)}
      </SelectRow>
      <SettingsManagerBlock>
        <SettingsTextareaField
          label={text("描述", "Description")}
          ariaLabel={text("反馈描述", "Feedback description")}
          maxLength={4000}
          value={detail}
          onChange={onDetailChange}
          placeholder={text(
            "发生了什么？如果和打字有关，写出输入方案、编码和期望结果。",
            "What happened? For typing issues, include the input scheme, code, and expected result.",
          )}
          rows={6}
        />
        {children}
      </SettingsManagerBlock>
    </>
  );
}

/** 提交失败时的说明，措辞与 Android 反馈页一致，在重试无济于事时指向下方的渠道。 */
function submissionFailure(code: string, text: SettingsText): string {
  switch (code) {
    case "account_rate_limited":
      return text("提交得太频繁了，请过一会儿再试", "Too many submissions. Try again in a moment.");
    case "account_unauthorized":
      return text(
        "登录账号后才能提交，也可以改用下面的渠道",
        "Sign in to submit, or use one of the channels below.",
      );
    case "account_unavailable":
      return text(
        "反馈服务暂时连不上，请稍后重试，或改用下面的渠道",
        "The feedback service is unavailable. Try again later or use one of the channels below.",
      );
  }
  return text("没有提交成功，请稍后重试", "Could not send feedback. Try again later.");
}

const englishFeedbackTypes: Record<FeedbackType, string> = {
  bug: "Issue",
  suggestion: "Suggestion",
  dictionary: "Dictionary correction",
};

export interface FeedbackSubmissionFormProps {
  feedback: FeedbackClient;
  /** 在发送时构建诊断字段，让它们描述用户报告时所处的状态；只在「附带诊断信息」打开时调用。 */
  diagnostics: () => Record<string, string>;
}

/**
 * 鸿蒙手机的应用内反馈（设计稿的「反馈」页，Android 的 `FeedbackPage`）：「类型」分组含报告类型和「附带诊断信息」开关，「描述」卡片含正文及其 `N / 500` 计数，以及一个通栏提交按钮。提交时经宿主的 `FeedbackClient` 发送报告；成功时按钮改为「已提交」并弹出 toast，失败时在按钮下方说明原因。提交后再编辑正文会让按钮重新可用。
 */
export function FeedbackSubmissionForm({ feedback, diagnostics }: FeedbackSubmissionFormProps) {
  const text = useSettingsText();
  const currentText = useLatestRef(text);
  const toast = useToast();
  const titleId = useId();
  const [type, setType] = useState<FeedbackType>("bug");
  const [attach, setAttach] = useState(false);
  const [detail, setDetail] = useState("");
  const [sending, setSending] = useState(false);
  const [sent, setSent] = useState(false);
  const [failure, setFailure] = useState<string>();
  const ready = !sending && !sent && detail.trim().length > 0 && detail.length <= feedbackMaxText;

  async function submit() {
    if (!ready) return;
    setSending(true);
    setFailure(undefined);
    try {
      await feedback.submit({
        type,
        text: detail.trim(),
        diagnostics: attach ? diagnostics() : null,
      });
      setSent(true);
      toast(currentText.current("已提交，感谢反馈", "Feedback sent. Thank you."));
    } catch (error) {
      setFailure(errorCode(error) ?? "unknown");
    } finally {
      setSending(false);
    }
  }

  return (
    <>
      <GroupList title={text("类型", "Type")}>
        <SelectRow
          title={text("反馈类型", "Feedback type")}
          value={type}
          onChange={(event) => setType(event.target.value as FeedbackType)}
        >
          {feedbackTypes.map((option) => (
            <option key={option.value} value={option.value}>
              {text(option.label, englishFeedbackTypes[option.value])}
            </option>
          ))}
        </SelectRow>
        <SwitchRow
          title={text("附带诊断信息", "Include diagnostics")}
          description={text(
            "包含系统版本、应用版本、当前方案与键盘设置，不含输入内容",
            "Includes the system and app versions, current input scheme, and keyboard settings. Typed text stays on your device.",
          )}
          checked={attach}
          onChange={setAttach}
        />
      </GroupList>
      <section className={controls.group} aria-labelledby={titleId}>
        <h3 id={titleId} className={controls.groupTitle} data-group-title="">
          {text("描述", "Description")}
        </h3>
        <div className={doc.feedbackTextCard}>
          <textarea
            className={doc.feedbackTextarea}
            aria-label={text("反馈描述", "Feedback description")}
            placeholder={text(
              "遇到了什么问题？可以写复现步骤、出错的词或期望的结果",
              "Describe the problem, steps to reproduce it, or the result you expected.",
            )}
            maxLength={feedbackMaxText}
            value={detail}
            onChange={(event) => {
              setDetail(event.currentTarget.value);
              setSent(false);
              setFailure(undefined);
            }}
          />
        </div>
        <span className={doc.feedbackCounter}>
          {detail.length} / {feedbackMaxText}
        </span>
        <button
          type="button"
          className={doc.feedbackSubmit(ready)}
          disabled={!ready}
          aria-busy={sending}
          onClick={() => void submit()}
        >
          {sent
            ? text("已提交", "Sent")
            : sending
              ? text("正在提交…", "Sending…")
              : text("提交", "Send feedback")}
        </button>
        {failure && (
          <p className={doc.feedbackError} role="alert">
            {submissionFailure(failure, text)}
          </p>
        )}
      </section>
    </>
  );
}
