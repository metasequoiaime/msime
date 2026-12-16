import { ActionButton } from "../core/action-button";
import { useSettingsText } from "../settings/settings-language";
import * as style from "./community-style";

export interface CommunityRatingButtonsProps {
  description: string;
  disabled: boolean;
  onRate: (stars: number) => void;
}

export function CommunityRatingButtons({
  description,
  disabled,
  onRate,
}: CommunityRatingButtonsProps) {
  const text = useSettingsText();
  return (
    <div
      className={`${style.divided} [&>p]:mt-0 [&>p]:mb-2.5 [&>p]:text-xs [&>p]:text-secondary`}
      aria-label={text("我的评分", "Your rating")}
    >
      <p>{description}</p>
      <div className="grid grid-cols-5 gap-1.5">
        {[1, 2, 3, 4, 5].map((stars) => (
          <ActionButton
            key={stars}
            action={() => onRate(stars)}
            className="secondary min-w-0 px-[5px]"
            disabled={disabled}
            ariaLabel={text(`评 ${stars} 星`, stars === 1 ? "Rate 1 star" : `Rate ${stars} stars`)}
            label={text(`${stars} 星`, stars === 1 ? "1 star" : `${stars} stars`)}
          />
        ))}
      </div>
    </div>
  );
}
