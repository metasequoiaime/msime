package app.msime.android;

import android.app.Application;

public final class MSIMEApplication extends Application {
    @Override public void onCreate() {
        super.onCreate();
        // 只有产品进程绑定 JNI，复用通用视图的独立编辑器不需要原生库。
        UiText.setConverter(NativeClient::convertUiChinese);
    }
}
