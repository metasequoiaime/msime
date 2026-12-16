package app.msime.android.test;

import android.content.ComponentName;
import android.content.Context;
import android.content.pm.ActivityInfo;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.content.res.Resources;
import android.os.LocaleList;

final class UiLocaleResourceDeviceChecks {
    private static final String[][] EXPECTED_VARIANTS = {
        {"zh-TW", "tw"}, {"zh-Hant", "tw"}, {"zh-Hant-SG", "tw"},
        {"zh-HK", "hk"}, {"zh-MO", "hk"},
        {"zh-CN", "hans"}, {"zh-SG", "hans"}, {"zh-Hans-HK", "hans"},
        {"en-US", "hans"}, {"en-US,zh-TW", "hans"}, {"ja-JP,zh-HK", "hans"},
        {"yue-HK", "hans"},
    };

    private UiLocaleResourceDeviceChecks() {}

    static void run(Context target) throws PackageManager.NameNotFoundException {
        String packageName = target.getPackageName();
        PackageManager packages = target.getPackageManager();
        ActivityInfo ocr = packages.getActivityInfo(
            new ComponentName(packageName, "app.msime.android.OcrSetupActivity"), 0);
        ActivityInfo voice = packages.getActivityInfo(
            new ComponentName(packageName, "app.msime.android.OfflineVoiceRecognitionActivity"), 0);

        for (String[] expected : EXPECTED_VARIANTS) {
            String languageTags = expected[0];
            String variant = expected[1];
            Configuration configuration = new Configuration(target.getResources().getConfiguration());
            configuration.setLocales(LocaleList.forLanguageTags(languageTags));
            Resources resources = target.createConfigurationContext(configuration).getResources();

            expect(languageTags, "ui_variant", variant, resources.getString(
                stringId(resources, packageName, "ui_variant")));
            boolean simplified = "hans".equals(variant);
            expect(languageTags, "app_name", simplified ? "水杉输入法" : "水杉輸入法",
                resources.getString(target.getApplicationInfo().labelRes));
            String ocrTitle = "tw".equals(variant) ? "拍照識字設定" : "拍照識字設置";
            expect(languageTags, "OCR 标题", simplified ? "拍照识字设置" : ocrTitle,
                resources.getString(ocr.labelRes));
            expect(languageTags, "离线语音标题", simplified ? "水杉离线语音输入" : "水杉離線語音輸入",
                resources.getString(voice.labelRes));
            String account = "tw".equals(variant) ? "已登入水杉帳號" : "已登入水杉帳戶";
            expect(languageTags, "account_signed_in", simplified ? "已登录水杉账号" : account,
                resources.getString(stringId(resources, packageName, "account_signed_in")));
            expect(languageTags, "about_version", "版本 1.2.3 (456)",
                resources.getString(stringId(resources, packageName, "about_version"), "1.2.3", "456"));
        }
    }

    private static int stringId(Resources resources, String packageName, String key) {
        int id = resources.getIdentifier(key, "string", packageName);
        if (id == 0) throw new AssertionError("缺少资源 " + key);
        return id;
    }

    private static void expect(String languageTags, String key, String expected, String actual) {
        if (!expected.equals(actual)) {
            throw new AssertionError(languageTags + " 的 " + key + " 应为 " + expected + "，实际为 " + actual);
        }
    }
}
