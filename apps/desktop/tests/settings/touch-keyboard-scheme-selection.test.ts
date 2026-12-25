// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import {
  allTouchKeyboardSchemes,
  defaultTouchKeyboardSchemes,
  inferredTouchKeyboardScheme,
  selectHomeTouchKeyboardScheme,
  updateTouchKeyboardSchemeEnabled,
  type Preferences,
  useTouchKeyboardSchemeSelection,
} from "@msime/ui";
import {
  selectTouchKeyboardScheme,
  touchKeyboardLanguages,
  touchKeyboardSchemeInputScheme,
  touchKeyboardSchemeOptions,
  touchKeyboardSchemeTitle,
} from "../../../../packages/ui/src/settings/touch-keyboard-scheme-helpers";
import { builtinShuangpinProfiles } from "../../../../packages/ui/src/settings/shuangpin-custom-profile";

const preferences: Preferences = {
  scheme: "quanpin",
  shuangpin_profile: "xiaohe",
  candidate_page_size: 5,
  learning: true,
  chinese_punctuation: true,
  touch_keyboard_schemes: {
    enabled: ["quanpin", "xiaohe", "wubi"],
    selected: "xiaohe",
  },
};

test("disabling the selected scheme selects the first remaining scheme", () => {
  const next = updateTouchKeyboardSchemeEnabled(preferences, "xiaohe", false);

  expect(next?.touch_keyboard_schemes).toEqual({
    enabled: ["quanpin", "wubi"],
    selected: "quanpin",
  });
  expect(next?.scheme).toBe("quanpin");
});

test("refuses to disable the final visible scheme", () => {
  const only: Preferences = {
    ...preferences,
    touch_keyboard_schemes: { enabled: ["quanpin"] },
  };

  expect(updateTouchKeyboardSchemeEnabled(only, "quanpin", false)).toBeNull();
});

test("selecting a home scheme enables it and updates the selected value", () => {
  const next = selectHomeTouchKeyboardScheme(
    { ...preferences, touch_keyboard_schemes: { enabled: ["quanpin"] } },
    "wubi",
  );

  expect(next.touch_keyboard_schemes).toEqual({
    enabled: ["quanpin", "wubi"],
    selected: "wubi",
  });
  expect(next.scheme).toBe("wubi");
});

test("selecting a visible scheme updates the draft through the shared hook", () => {
  const setDraft = vi.fn();
  const { result } = renderHook(() =>
    useTouchKeyboardSchemeSelection({ draft: preferences, setDraft }),
  );

  act(() => result.current.select("wubi"));

  const update = setDraft.mock.calls[0]?.[0];
  const next = typeof update === "function" ? update(preferences) : update;
  expect(next).toEqual(
    expect.objectContaining({
      scheme: "wubi",
      touch_keyboard_schemes: {
        enabled: ["quanpin", "xiaohe", "wubi"],
        selected: "wubi",
      },
    }),
  );
});

test("the helper exposes the complete stable scheme order", () => {
  expect(allTouchKeyboardSchemes).toEqual([
    "quanpin",
    "nine_key",
    "xiaohe",
    "ziranma",
    "microsoft",
    "shoudao",
    "wubi",
    "japanese_nine_key",
    "japanese",
    "handwriting",
    "korean",
    "cantonese",
    "zhuyin",
    "vietnamese",
    "tibetan",
    "stroke",
    "zhuyin_nine_key",
    "fourteen_key",
    "nine_key_shuangpin",
    "eighteen_key",
    "cantonese_shuangpin",
    "smart_abc",
    "sogou",
    "jiajia",
    "ziguang",
    "guobiao",
  ]);
  // 高情商回复是键盘工具栏上的工具，不再是输入方案。
  expect(allTouchKeyboardSchemes as string[]).not.toContain("thoughtful_reply");
});

test("selected and single-layout titles use the picker labels", () => {
  const selectedOption = touchKeyboardSchemeOptions.find(([scheme]) => scheme === "ziranma")!;
  const singleLayoutOption = touchKeyboardSchemeOptions.find(([scheme]) => scheme === "korean")!;
  const selectedLabel = selectedOption[1];
  const singleLayoutLabel = singleLayoutOption[1];
  try {
    selectedOption[1] = "自然码键盘";
    singleLayoutOption[1] = "韩语键盘";
    expect(
      touchKeyboardSchemeTitle({
        ...preferences,
        touch_keyboard_schemes: { ...preferences.touch_keyboard_schemes!, selected: "ziranma" },
      }),
    ).toBe("自然码键盘");
    expect(
      touchKeyboardSchemeTitle({
        ...preferences,
        scheme: "korean",
        touch_keyboard_schemes: undefined,
      }),
    ).toBe("韩语键盘");
  } finally {
    selectedOption[1] = selectedLabel;
    singleLayoutOption[1] = singleLayoutLabel;
  }
});

test("applies queued scheme changes to the latest draft", () => {
  let current: Preferences | undefined = preferences;
  const setDraft = vi.fn(
    (
      update:
        | Preferences
        | undefined
        | ((value: Preferences | undefined) => Preferences | undefined),
    ) => {
      current = typeof update === "function" ? update(current) : update;
    },
  );
  const { result } = renderHook(() =>
    useTouchKeyboardSchemeSelection({ draft: preferences, setDraft }),
  );

  act(() => {
    result.current.select("wubi");
    result.current.setEnabled("xiaohe", false);
  });

  expect(current?.scheme).toBe("wubi");
  expect(current?.touch_keyboard_schemes).toEqual({
    enabled: ["quanpin", "wubi"],
    selected: "wubi",
  });
});

test("selecting Korean remembers the Chinese scheme and uses the 26-key layout", () => {
  const next = selectHomeTouchKeyboardScheme(
    { ...preferences, scheme: "wubi", touch_keyboard_layout: "nine_key" },
    "korean",
  );

  expect(next.scheme).toBe("korean");
  expect(next.last_chinese_scheme).toBe("wubi");
  expect(next.touch_keyboard_layout).toBe("twenty_six_key");
  expect(next.touch_keyboard_schemes?.selected).toBe("korean");
});

test("switching from Japanese to Korean keeps the remembered Chinese scheme", () => {
  const next = selectHomeTouchKeyboardScheme(
    { ...preferences, scheme: "japanese", last_chinese_scheme: "shuangpin" },
    "korean",
  );

  expect(next.last_chinese_scheme).toBe("shuangpin");
});

test.each(["cantonese", "zhuyin", "vietnamese", "tibetan", "stroke"] as const)(
  "%s, which has no touch keyboard, maps to the remembered Chinese touch scheme",
  (scheme) => {
    const untouched = { ...preferences, scheme, touch_keyboard_schemes: undefined };
    expect(
      inferredTouchKeyboardScheme({
        ...untouched,
        last_chinese_scheme: "shuangpin",
        shuangpin_profile: "ziranma",
      }),
    ).toBe("ziranma");
    expect(inferredTouchKeyboardScheme({ ...untouched, last_chinese_scheme: "wubi" })).toBe("wubi");
    expect(inferredTouchKeyboardScheme({ ...untouched, last_chinese_scheme: "zhuyin" })).toBe(
      "quanpin",
    );
    expect(inferredTouchKeyboardScheme({ ...untouched, last_chinese_scheme: null })).toBe(
      "quanpin",
    );
  },
);

test("selecting Japanese from Vietnamese keeps the remembered Chinese scheme", () => {
  const next = selectHomeTouchKeyboardScheme(
    { ...preferences, scheme: "vietnamese", last_chinese_scheme: "cantonese" },
    "japanese",
  );

  expect(next.last_chinese_scheme).toBe("cantonese");
});

test("Cantonese, Zhuyin, Vietnamese, Tibetan and Stroke are appended after Korean and are opt-in", () => {
  expect(allTouchKeyboardSchemes).toHaveLength(26);
  expect(allTouchKeyboardSchemes.slice(10)).toEqual([
    "korean",
    "cantonese",
    "zhuyin",
    "vietnamese",
    "tibetan",
    "stroke",
    "zhuyin_nine_key",
    "fourteen_key",
    "nine_key_shuangpin",
    "eighteen_key",
    "cantonese_shuangpin",
    "smart_abc",
    "sogou",
    "jiajia",
    "ziguang",
    "guobiao",
  ]);
  expect(defaultTouchKeyboardSchemes).toEqual(allTouchKeyboardSchemes.slice(0, 11));
  // 没有列表的文档出自默认值改成只有中文之前的版本，按那时的默认列表回退（client-core 的 `LEGACY_DEFAULT_ENABLED`），日语和韩语不会在升级后消失。
  expect(defaultTouchKeyboardSchemes).toEqual(
    expect.arrayContaining(["japanese_nine_key", "japanese", "korean"]),
  );
});

test("Zhuyin nine-key writes the zhuyin scheme on the nine-key layout and is only inferred when enabled", () => {
  const next = selectTouchKeyboardScheme(
    { ...preferences, touch_keyboard_schemes: { enabled: ["quanpin", "zhuyin_nine_key"] } },
    "zhuyin_nine_key",
  );
  expect(next.scheme).toBe("zhuyin");
  expect(next.touch_keyboard_layout).toBe("nine_key");
  expect(next.touch_keyboard_schemes?.selected).toBe("zhuyin_nine_key");
  expect(touchKeyboardSchemeTitle(next)).toBe("注音 9 键");
  // 没打开注音 9 键时，全拼九宫格留下的 nine_key 不会把注音认成九键。
  const dachen = {
    ...preferences,
    scheme: "zhuyin" as const,
    touch_keyboard_layout: "nine_key" as const,
    touch_keyboard_schemes: { enabled: ["quanpin" as const, "zhuyin" as const] },
  };
  expect(inferredTouchKeyboardScheme(dachen)).toBe("zhuyin");
  expect(
    inferredTouchKeyboardScheme({
      ...dachen,
      touch_keyboard_schemes: { enabled: ["quanpin", "zhuyin", "zhuyin_nine_key"] },
    }),
  ).toBe("zhuyin_nine_key");
});

test("Quanpin 14-key writes quanpin on the 14-key layout, is opt-in and is inferred only for quanpin", () => {
  expect(defaultTouchKeyboardSchemes).not.toContain("fourteen_key");
  const next = selectHomeTouchKeyboardScheme(preferences, "fourteen_key");
  expect(next.scheme).toBe("quanpin");
  expect(next.last_chinese_scheme).toBe("quanpin");
  expect(next.touch_keyboard_layout).toBe("fourteen_key");
  expect(next.touch_keyboard_schemes).toEqual({
    enabled: ["quanpin", "xiaohe", "wubi", "fourteen_key"],
    selected: "fourteen_key",
  });
  expect(touchKeyboardSchemeTitle(next)).toBe("全拼 14 键");
  // 没有选中项时按布局推断，标题的回退也认得 14 键。
  const unselected: Preferences = {
    ...next,
    touch_keyboard_schemes: { enabled: ["quanpin", "fourteen_key"] },
  };
  expect(inferredTouchKeyboardScheme(unselected)).toBe("fourteen_key");
  expect(touchKeyboardSchemeTitle(unselected)).toBe("全拼 14 键");
  // 14 键只配全拼：双拼记着这个布局时仍是双拼；14 键没打开时退回全拼 26 键。
  expect(
    inferredTouchKeyboardScheme({
      ...unselected,
      scheme: "shuangpin",
      touch_keyboard_schemes: { enabled: ["quanpin", "xiaohe", "fourteen_key"] },
    }),
  ).toBe("xiaohe");
  expect(
    inferredTouchKeyboardScheme({
      ...unselected,
      touch_keyboard_schemes: { enabled: ["quanpin", "nine_key"] },
    }),
  ).toBe("quanpin");
  // 从 14 键换回 26 键或 9 键时布局跟着换。
  expect(selectTouchKeyboardScheme(next, "quanpin").touch_keyboard_layout).toBe("twenty_six_key");
  expect(selectTouchKeyboardScheme(next, "nine_key").touch_keyboard_layout).toBe("nine_key");
});

test("a document without a stored list does not show the opt-in schemes", () => {
  const next = selectHomeTouchKeyboardScheme(
    { ...preferences, touch_keyboard_schemes: undefined },
    "wubi",
  );
  expect(next.touch_keyboard_schemes?.enabled).toEqual(defaultTouchKeyboardSchemes);
  expect(
    updateTouchKeyboardSchemeEnabled(
      { ...preferences, touch_keyboard_schemes: undefined },
      "zhuyin",
      true,
    )?.touch_keyboard_schemes?.enabled,
  ).toEqual([...defaultTouchKeyboardSchemes, "zhuyin"]);
});

test.each(["cantonese", "zhuyin", "stroke"] as const)(
  "selecting %s selects and remembers it as the Chinese scheme on the 26-key layout",
  (scheme) => {
    const next = selectHomeTouchKeyboardScheme(
      { ...preferences, scheme: "wubi", touch_keyboard_layout: "nine_key" },
      scheme,
    );

    expect(next.scheme).toBe(scheme);
    expect(next.last_chinese_scheme).toBe(scheme);
    expect(next.touch_keyboard_layout).toBe("twenty_six_key");
    expect(next.touch_keyboard_schemes).toEqual({
      enabled: ["quanpin", "xiaohe", "wubi", scheme],
      selected: scheme,
    });
  },
);

test("selecting Vietnamese remembers the Chinese scheme and uses the 26-key layout", () => {
  const next = selectHomeTouchKeyboardScheme(
    { ...preferences, scheme: "zhuyin", touch_keyboard_layout: "nine_key" },
    "vietnamese",
  );

  expect(next.scheme).toBe("vietnamese");
  expect(next.last_chinese_scheme).toBe("zhuyin");
  expect(next.touch_keyboard_layout).toBe("twenty_six_key");
  expect(next.touch_keyboard_schemes?.selected).toBe("vietnamese");
});

test("selecting Tibetan from Vietnamese keeps the remembered Chinese scheme on the 26-key layout", () => {
  const next = selectHomeTouchKeyboardScheme(
    { ...preferences, scheme: "vietnamese", last_chinese_scheme: "wubi" },
    "tibetan",
  );

  expect(next.scheme).toBe("tibetan");
  expect(next.last_chinese_scheme).toBe("wubi");
  expect(next.touch_keyboard_layout).toBe("twenty_six_key");
  expect(next.touch_keyboard_schemes?.selected).toBe("tibetan");
  expect(touchKeyboardSchemeTitle(next)).toBe("藏文 26 键");
});

test.each(["cantonese", "zhuyin", "vietnamese", "tibetan", "stroke"] as const)(
  "%s infers its own touch scheme once that is enabled",
  (scheme) => {
    expect(
      inferredTouchKeyboardScheme({
        ...preferences,
        scheme,
        last_chinese_scheme: "wubi",
        touch_keyboard_layout: "nine_key",
        touch_keyboard_schemes: { enabled: ["quanpin", "wubi", scheme] },
      }),
    ).toBe(scheme);
  },
);

test("the single Wubi touch scheme is titled by the Wubi profile and keeps it when selected", () => {
  expect(
    touchKeyboardSchemeTitle({ ...preferences, scheme: "wubi", touch_keyboard_schemes: undefined }),
  ).toBe("86 五笔");
  const wubi98: Preferences = { ...preferences, wubi_profile: "wubi98" };
  const next = selectHomeTouchKeyboardScheme(wubi98, "wubi");
  expect(next.wubi_profile).toBe("wubi98");
  expect(touchKeyboardSchemeTitle(next)).toBe("98 五笔");
  expect(
    touchKeyboardSchemeTitle({ ...wubi98, scheme: "wubi", touch_keyboard_schemes: undefined }),
  ).toBe("98 五笔");
  const wubixsj = selectHomeTouchKeyboardScheme(
    { ...preferences, wubi_profile: "wubixsj" },
    "wubi",
  );
  expect(wubixsj.wubi_profile).toBe("wubixsj");
  expect(touchKeyboardSchemeTitle(wubixsj)).toBe("新世纪五笔");
  // 更新的宿主写来的、这一版不认识的值按 86 显示。
  expect(
    touchKeyboardSchemeTitle({
      ...preferences,
      wubi_profile: "wubi2030" as never,
      scheme: "wubi",
      touch_keyboard_schemes: undefined,
    }),
  ).toBe("86 五笔");
});

test("handwriting writes the edition's default scheme, so the wubi edition keeps it", () => {
  const wubi: Preferences = {
    ...preferences,
    scheme: "wubi",
    last_chinese_scheme: "wubi",
    touch_keyboard_schemes: { enabled: ["wubi", "handwriting"], selected: "wubi" },
  };
  const next = selectHomeTouchKeyboardScheme(wubi, "handwriting", "wubi");

  expect(next.scheme).toBe("wubi");
  expect(next.last_chinese_scheme).toBe("wubi");
  expect(next.touch_keyboard_layout).toBe("handwriting");
  expect(inferredTouchKeyboardScheme({ ...next, touch_keyboard_schemes: undefined }, "wubi")).toBe(
    "handwriting",
  );
  // full 的手写照旧写全拼，五笔加手写布局在 full 里不是手写。
  expect(selectHomeTouchKeyboardScheme(preferences, "handwriting").scheme).toBe("quanpin");
  expect(inferredTouchKeyboardScheme({ ...next, touch_keyboard_schemes: undefined })).toBe("wubi");
});

test("the selection hook writes the edition's handwriting scheme", () => {
  let draft: Preferences | undefined = {
    ...preferences,
    scheme: "wubi",
    touch_keyboard_schemes: { enabled: ["wubi", "handwriting"], selected: "wubi" },
  };
  const setDraft = vi.fn((update) => {
    draft = typeof update === "function" ? update(draft) : update;
  });
  const { result } = renderHook(() =>
    useTouchKeyboardSchemeSelection({ draft, setDraft, handwritingScheme: "wubi" }),
  );

  act(() => result.current.select("handwriting"));

  expect(draft?.scheme).toBe("wubi");
  expect(draft?.touch_keyboard_layout).toBe("handwriting");
});

test("the Stroke keypad keeps its own title under either layout", () => {
  for (const layout of ["twenty_six_key", "nine_key"] as const) {
    const stroke: Preferences = {
      ...preferences,
      scheme: "stroke",
      touch_keyboard_layout: layout,
      touch_keyboard_schemes: { enabled: ["quanpin", "stroke"] },
    };
    expect(inferredTouchKeyboardScheme(stroke)).toBe("stroke");
    expect(touchKeyboardSchemeTitle({ ...stroke, touch_keyboard_schemes: undefined })).toBe("笔画");
    expect(
      touchKeyboardSchemeTitle({
        ...stroke,
        touch_keyboard_schemes: { enabled: [], selected: "stroke" },
      }),
    ).toBe("笔画");
  }
});

test("custom shows on the Xiaohe keyboard", () => {
  const custom: Preferences = {
    ...preferences,
    scheme: "shuangpin",
    shuangpin_profile: "custom",
    touch_keyboard_schemes: { enabled: ["quanpin", "xiaohe"] },
  };

  expect(inferredTouchKeyboardScheme(custom)).toBe("xiaohe");
  expect(touchKeyboardSchemeTitle({ ...custom, touch_keyboard_schemes: undefined })).toBe(
    "自定义双拼",
  );
  // 先离开双拼再回来：记住的中文方案是双拼时，同样落在小鹤的键盘上。
  expect(
    inferredTouchKeyboardScheme({
      ...custom,
      scheme: "cantonese",
      last_chinese_scheme: "shuangpin",
    }),
  ).toBe("xiaohe");
});

test("smart ABC uses its own touch keyboard when enabled", () => {
  const smartAbc: Preferences = {
    ...preferences,
    scheme: "shuangpin",
    shuangpin_profile: "smart_abc",
    touch_keyboard_schemes: { enabled: ["quanpin", "smart_abc"] },
  };

  expect(inferredTouchKeyboardScheme(smartAbc)).toBe("smart_abc");
  expect(touchKeyboardSchemeTitle({ ...smartAbc, touch_keyboard_schemes: undefined })).toBe(
    "智能 ABC 双拼",
  );
});

test("九键双拼默认关闭，启用后写入全拼方案与独立布局并可回读", () => {
  expect(defaultTouchKeyboardSchemes).not.toContain("nine_key_shuangpin");
  const next = selectHomeTouchKeyboardScheme(preferences, "nine_key_shuangpin");
  expect(next.scheme).toBe("quanpin");
  expect(next.last_chinese_scheme).toBe("quanpin");
  expect(next.touch_keyboard_layout).toBe("nine_key_shuangpin");
  expect(next.touch_keyboard_schemes).toEqual({
    enabled: ["quanpin", "xiaohe", "wubi", "nine_key_shuangpin"],
    selected: "nine_key_shuangpin",
  });
  expect(touchKeyboardSchemeTitle(next)).toBe("九键双拼");
  expect(
    inferredTouchKeyboardScheme({
      ...next,
      touch_keyboard_schemes: { enabled: next.touch_keyboard_schemes!.enabled },
    }),
  ).toBe("nine_key_shuangpin");
  expect(selectTouchKeyboardScheme(next, "quanpin").touch_keyboard_layout).toBe("twenty_six_key");
});

test("粤语双拼写粤拼方案和 26 键布局，只靠 selected 与粤拼区分，默认不启用", () => {
  const next = selectTouchKeyboardScheme(
    {
      ...preferences,
      scheme: "quanpin",
      touch_keyboard_schemes: { enabled: ["quanpin", "cantonese", "cantonese_shuangpin"] },
    },
    "cantonese_shuangpin",
  );
  expect(next.scheme).toBe("cantonese");
  expect(next.last_chinese_scheme).toBe("cantonese");
  expect(next.touch_keyboard_layout).toBe("twenty_six_key");
  expect(next.touch_keyboard_schemes?.selected).toBe("cantonese_shuangpin");
  expect(inferredTouchKeyboardScheme(next)).toBe("cantonese_shuangpin");
  expect(touchKeyboardSchemeTitle(next)).toBe("粤语双拼");
  expect(touchKeyboardSchemeInputScheme("cantonese_shuangpin")).toBe("cantonese");
  expect(defaultTouchKeyboardSchemes).not.toContain("cantonese_shuangpin");
  expect(touchKeyboardLanguages.find(({ id }) => id === "cantonese")?.schemes).toEqual([
    "cantonese",
    "cantonese_shuangpin",
  ]);
});

test("没有记过触屏方案的双拼用户看到方案名，而不是内部代号", () => {
  const titled = (shuangpin_profile: Preferences["shuangpin_profile"], language?: "zh-CN" | "en") =>
    touchKeyboardSchemeTitle(
      {
        ...preferences,
        scheme: "shuangpin",
        shuangpin_profile,
        touch_keyboard_layout: "twenty_six_key",
        touch_keyboard_schemes: undefined,
      },
      language,
    );
  for (const [profile, title] of builtinShuangpinProfiles) expect(titled(profile)).toBe(title);
  expect(titled("custom")).toBe("自定义双拼");
  expect(titled("xiaohe", "en")).toBe("Xiaohe Double Pinyin");
  expect(titled("custom", "en")).toBe("Custom Double Pinyin");
  expect(titled("future" as Preferences["shuangpin_profile"])).toBe("双拼");
});
