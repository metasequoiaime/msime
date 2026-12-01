// 由 InputController.mm 的实现区引入：选中文字造词（#11949）。没有组字时按下 `keybindings.add_selected_word`，经 IMK 客户端读应用里选中的文字，交给共享 Rust 的只读 `selection_entry` 算出种类和建议编码，再打开预填好的「新增词条」。不读剪贴板，也不替用户按 Cmd+C。

// 一次最多读多少个 UTF-16 单元。共享 Rust 只把 32 个字以内的选区收成词，再长的选区不读，直接按空选区打开窗口，省一次到应用里的同步往返。
static const NSUInteger MSIMESelectedWordReadLimit = 64;

// 客户端里选中的文字；客户端不提供文档内容、没有选区或选区太长时为空串。
static NSString *MSIMESelectedWordText(id client) {
    if (!client || ![client respondsToSelector:@selector(selectedRange)] ||
        ![client respondsToSelector:@selector(attributedSubstringFromRange:)]) return @"";
    const NSRange selected = [client selectedRange];
    if (selected.location == NSNotFound || selected.length == 0 || selected.length > MSIMESelectedWordReadLimit) return @"";
    NSAttributedString *text = [client attributedSubstringFromRange:selected];
    return [text isKindOfClass:NSAttributedString.class] ? text.string ?: @"" : @"";
}

- (BOOL)handleAddSelectedWordHotkey:(NSEvent *)event client:(id)client {
    if (!MSIMEToggleChordMatches(_appearance.addSelectedWordToggleChord, event) || [self secureEventInputActive]) return NO;
    // 组字中按下时交还给应用，不打断正在输入的内容。
    if ([_view[@"editing_text"] length] || MSIMEViewHasCompositionCandidates(_view) || [_view[@"phrase_prefix"] length]) return NO;
    // 按住不放只开一次窗口。
    if (event.isARepeat) return YES;
    [self presentAddWordEditorForSelection:MSIMESelectedWordText(client) scheme:[self viewSchemeName]];
    return YES;
}

// 共享 Rust 的回答总是 {kind,key,value}（选区不能当成一个词时 key 和 value 是空串）；调用失败时按当前种类打开空表单。
- (void)presentAddWordEditorForSelection:(NSString *)text scheme:(NSString *)scheme {
    if (!_session || _focusPending) [self prepareSession];
    NSDictionary *options = _session.hostOptions;
    if (!options) { NSBeep(); return; }
    NSDictionary *request = @{ @"options": options,
                               @"action": @{ @"operation": @"selection_entry", @"text": text ?: @"", @"scheme": scheme ?: MSIMEEditionDefaultScheme() } };
    __weak MSIMEInputController *weakSelf = self;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
        NSDictionary *entry = [MSIMEClientSession dictionaryRequest:request error:nil];
        dispatch_async(dispatch_get_main_queue(), ^{
            [weakSelf showAddWordEditorWithEntry:[entry isKindOfClass:NSDictionary.class] ? entry : @{} options:options];
        });
    });
}

- (void)showAddWordEditorWithEntry:(NSDictionary *)entry options:(NSDictionary *)options {
    // 词典窗口还开着就在它上面弹表单，否则照「个人词典」菜单的回退路径新开一个。
    if (!_dictionaryWindow.window.isVisible)
        _dictionaryWindow = [[MSIMEDictionaryWindowController alloc] initWithOptions:options];
    [_dictionaryWindow showWindow:nil];
    MSIMEPresentWindow(_dictionaryWindow.window);
    [_dictionaryWindow presentNewEntryWithKind:entry[@"kind"] key:entry[@"key"] value:entry[@"value"]];
}
