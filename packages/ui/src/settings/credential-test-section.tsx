import { useSettingsText } from "./settings-language";
import { SettingsServiceRow } from "./settings-service-row";
import { ActionButton } from "./action-button";

import type { CredentialTestState } from "./credential-test-state";

export type { CredentialTestState } from "./credential-test-state";

export interface CredentialTestSectionProps {
  label: string;
  config: Record<string, unknown>;
  state?: CredentialTestState;
  disabled?: boolean;
  available?: boolean;
  onTest: () => void;
}

/** Test button and result status shared by provider configuration sections. */
export function CredentialTestSection({
  label,
  config,
  state,
  disabled = false,
  available = true,
  onTest,
}: CredentialTestSectionProps) {
  const text = useSettingsText();
  if (!available) return null;
  const signature = JSON.stringify(config);
  const visible = state?.signature === signature;
  return (
    <SettingsServiceRow>
      <div>
        <ActionButton
          action={onTest}
          ariaLabel={label}
          disabled={disabled || (visible && state.busy)}
          label={
            visible && state.busy ? text("测试中…", "Testing…") : text("测试配置", "Test settings")
          }
        />
        {visible && state.message && (
          <span role={state.ok ? "status" : "alert"}>{state.message}</span>
        )}
      </div>
    </SettingsServiceRow>
  );
}
