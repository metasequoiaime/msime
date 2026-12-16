// 原生设置窗口在另一个进程里写的八个键（含 #11949 的选中文字造词和 #11677 的打开云剪贴板两个快捷键），输入法进程保存外观时不能用自己滞后的缓存把它们改回去。输入法每次保存都把 -sharedPreferencesByMerging: 的结果经 MSIMEMergePreferenceSnapshot 叠在刚读到的文档上（InputController.mm 的 persistAppearancePreferences），所以只要这份覆盖里没有这六个键、嵌套的 keybindings 和 quanpin_helpcode 也只带它自己拥有的子键，文档里的值就留着。本机旧键（NSUserDefaults）全都设上，让覆盖里的 keybindings 尽可能满；缓存停在一份还没有这六个键的旧文档上，模拟设置窗口写完、输入法还没重读就保存的那一刻。不建窗口，没有图形会话也能跑。
#import "../../src/settings/AppearancePreferences.h"
#import "../../src/settings/PreferenceSnapshotMerge.h"
#import "TestPreferenceSuite.h"
#include <cstdio>

static int failures = 0;

static void expect(BOOL condition, const char *what) {
    if (condition) return;
    std::fprintf(stderr, "NativeKeysPreservedTest: %s\n", what);
    ++failures;
}

int main() {
    @autoreleasepool {
        NSString *suite = [@"msime.native-keys-preserved." stringByAppendingString:NSUUID.UUID.UUIDString];
        NSUserDefaults *defaults = [[NSUserDefaults alloc] initWithSuiteName:suite];
        for (NSString *key in @[@"MSIMEClientInputModeShortcut", @"MSIMEClientShiftTapShortcut", @"MSIMEClientControlTapShortcut",
                                @"MSIMEClientCapsLockTapShortcut", @"MSIMEClientControlOptionSpaceShortcut",
                                @"MSIMEClientCharacterSetShortcut", @"MSIMEClientFullWidthShortcut"])
            [defaults setBool:YES forKey:key];
        [defaults setObject:@"Ctrl+KeyK" forKey:@"MSIMEClientQuickPhraseHotkey"];
        NSString *root = [NSTemporaryDirectory() stringByAppendingPathComponent:NSUUID.UUID.UUIDString];
        MSIMEAppearancePreferences *appearance =
            [[MSIMEAppearancePreferences alloc] initWithDefaults:defaults skinsRoot:[NSURL fileURLWithPath:root]];
        // 输入法缓存里的旧文档：原生设置独占的键都还是出厂值（缺键）。
        NSDictionary *stale = @{
            @"keybindings": @{@"switch_language_shift": @YES},
            @"quanpin_helpcode": @{@"enabled": @YES},
            @"learning": @YES,
        };
        [appearance applySharedInputPreferences:stale];
        // 原生设置窗口随后写进文档的值，全是非出厂值。
        NSDictionary *written = @{
            @"keybindings": @{@"switch_language_shift": @YES, @"shift_tap_uppercase_english": @YES, @"symbol_panel_left_option_hold": @YES,
                              @"shift_tap_select_candidates": @YES,
                              @"add_selected_word": @"Ctrl+Alt+KeyW", @"open_cloud_clipboard": @"Ctrl+Alt+KeyV",
                              @"open_local_clipboard": @"Ctrl+Alt+KeyB"},
            @"quanpin_helpcode": @{@"enabled": @YES, @"schema": @"zhengma", @"component_filter_backtick": @YES},
            @"wubi_phrase_placement": @"top",
            @"preserve_english_punctuation": @[@",", @"`"],
            @"update_auto_download": @YES,
            @"learning": @YES,
        };
        NSDictionary *overrides = [appearance sharedPreferencesByMerging:@{}];
        expect(overrides != nil, "the host produced its overrides");
        for (NSString *key in @[@"wubi_phrase_placement", @"preserve_english_punctuation", @"update_auto_download"])
            expect(overrides[key] == nil, [[@"the host republishes " stringByAppendingString:key] UTF8String]);
        NSDictionary *keys = overrides[@"keybindings"];
        expect([keys isKindOfClass:NSDictionary.class] && keys.count > 0, "the local shortcuts reach keybindings, so the nested merge is exercised");
        expect(keys[@"shift_tap_uppercase_english"] == nil, "the host republishes keybindings.shift_tap_uppercase_english");
        expect(keys[@"shift_tap_select_candidates"] == nil, "输入法的外观保存补丁不包含左右 Shift 选词");
        expect(keys[@"symbol_panel_left_option_hold"] == nil, "the host republishes keybindings.symbol_panel_left_option_hold");
        expect(keys[@"add_selected_word"] == nil, "the host republishes keybindings.add_selected_word");
        expect(keys[@"open_cloud_clipboard"] == nil, "the host republishes keybindings.open_cloud_clipboard");
        expect(keys[@"open_local_clipboard"] == nil, "输入法的外观保存补丁不包含本地剪贴板快捷键");
        // 输入法拥有 quanpin_helpcode.enabled 并逐字段合并，只要覆盖里没有 component_filter_backtick 就不会改回。
        NSDictionary *helpcode = overrides[@"quanpin_helpcode"];
        expect(![helpcode isKindOfClass:NSDictionary.class] || helpcode[@"component_filter_backtick"] == nil,
               "the host republishes quanpin_helpcode.component_filter_backtick");

        NSDictionary *merged = MSIMEMergePreferenceSnapshot(written, overrides);
        expect([merged[@"keybindings"][@"shift_tap_uppercase_english"] isEqual:@YES], "keybindings.shift_tap_uppercase_english survived the host's save");
        expect([merged[@"keybindings"][@"shift_tap_select_candidates"] isEqual:@YES], "保存外观后仍保留原生设置写入的左右 Shift 选词");
        expect([merged[@"keybindings"][@"symbol_panel_left_option_hold"] isEqual:@YES], "keybindings.symbol_panel_left_option_hold survived the host's save");
        expect([merged[@"keybindings"][@"add_selected_word"] isEqual:@"Ctrl+Alt+KeyW"], "keybindings.add_selected_word survived the host's save");
        expect([merged[@"keybindings"][@"open_cloud_clipboard"] isEqual:@"Ctrl+Alt+KeyV"], "keybindings.open_cloud_clipboard survived the host's save");
        expect([merged[@"keybindings"][@"open_local_clipboard"] isEqual:@"Ctrl+Alt+KeyB"], "保存外观后，原生设置写入的本地剪贴板快捷键仍然存在");
        expect([merged[@"quanpin_helpcode"][@"component_filter_backtick"] isEqual:@YES], "quanpin_helpcode.component_filter_backtick survived the host's save");
        expect([merged[@"wubi_phrase_placement"] isEqual:@"top"], "wubi_phrase_placement survived the host's save");
        expect([merged[@"preserve_english_punctuation"] isEqual:(@[@",", @"`"])], "preserve_english_punctuation survived the host's save");
        expect([merged[@"update_auto_download"] isEqual:@YES], "update_auto_download survived the host's save");
        MSIMERemoveTestPreferenceSuite(defaults, suite);
    }
    return failures == 0 ? 0 : 1;
}
