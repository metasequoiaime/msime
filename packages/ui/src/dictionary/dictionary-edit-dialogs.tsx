import { useId, useState, type ReactNode } from "react";
import { isComposingKeyEvent } from "../core/ime-key-event";
import { LabeledInputField } from "../core/labeled-input-field";
import { useSettingsText } from "../settings/settings-language";
import * as dialog from "../community/community-style";
import {
  normalizeCantoneseCode,
  normalizePinyinCode,
  validCantoneseCode,
  validCollectionName,
  validPinyinCode,
} from "./dictionary-collections";

/** 页内的小对话框：标题、若干输入框、取消和确认。 */
function FormDialog({
  title,
  submitLabel,
  cancelLabel = "取消",
  error,
  onClose,
  onSubmit,
  children,
}: {
  title: string;
  submitLabel: string;
  cancelLabel?: string;
  error: string;
  onClose: () => void;
  onSubmit: () => Promise<void>;
  children: ReactNode;
}) {
  const titleId = useId();
  const [submitting, setSubmitting] = useState(false);
  const submit = async () => {
    if (submitting) return;
    setSubmitting(true);
    try {
      await onSubmit();
    } finally {
      setSubmitting(false);
    }
  };
  return (
    <div
      // 与底部动作面板同一层：手机上收起的页头和底部标签栏都在 z-20 之上，键盘弹起时会把对话框的按钮盖住。
      className={`${dialog.backdrop} z-50`}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget && !submitting) onClose();
      }}
    >
      {/* 不用 <form>：整个设置页已经在一个 <form> 里，嵌套的表单在 WebView 里会被当成外层表单提交，页面整个重新加载回首页。回车由输入框自己确认。 */}
      <div
        className={`${dialog.dialog} w-[min(420px,100%)]`}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        onKeyDown={(event) => {
          if (isComposingKeyEvent(event)) return;
          if (event.key === "Escape" && !submitting) onClose();
          if (event.key === "Enter" && event.target instanceof HTMLInputElement) {
            event.preventDefault();
            void submit();
          }
        }}
      >
        <h2 id={titleId} className={dialog.dialogTitle}>
          {title}
        </h2>
        {children}
        {error && (
          <p role="alert" className="m-0 text-[13px] text-danger">
            {error}
          </p>
        )}
        <div className={dialog.dialogActions}>
          <button type="button" className="secondary" disabled={submitting} onClick={onClose}>
            {cancelLabel}
          </button>
          <button
            type="button"
            className="primary"
            disabled={submitting}
            onClick={() => void submit()}
          >
            {submitLabel}
          </button>
        </div>
      </div>
    </div>
  );
}

function DialogField({
  label,
  value,
  placeholder,
  onChange,
}: {
  label: string;
  value: string;
  placeholder?: string;
  onChange: (value: string) => void;
}) {
  return (
    <LabeledInputField
      label={label}
      labelClassName="flex flex-col gap-1.5 text-[14px] [color:var(--p-sub)]"
      className={dialog.fieldControl}
      ariaLabel={label}
      value={value}
      placeholder={placeholder}
      onChange={onChange}
    />
  );
}

/** 「新建词库」：起个名字，比如「工作」「游戏」。 */
export function DictionaryNameDialog({
  onClose,
  onSubmit,
}: {
  onClose: () => void;
  onSubmit: (name: string) => Promise<void>;
}) {
  const text = useSettingsText();
  const [name, setName] = useState("");
  const [invalidName, setInvalidName] = useState(false);
  return (
    <FormDialog
      title={text("新建词库", "New dictionary")}
      submitLabel={text("创建", "Create")}
      cancelLabel={text("取消", "Cancel")}
      error={
        invalidName
          ? text("词库名需要 1–32 个字。", "Use 1–32 characters for the dictionary name.")
          : ""
      }
      onClose={onClose}
      onSubmit={async () => {
        const trimmed = name.trim();
        if (!validCollectionName(trimmed)) {
          setInvalidName(true);
          return;
        }
        await onSubmit(trimmed);
      }}
    >
      <DialogField
        label={text("词库名称", "Dictionary name")}
        value={name}
        placeholder={text("比如「工作」「游戏」", "e.g. Work or Games")}
        onChange={(value) => {
          setName(value);
          setInvalidName(false);
        }}
      />
    </FormDialog>
  );
}

/** 「添加词条」：词语和它的拼音。 */
export function DictionaryWordDialog({
  onClose,
  onSubmit,
  cantonese = false,
}: {
  onClose: () => void;
  onSubmit: (word: string, code: string) => Promise<void>;
  /** 粤语词库：编码填粤拼，音节用空格分隔。 */
  cantonese?: boolean;
}) {
  const text = useSettingsText();
  const [word, setWord] = useState("");
  const [pinyin, setPinyin] = useState("");
  const [error, setError] = useState<"" | "word" | "code">("");
  const codeError = cantonese
    ? text(
        "粤拼只能是字母，每个字一个音节，音节之间用空格分开。",
        "Use letters for Jyutping, with one syllable per character. Separate syllables with spaces.",
      )
    : text(
        "拼音只能是字母，音节之间可以用空格或 ' 分开。",
        "Use letters for Pinyin. Separate syllables with spaces or apostrophes.",
      );
  return (
    <FormDialog
      title={text("添加词条", "Add entry")}
      submitLabel={text("添加", "Add")}
      cancelLabel={text("取消", "Cancel")}
      error={
        error === "word" ? text("请填写词语。", "Enter a word.") : error === "code" ? codeError : ""
      }
      onClose={onClose}
      onSubmit={async () => {
        const value = word.trim();
        const code = cantonese ? normalizeCantoneseCode(pinyin) : normalizePinyinCode(pinyin);
        if (!value) {
          setError("word");
          return;
        }
        if (cantonese ? !validCantoneseCode(code) : !validPinyinCode(code)) {
          setError("code");
          return;
        }
        await onSubmit(value, code);
      }}
    >
      <DialogField
        label={text("词语", "Word")}
        value={word}
        onChange={(value) => {
          setWord(value);
          setError("");
        }}
      />
      <DialogField
        label={cantonese ? text("粤拼", "Jyutping") : text("拼音", "Pinyin")}
        value={pinyin}
        placeholder={
          cantonese
            ? text("比如 nei hou", "e.g. nei hou")
            : text("比如 shui shan", "e.g. shui shan")
        }
        onChange={(value) => {
          setPinyin(value);
          setError("");
        }}
      />
    </FormDialog>
  );
}
