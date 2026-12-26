#include <sys/qos.h>

// 用真正的会话取两次快照，分别验证纯文本、带词性和分号的释义。不能忽略身份或高亮变化。
static bool TestGlossSnapshotFields(NSString *root) {
    NSMutableDictionary *options = [@{@"api_version":@1, @"preferences":@{@"scheme":@"quanpin",
        @"default_ime_mode":@"chinese", @"learning":@NO, @"candidate_english_gloss":@YES,
        @"candidate_translations":@YES, @"candidate_translation_scope":@"highlighted"}} mutableCopy];
    for (NSString *name in @[@"resources", @"user_data", @"cache", @"dictionaries"]) {
        NSString *path = [root stringByAppendingPathComponent:name];
        assert([NSFileManager.defaultManager createDirectoryAtPath:path withIntermediateDirectories:YES attributes:nil error:nil]);
        options[name] = path;
    }
    MSIMEClientSession *session = [[MSIMEClientSession alloc] initWithOptions:options error:nil];
    assert([session setFocused:YES error:nil]);
    NSDictionary *before = nil;
    for (char byte : std::string("U4e2d"))
        before = [session typeASCII:byte shift:byte == 'U' error:nil][@"view"];
    NSDictionary *candidate = [before[@"candidates"] firstObject];
    assert(candidate && !candidate[@"translation"]);
    bool reusable = true;
    for (NSString *value in @[@"to add, to increase", @"v. to add, to increase; to join"]) {
        NSDictionary *after = [session applyTranslations:@[@{@"text":candidate[@"text"], @"translation":value}]
            generation:[before[@"generation"] unsignedLongLongValue] error:nil][@"view"];
        assert([after[@"candidates"][0][@"translation"] isEqual:value]);
        if (const char *path = std::getenv("MSIME_FRAME_CAPTURE")) {
            NSString *name = [value hasPrefix:@"v."] ? @"segmented.json" : @"plain.json";
            assert(([[NSJSONSerialization dataWithJSONObject:@[before, after] options:NSJSONWritingPrettyPrinted error:nil]
                writeToFile:[@(path) stringByAppendingPathComponent:name] atomically:YES]));
        }
        reusable &= MSIMEOnlyCandidateTranslationsChanged(before, after);
        NSMutableDictionary *changed = [after mutableCopy];
        changed[@"generation"] = @([before[@"generation"] unsignedLongLongValue] + 1);
        assert(!MSIMEOnlyCandidateTranslationsChanged(before, changed));
    }
    return reusable;
}

// 让合成会话的按键和回填都经过控制器，按真实快照同时更新译文和词性范围。
@interface GlossFrameSession : CustomTranslationSession
@property(nonatomic, copy) NSString *resources;
@property(nonatomic, copy) NSString *editing;
@end
@implementation GlossFrameSession
- (NSDictionary *)hostOptions { return self.resources ? @{@"resources":self.resources} : @{}; }
- (NSDictionary *)viewWithError:(NSError **)error {
    NSMutableDictionary *view = [[super viewWithError:error] mutableCopy];
    NSMutableArray *rows = [NSMutableArray array];
    for (NSDictionary *candidate in self.page) {
        NSMutableDictionary *row = [candidate mutableCopy];
        for (NSDictionary *entry in self.delivered) {
            if (![entry[@"text"] isEqual:row[@"text"]]) continue;
            NSString *value = entry[@"translation"];
            row[@"translation"] = value;
            if ([value hasPrefix:@"v. "] || [value hasPrefix:@"n. "])
                row[@"translation_runs"] = @[@{@"start":@0, @"length":@2, @"role":@"pos"}];
            break;
        }
        [rows addObject:row];
    }
    [view addEntriesFromDictionary:@{@"focused":@YES, @"session":@1, @"editing_text":self.editing,
        @"preedit":self.editing, @"caret_position":@(self.editing.length), @"page":@0, @"page_count":@2,
        @"candidates":rows}];
    return view;
}
@end

@interface GlossFramePanel : HiddenCandidatePanel
@property(nonatomic) NSUInteger replacements;
@property(nonatomic) NSUInteger changes;
@property(nonatomic) NSUInteger resizes;
@property(nonatomic) NSUInteger orders;
@end
@implementation GlossFramePanel
- (void)orderFrontRegardless { ++self.orders; [super orderFrontRegardless]; }
- (void)setContentView:(NSView *)view {
    if (self.contentView != view) ++self.replacements;
    [super setContentView:view];
}
- (void)setFrame:(NSRect)frame display:(BOOL)display {
    NSRect before = self.frame;
    [super setFrame:frame display:display];
    if (!NSEqualRects(before, self.frame)) ++self.changes;
    if (!NSEqualSizes(before.size, self.frame.size)) ++self.resizes;
}
@end

@interface GlossFrameController : ModeController
@property(nonatomic, strong) GlossFramePanel *fixture;
@property(nonatomic) NSUInteger renders;
@property(nonatomic) NSUInteger rebuilds;
@property(nonatomic) NSUInteger delay;
@property(nonatomic) BOOL slow;
@property(nonatomic) BOOL firstGloss;
@property(nonatomic) BOOL systemReply;
@property(nonatomic) BOOL applying;
@property(nonatomic) NSUInteger applies;
@property(atomic) qos_class_t lookupQoS;
@property(atomic) uint64_t lookupUs;
@property(nonatomic) uint64_t queryStart;
@property(nonatomic) uint64_t queryUs;
@property(nonatomic, strong) NSMutableArray<NSString *> *paths;
@end
@implementation GlossFrameController
- (NSDictionary *)currentGlossRequest {
    if (!self.queryStart) self.queryStart = clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
    return [super currentGlossRequest];
}
- (NSDictionary *)readCandidateGloss:(NSDictionary *)request resources:(NSString *)resources {
    self.lookupQoS = qos_class_self();
    auto start = clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
    if (self.slow) usleep(30000);
    NSDictionary *result = [super readCandidateGloss:request resources:resources];
    self.lookupUs = (clock_gettime_nsec_np(CLOCK_UPTIME_RAW) - start) / 1000;
    return result;
}
// 各横竖布局独立测未命中，上一轮的模拟系统译文不写入下一轮的测试词库。
- (void)persistOnDeviceGlosses:(NSDictionary *)values { (void)values; }
- (void)fetchOnDeviceGlosses:(NSArray<NSString *> *)words targets:(NSArray<NSString *> *)targets {
    assert(words.count == 1 && [targets.firstObject isEqual:@"en"]);
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, self.delay * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
        self.systemReply = YES;
        [self onDeviceCandidateTranslationsDidArrive:[NSNotification notificationWithName:@"fixture" object:nil
            userInfo:@{@"target":@"en", @"translations":@{words.firstObject:@"a long sentence, with punctuation"}}]];
        self.systemReply = NO;
    });
}
- (BOOL)applyCandidateTranslationResults {
    ++self.applies;
    BOOL previous = self.applying;
    self.applying = YES;
    BOOL result = [super applyCandidateTranslationResults];
    self.applying = previous;
    return result;
}
- (void)renderCandidates {
    if (self.queryStart && !self.queryUs && [self valueForKey:@"glossResults"])
        self.queryUs = (clock_gettime_nsec_np(CLOCK_UPTIME_RAW) - self.queryStart) / 1000;
    GlossFramePanel *panel = self.fixture;
    MSIMECandidateButton *before = PageButton(panel.contentView, 0);
    NSSize old = panel.frame.size;
    BOOL onlyGloss = MSIMEOnlyCandidateTranslationsChanged([self valueForKey:@"renderedCandidateView"], [self valueForKey:@"view"]);
    [super renderCandidates];
    MSIMECandidateButton *after = PageButton(panel.contentView, 0);
    assert(after);
    if (!self.renders++) self.firstGloss = PageButton(panel.contentView, 1).translation.length > 0;
    const char *directory = std::getenv("MSIME_FRAME_CAPTURE");
    if (directory && [[self valueForKey:@"view"][@"generation"] isEqual:@2]) {
        NSView *view = panel.contentView;
        [view layoutSubtreeIfNeeded];
        NSBitmapImageRep *bitmap = [view bitmapImageRepForCachingDisplayInRect:view.bounds];
        [view cacheDisplayInRect:view.bounds toBitmapImageRep:bitmap];
        MSIMEAppearancePreferences *prefs = [self valueForKey:@"appearance"];
        NSString *name = [NSString stringWithFormat:@"%d-%d-%lu.png", prefs.vertical, prefs.candidateTranslations, self.renders];
        assert([[bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}]
            writeToFile:[@(directory) stringByAppendingPathComponent:name] atomically:YES]);
    }
    if (after != before) ++self.rebuilds;
    NSString *reason = after == before ? @"reuse" : !onlyGloss ? @"fields" : !NSEqualSizes(old, panel.frame.size) ? @"size" : @"controls";
    [self.paths addObject:[NSString stringWithFormat:@"%@/%@/%.0fx%.0f", self.systemReply ? @"system" : self.applying ? @"apply" : @"key",
        reason, panel.frame.size.width, panel.frame.size.height]];
}
@end

// 后台同步先创建队列。随后由主线程等候的首帧查询应按自己的优先级执行。
static void TestFirstFrameGlossPriority(GlossFrameSession *session, NestingClient *client) {
    GlossFrameController *controller = [GlossFrameController alloc];
    [controller setValue:session forKey:@"session"];
    [controller setValue:client forKey:@"activeClient"];
    [controller synchronizeCandidateGloss];
    NSOperationQueue *queue = [controller valueForKey:@"glossQueue"];
    [queue waitUntilAllOperationsAreFinished];
    qos_class_t background = controller.lookupQoS;
    [controller cancelCandidateGloss];
    controller.lookupQoS = QOS_CLASS_UNSPECIFIED;
    [controller synchronizeCandidateGlossBeforeDrawing:YES];
    [queue waitUntilAllOperationsAreFinished];
    std::printf("QOS background=%u first=%u expected=%u\n", background, controller.lookupQoS, QOS_CLASS_USER_INITIATED);
    std::fflush(stdout);
    assert(background == QOS_CLASS_UTILITY);
    assert(controller.lookupQoS == QOS_CLASS_USER_INITIATED);
    [controller cancelCandidateGloss];
    DrainMainQueue();
}

static void TestCandidateGlossFrames() {
    NSString *root = [NSTemporaryDirectory() stringByAppendingPathComponent:NSUUID.UUID.UUIDString];
    assert([NSFileManager.defaultManager createDirectoryAtPath:root withIntermediateDirectories:YES attributes:nil error:nil]);
    sqlite3 *database = nullptr;
    assert(sqlite3_open([[root stringByAppendingPathComponent:@"msime-english.db"] fileSystemRepresentation], &database) == SQLITE_OK);
    assert(sqlite3_exec(database, "CREATE TABLE english_words(word TEXT,display TEXT,weight INTEGER);"
        "CREATE TABLE en_zh_glosses(english TEXT PRIMARY KEY,chinese_gloss TEXT);"
        "CREATE TABLE zh_en_glosses(chinese TEXT PRIMARY KEY,english_gloss TEXT);"
        "INSERT INTO zh_en_glosses VALUES ('加','v. to add, to increase'),('甲','n. first'),('乙','second'),"
        "('丙','third'),('丁','fourth'),('戊','fifth'),('己','sixth'),('庚','seventh');",
        nullptr, nullptr, nullptr) == SQLITE_OK);
    assert(sqlite3_close(database) == SQLITE_OK);
    // 区分首次打开词库和首次未命中时的繁简表初始化，连打用同一进程里的热查询。
    dispatch_sync([MSIMEInputController learnedTranslationQueue], ^{
        for (NSString *word in @[@"加", @"詞典預熱"]) {
            auto start = clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
            NSDictionary *response = [MSIMEClientSession candidateGlossRequest:@{@"generation":@0,
                @"candidates":@[@{@"text":word, @"source":@0}]} resources:root error:nil];
            assert(response);
            std::printf("COLD %s %llu\n", [response[@"translations"] count] ? "open" : "miss",
                (clock_gettime_nsec_np(CLOCK_UPTIME_RAW) - start) / 1000);
        }
    });
    BOOL fields = TestGlossSnapshotFields(root);
    BOOL sameFrame = YES, stable = YES, bounded = YES, staleIgnored = YES, buttons = YES, sizes = YES;
    BOOL lateReuse = YES, orderedOnce = YES;
    NSString *theme = @(std::getenv("MSIME_FRAME_THEME") ?: "follow");
    if ([theme isEqual:@"external"]) {
        NSString *skin = [root stringByAppendingPathComponent:@"synthetic"];
        assert([NSFileManager.defaultManager createDirectoryAtPath:skin withIntermediateDirectories:YES attributes:nil error:nil]);
        WriteSolidPNG(std::filesystem::path(skin.fileSystemRepresentation) / "preview.png", 220, 210, 200);
        NSString *manifest = @"schema_version = 1\nid = \"synthetic\"\nname = \"Synthetic\"\nversion = \"1.0\"\n"
            "base = \"system\"\npreview = \"preview.png\"\n[supports]\nlayouts = [\"horizontal\", \"vertical\"]\nthemes = [\"dark\", \"light\"]\n"
            "[candidate_window]\nmin_width_dip = 240\n[candidate.light]\nsurface = \"#fff7fa\"\n[candidate.dark]\nsurface = \"#141519\"\n";
        assert([manifest writeToFile:[skin stringByAppendingPathComponent:@"skin.toml"] atomically:YES
            encoding:NSUTF8StringEncoding error:nil]);
    }
    for (BOOL vertical : {NO, YES}) for (BOOL system : {NO, YES}) @autoreleasepool {
        [[MSIMETranslationCache sharedCache] clear];
        NSString *suite = [@"msime.frames." stringByAppendingString:NSUUID.UUID.UUIDString];
        NSUserDefaults *defaults = [[NSUserDefaults alloc] initWithSuiteName:suite];
        MSIMEAppearancePreferences *prefs = [[MSIMEAppearancePreferences alloc] initWithDefaults:defaults
            skinsRoot:[NSURL fileURLWithPath:root isDirectory:YES]];
        NSDictionary *settings = @{@"candidate_layout":vertical ? @"vertical" : @"horizontal",
            @"candidate_count_mode":@"fixed", @"candidate_page_size":@8, @"candidate_font_size":@15,
            @"candidate_scale_percent":@105, @"candidate_translation_scope":@"highlighted",
            @"candidate_english_gloss":@YES, @"candidate_translations":@(system), @"candidate_pronunciation":@NO,
            @"candidate_translation_show_pos":@NO};
        [prefs applySharedCandidatePreferences:settings];
        prefs.englishMode = NO;
        prefs.candidateTranslations = system;
        prefs.candidateEnglishGloss = YES;
        GlossFrameController *controller = [GlossFrameController alloc];
        GlossFrameSession *session = [GlossFrameSession new];
        session.enabled = YES;
        session.resources = root;
        session.targetLanguages = @[@"en"];
        NestingClient *client = [NestingClient new];
        client.caret = NSMakeRect(200, 500, 1, 18);
        GlossFramePanel *panel = [[GlossFramePanel alloc] initWithContentRect:NSZeroRect styleMask:NSWindowStyleMaskBorderless |
            NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
        controller.fixture = panel;
        [controller setValue:prefs forKey:@"appearance"];
        [controller applySharedToolbarPreferences:settings];
        if ([theme isEqual:@"external"]) {
            [prefs selectExternalSkin:@"synthetic" base:@"system"];
            assert([prefs resolvedSkinForDark:NO].candidateSkin == "synthetic");
        } else prefs.candidateTheme = theme;
        assert(prefs.vertical == vertical && prefs.pageSize == 8 && !prefs.adaptiveCandidateCount &&
            prefs.candidateScalePercent == 105 && prefs.fontSize == 15 && prefs.candidateEnglishGloss &&
            prefs.candidateTranslations == system);
        [controller setValue:session forKey:@"session"];
        [controller setValue:client forKey:@"activeClient"];
        [controller setValue:panel forKey:@"panel"];
        [controller setValue:root forKey:@"preferencesDirectory"];
        NSArray *misses = @[@"辛", @"壬", @"癸", @"子", @"丑", @"寅"];
        for (NSUInteger key = 0; key < 12; ++key) @autoreleasepool {
            BOOL miss = key % 2;
            session.generation = key + 1;
            session.editing = [@"jiajiajiajia" substringToIndex:key + 1];
            session.delivered = nil;
            NSMutableArray *page = [NSMutableArray array];
            for (NSString *word in @[miss ? misses[key / 2] : @"加", @"甲", @"乙", @"丙", @"丁", @"戊", @"己", @"庚"]) {
                NSUInteger i = page.count;
                [page addObject:@{@"text":word, @"source":@0, @"highlighted":@(i == 0),
                    @"online_gloss":@(system && i == 0), @"translation_reserved":@(system && i == 0),
                    @"id":@{@"session":@1, @"generation":@(session.generation), @"index":@(i)}}];
            }
            session.page = page;
            session.queryCandidates = system ? @[page.firstObject] : page;
            session.glossQuery = system ? @{@"target_language":@"en", @"target_languages":@[@"en"],
                @"english_gloss":@YES, @"candidates":page, @"offline_gloss_languages":@[]} : nil;
            controller.delay = 12 + key % 5;
            controller.paths = [NSMutableArray array];
            controller.renders = controller.rebuilds = panel.changes = panel.resizes = panel.orders = panel.replacements = 0;
            controller.lookupUs = controller.applies = controller.queryUs = controller.queryStart = 0;
            NSUInteger interval = 40 + key % 6 * 10;
            NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:interval / 1000.0];
            [controller apply:@{@"handled":@YES, @"view":[session viewWithError:nil]}];
            NSView *first = panel.contentView;
            MSIMECandidateButton *button = PageButton(first, 0);
            [NSRunLoop.mainRunLoop runUntilDate:deadline];
            [(NSOperationQueue *)[controller valueForKey:@"glossQueue"] waitUntilAllOperationsAreFinished];
            DrainMainQueue();
            if (system && miss && !PageButton(panel.contentView, 0).translation.length)
                [NSRunLoop.mainRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.03]];
            if (system && !miss && key) {
                NSUInteger count = controller.applies;
                [controller onDeviceCandidateTranslationsDidArrive:[NSNotification notificationWithName:@"fixture" object:nil
                    userInfo:@{@"target":@"en", @"translations":@{misses[key / 2 - 1]:@"stale"}}]];
                staleIgnored &= count == controller.applies;
            }
            NSString *expected = !miss ? @"to add, to increase" : system ? @"a long sentence, with punctuation" : @"";
            NSString *actual = PageButton(panel.contentView, 0).translation ?: @"";
            std::printf("FRAME %d %d %lu %lu %lu %lu %lu %lu %lu %lu %lu %d %d %lu %s\n", vertical, system, key, interval,
                controller.renders, panel.replacements, controller.rebuilds, panel.changes, panel.resizes, (unsigned long)controller.lookupUs, (unsigned long)controller.queryUs,
                controller.firstGloss, first == panel.contentView, panel.orders, [controller.paths componentsJoinedByString:@","].UTF8String);
            std::fflush(stdout);
            if (![actual isEqual:expected]) std::fprintf(stderr, "actual=%s\n", actual.UTF8String);
            assert([actual isEqual:expected] && [PageButton(panel.contentView, 1).translation isEqual:@"first"]);
            sameFrame &= controller.firstGloss;
            stable &= first == panel.contentView;
            buttons &= button == PageButton(panel.contentView, 0) && controller.rebuilds == 1;
            sizes &= panel.resizes <= (NSUInteger)(1 + (miss && system));
            orderedOnce &= panel.orders == 1;
            assert([PageButton(panel.contentView, 0).candidateID isEqual:session.page[0][@"id"]]);
            bounded &= controller.renders <= (NSUInteger)(1 + (miss && system)) && panel.replacements <= 1;
        }
        // 慢查询不能卡住按键，也不能让旧代次盖住新页。排空后只允许当前页的回答落到原按钮上。
        if (!system && !vertical) {
            TestFirstFrameGlossPriority(session, client);
            controller.slow = YES;
            [controller cancelCandidateGloss];
            session.generation++;
            session.delivered = nil;
            [controller apply:@{@"view":[session viewWithError:nil]}];
            assert(!PageButton(panel.contentView, 1).translation.length);
            MSIMECandidateButton *original = PageButton(panel.contentView, 1);
            NSView *originalView = panel.contentView;
            [(NSOperationQueue *)[controller valueForKey:@"glossQueue"] waitUntilAllOperationsAreFinished];
            DrainMainQueue();
            lateReuse &= panel.contentView == originalView && PageButton(panel.contentView, 1) == original &&
                [original.translation isEqual:@"first"];
        }
        [controller cancelCandidateGloss];
        [panel orderOut:nil];
        MSIMERemoveTestPreferenceSuite(defaults, suite);
    }
    [[MSIMETranslationCache sharedCache] clear];
    assert([NSFileManager.defaultManager removeItemAtPath:root error:nil]);
    std::printf("CHECK first=%d stable=%d bounded=%d stale=%d fields=%d buttons=%d sizes=%d late=%d order=%d\n",
                sameFrame, stable, bounded, staleIgnored, fields, buttons, sizes, lateReuse, orderedOnce);
    std::fflush(stdout);
    assert(sameFrame && stable && bounded && staleIgnored && fields && buttons && sizes && lateReuse && orderedOnce);
}
