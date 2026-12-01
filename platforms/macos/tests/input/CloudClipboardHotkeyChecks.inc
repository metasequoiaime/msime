// #11677：打开云剪贴板面板的快捷键。缺省不绑定；绑定后先上屏组字再开面板，重复事件只吞不重开，安全输入期间交给应用。
static void TestCloudClipboardHotkeyRouting() {
    NSString *suite = [@"msime.cloud-clipboard-hotkey." stringByAppendingString:NSUUID.UUID.UUIDString];
    NSUserDefaults *defaults = [[NSUserDefaults alloc] initWithSuiteName:suite];
    MSIMEAppearancePreferences *appearance = [[MSIMEAppearancePreferences alloc] initWithDefaults:defaults];
    ModeController *controller = [ModeController alloc];
    ShortcutClient *client = [ShortcutClient new];
    ShortcutSession *session = [ShortcutSession new];
    [controller setValue:appearance forKey:@"appearance"];
    [controller setValue:client forKey:@"activeClient"];
    [controller setValue:session forKey:@"session"];
    NSDictionary *idle = @{@"editing_text":@"", @"candidates":@[]};
    [controller setValue:idle forKey:@"view"];
    const NSEventModifierFlags ctrlOption = NSEventModifierFlagControl | NSEventModifierFlagOption;
    assert(!appearance.cloudClipboardToggleChord.bound);
    assert(![controller handleCloudClipboardHotkey:ModeKey(9, ctrlOption, NO)]);
    assert(controller.cloudClipboardCalls == 0);

    [appearance applySharedInputPreferences:@{@"keybindings":@{@"open_cloud_clipboard":@"Ctrl+Alt+KeyV"}}];
    assert(appearance.cloudClipboardToggleChord.bound);
    // 修饰键必须完全一致：多一个 Shift 或少一个 Option 都不是它。
    assert(![controller handleCloudClipboardHotkey:ModeKey(9, ctrlOption | NSEventModifierFlagShift, NO)]);
    assert(![controller handleCloudClipboardHotkey:ModeKey(9, NSEventModifierFlagControl, NO)]);
    assert(controller.cloudClipboardCalls == 0);
    assert([controller handleEvent:ModeKey(9, ctrlOption, NO) client:client]);
    assert(controller.cloudClipboardCalls == 1 && session.commandCalls == 0);
    assert([controller handleEvent:ModeKey(9, ctrlOption, YES) client:client]);
    assert(controller.cloudClipboardCalls == 1);

    // 英文模式下同样生效。
    appearance.englishMode = YES;
    assert([controller handleEvent:ModeKey(9, ctrlOption, NO) client:client]);
    assert(controller.cloudClipboardCalls == 2);
    appearance.englishMode = NO;

    // 有组字时先上屏再开面板。
    [controller setValue:@{@"editing_text":@"ni", @"candidates":@[]} forKey:@"view"];
    session.nextTransition = @{@"handled":@YES, @"commit":@"你", @"view":idle};
    assert([controller handleEvent:ModeKey(9, ctrlOption, NO) client:client]);
    assert(session.lastCommand == MSIME_FINISH_COMPOSITION && controller.cloudClipboardCalls == 3);
    session.nextTransition = nil;

    controller.secureInput = YES;
    assert(![controller handleCloudClipboardHotkey:ModeKey(9, ctrlOption, NO)]);
    controller.secureInput = NO;
    assert(controller.cloudClipboardCalls == 3);

    // 解绑后交还应用。
    [appearance applySharedInputPreferences:@{@"keybindings":@{@"open_cloud_clipboard":@""}}];
    assert(!appearance.cloudClipboardToggleChord.bound);
    assert(![controller handleCloudClipboardHotkey:ModeKey(9, ctrlOption, NO)]);
    MSIMERemoveTestPreferenceSuite(defaults, suite);
}
