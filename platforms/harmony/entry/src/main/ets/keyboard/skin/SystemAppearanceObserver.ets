import mediaquery from '@ohos.mediaquery';

/** 随键盘视图订阅系统明暗，丢弃已经解绑的视图收到的回调。 */
export class SystemAppearanceObserver {
  private query: mediaquery.MediaQueryListener | undefined = undefined;

  start(context: UIContext, update: (dark: boolean) => void): void {
    this.stop();
    const query: mediaquery.MediaQueryListener = context.getMediaQuery().matchMediaSync('(dark-mode: true)');
    this.query = query;
    query.on('change', (result: mediaquery.MediaQueryResult): void => {
      if (this.query === query) update(result.matches);
    });
    update(query.matches);
  }

  stop(): void {
    const query: mediaquery.MediaQueryListener | undefined = this.query;
    this.query = undefined;
    query?.off('change');
  }
}
