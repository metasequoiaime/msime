import app.msime.android.HostDeepLink;
import app.msime.android.home.NsgoRoutes;
import app.msime.android.home.NsgoRoutes.Legacy;

/**
 * The routes between the Java settings and the NSGo settings (NsgoRoutes): which Java page goes to which NSGo page, what native.open_legacy hands back, and the client-core route syntax both sides check. The intents built from them (NsgoSettings) need Android and are not run here.
 */
public final class NsgoRoutesSmoke {
    public static void main(String[] arguments) {
        // Java pages with an NSGo version open it; several Java pages share one NSGo page.
        check("settings:skin".equals(NsgoRoutes.route("SKINS")), "skins");
        check("settings:skin".equals(NsgoRoutes.route("AI_SKIN")), "the AI skin page is part of the skin page");
        check("settings:input".equals(NsgoRoutes.route("TYPING")) && "settings:input".equals(NsgoRoutes.route("FUZZY_PINYIN"))
            && "settings:input".equals(NsgoRoutes.route("NINE_KEY_SHUANGPIN")), "typing pages go to input");
        check("settings:dictionary".equals(NsgoRoutes.route("LEXICON")) && "settings:dictionary".equals(NsgoRoutes.route("DICTIONARY_SYNC")),
            "dictionary pages go to dictionary");
        check("settings:account".equals(NsgoRoutes.route("PROFILE")) && "settings:account".equals(NsgoRoutes.route("QQ_LINKS")), "account");
        check("settings:tools".equals(NsgoRoutes.route("CLOUD_CLIPBOARD")), "the cloud clipboard is on the tools page");

        // Pages without an NSGo version stay Java; 开发者选项 holds the switch and never goes over.
        check(NsgoRoutes.route("DEVELOPER") == null, "developer stays Java");
        check(NsgoRoutes.route("LEXICON_DETAIL") == null && NsgoRoutes.route("CLIPBOARD_EDIT") == null, "parametric pages stay Java");
        check(NsgoRoutes.route("NO_SUCH_PAGE") == null, "an unknown page stays Java");

        // Every route a Java page sends is valid and has a Java page to come back to.
        for (String page : new String[] {"SKINS", "AI_SKIN", "KEYBOARD_OPTIONS", "KEY_LAYOUT_STYLES", "PLUGINS", "CHAT", "AI_SETTINGS",
                "TYPING", "CONTACTS", "EXPRESSION", "LEXICON", "VOCABULARY_REVIEW", "PHRASES", "VOICE", "HANDWRITING", "FEEDBACK",
                "ABOUT", "HELP", "DOWNLOAD", "CLOUD_CLIPBOARD", "PROFILE", "BACKUP", "DEVICES", "PRIVACY", "BLOCKED_AUTHORS"}) {
            String route = NsgoRoutes.route(page);
            check(route != null && NsgoRoutes.valid(route), page + " has a valid route");
            Legacy back = NsgoRoutes.legacy(route);
            check(back != null && back.page() != null, page + " has a Java page to come back to");
        }

        // native.open_legacy: pages, tab roots and the fallbacks.
        check(page("settings:skin", "SKINS"), "skin");
        check(page("settings:appearance", "KEYBOARD_OPTIONS") && page("settings:floating-toolbar", "KEYBOARD_OPTIONS"),
            "candidate and toolbar settings live on the keyboard page");
        check(page("settings:mcp", "AI_SETTINGS") && page("settings:ai", "AI_SETTINGS"), "ai and mcp");
        check(page("settings:shortcuts", "TYPING"), "shortcuts live on the typing page");
        check(page("settings:tools", "CLIPBOARD_SEARCH"), "tools opens the clipboard search");
        check(page("settings:usage-reporting", "PRIVACY"), "usage reporting lives on the privacy page");
        check(page("settings:developer", "DEVELOPER"), "the NSGo developer page hands back to the Java one");
        check(page("try-keyboard", "CHAT"), "the keyboard tryout is the chat page");
        check(tab("settings:typing-statistics", HostDeepLink.TAB_STATISTICS), "statistics is a tab");
        check(tab("settings:community", HostDeepLink.TAB_COMMUNITY), "community is a tab");
        check(tab("home", HostDeepLink.TAB_SETTINGS) && tab("settings", HostDeepLink.TAB_SETTINGS), "the roots open the settings tab");
        check(tab("settings:windows-only", HostDeepLink.TAB_SETTINGS), "a page Android has no Java version of opens the settings tab");
        check(tab("community", HostDeepLink.TAB_SETTINGS), "a top-level route that is not a root opens the settings tab");
        check(tab("settings:", HostDeepLink.TAB_SETTINGS), "an empty page id opens the settings tab");

        // The syntax: [a-z0-9:-]{1,64}; anything else opens nothing and falls back to the root when launching.
        for (String bad : new String[] {null, "", "Settings", "settings:skin/x", "settings:皮肤", "settings skin", "a".repeat(65)}) {
            check(!NsgoRoutes.valid(bad), "invalid: " + bad);
            check(NsgoRoutes.legacy(bad) == null, "nothing opens for " + bad);
            check(NsgoRoutes.ROOT.equals(NsgoRoutes.orRoot(bad)), "launch falls back to the root for " + bad);
        }
        check(NsgoRoutes.valid("a".repeat(64)), "64 bytes are allowed");
        check("settings:voice".equals(NsgoRoutes.orRoot("settings:voice")), "a valid route is kept");
        System.out.println("NsgoRoutesSmoke passed");
    }

    private static boolean page(String route, String page) {
        Legacy legacy = NsgoRoutes.legacy(route);
        return legacy != null && page.equals(legacy.page());
    }

    private static boolean tab(String route, int tab) {
        Legacy legacy = NsgoRoutes.legacy(route);
        return legacy != null && legacy.page() == null && legacy.tab() == tab;
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
