#import "../../src/input/InputController.mm"
#import "../settings/TestPreferenceSuite.h"
#include <cassert>
#include <sqlite3.h>

@interface SpacingClient : NSObject <MSIMETextClient>
@property(nonatomic, copy) NSString *document;
@property(nonatomic) NSRange selection;
@property(nonatomic) NSRange marking;
@property(nonatomic) BOOL unreadable;
@property(nonatomic) BOOL keepMarkAfterCommit;
@end
@implementation SpacingClient
- (NSString *)bundleIdentifier { return @"app.example.Writer"; }
- (NSRange)selectedRange { return self.selection; }
- (NSRange)markedRange { return self.marking; }
- (NSAttributedString *)attributedSubstringFromRange:(NSRange)range {
    if (self.unreadable || range.location > self.document.length || range.length > self.document.length - range.location) return nil;
    return [[NSAttributedString alloc] initWithString:[self.document substringWithRange:range]];
}
- (void)insertText:(id)value replacementRange:(NSRange)range {
    NSString *text = [value isKindOfClass:NSAttributedString.class] ? [value string] : value;
    NSRange target = range.location != NSNotFound ? range : self.marking.location != NSNotFound ? self.marking : self.selection;
    self.document = [self.document stringByReplacingCharactersInRange:target withString:text];
    self.selection = NSMakeRange(target.location + text.length, 0);
    if (!self.keepMarkAfterCommit) self.marking = NSMakeRange(NSNotFound, 0);
}
- (void)setMarkedText:(id)value selectionRange:(NSRange)selection replacementRange:(NSRange)replacement {
    NSString *text = [value isKindOfClass:NSAttributedString.class] ? [value string] : value;
    if (self.keepMarkAfterCommit && !text.length) return;
    NSRange target = replacement.location != NSNotFound ? replacement : self.marking.location != NSNotFound ? self.marking : self.selection;
    self.document = [self.document stringByReplacingCharactersInRange:target withString:text ?: @""];
    self.marking = text.length ? NSMakeRange(target.location, text.length) : NSMakeRange(NSNotFound, 0);
    self.selection = NSMakeRange(target.location + selection.location, selection.length);
}
@end

// 按 Chromium 的 RenderWidgetHostViewCocoa 和 Blink 的次序建模（ChatGPT 桌面版、Brave 网页同此）：
// 输入法的查询读浏览器进程的本地缓存；按键处理中不带范围的 insertText: 只记进 _textToBeInserted，按键结束才提交给渲染进程，
// 同时在本地缓存里先插入原文并清掉 _hasMarkedText；带范围的 insertText: 立即提交，渲染进程按范围替换（ReplaceTextAndKeepSelection）
// 并结束组字；不带范围的提交有组字时替换组字，否则插在光标处。按键结束后缓存与渲染进程同步。
@interface ChromiumSpacingClient : NSObject <MSIMETextClient>
@property(nonatomic, copy) NSString *rendered;
@property(nonatomic) NSRange composition;
@property(nonatomic) NSUInteger caret;
@property(nonatomic, copy) NSString *cache;
@property(nonatomic) NSRange cacheSelection;
@property(nonatomic) NSRange marked;
@property(nonatomic) BOOL handlingKey;
@property(nonatomic, copy) NSString *queued;
@end
@implementation ChromiumSpacingClient
- (NSString *)bundleIdentifier { return @"app.example.Writer"; }
- (NSRange)selectedRange { return self.cacheSelection; }
- (NSRange)markedRange { return self.marked; }
- (NSAttributedString *)attributedSubstringFromRange:(NSRange)range {
    if (range.location > self.cache.length || range.length > self.cache.length - range.location) return nil;
    return [[NSAttributedString alloc] initWithString:[self.cache substringWithRange:range]];
}
- (void)renderCommit:(NSString *)text range:(NSRange)range {
    if (range.location != NSNotFound) {
        // SetSelectionOffsets 越界失败时整个替换作废。
        if (range.location > self.rendered.length || range.length > self.rendered.length - range.location) return;
        self.rendered = [self.rendered stringByReplacingCharactersInRange:range withString:text];
        if (self.caret >= NSMaxRange(range)) self.caret = self.caret + text.length - range.length;
        self.composition = NSMakeRange(NSNotFound, 0);
        return;
    }
    const NSRange target = self.composition.location != NSNotFound ? self.composition : NSMakeRange(self.caret, 0);
    self.rendered = [self.rendered stringByReplacingCharactersInRange:target withString:text];
    self.caret = target.location + text.length;
    self.composition = NSMakeRange(NSNotFound, 0);
}
- (void)insertText:(id)value replacementRange:(NSRange)range {
    NSString *text = [value isKindOfClass:NSAttributedString.class] ? [value string] : value;
    if (self.handlingKey && range.location == NSNotFound) {
        self.queued = [self.queued ?: @"" stringByAppendingString:text];
        const NSUInteger start = self.marked.location != NSNotFound ? self.marked.location : self.cacheSelection.location;
        self.cache = [self.cache stringByReplacingCharactersInRange:NSMakeRange(start, 0) withString:text];
        self.cacheSelection = NSMakeRange(start + text.length, 0);
    } else {
        [self renderCommit:text range:range];
    }
    self.marked = NSMakeRange(NSNotFound, 0);
}
- (void)setMarkedText:(id)value selectionRange:(NSRange)selection replacementRange:(NSRange)replacement {
    (void)selection; (void)replacement;
    NSString *text = [value isKindOfClass:NSAttributedString.class] ? [value string] : value;
    assert(!text.length);
    self.marked = NSMakeRange(NSNotFound, 0);
}
- (void)endKey {
    self.handlingKey = NO;
    if (self.queued.length) [self renderCommit:self.queued range:NSMakeRange(NSNotFound, 0)];
    self.queued = nil;
    self.cache = self.rendered;
    self.cacheSelection = NSMakeRange(self.caret, 0);
}
@end

static ChromiumSpacingClient *ChromiumClient(NSString *document, NSRange composition) {
    ChromiumSpacingClient *client = [ChromiumSpacingClient new];
    client.rendered = document;
    client.cache = document;
    client.composition = composition;
    client.marked = composition;
    client.caret = document.length;
    client.cacheSelection = NSMakeRange(document.length, 0);
    return client;
}

@interface SpacingController : MSIMEInputController
@property(nonatomic) BOOL secure;
@property(nonatomic) BOOL switchesModeDuringEvent;
@property(nonatomic) msime::mac::TypingSource lastKeySource;
@end
@implementation SpacingController
- (void)ensureAppearance {}
- (void)prepareSession {}
- (BOOL)secureEventInputActive { return self.secure; }
- (void)recordKeyPress:(NSEvent *)event client:(id)sender source:(msime::mac::TypingSource)source {
    (void)event; (void)sender;
    self.lastKeySource = source;
}
- (BOOL)handleKeyEvent:(NSEvent *)event client:(id)sender {
    if (!self.switchesModeDuringEvent) return [super handleKeyEvent:event client:sender];
    MSIMEAppearancePreferences *appearance = [self valueForKey:@"appearance"];
    appearance.englishMode = YES;
    return NO;
}
- (void)recordPassthroughKey:(NSEvent *)event client:(id)sender { (void)event; (void)sender; }
- (void)reportKeyToLifecycle:(NSEvent *)event { (void)event; }
- (void)renderCandidates {}
- (void)synchronizeCandidateServices {}
- (void)refreshFloatingToolbarState {}
@end

static SpacingClient *Client(NSString *document) {
    SpacingClient *client = [SpacingClient new];
    client.document = document;
    client.selection = NSMakeRange(document.length, 0);
    client.marking = NSMakeRange(NSNotFound, 0);
    return client;
}
// 跨次空格在按键返回后的主队列里改写：排在它后面的哨兵跑过，它就跑过了。
static void Drain() {
    __block BOOL drained = NO;
    dispatch_async(dispatch_get_main_queue(), ^{ drained = YES; });
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:5];
    while (!drained && deadline.timeIntervalSinceNow > 0) CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.05, true);
    assert(drained);
}
static NSEvent *Key(NSString *text, NSEventModifierFlags flags = 0) {
    return [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:flags timestamp:0
        windowNumber:0 context:nil characters:text charactersIgnoringModifiers:text isARepeat:NO keyCode:0];
}

int main() {
    @autoreleasepool {
        [NSApplication sharedApplication];
        char *defaults = msime_client_default_preferences();
        NSDictionary *reply = [NSJSONSerialization JSONObjectWithData:[[NSString stringWithUTF8String:defaults] dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
        msime_client_string_free(defaults);
        NSMutableDictionary *preferences = [reply[@"value"] mutableCopy];
        preferences[@"default_ime_mode"] = @"chinese";
        preferences[@"cross_commit_spacing"] = @YES;
        preferences[@"learning"] = @NO;
        NSString *root = [NSTemporaryDirectory() stringByAppendingPathComponent:NSUUID.UUID.UUIDString];
        NSMutableDictionary *options = [@{@"api_version": @1, @"preferences": preferences} mutableCopy];
        for (NSString *name in @[@"resources", @"user_data", @"cache", @"dictionaries"]) {
            options[name] = [root stringByAppendingPathComponent:name];
            assert([NSFileManager.defaultManager createDirectoryAtPath:options[name] withIntermediateDirectories:YES attributes:nil error:nil]);
        }
        sqlite3 *database = nullptr;
        assert(sqlite3_open([[options[@"dictionaries"] stringByAppendingPathComponent:@"msime-pinyin.db"] fileSystemRepresentation], &database) == SQLITE_OK);
        assert(sqlite3_exec(database, "CREATE TABLE tbl_1_j(key TEXT,jp TEXT,value TEXT,weight INTEGER); INSERT INTO tbl_1_j VALUES('jia','j','甲',100);", nullptr, nullptr, nullptr) == SQLITE_OK);
        assert(sqlite3_close(database) == SQLITE_OK);
        NSError *error = nil;
        MSIMEClientSession *session = [[MSIMEClientSession alloc] initWithOptions:options error:&error];
        assert(session && !error);
        assert([session setFocused:YES error:&error] && !error);
        NSString *suite = [@"msime.cross-commit-spacing." stringByAppendingString:NSUUID.UUID.UUIDString];
        NSUserDefaults *defaultsSuite = [[NSUserDefaults alloc] initWithSuiteName:suite];
        MSIMEAppearancePreferences *appearance = [[MSIMEAppearancePreferences alloc] initWithDefaults:defaultsSuite];
        appearance.floatingToolbarEnabled = NO;
        [appearance activateInputModeForApplication:@"app.example.Writer"];
        [appearance applySharedInputPreferences:preferences];
        appearance.englishMode = YES;
        appearance.fullWidthInput = NO;
        SpacingController *controller = [SpacingController alloc];
        [controller setValue:appearance forKey:@"appearance"];
        [controller setValue:session forKey:@"session"];
        [controller setValue:@{@"scheme": @0, @"editing_text": @"", @"candidates": @[]} forKey:@"view"];
        SpacingClient *client = Client(@"甲");
        [controller setValue:client forKey:@"activeClient"];
        assert([controller handleEvent:Key(@"A") client:client]);
        Drain();
        assert([client.document isEqual:@"甲 A"]);
        assert([controller handleEvent:Key(@"B") client:client]);
        Drain();
        assert([client.document isEqual:@"甲 AB"]);
        assert(![controller handleEvent:Key(@"A", NSEventModifierFlagCommand) client:client]);
        client = Client(@"甲");
        client.unreadable = YES;
        [controller setValue:client forKey:@"activeClient"];
        [controller apply:@{@"commit":@"AB", @"commit_context":@{@"scheme":@0, @"local_mode":@"temporary_english"},
            @"view":[session viewWithError:nil]}];
        Drain();
        assert([client.document isEqual:@"甲AB"]);
        appearance.englishMode = NO;
        // 候选提交经真实会话与控制器 apply:，避开文档里的预编辑后在英文右侧补空格。
        client = Client(@"A");
        [controller setValue:client forKey:@"activeClient"];
        for (uint8_t character : {'j', 'i', 'a'})
            [controller apply:[session typeASCII:character shift:NO error:nil]];
        [controller apply:[session command:MSIME_COMMIT_CANDIDATE error:nil]];
        Drain();
        assert([client.document isEqual:@"A 甲"]);
        // IMK 客户端若在提交回调后仍报告旧 marked text，不能再做绝对范围替换，
        // 否则同一段英文会被追加一次（#11149）。
        appearance.englishMode = NO;
        client = Client(@"甲mcp");
        client.selection = NSMakeRange(client.document.length, 0);
        client.marking = NSMakeRange(1, 3);
        client.keepMarkAfterCommit = YES;
        [controller setValue:client forKey:@"activeClient"];
        [controller setValue:@YES forKey:@"clientHasMarkedText"];
        [controller apply:@{@"commit":@"mcp", @"commit_context":@{@"scheme":@0, @"local_mode":@"none"},
            @"view":@{@"scheme":@0, @"editing_text":@"", @"candidates":@[]}}];
        Drain();
        assert([client.document isEqual:@"甲mcp"]);
        assert(NSEqualRanges(client.marking, NSMakeRange(1, 3)));
        client = Client(@"甲");
        [controller setValue:client forKey:@"activeClient"];
        [controller apply:@{@"commit": @"AB", @"commit_context": @{@"scheme": @0, @"local_mode": @"temporary_english"},
            @"view": [session viewWithError:nil]}];
        Drain();
        assert([client.document isEqual:@"甲 AB"]);
        // Chromium 系客户端：组字里的 PR 上屏要等按键结束才送到渲染进程，同步的范围替换抢先落地，
        // 结束了组字，随后的原文又插一次，得到 "甲 PRPR"。
        ChromiumSpacingClient *chromium = ChromiumClient(@"甲PR", NSMakeRange(1, 2));
        [controller setValue:chromium forKey:@"activeClient"];
        [controller setValue:@YES forKey:@"clientHasMarkedText"];
        chromium.handlingKey = YES;
        [controller apply:@{@"commit":@"PR", @"commit_context":@{@"scheme":@0, @"local_mode":@"none"},
            @"view":@{@"scheme":@0, @"editing_text":@"", @"candidates":@[]}}];
        [chromium endKey];
        Drain();
        assert([chromium.rendered isEqual:@"甲 PR"]);
        // 英文模式直接上屏的大写字母同样晚到；同步替换越界作废，空格加不上。
        appearance.englishMode = YES;
        chromium = ChromiumClient(@"甲", NSMakeRange(NSNotFound, 0));
        [controller setValue:chromium forKey:@"activeClient"];
        [controller setValue:@NO forKey:@"clientHasMarkedText"];
        chromium.handlingKey = YES;
        assert([controller handleEvent:Key(@"P", NSEventModifierFlagShift) client:chromium]);
        [chromium endKey];
        Drain();
        assert([chromium.rendered isEqual:@"甲 P"]);
        appearance.englishMode = NO;
        client = Client(@"甲");
        [controller setValue:client forKey:@"activeClient"];
        [controller apply:@{@"commit": @"AB", @"commit_context": @{@"scheme": @0, @"local_mode": @"url"},
            @"view": [session viewWithError:nil]}];
        Drain();
        assert([client.document isEqual:@"甲AB"]);
        preferences[@"cross_commit_spacing_excluded_apps"] = @[@"APP.EXAMPLE.WRITER"];
        assert(([session updatePreferencesSnapshot:@{@"format_version": @1, @"revision": @1, @"preferences": preferences} error:nil]));
        [appearance applySharedInputPreferences:preferences];
        appearance.englishMode = YES;
        client = Client(@"甲");
        [controller setValue:client forKey:@"activeClient"];
        assert(![controller handleEvent:Key(@"A") client:client]);
        [controller apply:@{@"commit":@"AB", @"commit_context":@{@"scheme":@0, @"local_mode":@"temporary_english"},
            @"view":[session viewWithError:nil]}];
        Drain();
        assert([client.document isEqual:@"甲AB"]);
        // 通过真实事件分派检查快照时序：键内切模式也不能重标这个键。
        const bool statisticsBefore = MSIMETypingStatisticsEnabled.exchange(true);
        controller.switchesModeDuringEvent = YES;
        appearance.englishMode = NO;
        [controller setValue:client forKey:@"activeClient"];
        [controller setValue:@{@"scheme": @0, @"local_mode": @"none"} forKey:@"view"];
        [controller handleEvent:Key(@"A") client:client];
        assert(appearance.englishMode && controller.lastKeySource == msime::mac::TypingSource::Quanpin);
        // 英文关闭态不被上一次留下的临时日文模式覆盖。
        [controller setValue:@{@"scheme": @0, @"local_mode": @"temporary_japanese"} forKey:@"view"];
        [controller handleEvent:Key(@"A") client:client];
        assert(controller.lastKeySource == msime::mac::TypingSource::English);
        // 尚未接管的新客户端不能借用旧客户端视图。
        [controller handleEvent:Key(@"A") client:Client(@"合成")];
        assert(controller.lastKeySource == msime::mac::TypingSource::Unknown);
        MSIMETypingStatisticsEnabled.store(statisticsBefore);
        [controller setValue:nil forKey:@"session"];
        session = nil;
        assert([NSFileManager.defaultManager removeItemAtPath:root error:nil]);
        MSIMERemoveTestPreferenceSuite(defaultsSuite, suite);
    }
    return 0;
}
