#pragma once
#import <AppKit/AppKit.h>
#import "../core/EditionIdentity.h"

inline NSMenuItem *CreateInputModeItem(NSString *title, SEL action, id target, BOOL selected)
{
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:@""];
    item.target = target;
    item.enabled = YES;
    item.state = selected ? NSControlStateValueOn : NSControlStateValueOff;
    return item;
}

/// 菜单按颜色模式（`theme`）着色，`system` 时交给 AppKit 跟随系统。macOS 的菜单没有单独的明暗设置；固定明暗的主题由 InputController 把 `theme` 钉住再交过来。
inline void ApplyMetasequoiaMenuTheme(NSMenu *menu, NSDictionary *preferences)
{
    if (menu == nil) return;
    id resolved = preferences[@"theme"];
    if ([resolved isEqual:@"light"])
        menu.appearance = [NSAppearance appearanceNamed:NSAppearanceNameAqua];
    else if ([resolved isEqual:@"system"])
        menu.appearance = nil;
    else
        menu.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
}

inline NSMenu *CreateMetasequoiaInputMenu(id target, BOOL englishMode, BOOL traditionalOutput)
{
    NSMenu *menu = [[NSMenu alloc] initWithTitle:MSIMEEditionDisplayName()];
    menu.autoenablesItems = NO;
    [menu addItem:CreateInputModeItem(@"中文输入", @selector(selectChineseMode:), target, !englishMode)];
    [menu addItem:CreateInputModeItem(@"英文输入", @selector(selectEnglishMode:), target, englishMode)];
    [menu addItem:[NSMenuItem separatorItem]];
    [menu addItem:CreateInputModeItem(@"简体输出", @selector(selectSimplifiedOutput:), target, !traditionalOutput)];
    [menu addItem:CreateInputModeItem(@"繁体输出", @selector(selectTraditionalOutput:), target, traditionalOutput)];
    [menu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *palette = [[NSMenuItem alloc] initWithTitle:@"表情与符号…" action:@selector(openCharacterPalette:) keyEquivalent:@""];
    palette.target = target; palette.enabled = YES; [menu addItem:palette];
    NSMenuItem *update = [[NSMenuItem alloc] initWithTitle:@"检查更新…" action:@selector(checkForUpdates:) keyEquivalent:@""];
    update.target = target; update.enabled = YES; [menu addItem:update];
    NSMenuItem *settings = [[NSMenuItem alloc] initWithTitle:[MSIMEEditionDisplayName() stringByAppendingString:@"设置…"] action:@selector(showPreferences:) keyEquivalent:@""];
    settings.target = target; settings.enabled = YES; [menu addItem:settings];
    // 原生设置窗口（shared/settings-ui）放着设置应用里还没有的设置，迁移期两个设置界面并存。
    NSMenuItem *nativeSettings = [[NSMenuItem alloc] initWithTitle:@"更多设置…" action:@selector(showNativeSettings:) keyEquivalent:@""];
    nativeSettings.target = target; nativeSettings.enabled = YES; [menu addItem:nativeSettings];
    NSMenuItem *localTranslation = [[NSMenuItem alloc] initWithTitle:@"本地模型翻译…" action:@selector(showLocalTranslationSettings:) keyEquivalent:@""];
    localTranslation.target = target; localTranslation.enabled = YES; [menu addItem:localTranslation];
    [menu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *voice = [[NSMenuItem alloc] initWithTitle:@"开始/结束语音输入（⌃⌥V）" action:@selector(showVoicePanel) keyEquivalent:@""];
    voice.target = target; voice.enabled = YES; [menu addItem:voice];
    NSMenuItem *voiceSettings = [[NSMenuItem alloc] initWithTitle:@"语音输入设置…" action:@selector(showVoiceSettings:) keyEquivalent:@""];
    voiceSettings.target = target; voiceSettings.enabled = YES; [menu addItem:voiceSettings];
    return menu;
}
