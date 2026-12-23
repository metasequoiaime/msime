package app.msime.android;

import java.util.ArrayList;
import java.util.List;

public final class VoiceTraditionalOutputSmoke {
    public static void main(String[] arguments) {
        List<String> converted = new ArrayList<>();
        ChineseOutputPolicy.Converter phrase = text -> {
            converted.add(text);
            return text.replace("软件", "軟體");
        };

        check(voice("装软件", false, "zh-cn", phrase).equals("装软件"), "关闭繁体输出时逐字不变");
        check(converted.isEmpty(), "关闭繁体输出时不调用转换");

        for (String language : new String[] {"zh-cn", "zh-CN", "yue", "en", "auto", "", null, "jv-ID"}) {
            check(voice("装软件", true, language, phrase).equals("装軟體"),
                "打开繁体输出时要转换，识别语言 " + language);
        }
        for (String language : new String[] {"ja", "ja-JP", "ja_JP", "JA-jp"}) {
            check(voice("软件", true, language, phrase).equals("软件"),
                "日语语音原样上屏，识别语言 " + language);
        }

        check(voice("软件", true, "zh-cn", text -> {
            throw new UnsatisfiedLinkError("synthetic");
        }).equals("软件"), "转换库缺失时上屏原文");
        check(voice(null, true, "zh-cn", phrase) == null, "没有文字时不转换");
        exitsConvertAndArchivesKeepTheOriginal();
        System.out.println("Android voice Traditional output policy passed");
    }

    private static boolean traditional;
    private static String variant;

    private static void exitsConvertAndArchivesKeepTheOriginal() {
        List<String> editor = new ArrayList<>();
        VoiceTextOutput output = new VoiceTextOutput(() -> traditional, () -> variant,
            (text, on, code, language) -> ChineseOutputPolicy.voiceOutput(text, on, language,
                value -> value.replace("软件", "s2twp".equals(code) ? "軟體" : "軟件")),
            editor::add);

        traditional = false;
        variant = "s2t";
        check(output.shown("软件", "zh-cn").equals("软件"), "切换前显示原文");
        traditional = true;
        check(output.shown("软件", "zh-cn").equals("軟件"), "显示按切换后的设定");
        variant = "s2twp";
        check(output.shown("软件", "zh-cn").equals("軟體"), "显示按切换后的变体");
        check(output.commit("软件", "zh-cn") && editor.equals(List.of("軟體")), "上屏出口要转换");

        Recorder direct = new Recorder(ImeVoicePreview.Delivery.NONE, true);
        editor.clear();
        check(output.deliver("软件", "zh-cn", direct) == VoiceTextOutput.Outcome.COMMITTED, "直接上屏");
        check(editor.equals(List.of("軟體")), "直接上屏要转换");
        check(direct.committed.equals(List.of("软件")), "语音贡献拿识别原文");
        check(direct.stashed.isEmpty(), "上屏成功不存语音结果");

        Recorder replaced = new Recorder(ImeVoicePreview.Delivery.COMMITTED, false);
        editor.clear();
        check(output.deliver("软件", "zh-cn", replaced) == VoiceTextOutput.Outcome.COMMITTED, "临时稿换成正文");
        check(editor.isEmpty(), "临时稿已经上屏时不重复写");
        check(replaced.drafted.equals(List.of("软件")) && replaced.committed.equals(List.of("软件")),
            "临时稿与语音贡献都收识别原文");

        for (ImeVoicePreview.Delivery draft : new ImeVoicePreview.Delivery[] {
                ImeVoicePreview.Delivery.NONE, ImeVoicePreview.Delivery.POSITION_CHANGED}) {
            Recorder moved = new Recorder(draft, false);
            editor.clear();
            check(output.deliver("软件", "zh-cn", moved) == VoiceTextOutput.Outcome.STASHED, "位置变了要存下");
            check(moved.stashed.equals(List.of("软件")), "语音结果存识别原文");
            check(editor.isEmpty() && moved.committed.isEmpty(), "位置变了不上屏也不贡献");
        }

        Recorder lost = new Recorder(ImeVoicePreview.Delivery.POSITION_CHANGED, true);
        lost.keeps = false;
        check(output.deliver("软件", "zh-cn", lost) == VoiceTextOutput.Outcome.LOST, "存不下要告知");

        Recorder rejected = new Recorder(ImeVoicePreview.Delivery.REJECTED, true);
        editor.clear();
        check(output.deliver("软件", "zh-cn", rejected) == VoiceTextOutput.Outcome.REJECTED, "编辑器拒绝");
        check(editor.isEmpty() && rejected.committed.isEmpty() && rejected.stashed.isEmpty(),
            "编辑器拒绝后不重写、不贡献、不存");
    }

    private static final class Recorder implements VoiceTextOutput.Target {
        private final ImeVoicePreview.Delivery draft;
        private final boolean insertable;
        boolean keeps = true;
        final List<String> drafted = new ArrayList<>();
        final List<String> stashed = new ArrayList<>();
        final List<String> committed = new ArrayList<>();

        Recorder(ImeVoicePreview.Delivery draft, boolean insertable) {
            this.draft = draft;
            this.insertable = insertable;
        }

        @Override public ImeVoicePreview.Delivery replaceDraft(String recognized, String language) {
            drafted.add(recognized);
            return draft;
        }

        @Override public boolean canInsert() { return insertable; }

        @Override public boolean stash(String recognized) {
            stashed.add(recognized);
            return keeps;
        }

        @Override public void committed(String recognized) { committed.add(recognized); }
    }

    private static String voice(String text, boolean traditional, String language,
                                ChineseOutputPolicy.Converter converter) {
        return ChineseOutputPolicy.voiceOutput(text, traditional, language, converter);
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
