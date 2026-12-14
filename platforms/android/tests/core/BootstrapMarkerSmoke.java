package app.msime.android;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Comparator;
import java.util.stream.Stream;
import java.nio.charset.StandardCharsets;
import java.io.ByteArrayInputStream;

public final class BootstrapMarkerSmoke {
    static void check(boolean condition) { if (!condition) throw new AssertionError(); }

    public static void main(String[] args) throws Exception {
        for (String name : new String[] {"msime-zhuyin.db", "plugin.toml", ".package"})
            Bootstrap.requireAssetName(name);
        for (String name : new String[] {null, "", "../outside", "a..b", "a/b", "a\\b", "音.db"}) {
            boolean rejected = false;
            try { Bootstrap.requireAssetName(name); }
            catch (IllegalArgumentException expected) { rejected = true; }
            check(rejected);
        }
        Path exact = Files.createTempFile("bootstrap-marker", ".txt");
        Path oversized = Files.createTempFile("bootstrap-marker", ".txt");
        Path markerRoot = Files.createTempDirectory("bootstrap-marker-link");
        Path markerOutside = Files.createTempFile("bootstrap-marker-outside", ".txt");
        try {
            String stamp = "1234567890123";
            Files.write(exact, stamp.getBytes(StandardCharsets.UTF_8));
            Files.write(oversized, new byte[65]);
            check(stamp.equals(Bootstrap.readMarker(exact)));
            check(Bootstrap.readMarker(oversized) == null);
            Files.write(markerOutside, stamp.getBytes(StandardCharsets.UTF_8));
            Path linked = markerRoot.resolve(".package");
            Files.createSymbolicLink(linked, markerOutside);
            check(Bootstrap.readMarker(linked) == null);
            Path hardLinked = markerRoot.resolve("hardlinked.package");
            Files.createLink(hardLinked, markerOutside);
            check(Bootstrap.readMarker(hardLinked) == null);

            Path configurationOutside = Files.createTempFile("bootstrap-config-outside", ".json");
            Path configurationLink = markerRoot.resolve("runtime-options.json");
            Files.createSymbolicLink(configurationLink, configurationOutside);
            boolean configurationRejected = false;
            try {
                Bootstrap.existingConfiguration(configurationLink.toFile());
            } catch (java.io.IOException expected) {
                configurationRejected = true;
            }
            check(configurationRejected);
            Files.deleteIfExists(configurationLink);
            Files.writeString(configurationOutside, "synthetic");
            Files.createLink(configurationLink, configurationOutside);
            configurationRejected = false;
            try {
                Bootstrap.existingConfiguration(configurationLink.toFile());
            } catch (java.io.IOException expected) {
                configurationRejected = true;
            }
            check(configurationRejected);
            Files.deleteIfExists(configurationLink);
            Files.deleteIfExists(configurationOutside);
        } finally {
            Files.deleteIfExists(exact);
            Files.deleteIfExists(oversized);
            Files.deleteIfExists(markerRoot.resolve(".package"));
            Files.deleteIfExists(markerRoot.resolve("hardlinked.package"));
            Files.deleteIfExists(markerRoot.resolve("runtime-options.json"));
            Files.deleteIfExists(markerRoot);
            Files.deleteIfExists(markerOutside);
        }
        Path root = Files.createTempDirectory("bootstrap-delete-tree");
        Path outside = Files.createTempDirectory("bootstrap-delete-outside");
        try {
            Path sentinel = outside.resolve("keep.txt");
            Files.writeString(sentinel, "synthetic");
            Path link = root.resolve("offline-glosses");
            Files.createSymbolicLink(link, outside);
            java.lang.reflect.Method deleteTree = Bootstrap.class.getDeclaredMethod("deleteTree", java.io.File.class);
            deleteTree.setAccessible(true);
            deleteTree.invoke(null, link.toFile());
            check(Files.exists(outside));
            check(Files.exists(sentinel));
            check(!Files.exists(link));
        } finally {
            try (Stream<Path> paths = Files.walk(root)) {
                paths.sorted(Comparator.reverseOrder()).forEach(path -> {
                    try { Files.deleteIfExists(path); }
                    catch (Exception error) { throw new IllegalStateException(error); }
                });
            }
            try (Stream<Path> paths = Files.walk(outside)) {
                paths.sorted(Comparator.reverseOrder()).forEach(path -> {
                    try { Files.deleteIfExists(path); }
                    catch (Exception error) { throw new IllegalStateException(error); }
                });
            }
        }
        Path lockRoot = Files.createTempDirectory("bootstrap-lock-root");
        Path lockTarget = Files.createTempFile("bootstrap-lock-target", ".lock");
        try {
            Path linkedLock = lockRoot.resolve("bootstrap.lock");
            Files.createSymbolicLink(linkedLock, lockTarget);
            boolean rejected = false;
            java.nio.channels.FileChannel opened = null;
            try {
                opened = Bootstrap.openLock(linkedLock);
            } catch (java.io.IOException expected) {
                rejected = true;
            } finally {
                if (opened != null) opened.close();
            }
            check(rejected);
        } finally {
            Files.deleteIfExists(lockRoot.resolve("bootstrap.lock"));
            Files.deleteIfExists(lockRoot);
            Files.deleteIfExists(lockTarget);
        }
        Path boundaryRoot = Files.createTempDirectory("bootstrap-boundary-root");
        Path boundaryOutside = Files.createTempDirectory("bootstrap-boundary-outside");
        try {
            Files.createSymbolicLink(boundaryRoot.resolve("bootstrap"), boundaryOutside);
            boolean rejected = false;
            try {
                Bootstrap.ensureSafeDirectory(boundaryRoot.resolve("bootstrap/resources"));
            } catch (java.io.IOException expected) {
                rejected = true;
            }
            check(rejected);
            check(!Files.exists(boundaryOutside.resolve("resources")));
        } finally {
            Files.deleteIfExists(boundaryRoot.resolve("bootstrap"));
            Files.deleteIfExists(boundaryRoot);
            Files.deleteIfExists(boundaryOutside.resolve("resources"));
            Files.deleteIfExists(boundaryOutside);
        }
        // 系统自己的链接（Android 应用 mount namespace 里的 `/data/user/0 -> /data/data`，macOS 的 `/tmp` 和 `/var`）只有目标完全一致时才放行；拒绝它们的设备永远准备不好词库。
        check(SafePaths.trustedSystemAliasTarget(Path.of("/data/user/0"), Path.of("/data/data")));
        check(SafePaths.trustedSystemAliasTarget(Path.of("/var"), Path.of("private/var")));
        check(!SafePaths.trustedSystemAliasTarget(Path.of("/data/user/0"), Path.of("/data/local/tmp")));
        check(!SafePaths.trustedSystemAliasTarget(Path.of("/data/user/10"), Path.of("/data/data")));
        check(!SafePaths.trustedSystemAliasTarget(Path.of("/data/user/0/app"), Path.of("/data/data/app")));
        Path aliasRoot = Files.createTempDirectory("bootstrap-alias-root").toRealPath();
        Path aliasOutside = Files.createTempDirectory("bootstrap-alias-outside");
        try {
            Path planted = aliasRoot.resolve("files");
            Files.createSymbolicLink(planted, aliasOutside);
            boolean rejected = false;
            try {
                SafePaths.ensureDirectory(planted.resolve("bootstrap"));
            } catch (java.io.IOException expected) {
                rejected = true;
            }
            check(rejected);
            check(!Files.exists(aliasOutside.resolve("bootstrap")));
            SafePaths.ensureDirectory(aliasRoot.resolve("real/bootstrap"));
            check(Files.isDirectory(aliasRoot.resolve("real/bootstrap")));
        } finally {
            Files.deleteIfExists(aliasRoot.resolve("real/bootstrap"));
            Files.deleteIfExists(aliasRoot.resolve("real"));
            Files.deleteIfExists(aliasRoot.resolve("files"));
            Files.deleteIfExists(aliasRoot);
            Files.deleteIfExists(aliasOutside);
        }
        Path copyRoot = Files.createTempDirectory("bootstrap-copy-root");
        Path copyOutside = Files.createTempDirectory("bootstrap-copy-outside");
        try {
            Path destination = copyRoot.resolve("table.txt");
            Path sentinel = copyOutside.resolve("sentinel.txt");
            Files.writeString(sentinel, "keep");
            Files.createSymbolicLink(destination, sentinel);
            Bootstrap.copyAsset(new ByteArrayInputStream("replacement".getBytes(StandardCharsets.UTF_8)), destination);
            check(Files.readString(sentinel).equals("keep"));
            check(Files.readString(destination).equals("replacement"));
        } finally {
            Files.deleteIfExists(copyRoot.resolve("table.txt"));
            Files.deleteIfExists(copyRoot);
            Files.deleteIfExists(copyOutside.resolve("sentinel.txt"));
            Files.deleteIfExists(copyOutside);
        }
        Path assetRoot = Files.createTempDirectory("bootstrap-assets");
        Path assetLinkRoot = Files.createTempDirectory("bootstrap-assets-link");
        Path outsideAsset = Files.createTempFile("bootstrap-assets-outside", ".txt");
        try {
            String[] assets = {"helpcode.txt", "wubi86_helpcode.txt", "NOTICE.md"};
            for (String asset : assets) Files.writeString(assetRoot.resolve(asset), "synthetic");
            check(Bootstrap.completeAssetSet(assetRoot.toFile(), assets));
            check(!Bootstrap.completeAssetSet(assetRoot.toFile(), new String[] {"../outside"}));
            Path linkedDestination = assetLinkRoot.resolve("helpcodes");
            Files.createSymbolicLink(linkedDestination, assetRoot);
            check(!Bootstrap.completeAssetSet(linkedDestination.toFile(), assets));
            Files.delete(assetRoot.resolve("wubi86_helpcode.txt"));
            check(!Bootstrap.completeAssetSet(assetRoot.toFile(), assets));
            Files.createSymbolicLink(assetRoot.resolve("wubi86_helpcode.txt"), outsideAsset);
            check(!Bootstrap.completeAssetSet(assetRoot.toFile(), assets));
            Files.delete(assetRoot.resolve("wubi86_helpcode.txt"));
            Files.createLink(assetRoot.resolve("wubi86_helpcode.txt"), outsideAsset);
            check(!Bootstrap.completeAssetSet(assetRoot.toFile(), assets));
            Files.delete(assetRoot.resolve("wubi86_helpcode.txt"));
            Files.createDirectory(assetRoot.resolve("wubi86_helpcode.txt"));
            check(!Bootstrap.completeAssetSet(assetRoot.toFile(), assets));
        } finally {
            for (Path dir : new Path[] {assetRoot, assetLinkRoot}) {
                try (Stream<Path> paths = Files.walk(dir)) {
                    paths.sorted(Comparator.reverseOrder()).forEach(path -> {
                        try { Files.deleteIfExists(path); }
                        catch (Exception error) { throw new IllegalStateException(error); }
                    });
                }
            }
            Files.deleteIfExists(outsideAsset);
        }
        System.out.println("Android bootstrap marker bounds passed");
    }
}
