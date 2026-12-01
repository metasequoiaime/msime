// 由 InputController.mm 的实现区引入。#11677：打开云剪贴板面板的快捷键，只在水杉是当前输入法、按键经 IMK 送到这里时生效，不注册系统全局热键。
- (BOOL)handleCloudClipboardHotkey:(NSEvent *)event {
    if (!MSIMEToggleChordMatches(_appearance.cloudClipboardToggleChord, event)) return NO;
    // 密码框和终端的安全输入期间不列云端历史，组合键照常交给应用。
    if ([self secureEventInputActive]) return NO;
    // 按住时的重复事件也吞掉，面板只开一次。
    if (event.isARepeat) return YES;
    // 和长按左 Option 打开表情面板一样，先把正在输入的内容上屏，面板里选的条目再插到光标处。
    if (_session && _activeClient && ([_view[@"editing_text"] length] || [_view[@"phrase_prefix"] length])) {
        NSDictionary *finished = [_session command:MSIME_FINISH_COMPOSITION error:nil];
        if (finished) [self apply:finished];
    }
    [self showCloudClipboard:nil];
    return YES;
}
