#import <AppKit/AppKit.h>
@interface MSIMEDictionaryWindowController : NSWindowController
- (instancetype)initWithOptions:(NSDictionary<NSString *, id> *)options;
/// 选中文字造词（#11949）：切到 `kind` 那一类（为空或认不出时保持当前的类），弹出预填了编码和词条的「新增词条」，保存与「新增…」相同，`previous` 为 null。词典运行目录无效或窗口上已经有一张表单时什么也不弹。
- (void)presentNewEntryWithKind:(NSString *)kind key:(NSString *)key value:(NSString *)value;
@end
