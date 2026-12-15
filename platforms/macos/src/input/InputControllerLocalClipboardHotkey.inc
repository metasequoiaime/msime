// #11390：当前输入法收到快捷键时，打开原生面板的本地剪贴板页。
- (BOOL)handleLocalClipboardHotkey:(NSEvent *)event {
    if (!MSIMEToggleChordMatches(_appearance.localClipboardToggleChord, event) ||
        [self secureEventInputActive]) return NO;
    if (event.isARepeat) return YES;
    return [self openLocalClipboardForCurrentClient];
}

- (BOOL)openLocalClipboardForCurrentClient {
    Class bridge = NSClassFromString(@"MSIMEBackendWindowBridge");
    id shared = [bridge respondsToSelector:@selector(shared)] ? [bridge performSelector:@selector(shared)] : nil;
    if (![shared respondsToSelector:@selector(showLocalClipboardWithOptions:selectionAttempt:)] ||
        ![self sharedTextToolApplication]) return NO;
    if (_session && ([_view[@"editing_text"] length] || [_view[@"phrase_prefix"] length])) {
        NSDictionary *finished = [_session command:MSIME_FINISH_COMPOSITION error:nil];
        if (!finished) return NO;
        [self apply:finished];
    }
    return [self showSharedTextTool:@"local-clipboard" options:[self runtimeOptions] bridge:shared];
}
