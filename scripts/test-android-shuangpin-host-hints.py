#!/usr/bin/env python3
"""编译执行真实宿主提示方法，验证粤语双拼及会话空窗的键面。"""

from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
JAVA = ROOT / "platforms/android/java/app/msime/android"

HARNESS = r'''
package app.msime.android;
import java.util.*;
import org.json.JSONObject;

// 取表走真的 ShuangpinKeyHintTables，它调的原生库换成这个桩。
final class NativeClient {
    static String requested="";
    static String shuangpinKeyHints(String profile) {
        requested=profile;
        return "{\"ok\":true,\"value\":{\"I\":\"gw / i\"}}";
    }
    static String shuangpinCustomLayout(String request) {
        return "{\"ok\":true,\"value\":{\"keys\":[]}}";
    }
}

public final class HostHintsSmoke {
    static final class View { int scheme; String profile;
        View(int scheme, String profile) { this.scheme=scheme; this.profile=profile; } }
    static final class InputViewValuePolicy {
        static int scheme(View view, int fallback) { return view.scheme; }
        static String textOr(View view, String key, String fallback) {
            return key.equals("shuangpin_profile") ? view.profile : "none";
        }
    }
    static final class Selected {
        String id="cantonese_shuangpin";
        String preferenceId() { return id; }
    }
    static final class ShuangpinHintButton {
        String hint="";
        void setHintText(String value) { hint=value; }
        void setHintColor(int color) { }
        void setContentDescription(String value) { }
    }
    static final class Color { static int parseColor(String value) { return 0; } }
    static final class ImeKeyFaces { void refresh() { } }
    static final class Skin { String accent() { return "#123456"; } }
    static final class LetterCase { boolean usesUppercase() { return false; } }
    static final class LetterKeyFacePolicy {
        static String accessibilityLabel(String key, boolean chinese, boolean local, boolean shifted) { return key; }
    }
    View view=new View(5, "");
    Selected selectedScheme=new Selected();
    long session=1;
    boolean dedicatedEnglish=false, shuangpinKeyHintsEnabled=true;
    String remembered="", shuangpinHintsProfile="";
    String shuangpinHintsRequest="";
    JSONObject preferencesSnapshot=null;
    Map<String,String> shuangpinHints=Map.of();
    Skin skin=new Skin();
    ImeKeyFaces imeKeyFaces=new ImeKeyFaces();
    LetterCase letterCase=new LetterCase();
    List<ShuangpinHintButton> shuangpinKeyButtons=List.of(new ShuangpinHintButton());
    List<String> shuangpinKeyInputs=List.of("i");
    void rememberShuangpinProfile(String value) { remembered=value; }
    String shuangpinProfileHint() { return remembered; }
    boolean engineStartupPending() { return false; }
    boolean letterCaseSchemeActive() { return false; }

    __METHOD__

    static void check(boolean ok, String message) {
        if (!ok) throw new AssertionError(message);
    }
    public static void main(String[] args) {
        HostHintsSmoke host=new HostHintsSmoke();
        host.updateShuangpinKeyHints();
        check(host.shuangpinKeyButtons.get(0).hint.equals("gw / i"), "粤语双拼必须显示引擎键面提示");
        check(NativeClient.requested.equals("cantonese"), "粤语双拼必须请求保留键面");
        host.view=null;
        host.updateShuangpinKeyHints();
        check(host.shuangpinKeyButtons.get(0).hint.equals("gw / i"), "会话空窗仍沿用粤语双拼键面");
        host.selectedScheme.id="cantonese";
        host.updateShuangpinKeyHints();
        check(host.shuangpinKeyButtons.get(0).hint.isEmpty(), "切到完整粤拼后不能沿用粤语双拼提示");
        host.view=new View(5, "");
        host.updateShuangpinKeyHints();
        check(host.shuangpinKeyButtons.get(0).hint.isEmpty(), "普通粤拼不显示双拼提示");
        host.view=new View(1, "xiaohe");
        host.updateShuangpinKeyHints();
        check(!host.shuangpinKeyButtons.get(0).hint.isEmpty(), "普通话双拼继续显示提示");
        host.shuangpinKeyHintsEnabled=false;
        host.updateShuangpinKeyHints();
        check(host.shuangpinKeyButtons.get(0).hint.isEmpty(), "关闭提示开关继续生效");
        System.out.println("Android 宿主双拼键面：6 组行为通过");
    }
}
'''

# 宿主 JVM 没有 org.json；方法和 ShuangpinKeyHintTables 只用到这几样，桩成空的。
JSON_STUBS = {
    "JSONException": "public class JSONException extends Exception { }",
    "JSONArray": """public class JSONArray {
    public int length() { return 0; }
    public JSONObject optJSONObject(int index) { return null; }
}""",
    "JSONObject": """public class JSONObject {
    public JSONObject() { }
    public JSONObject(String value) throws JSONException { }
    public JSONObject put(String key, Object value) throws JSONException { return this; }
    public JSONObject optJSONObject(String key) { return null; }
    public JSONArray optJSONArray(String key) { return null; }
    public boolean optBoolean(String key, boolean fallback) { return fallback; }
    public String optString(String key, String fallback) { return fallback; }
    @Override public String toString() { return "{}"; }
}""",
}


def main():
    if not shutil.which("javac") or not shutil.which("java"):
        print("skipped: Android 宿主键面行为需要 JDK")
        return
    source = (JAVA / "core/MSIMEInputService.java").read_text()
    start = source.index("    private void updateShuangpinKeyHints() {")
    end = source.index("\n    private void updateAutomaticCapitalization()", start)
    method = source[start:end]
    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        harness = root / "HostHintsSmoke.java"
        harness.write_text(HARNESS.replace("__METHOD__", method))
        stubs = []
        for name, body in JSON_STUBS.items():
            stub = root / "org/json" / f"{name}.java"
            stub.parent.mkdir(parents=True, exist_ok=True)
            stub.write_text(f"package org.json;\n{body}\n")
            stubs.append(str(stub))
        subprocess.run([
            "javac", "-encoding", "UTF-8", "-d", directory,
            str(JAVA / "keyboard/ShuangpinKeyHintPolicy.java"),
            str(JAVA / "keyboard/ShuangpinKeyHintTables.java"),
            str(JAVA / "policy/InputSchemeTraits.java"),
            str(JAVA / "TextPolicy.java"), str(harness), *stubs,
        ], check=True)
        subprocess.run(["java", "-cp", directory, "app.msime.android.HostHintsSmoke"], check=True)


if __name__ == "__main__":
    main()
