import { useRef } from "react";
import { resourceScopeTitle } from "./community-helpers";
import * as style from "./community-style";
import { ActionButton } from "../core/action-button";
import { useSettingsText } from "../settings/settings-language";

import type { CommunityResourceScope } from "./community-resource-model";
export type { CommunityResourceScope } from "./community-resource-model";

export interface CommunityResourceScopeButtonsProps {
  resourceLabel: string;
  scope: CommunityResourceScope;
  onScopeChange: (scope: CommunityResourceScope) => void;
}

/** Three-option scope controls shared by community resource galleries. */
export function CommunityResourceScopeButtons({
  resourceLabel,
  scope,
  onScopeChange,
}: CommunityResourceScopeButtonsProps) {
  const text = useSettingsText();
  const options: CommunityResourceScope[] = ["", "saved", "mine"];
  const menuLabel = text(`${resourceLabel}筛选范围`, `Filter ${resourceLabel}`);
  const menuRef = useRef<HTMLDetailsElement>(null);
  return (
    <>
      <div
        className={style.scopeButtonsCollapsing}
        role="group"
        aria-label={text(`${resourceLabel}范围`, menuLabel)}
      >
        {options.map((option) => (
          <ActionButton
            key={option || "all"}
            action={() => onScopeChange(option)}
            className={scope === option ? "primary" : "secondary"}
            ariaPressed={scope === option}
            label={resourceScopeTitle(option, text)}
          />
        ))}
      </div>
      <details ref={menuRef} className={style.scopeMenu}>
        <summary className={style.scopeMenuSummary} aria-label={menuLabel}>
          {resourceScopeTitle(scope, text)}
        </summary>
        <div className={style.scopeMenuList} role="group" aria-label={menuLabel}>
          {options.map((option) => (
            <ActionButton
              key={option || "all"}
              action={() => {
                onScopeChange(option);
                menuRef.current?.removeAttribute("open");
              }}
              className={style.scopeMenuItem}
              ariaLabel={text(
                `筛选范围：${resourceScopeTitle(option)}`,
                `Filter: ${resourceScopeTitle(option, text)}`,
              )}
              ariaPressed={scope === option}
              label={resourceScopeTitle(option, text)}
            />
          ))}
        </div>
      </details>
    </>
  );
}
