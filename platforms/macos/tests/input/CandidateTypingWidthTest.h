// 真实控制器和离屏面板。逐次交付确定的候选页，不依赖机器能否启用重排模型。
@interface TypingWidthController : ModeController
@property(nonatomic) NSUInteger draws;
@end

@implementation TypingWidthController
- (void)synchronizeCandidateServices {}
- (void)renderCandidates {
    ++self.draws;
    [super renderCandidates];
}
@end

static void TestCandidateTypingWidth() {
    NSString *suite = [@"msime.typing-width." stringByAppendingString:NSUUID.UUID.UUIDString];
    NSUserDefaults *defaults = [[NSUserDefaults alloc] initWithSuiteName:suite];
    MSIMEAppearancePreferences *prefs = [[MSIMEAppearancePreferences alloc] initWithDefaults:defaults];
    TypingWidthController *controller = [TypingWidthController alloc];
    GlossFrameSession *session = [GlossFrameSession new];
    NestingClient *client = [NestingClient new];
    client.caret = NSMakeRect(200, 500, 1, 18);
    GlossFramePanel *panel = [[GlossFramePanel alloc] initWithContentRect:NSZeroRect
        styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
    [controller setValue:prefs forKey:@"appearance"];
    [controller applySharedToolbarPreferences:@{@"candidate_layout":@"horizontal", @"candidate_count_mode":@"fixed",
        @"candidate_page_size":@8, @"candidate_font_size":@15, @"candidate_scale_percent":@105,
        @"candidate_english_gloss":@YES, @"candidate_translations":@YES,
        @"candidate_translation_show_pos":@NO}];
    prefs.englishMode = NO;
    prefs.candidateTheme = @"follow";
    [controller setValue:session forKey:@"session"];
    [controller setValue:client forKey:@"activeClient"];
    [controller setValue:panel forKey:@"panel"];
    auto show = [&](NSString *edit, NSArray *words, int page = 0, BOOL settled = NO) {
        ++session.generation;
        session.editing = edit;
        NSMutableArray *items = [NSMutableArray array];
        for (NSString *word in words) {
            NSUInteger i = items.count;
            [items addObject:@{@"text":word, @"source":@0, @"highlighted":@(i == 0),
                @"id":@{@"session":@1, @"generation":@(session.generation), @"index":@(i)}}];
        }
        session.page = items;
        NSMutableDictionary *view = [[session viewWithError:nil] mutableCopy];
        view[@"page"] = @(page);
        [controller apply:settled ? @{@"view":view, @"status":@"done", @"moved":@YES, @"deferred":@YES} : @{@"view":view}];
        assert(panel.isVisible);
        return panel.frame.size.width;
    };
    auto deliver = [&](NSString *translation) {
        session.delivered = @[@{@"text":session.page[0][@"text"], @"translation":translation}];
        [controller setValue:[session viewWithError:nil] forKey:@"view"];
        [controller renderCandidates];
        assert([MSIMECandidateTranslationColumn(PageButton(panel.contentView, 0).candidateSelection, 1) isEqual:translation]);
    };
    NSArray *wide = @[@"今天下午我们一起去公园散步", @"今天天气很好", @"今天"];
    NSArray *small = @[@"今", @"今天", @"京"];
    const CGFloat narrow = show(@"j", small);
    const CGFloat large = show(@"ji", wide);
    assert(large > narrow);
    BOOL growing = show(@"jin", small) == large;
    panel.resizes = 0;
    const NSRect secondColumn = PageButton(panel.contentView, 1).frame;
    deliver(@"I");
    MSIMECandidateButton *translated = PageButton(panel.contentView, 0);
    BOOL fits = panel.frame.size.width == large && panel.resizes == 0 && translated.itemLayout.translation.width > 0 &&
        NSEqualRects(secondColumn, PageButton(panel.contentView, 1).frame);
    // 原先的完整译文必须一直可见，直到能完整放下较长的替代译文。
    deliver(@"a much longer answer");
    BOOL retained = [translated.translation isEqual:@"I"] && translated.itemLayout.translation.width > 0 &&
        NSEqualRects(secondColumn, PageButton(panel.contentView, 1).frame);

    session.delivered = nil;
    show(@"jint", small);
    NSUInteger draws = controller.draws;
    show(@"jint", small, 0, YES);
    BOOL unchanged = controller.draws == draws;
    MSIMECandidateButton *first = PageButton(panel.contentView, 0);
    BOOL identity = [first.candidateID isEqual:session.page[0][@"id"]] &&
        [PageButton(panel.contentView, -2).candidateID[@"generation"] isEqual:@(session.generation)];
    NSRect held = panel.frame;
    client.caret = NSOffsetRect(client.caret, 24, 0);
    show(@"jint", @[@"今天", @"今", @"京"], 0, YES);
    BOOL reordered = first == PageButton(panel.contentView, 0) && NSEqualRects(held, panel.frame) &&
        [first.candidateSelection isEqual:session.page[0]] && [first.accessibilityLabel containsString:@"今天"];
    client.caret = NSOffsetRect(client.caret, -24, 0);
    [NSRunLoop.mainRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.31]];
    BOOL contracted = panel.resizes == 1 && panel.frame.size.width == narrow;
    panel.resizes = 0;
    show(@"jinti", small);
    panel.resizes = 0;
    NSSize beforeReply = panel.frame.size;
    const NSRect previousColumn = PageButton(panel.contentView, 1).frame;
    deliver(@"a long translation that will not fit in the first column");
    BOOL deferred = NSEqualSizes(panel.frame.size, beforeReply) && panel.resizes == 0 &&
        PageButton(panel.contentView, 0).itemLayout.translation.width == 0 &&
        NSEqualRects(previousColumn, PageButton(panel.contentView, 1).frame);
    [NSRunLoop.mainRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.31]];
    BOOL expanded = panel.resizes == 1 && panel.frame.size.width > narrow &&
        PageButton(panel.contentView, 0).itemLayout.translation.width > 0;
    session.delivered = nil;
    // 每次先让连打保持一个较宽的窗口，再验证退出当前页时立即释放宽度。
    auto start = [&]() {
        show(@"j", wide);
        return show(@"ji", small) == large;
    };
    // 当前高亮词有在途请求时，把回填和停顿收窄合在一起。无回答也必须释放多余宽度。
    auto pending = [&]() {
        BOOL heldWidth = start();
        [controller setValue:@{@"target_languages":@[@"en"]} forKey:@"onDeviceGlossRequest"];
        [controller setValue:[@{@"今":@[@{}]} mutableCopy] forKey:@"onDeviceEnglishQueries"];
        panel.resizes = 0;
        [NSRunLoop.mainRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.30]];
        return heldWidth && panel.resizes == 0 && panel.frame.size.width == large;
    };
    BOOL combined = pending();
    deliver(@"today");
    combined &= panel.resizes == 1 && panel.frame.size.width < large;
    session.delivered = nil;
    BOOL bounded = pending();
    [NSRunLoop.mainRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.48]];
    bounded &= panel.resizes == 1 && panel.frame.size.width == narrow;
    [controller cancelOnDeviceGloss];
    BOOL page = start();
    page &= show(@"ji", small, 1) == narrow;
    BOOL deletion = start();
    deletion &= show(@"j", small) == narrow;
    BOOL hidden = start();
    [controller hideCandidatePanel:"empty"];
    hidden &= show(@"jin", small) == narrow;
    BOOL theme = start();
    prefs.candidateTheme = @"light";
    theme &= show(@"jin", small) < large;
    prefs.candidateTheme = @"follow";
    BOOL font = start();
    prefs.fontSize = 14;
    font &= show(@"jin", small) < large;
    auto endWidth = panel.frame.size.width;
    [NSRunLoop.mainRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.30]];
    assert(panel.frame.size.width == endWidth);
    // 内存里已有系统译文时，查询结果为空的这一键也要在首帧合并，不另发请求。
    session.resources = @"";
    session.enabled = YES;
    session.targetLanguages = @[@"en"];
    session.queryCandidates = @[@{@"text":@"今", @"source":@0, @"online_gloss":@YES}];
    [[MSIMETranslationCache sharedCache] rememberTranslation:@"cached answer" identity:MSIMEOnDeviceGlossIdentity(@"en", @"今")];
    show(@"jint", small);
    BOOL cached = [PageButton(panel.contentView, 0).translation isEqual:@"cached answer"] &&
        PageButton(panel.contentView, 0).itemLayout.translation.width > 0;
    [[MSIMETranslationCache sharedCache] clear];
    std::printf("WIDTH grow=%d fits=%d unchanged=%d identity=%d order=%d shrink=%d defer=%d expand=%d page=%d delete=%d hide=%d theme=%d font=%d retained=%d combined=%d bounded=%d cached=%d\n",
        growing, fits, unchanged, identity, reordered, contracted, deferred, expanded, page, deletion, hidden, theme, font, retained, combined, bounded, cached);
    std::fflush(stdout);
    assert(growing && fits && unchanged && identity && reordered && contracted && deferred && expanded &&
        page && deletion && hidden && theme && font && retained && combined && bounded && cached);
    [controller hideCandidatePanel:"empty"];
    MSIMERemoveTestPreferenceSuite(defaults, suite);
}
