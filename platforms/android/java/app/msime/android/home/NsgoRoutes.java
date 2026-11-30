package app.msime.android.home;

import app.msime.android.HostDeepLink;
import java.util.HashMap;
import java.util.Map;
import java.util.regex.Pattern;

/**
 * The routes the Java settings and the NSGo settings exchange (design 2026-11-15-nsgo-settings-migration.md section 3): the NSGo route of each Java page that has an NSGo version on Android, and the Java page or tab each route native.open_legacy may name opens. Pages are named by their {@link PageId} constant, so this class needs neither Android nor androidx and check-host runs NsgoRoutesSmoke on it; check-host also holds every name here to an existing PageId and every NSGo page id to a page apps/settings-nsgo registers.
 */
public final class NsgoRoutes {
    private NsgoRoutes() {}

    /** The route the NSGo settings open on when none, or an invalid one, is asked for. */
    public static final String ROOT = "settings";
    /** client-core's SurfaceRoute syntax, as hostenv.ParseRoute checks it. */
    private static final Pattern ROUTE = Pattern.compile("[a-z0-9:-]{1,64}");

    /** The NSGo page id of each Java page that has an NSGo version on Android, by PageId name. Pages missing here (parametric pages, 开发者选项 with the switch, pages NSGo has no counterpart of) stay Java. */
    private static final Map<String, String> ROUTES = new HashMap<>();
    /** The Java page, by PageId name, that shows each NSGo page id native.open_legacy may name. */
    private static final Map<String, String> LEGACY_PAGES = new HashMap<>();
    /** NSGo page ids whose Java counterpart is a tab root rather than a page. */
    private static final Map<String, Integer> LEGACY_TABS = new HashMap<>();

    static {
        route("SKINS", "skin");
        route("AI_SKIN", "skin");
        route("KEYBOARD_OPTIONS", "screen-keyboard");
        route("KEY_LAYOUT_STYLES", "key-layout-styles");
        route("PLUGINS", "plugins");
        route("CHAT", "chat");
        route("AI_SETTINGS", "ai");
        route("TYPING", "input");
        route("FUZZY_PINYIN", "input");
        route("NINE_KEY_SHUANGPIN", "input");
        route("CONTACTS", "contacts");
        route("TRANSLATION_SERVICE", "expression");
        route("EXPRESSION", "expression");
        route("LEXICON", "dictionary");
        route("VOCABULARY_REVIEW", "vocabulary");
        route("PHRASES", "phrases");
        route("VOICE", "voice");
        route("HANDWRITING", "handwriting");
        route("FEEDBACK", "feedback");
        route("ABOUT", "about");
        route("HELP", "help");
        route("DOWNLOAD", "download");
        route("CLOUD_CLIPBOARD", "tools");
        route("DICTIONARY_SYNC", "dictionary");
        route("PROFILE", "account");
        route("QQ_LINKS", "account");
        route("BACKUP", "backup");
        route("DEVICES", "devices");
        route("PRIVACY", "privacy");
        route("BLOCKED_AUTHORS", "blocked-authors");

        legacy("skin", "SKINS");
        legacy("screen-keyboard", "KEYBOARD_OPTIONS");
        legacy("appearance", "KEYBOARD_OPTIONS");
        legacy("floating-toolbar", "KEYBOARD_OPTIONS");
        legacy("key-layout-styles", "KEY_LAYOUT_STYLES");
        legacy("plugins", "PLUGINS");
        legacy("chat", "CHAT");
        legacy("ai", "AI_SETTINGS");
        legacy("mcp", "AI_SETTINGS");
        legacy("input", "TYPING");
        legacy("shortcuts", "TYPING");
        legacy("contacts", "CONTACTS");
        legacy("expression", "EXPRESSION");
        legacy("dictionary", "LEXICON");
        legacy("vocabulary", "VOCABULARY_REVIEW");
        legacy("phrases", "PHRASES");
        legacy("voice", "VOICE");
        legacy("handwriting", "HANDWRITING");
        legacy("developer", "DEVELOPER");
        legacy("feedback", "FEEDBACK");
        legacy("about", "ABOUT");
        legacy("help", "HELP");
        legacy("download", "DOWNLOAD");
        legacy("tools", "CLIPBOARD_SEARCH");
        legacy("account", "PROFILE");
        legacy("backup", "BACKUP");
        legacy("devices", "DEVICES");
        legacy("privacy", "PRIVACY");
        legacy("usage-reporting", "PRIVACY");
        legacy("blocked-authors", "BLOCKED_AUTHORS");
        LEGACY_TABS.put("typing-statistics", HostDeepLink.TAB_STATISTICS);
        LEGACY_TABS.put("community", HostDeepLink.TAB_COMMUNITY);
    }

    private static void route(String page, String id) { ROUTES.put(page, id); }

    private static void legacy(String id, String page) { LEGACY_PAGES.put(id, page); }

    /** Whether route is one client-core's syntax allows. */
    public static boolean valid(String route) {
        return route != null && ROUTE.matcher(route).matches();
    }

    /** The route to open: route itself when it is valid, else {@link #ROOT}. */
    public static String orRoot(String route) {
        return valid(route) ? route : ROOT;
    }

    /** The NSGo route of the Java page named page (a PageId name), or null when the page stays Java. */
    public static String route(String page) {
        String id = ROUTES.get(page);
        return id == null ? null : "settings:" + id;
    }

    /** What native.open_legacy opens in the Java settings: a page (by PageId name) or a tab root. */
    public record Legacy(String page, int tab) {
        static Legacy ofPage(String page) { return new Legacy(page, HostDeepLink.TAB_SETTINGS); }

        static Legacy ofTab(int tab) { return new Legacy(null, tab); }
    }

    /**
     * What native.open_legacy's route opens in the Java settings: a host root (`home`) and the settings list open the 设置 tab, `try-keyboard` opens the chat page that hosts the keyboard tryout, a page with a Java counterpart opens it, one whose counterpart is a tab root opens that tab, and any other valid route opens the 设置 tab.
     *
     * @return null for a route that is not one client-core's syntax allows
     */
    public static Legacy legacy(String route) {
        if (!valid(route)) return null;
        if (route.equals("home") || route.equals("settings")) return Legacy.ofTab(HostDeepLink.TAB_SETTINGS);
        if (route.equals("try-keyboard")) return Legacy.ofPage("CHAT");
        if (!route.startsWith("settings:")) return Legacy.ofTab(HostDeepLink.TAB_SETTINGS);
        String id = route.substring("settings:".length());
        Integer tab = LEGACY_TABS.get(id);
        if (tab != null) return Legacy.ofTab(tab);
        String page = LEGACY_PAGES.get(id);
        return page == null ? Legacy.ofTab(HostDeepLink.TAB_SETTINGS) : Legacy.ofPage(page);
    }
}
