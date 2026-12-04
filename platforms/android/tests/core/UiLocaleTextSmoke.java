import app.msime.android.UiLocaleText;
import app.msime.android.home.SettingsSearchAnchorPolicy;
import java.util.List;
import java.util.Locale;

/**
 * 台灣繁體中文（zh-TW）介面在地化邊界層的 JVM 冒煙測試。
 *
 * <p>驗證語系判斷、台灣資訊與輸入法詞彙轉換、一對多歧義修正、URL 與預留位置保護、
 * 使用者原文（{@link UiLocaleText#raw}）豁免，以及設定搜尋對台灣繁體查詢詞的命中。
 */
public final class UiLocaleTextSmoke {
    private static final Locale ZH_TW = Locale.forLanguageTag("zh-TW");
    private static final Locale ZH_HANT_TW = Locale.forLanguageTag("zh-Hant-TW");
    private static final Locale ZH_HANT = Locale.forLanguageTag("zh-Hant");
    private static final Locale ZH_CN = Locale.forLanguageTag("zh-CN");
    private static final Locale ZH_HANS = Locale.forLanguageTag("zh-Hans-CN");
    private static final Locale EN_US = Locale.forLanguageTag("en-US");

    public static void main(String[] arguments) {
        localeMatching();
        taiwanTerminology();
        disambiguation();
        preservation();
        settingsSearchInTaiwanChinese();
        System.out.println("UiLocaleTextSmoke ok");
    }

    private static void localeMatching() {
        check(UiLocaleText.isTraditionalTaiwan(ZH_TW), "zh-TW 應啟用台灣繁體介面");
        check(UiLocaleText.isTraditionalTaiwan(ZH_HANT_TW), "zh-Hant-TW 應啟用台灣繁體介面");
        check(UiLocaleText.isTraditionalTaiwan(ZH_HANT), "zh-Hant 應啟用台灣繁體介面");
        check(!UiLocaleText.isTraditionalTaiwan(ZH_CN), "zh-CN 不得改寫為台灣繁體");
        check(!UiLocaleText.isTraditionalTaiwan(ZH_HANS), "zh-Hans-CN 不得改寫為台灣繁體");
        check(!UiLocaleText.isTraditionalTaiwan(EN_US), "en-US 不得改寫為台灣繁體");
        check(!UiLocaleText.isTraditionalTaiwan((Locale) null), "null 語系不得拋錯或啟用");

        String source = "剪贴板默认设置";
        check(source == UiLocaleText.localizeForLocale(ZH_CN, source),
            "zh-CN 下應原樣回傳同一字串物件");
        check(source == UiLocaleText.localizeForLocale(EN_US, source),
            "非中文語系下應原樣回傳同一字串物件");
        check("剪貼簿預設設定".equals(UiLocaleText.localizeForLocale(ZH_TW, source)),
            "zh-TW 下應轉為台灣用語");
    }

    private static void taiwanTerminology() {
        checkEqual("設定", UiLocaleText.toTaiwan("设置"));
        checkEqual("預設", UiLocaleText.toTaiwan("默认"));
        checkEqual("剪貼簿", UiLocaleText.toTaiwan("剪贴板"));
        checkEqual("登出", UiLocaleText.toTaiwan("退出登录"));
        checkEqual("登入帳號", UiLocaleText.toTaiwan("登录账号"));
        checkEqual("螢幕與網路", UiLocaleText.toTaiwan("屏幕与网络"));
        checkEqual("從資料夾匯入檔案", UiLocaleText.toTaiwan("从文件夹导入文件"));
        checkEqual("自訂游標字型與字級", UiLocaleText.toTaiwan("自定义光标字体与字号"));
        checkEqual("外掛、快取、連結與介面", UiLocaleText.toTaiwan("插件、缓存、链接与接口"));
        checkEqual("權杖、憑證、驗證與雲端硬碟", UiLocaleText.toTaiwan("令牌、凭据、鉴权与网盘"));
        checkEqual("外觀主題社群", UiLocaleText.toTaiwan("皮肤社区"));
        checkEqual("問題回報與建議", UiLocaleText.toTaiwan("反馈问题与建议"));
        checkEqual("AI 潤飾與回覆範本", UiLocaleText.toTaiwan("AI 润色与回复模板"));
        checkEqual("工具列與候選列", UiLocaleText.toTaiwan("工具栏与候选栏"));
        checkEqual("使用行動網路下載？", UiLocaleText.toTaiwan("使用移动数据下载？"));
    }

    private static void disambiguation() {
        checkEqual("7 天後自動刪除", UiLocaleText.toTaiwan("7 天后自动删除"));
        checkEqual("五筆碼表", UiLocaleText.toTaiwan("五笔码表"));
        checkEqual("註銷帳號", UiLocaleText.toTaiwan("注销账号"));
        checkEqual("中英文之間加空格", UiLocaleText.toTaiwan("中英文之间加空格"));
        checkEqual("空白鍵", UiLocaleText.toTaiwan("空格"));
        checkEqual("空白鍵滑動移動游標", UiLocaleText.toTaiwan("空格键滑动移动光标"));
        checkEqual("合併、複製、重複、回覆", UiLocaleText.toTaiwan("合并、复制、重复、回复"));
        checkEqual("製作與控制限制", UiLocaleText.toTaiwan("制作与控制限制"));
        checkEqual("備註與注音", UiLocaleText.toTaiwan("备注与注音"));
        checkEqual("這台裝置與台灣正體", UiLocaleText.toTaiwan("这台设备与台湾正体"));
        checkEqual("摺疊螢幕", UiLocaleText.toTaiwan("折叠屏"));
        checkEqual("注音 9 鍵", UiLocaleText.toTaiwan("注音 9 键"));
    }

    private static void preservation() {
        String ascii = "METASEQUOIA IME 1.0";
        check(ascii == UiLocaleText.toTaiwan(ascii), "純 ASCII 字串應零配置原樣回傳");
        checkEqual("版本 %1$s (%2$s)", UiLocaleText.toTaiwan("版本 %1$s (%2$s)"));
        checkEqual("詳見 https://example.com/设置/默认 說明",
            UiLocaleText.toTaiwan("详见 https://example.com/设置/默认 说明"));
        checkEqual("Telegram 群組 · t.me/msimegroup",
            UiLocaleText.toTaiwan("Telegram 群组 · t.me/msimegroup"));
        CharSequence raw = UiLocaleText.raw("用户剪贴板原文设置");
        check("用户剪贴板原文设置".equals(raw.toString()), "raw() 應完整保留使用者原文");
        String once = UiLocaleText.toTaiwan("剪贴板默认设置与皮肤社区反馈");
        checkEqual(once, UiLocaleText.toTaiwan(once));
    }

    private static void settingsSearchInTaiwanChinese() {
        List<String> keywords = List.of("浮动键盘", "剪贴板", "显示页码", "皮肤", "键盘高度");
        checkEqual("剪贴板", SettingsSearchAnchorPolicy.anchor(keywords, "剪貼簿"));
        checkEqual("浮动键盘", SettingsSearchAnchorPolicy.anchor(keywords, "浮動鍵盤"));
        checkEqual("皮肤", SettingsSearchAnchorPolicy.anchor(keywords, "外觀主題"));
        check(SettingsSearchAnchorPolicy.target("皮肤", keywords, "外觀主題") == null,
            "查詢命中在地化頁面標題時不應帶行定位目標");
        checkEqual("显示页码", SettingsSearchAnchorPolicy.target("键盘", keywords, "頁碼"));
        checkEqual("社区插件", SettingsSearchAnchorPolicy.section(List.of("我的插件", "社区插件"), "社群外掛"));
        check(SettingsSearchAnchorPolicy.labels("顯示頁碼", "显示页码"),
            "DetailPage 應能以繁體顯示標題對齊 canonical 定位錨點");
        check(SettingsSearchAnchorPolicy.labels("鍵盤高度（展開螢幕）", "键盘高度"),
            "展開螢幕高度行在繁體介面下應維持高度錨點相容");
    }

    private static void checkEqual(String expected, String actual) {
        if (!expected.equals(actual)) {
            throw new AssertionError("預期「" + expected + "」，實際「" + actual + "」");
        }
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
