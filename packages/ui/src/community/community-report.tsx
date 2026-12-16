import { useState } from "react";
import * as style from "./community-style";
import { CommunityTextareaField } from "./community-textarea-field";
import { CommunityConfirmationActions } from "./community-confirmation-actions";
import { ActionButton } from "../core/action-button";
import { useSettingsText } from "../settings/settings-language";

import {
  communityReportReasons,
  type CommunityReportReason,
  communityReportDetailLimit,
  type CommunityModeration,
} from "./community-report-model";
export {
  type CommunityReportKind,
  communityReportReasons,
  type CommunityReportReason,
  communityReportDetailLimit,
  type CommunityModeration,
  communityReportedNotice,
} from "./community-report-model";

/** 管理员下架的作品只在作者自己的列表显示「已下架」徽标。 */
export function CommunityRemovedBadge({
  owned,
  moderation,
}: {
  owned: boolean;
  moderation?: CommunityModeration | null;
}) {
  const text = useSettingsText();
  if (!owned || moderation !== "removed") return null;
  return (
    <span
      className={style.detailBadge}
      title={text(
        "已被管理员下架，其他用户看不到这个作品",
        "Removed by moderators and hidden from other users",
      )}
    >
      {text("已下架", "Removed")}
    </span>
  );
}

export interface CommunityReportSectionProps {
  actionBusy: boolean;
  /** Files the report; resolves true once the server accepted it, which closes the form. */
  onReport: (reason: CommunityReportReason, detail: string) => Promise<boolean>;
}

const englishReportReasons: Record<CommunityReportReason, string> = {
  "侵权/抄袭": "Infringement or plagiarism",
  色情低俗: "Sexual or obscene content",
  违法违规: "Illegal content or rule violation",
  垃圾广告: "Spam or advertising",
  恶意插件: "Malicious plugin",
  其他: "Other",
};

/** 举报他人作品时选择固定的原因，另可填写补充说明。 */
export function CommunityReportSection({ actionBusy, onReport }: CommunityReportSectionProps) {
  const text = useSettingsText();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState<CommunityReportReason | "">("");
  const [detail, setDetail] = useState("");
  const close = () => {
    setOpen(false);
    setReason("");
    setDetail("");
  };
  if (!open) {
    return (
      <ActionButton
        action={() => setOpen(true)}
        className="danger-text self-start pt-0"
        disabled={actionBusy}
        label={text("举报", "Report")}
      />
    );
  }
  return (
    <div
      className={style.confirmation}
      role="alertdialog"
      aria-label={text("举报作品", "Report post")}
    >
      <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0" disabled={actionBusy}>
        <legend className="mb-1.5 p-0">{text("请选择举报原因", "Select a reason")}</legend>
        {communityReportReasons.map((item) => (
          <label key={item} className="flex items-center gap-2">
            <input
              type="radio"
              name="community-report-reason"
              value={item}
              checked={reason === item}
              onChange={() => setReason(item)}
            />
            {text(item, englishReportReasons[item])}
          </label>
        ))}
      </fieldset>
      <CommunityTextareaField
        label={text("补充说明（选填）", "Additional details (optional)")}
        ariaLabel={text("举报补充说明", "Report details")}
        maxLength={communityReportDetailLimit}
        rows={3}
        value={detail}
        disabled={actionBusy}
        onChange={setDetail}
      />
      <CommunityConfirmationActions>
        <ActionButton
          action={() => {
            if (!reason) return;
            void onReport(reason, detail.trim()).then((reported) => {
              if (reported) close();
            });
          }}
          className="danger"
          disabled={actionBusy || !reason}
          ariaBusy={actionBusy}
          label={text("提交举报", "Submit report")}
        />
        <ActionButton action={close} disabled={actionBusy} label={text("取消", "Cancel")} />
      </CommunityConfirmationActions>
    </div>
  );
}
