// 选中文字造词键（#11949）的路由：出厂不绑定；绑上以后只在没有组字时接管，读客户端里选中的文字和当时的方案交给表单；按住不放只开一次；密码框里不生效；选区太长时不读文字。
static void TestAddSelectedWordHotkeyRouting() {
    NSString *suite = [@"msime.add-selected-word-hotkey." stringByAppendingString:NSUUID.UUID.UUIDString];
    NSUserDefaults *defaults = [[NSUserDefaults alloc] initWithSuiteName:suite];
    MSIMEAppearancePreferences *appearance = [[MSIMEAppearancePreferences alloc] initWithDefaults:defaults];
    ModeController *controller = [ModeController alloc];
    ShortcutClient *client = [ShortcutClient new];
    ShortcutSession *session = [ShortcutSession new];
    [controller setValue:appearance forKey:@"appearance"];
    [controller setValue:client forKey:@"activeClient"];
    [controller setValue:session forKey:@"session"];
    NSDictionary *idle = @{@"local_mode":@"none", @"editing_text":@"", @"candidates":@[]};
    [controller setValue:idle forKey:@"view"];
    appearance.englishMode = YES;
    client.document = @"我爱水杉输入法";
    client.selection = NSMakeRange(2, 2);
    const NSEventModifierFlags chord = NSEventModifierFlagControl | NSEventModifierFlagOption;

    // 出厂不绑定：同一个组合交还给应用，不读文档。
    assert(![controller handleAddSelectedWordHotkey:ModeKey(13, chord, NO) client:client]);
    assert(controller.addWordRequests.count == 0 && client.documentReads == 0);

    [appearance applySharedInputPreferences:@{@"keybindings":@{@"add_selected_word":@"Ctrl+Alt+KeyW"}}];
    assert([controller handleEvent:ModeKey(13, chord, NO) client:client]);
    assert([controller.addWordRequests isEqualToArray:(@[@[@"水杉", @"quanpin"]])]);
    assert([client.document isEqualToString:@"我爱水杉输入法"] && client.insertions.count == 0);

    // 按住不放：重复事件吞掉，不再开表单。
    assert([controller handleEvent:ModeKey(13, chord, YES) client:client]);
    assert(controller.addWordRequests.count == 1);

    // 修饰键不同不算。
    assert(![controller handleAddSelectedWordHotkey:ModeKey(13, NSEventModifierFlagControl, NO) client:client]);
    assert(controller.addWordRequests.count == 1);

    // 组字中交还给应用，不打断正在输入的内容。
    [controller setValue:@{@"local_mode":@"none", @"editing_text":@"shui", @"candidates":@[]} forKey:@"view"];
    assert(![controller handleAddSelectedWordHotkey:ModeKey(13, chord, NO) client:client]);
    assert(controller.addWordRequests.count == 1);

    // 密码框里不生效，也不读文档。
    [controller setValue:idle forKey:@"view"];
    controller.secureInput = YES;
    const NSUInteger readsBeforeSecure = client.documentReads;
    assert(![controller handleAddSelectedWordHotkey:ModeKey(13, chord, NO) client:client]);
    assert(controller.addWordRequests.count == 1 && client.documentReads == readsBeforeSecure);
    controller.secureInput = NO;

    // 五笔方案里按下时带上五笔的方案标识，由共享 Rust 选五笔词库。
    [controller setValue:@{@"local_mode":@"none", @"editing_text":@"", @"candidates":@[], @"scheme":@(msime::mac::scheme::Wubi)} forKey:@"view"];
    assert([controller handleAddSelectedWordHotkey:ModeKey(13, chord, NO) client:client]);
    assert([controller.addWordRequests.lastObject isEqualToArray:(@[@"水杉", @"wubi"])]);

    // 没有选区时仍然打开表单，文字为空，由用户自己填。
    [controller setValue:idle forKey:@"view"];
    client.selection = NSMakeRange(3, 0);
    assert([controller handleAddSelectedWordHotkey:ModeKey(13, chord, NO) client:client]);
    assert([controller.addWordRequests.lastObject isEqualToArray:(@[@"", @"quanpin"])]);

    // 选区比一个词长得多时只问一次选区，不读文字。
    NSMutableString *paragraph = [NSMutableString string];
    for (int i = 0; i < 20; ++i) [paragraph appendString:@"一段很长的话"];
    client.document = paragraph;
    client.selection = NSMakeRange(0, paragraph.length);
    const NSUInteger readsBeforeLong = client.documentReads;
    assert([controller handleAddSelectedWordHotkey:ModeKey(13, chord, NO) client:client]);
    assert([controller.addWordRequests.lastObject isEqualToArray:(@[@"", @"quanpin"])]);
    assert(client.documentReads == readsBeforeLong + 1);

    // 清掉绑定以后又交还给应用。
    [appearance applySharedInputPreferences:@{@"keybindings":@{@"add_selected_word":@""}}];
    const NSUInteger requests = controller.addWordRequests.count;
    assert(![controller handleAddSelectedWordHotkey:ModeKey(13, chord, NO) client:client]);
    assert(controller.addWordRequests.count == requests);
    MSIMERemoveTestPreferenceSuite(defaults, suite);
}
