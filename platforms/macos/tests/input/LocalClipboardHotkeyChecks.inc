// #11390：打开本地历史和打开云剪贴板分别认各自的组合键。
static void TestLocalClipboardHotkeyRouting() {
    NSString *suite = [@"msime.local-clipboard-hotkey." stringByAppendingString:NSUUID.UUID.UUIDString];
    NSUserDefaults *defaults = [[NSUserDefaults alloc] initWithSuiteName:suite];
    MSIMEAppearancePreferences *appearance = [[MSIMEAppearancePreferences alloc] initWithDefaults:defaults];
    ModeController *controller = [ModeController alloc];
    ShortcutClient *client = [ShortcutClient new];
    [controller setValue:appearance forKey:@"appearance"];
    [controller setValue:client forKey:@"activeClient"];
    [controller setValue:[ShortcutSession new] forKey:@"session"];
    [controller setValue:@{@"editing_text":@"", @"candidates":@[]} forKey:@"view"];
    const NSEventModifierFlags modifiers = NSEventModifierFlagControl | NSEventModifierFlagOption;
    assert(!appearance.localClipboardToggleChord.bound);
    assert(![controller handleLocalClipboardHotkey:ModeKey(11, modifiers, NO)]);

    [appearance applySharedInputPreferences:@{@"keybindings":@{
        @"open_local_clipboard":@"Ctrl+Alt+KeyB", @"open_cloud_clipboard":@"Ctrl+Alt+KeyV"}}];
    assert(appearance.localClipboardToggleChord.bound);
    assert(![controller handleLocalClipboardHotkey:ModeKey(9, modifiers, NO)]);
    assert(![controller handleLocalClipboardHotkey:ModeKey(11, NSEventModifierFlagControl, NO)]);
    assert([controller handleEvent:ModeKey(11, modifiers, NO) client:client]);
    assert([controller handleEvent:ModeKey(11, modifiers, YES) client:client]);
    assert(controller.localClipboardCalls == 1 && controller.cloudClipboardCalls == 0);
    controller.secureInput = YES;
    assert(![controller handleLocalClipboardHotkey:ModeKey(11, modifiers, NO)]);
    assert(controller.localClipboardCalls == 1);
    MSIMERemoveTestPreferenceSuite(defaults, suite);
}
