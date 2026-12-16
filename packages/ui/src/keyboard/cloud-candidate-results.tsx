import { useSettingsText } from "../settings/settings-language";
import type { CloudCandidate, CloudDictionaryKind, CloudFixedPosition } from "./panel-client";
import { CloudDictionaryItem } from "./cloud-dictionary-item";
import { candidateMutationCode } from "./cloud-response";
import * as cloud from "./cloud-panel-style";

export interface CloudCandidateResultsProps {
  kind: CloudDictionaryKind;
  queryText: string;
  revision: number;
  candidates: readonly CloudCandidate[];
  busy: boolean;
  position: number;
  onRank: (candidate: CloudCandidate) => void;
  onSetFixed: (candidate: CloudCandidate, position: number) => void;
  onRemove: (candidate: CloudCandidate) => void;
}

export function CloudCandidateResults({
  kind,
  queryText,
  revision,
  candidates,
  busy,
  position,
  onRank,
  onSetFixed,
  onRemove,
}: CloudCandidateResultsProps) {
  const text = useSettingsText();
  return (
    <>
      <div
        className={cloud.dictionaryList}
        aria-label={text("云端候选结果", "Cloud candidate results")}
      >
        <p>
          {text(
            `查询编码：${queryText} · 云端版本 ${revision}`,
            `Code ${queryText} · Cloud revision ${revision}`,
          )}
        </p>
        {candidates.length ? (
          candidates.map((candidate, index) => (
            <CloudDictionaryItem
              key={`${candidateMutationCode(candidate)}:${candidate.word}`}
              ariaLabel={text(`调频候选 ${candidate.word}`, `Reorder ${candidate.word}`)}
              busy={busy}
              disabled={kind === "quick"}
              onClick={() => void onRank(candidate)}
              actions={
                kind !== "quick" && (
                  <>
                    <button
                      type="button"
                      className="secondary"
                      onClick={() => void onRank(candidate)}
                      disabled={busy}
                    >
                      {text("调频", "Reorder")}
                    </button>
                    <button
                      type="button"
                      className="secondary"
                      onClick={() => void onSetFixed(candidate, position)}
                      disabled={busy}
                    >
                      {text("固定", "Pin")}
                    </button>
                    <button
                      type="button"
                      className="secondary"
                      onClick={() => void onRemove(candidate)}
                      disabled={
                        busy || (kind !== "english" && Array.from(candidate.word).length <= 1)
                      }
                    >
                      {text("删除", "Delete")}
                    </button>
                  </>
                )
              }
            >
              <strong>
                {index + 1}. <span className="wrap-anywhere">{candidate.word}</span>
              </strong>
              <small>
                {text(
                  `${candidate.code} · 权重 ${candidate.weight}`,
                  `${candidate.code} · Weight ${candidate.weight}`,
                )}
              </small>
            </CloudDictionaryItem>
          ))
        ) : (
          <p className={cloud.dictionaryEmpty}>
            {text("没有匹配的候选", "No matching candidates")}
          </p>
        )}
      </div>
      {candidates.length > 0 && (
        <p className={cloud.dictionaryMobileHint}>
          {text(
            "点按候选可调频；窄屏下的固定和删除操作会分组显示。",
            "Tap a candidate to reorder it. Pin and delete actions are grouped on narrow screens.",
          )}
        </p>
      )}
    </>
  );
}

export interface CloudFixedPositionsProps {
  items: readonly CloudFixedPosition[];
  busy: boolean;
  onUnfix: (item: CloudFixedPosition) => void;
}

export function CloudFixedPositions({ items, busy, onUnfix }: CloudFixedPositionsProps) {
  const text = useSettingsText();
  if (!items.length) return null;
  return (
    <div className={cloud.dictionaryList} aria-label={text("固定位置", "Pinned positions")}>
      <p>{text("此查询的固定位置", "Pinned positions for this search")}</p>
      {items.map((item) => (
        <article className={cloud.dictionaryItem} key={`${item.context}:${item.code}:${item.word}`}>
          <div className={`${cloud.dictionaryItemMain} ${cloud.dictionaryItemStatic}`}>
            <strong>
              {text(
                `第 ${item.position} 位 · ${item.word}`,
                `Position ${item.position} · ${item.word}`,
              )}
            </strong>
            <small>{item.code}</small>
          </div>
          <div className={cloud.dictionaryItemActions}>
            <button
              type="button"
              className="secondary"
              onClick={() => void onUnfix(item)}
              disabled={busy}
            >
              {text("取消固定", "Unpin")}
            </button>
          </div>
        </article>
      ))}
    </div>
  );
}
