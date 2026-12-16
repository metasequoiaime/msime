#import <Cocoa/Cocoa.h>

/// 独立的原生分组管理窗口，不扩展冻结的设置回退容器。
@interface MSIMEDictionaryCollectionsWindow : NSWindowController
+ (void)showWithOptions:(NSDictionary *)options;
/// 原生设置进程用分布式通知唤醒输入法进程里的词库会话。
+ (instancetype)showFromSettingsWithOptions:(NSDictionary *)options;
/// 正在读写词库时登记回调，让设置进程等这次操作完成后退出。
- (BOOL)finishPendingWork:(dispatch_block_t)completion;
@end
