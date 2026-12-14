import { PreferenceSyncPoller } from "../entry/src/main/ets/keyboard/PreferenceSyncPoller";
import { MirrorManifest } from "../entry/src/main/ets/keyboard/SharedStateMirrorPolicy";
import { SharedStateSyncPolicy } from "../entry/src/main/ets/keyboard/input/SharedStateSyncPolicy";

let failures = 0;
let checks = 0;

function check(condition: boolean, message: string): void {
  checks++;
  if (!condition) throw new Error(message);
}

function group(name: string, body: () => void): void {
  try {
    body();
    console.log(`  ok  ${name}`);
  } catch (error) {
    failures++;
    console.log(`FAIL  ${name}`);
    console.log(`      ${error instanceof Error ? error.message : String(error)}`);
  }
}

interface PendingTimer {
  callback: () => void;
  delay: number;
}

function manifest(fingerprint: string): MirrorManifest {
  return {
    format: 1,
    publisher: "settings",
    entries: [{ name: "preferences", fingerprint, changedMs: 1 }],
    applied: [],
  };
}

console.log("Harmony preference sync poller");

group("live settings token observes preferences, feedback, and desktop skins", () => {
  const initial = manifest("same");
  const initialToken = SharedStateSyncPolicy.liveSettingsToken(initial, true);
  check(
    SharedStateSyncPolicy.liveSettingsToken(manifest("changed"), true) !== initialToken,
    "a changed preference fingerprint triggers a poll",
  );
  check(
    SharedStateSyncPolicy.liveSettingsToken(
      { ...initial, entries: [{ name: "preferences", fingerprint: "same", changedMs: 2 }] },
      true,
    ) === initialToken,
    "the changed timestamp alone does not trigger a session rebuild",
  );
  const withFeedback: MirrorManifest = {
    ...initial,
    entries: [...initial.entries, { name: "key-feedback", fingerprint: "old", changedMs: 1 }],
  };
  const feedbackToken = SharedStateSyncPolicy.liveSettingsToken(withFeedback, false);
  check(
    feedbackToken !== SharedStateSyncPolicy.liveSettingsToken(initial, false),
    "the token observes the first feedback publication",
  );
  check(
    feedbackToken !==
      SharedStateSyncPolicy.liveSettingsToken(
        {
          ...withFeedback,
          entries: [...initial.entries, { name: "key-feedback", fingerprint: "new", changedMs: 2 }],
        },
        false,
      ),
    "a fresh vibration setting wakes the keyboard even when the preferences fingerprint is unchanged",
  );
  check(
    feedbackToken ===
      SharedStateSyncPolicy.liveSettingsToken(
        {
          ...withFeedback,
          entries: withFeedback.entries.map((entry) => ({ ...entry, changedMs: 2 })),
        },
        false,
      ),
    "updated timestamps with unchanged content do not trigger an import",
  );
  const skinUpdate: MirrorManifest = {
    ...initial,
    entries: [...initial.entries, { name: "skins", fingerprint: "updated", changedMs: 3 }],
  };
  check(
    SharedStateSyncPolicy.liveSettingsToken(skinUpdate, true) !== initialToken,
    "a replacement skin is observable with unchanged preferences on a computer",
  );
  check(
    SharedStateSyncPolicy.liveSettingsToken(skinUpdate, false) ===
      SharedStateSyncPolicy.liveSettingsToken(initial, false),
    "mobile keyboards do not start importing on skin-only changes",
  );
  check(
    SharedStateSyncPolicy.liveSettingsToken(null, true) === "",
    "an absent manifest has an empty token",
  );
  check(
    SharedStateSyncPolicy.liveEntry("preferences", false) &&
      SharedStateSyncPolicy.liveEntry("key-feedback", false) &&
      !SharedStateSyncPolicy.liveEntry("skins", false) &&
      SharedStateSyncPolicy.liveEntry("skins", true),
    "liveEntry covers preferences, key-feedback, and desktop skins",
  );
});

group("polling stops while hidden and resumes after being shown", () => {
  const timers: PendingTimer[] = [];
  let allowed = true;
  let polls = 0;
  const poller = new PreferenceSyncPoller(
    () => allowed,
    () => polls++,
    500,
    (callback, delay) => {
      timers.push({ callback, delay });
      return timers.length;
    },
    () => undefined,
  );
  poller.start();
  check(timers.length === 1 && timers[0].delay === 500, "start schedules one bounded poll");
  timers.shift()?.callback();
  check(polls === 1 && timers.length === 1, "an active poll reschedules itself");
  allowed = false;
  timers.shift()?.callback();
  check(polls === 1 && timers.length === 1, "an ineligible poll does not call the reader");
  poller.stop();
  timers.shift()?.callback();
  check(timers.length === 0, "stop prevents another poll from being scheduled");
});

if (failures > 0) {
  throw new Error(`${failures} groups failed (${checks} checks)`);
}
console.log(`  ${checks} checks passed`);
