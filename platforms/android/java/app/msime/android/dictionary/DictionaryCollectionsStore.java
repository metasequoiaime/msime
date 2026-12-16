package app.msime.android;

import android.content.Context;
import app.msime.android.policy.HostOptionsPolicy;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * 词库页的数据入口：命名词库（`msime_client_dictionary_collections`）、内置词库的条数与词条（`msime_client_dictionary`），以及经个人词库队列写入的词条（`msime_client_personal_dictionary_request`）。
 *
 * <p>键盘会话开着的时候 `msime_client_dictionary` 的编辑会返回 busy，所以加词都走队列：命名词库的增删由 client-services 自己分批送进队列，内置词库的新词经 {@link #queueWord} 入队，导入后趁空闲立即应用，忙碌时由键盘在后续空闲时继续。修改和删除已有词条（{@link #editWord}）先直接编辑，好让列表马上变，忙时才排队，见 {@link LexiconEntryPolicy}。列表、条数和导出只读，直接问 Engine。
 *
 * <p>所有方法都读写磁盘或等词库锁，只能在工作线程调用；失败不抛异常，而是一个带可直接展示原因的 {@link Result}。写词条成功后标记「个人词库」同步分类有本机改动（命名词库的元数据不同步，P9）。
 */
public final class DictionaryCollectionsStore {
    /** 内置主词库在集合请求里的 id 前缀，例如 `builtin:pinyin`。它常开，不能停用或改名。 */
    public static final String BUILTIN_PREFIX = "builtin:";
    /** 内置拼音词库的 id。 */
    public static final String BUILTIN_PINYIN = BUILTIN_PREFIX + "pinyin";
    /** 粤语词库的 id：只有用户自己加的粤语词，和拼音词库一样常开，不是命名词库。 */
    public static final String BUILTIN_CANTONESE = BUILTIN_PREFIX + "cantonese";
    /** 集合名最多的字数，与 client-services 一致。 */
    public static final int MAX_NAME_CHARS = 32;
    /** 导入文件读进内存的上限，与 client-services 的导入文本上限一致。 */
    public static final int MAX_IMPORT_BYTES = 16 * 1024 * 1024;
    /** 二进制词库（搜狗细胞词库）的上限，与 client-services 的 `scel::MAX_SCEL_BYTES` 一致：按 base64 传，8 MiB 编码后约 10.7 MiB，加上宿主选项仍在 17 MiB 的请求上限之内。 */
    public static final int MAX_SCEL_IMPORT_BYTES = 8 * 1024 * 1024;
    /** 单次导出上限，与 iOS 个人词库导出一致，避免分页结果在 Java 堆中无限累积。 */
    public static final int MAX_EXPORT_BYTES = 8 * 1024 * 1024;
    /** 新词的默认权重，与导入时省略权重的默认值一致。 */
    public static final long DEFAULT_WEIGHT = 10000;
    /** 新粤语词的默认权重。粤语词库的权重按语料词频算，多字词大多在几万以下：手动加的词默认排在同一编码的多数发布词前面，单字的高频读音仍在它前面。与共享设置页的 `CANTONESE_NEW_WORD_WEIGHT`、iOS 的默认权重相同。 */
    public static final long CANTONESE_DEFAULT_WEIGHT = 100_000;
    private static final int EXPORT_PAGE = 1000;

    /** 待写入个人词库的条数；键盘会话结束后才会应用，零条时不显示。 */
    public static String pendingDescription(int pending) {
        return pending <= 0 ? "" : "，还有 " + NumberPolicy.groupedCount(pending) + "等键盘同步";
    }

    /** 一个命名词库；`sourceType` 是 `user`、`import` 或 `community`，社区词库带 `resourceId`，导入词库带来源格式 `sourceFormat`（其余为空串）。 */
    public record Collection(String id, String name, String kind, String sourceType, String resourceId,
                             String sourceFormat, boolean enabled, int entryCount, int pending) {
        /** 能否作为某个格式文件的导入目标，与共享层 `import_text` 的来源规则一致：只收拼音、不收社区词库；细胞词库只能进同为细胞词库导入的分组。 */
        public boolean acceptsImport(String format) {
            if (!"pinyin".equals(kind) || "community".equals(sourceType)) return false;
            return !"scel".equals(format) || ("import".equals(sourceType) && "scel".equals(sourceFormat));
        }
    }

    /** 一次导入的结果。 */
    public record ImportReport(int imported, int duplicates, int failed, boolean truncated, String applicationNotice) {}

    /** 集合操作返回的整份视图；`formats` 是 client-services 接受的导入格式，`importReport` 只在导入后非空。 */
    public record View(List<Collection> collections, List<String> formats, int outboxPending,
                       ImportReport importReport) {
        /** 按 id 找集合，找不到时为 null。 */
        public Collection find(String id) {
            for (Collection collection : collections) if (collection.id().equals(id)) return collection;
            return null;
        }

        /** 某个社区资源是否已经装成了词库。 */
        public boolean installed(String resourceId) {
            for (Collection collection : collections) {
                if ("community".equals(collection.sourceType()) && collection.resourceId().equals(resourceId)) return true;
            }
            return false;
        }
    }

    /** 一个词条：`key` 是编码（拼音带撇号分隔），`source` 是 `user` 或 `bundled`。 */
    public record Word(String kind, String key, String value, long weight, String source) {}

    /** 一页词条。 */
    public record WordPage(List<Word> words, boolean hasMore) {}

    /** 一个命名词库的一页词条。 */
    public record CollectionWordPage(String id, String name, int page, int pageCount, List<Word> words) {}

    /** 一个导入来源：client-services 的格式名、展示文字和文件选择器用的 MIME 类型。 */
    public record ImportSource(String format, String label, String[] mimeTypes) {}

    /** 一次操作的结果：成功时 `value` 非空、`failure` 为空串；失败时 `value` 为空、`failure` 是可直接展示的原因。 */
    public record Result<T>(T value, String failure) {
        public boolean ok() { return value != null; }

        static <T> Result<T> failed(String failure) { return new Result<>(null, failure); }

        static <T> Result<T> of(T value) { return new Result<>(value, ""); }
    }

    private DictionaryCollectionsStore() {}

    public static Result<View> load(Context context) {
        try {
            return collections(context, action("load"), false);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 把还没交给个人词库队列的增删再送一批，刷新时用。 */
    public static Result<View> flush(Context context) {
        try {
            return collections(context, action("flush"), false);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 读取命名词库的一页词条；只读，不触发词库同步。 */
    public static Result<CollectionWordPage> collectionWords(Context context, String id, int page) {
        return collectionWords(context, id, "", page);
    }

    /** 在同一命名词库中先搜索再分页。 */
    public static Result<CollectionWordPage> collectionWords(Context context, String id, String query, int page) {
        if (id == null || id.isEmpty() || page < 0) return Result.failed(failureMessage("collections_not_found"));
        String options = hostOptions(context);
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        final String response;
        try {
            JSONObject request = action("list_words").put("id", id).put("page", page);
            if (query != null && !query.isEmpty()) request.put("query", query);
            response = NativeClient.dictionaryCollections(new JSONObject()
                .put("options", new JSONObject(options))
                .put("action", request).toString());
        } catch (JSONException | RuntimeException | LinkageError error) {
            return Result.failed(failureMessage(""));
        }
        JSONObject value = value(response);
        if (value == null) return Result.failed(failureMessage(errorOf(response)));
        CollectionWordPage pageValue = parseCollectionWordPageResponse(value);
        return pageValue == null ? Result.failed(failureMessage("")) : Result.of(pageValue);
    }

    /**
     * 送一批待发送的增删，返回这次实际送出的条数。
     *
     * <p>个人词库队列一次只收 128 条，导入的大词库要分很多批。键盘每处理完一批就调这里送下一批，送出 0 条（全部送完，或队列还没空出来）时停下，用户不用去词库页手动刷新。
     */
    public static Result<Integer> flushSent(Context context) {
        String options = hostOptions(context);
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        final String response;
        try {
            response = NativeClient.dictionaryCollections(new JSONObject()
                .put("options", new JSONObject(options)).put("action", action("flush")).toString());
        } catch (JSONException | RuntimeException | LinkageError error) {
            return Result.failed(failureMessage(""));
        }
        JSONObject value = value(response);
        if (value == null) return Result.failed(failureMessage(errorOf(response)));
        Integer sent = JsonPolicy.nonNegativeInteger(value.opt("sent"));
        return Result.of(sent == null ? 0 : sent);
    }

    /**
     * 「清除学习记录」的结果。
     *
     * @param requeued 重新排队的命名词库词数
     * @param pending 这一次没写完、等键盘空闲时继续写的条数
     * @param collectionsFailed 重置做完了，已添加词库的词却没能重新排队（Rust 回答里带 `collections_error`）
     * @param unsynced 云同步开着，却没能记下这次清除
     */
    public record ResetReport(int requeued, int pending, boolean collectionsFailed, boolean unsynced) {}

    /**
     * 清除学习记录：已登录时先保存当前登录的学习同步屏障，再复用共享重置；未登录时走本机重置。两条路径都删掉待合并的输入记录和输入习惯，换回随包的工作词库、清空学习日志，并把已启用命名词库的词重新排队；设置、常用语、剪贴板和打字统计不动。
     *
     * <p>重置成功后调云同步的 `dictionary_reset`（{@link SyncSignals#dictionaryReset}）：取消清除之前下载、还在等激活的云端快照，给「个人词库」打待上传标记，下一轮云同步把清除后的这一份整份传上去、替换云端那份（重新排队的词全部写进词库之前不会上传）。重新排队失败时重置照样算成功、照样打标记，提示里说已添加词库的词没能写回。接着趁设置页拿得到维护权，在两秒预算内把重新排队的词写回去，剩下的由键盘空闲时继续。键盘会话开着时 Rust 报忙，什么也不换。
     */
    public static Result<ResetReport> resetLearning(Context context) {
        String options = hostOptions(context);
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        final JSONObject value;
        try {
            value = AccountLearningReset.reset(context, new JSONObject(options));
        } catch (AccountStore.Failure error) {
            return Result.failed(resetFailureMessage(error.code));
        } catch (JSONException | RuntimeException | LinkageError error) {
            return Result.failed(resetFailureMessage(""));
        }
        if (!JsonPolicy.strictTrue(value.opt("reset"))) {
            return Result.failed(resetFailureMessage(""));
        }
        boolean unsynced = !SyncSignals.dictionaryReset(context) && SyncSignals.enabled(context);
        boolean collectionsFailed = value.has("collections_error");
        int requeued = JsonPolicy.nonNegativeInteger(value.opt("collections_requeued"), 0);
        if (requeued == 0) return Result.of(new ResetReport(0, 0, collectionsFailed, unsynced));
        Result<DictionaryImportSynchronization.Batch> written = synchronize(options, 2000);
        return Result.of(new ResetReport(requeued, written.ok() ? written.value().pending() : requeued, false, unsynced));
    }

    /** 清除学习记录失败时的话：键盘会话开着时 Rust 报 `dictionary maintenance busy`，其余一律按通用失败说。 */
    public static String resetFailureMessage(String error) {
        if ("dictionary maintenance busy".equals(error) || "learning_busy".equals(error)) return ClearLearningCopy.BUSY;
        return ClearLearningCopy.FAILED;
    }

    /** 空闲工作线程以短预算继续导入；返回的待处理数量包含尚未进入活动队列的词。 */
    public static Result<DictionaryImportSynchronization.Batch> synchronizeIdle(String options) {
        return synchronize(options, 100);
    }

    private static Result<DictionaryImportSynchronization.Batch> synchronize(String options, int budgetMillis) {
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        try {
            JSONObject synchronizedWords = value(NativeClient.dictionaryCollections(new JSONObject()
                .put("options", new JSONObject(options)).put("action", action("synchronize")
                    .put("budget_millis", budgetMillis)).toString()));
            if (synchronizedWords == null) return Result.failed(failureMessage(""));
            int pending = JsonPolicy.nonNegativeInteger(synchronizedWords.opt("pending_count"), -1);
            int sent = JsonPolicy.nonNegativeInteger(synchronizedWords.opt("sent"), -1);
            int failed = JsonPolicy.nonNegativeInteger(synchronizedWords.opt("failed_count"), -1);
            int applied = synchronizedWords.has("applied_count")
                ? JsonPolicy.nonNegativeInteger(synchronizedWords.opt("applied_count"), -1) : 0;
            if (pending < 0 || sent < 0 || failed < 0 || applied < 0) return Result.failed(failureMessage(""));
            return Result.of(new DictionaryImportSynchronization.Batch(pending, sent, failed, applied));
        } catch (JSONException | RuntimeException | LinkageError error) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 还没交给个人词库队列的集合增删总数；云同步导出前必须等它清零。 */
    public static Result<Integer> pendingOutbox(Context context) {
        String options = hostOptions(context);
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        try {
            JSONObject value = value(NativeClient.dictionaryCollections(new JSONObject()
                .put("options", new JSONObject(options)).put("action", action("load")).toString()));
            if (value == null) return Result.failed(failureMessage(""));
            Integer pending = JsonPolicy.nonNegativeInteger(value.opt("outbox_pending"));
            return pending == null ? Result.failed(failureMessage("")) : Result.of(pending);
        } catch (JSONException | RuntimeException | LinkageError error) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 新建一个空的拼音词库。 */
    public static Result<View> create(Context context, String name) {
        if (!validName(name)) return Result.failed(failureMessage("collections_name_invalid"));
        try {
            return collections(context, action("create").put("name", name).put("kind", "pinyin"), false);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    public static Result<View> rename(Context context, String id, String name) {
        if (!validName(name)) return Result.failed(failureMessage("collections_name_invalid"));
        try {
            return collections(context, action("rename").put("id", id).put("name", name), false);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    public static Result<View> delete(Context context, String id) {
        try {
            return collections(context, action("delete").put("id", id), true);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 多选操作的校验、去重和提交统一由共享集合服务执行。 */
    public static Result<View> changeSelected(Context context, List<String> ids, Boolean enabled) {
        try {
            JSONObject request = action(enabled == null ? "delete_many" : "set_enabled_many")
                .put("ids", new JSONArray(ids));
            if (enabled != null) request.put("enabled", enabled);
            return collections(context, request, true);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    public static Result<View> setEnabled(Context context, String id, boolean enabled) {
        try {
            return collections(context, action("set_enabled").put("id", id).put("enabled", enabled), true);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 往命名词库里加词，client-services 负责去重和分批入队。 */
    public static Result<View> addWords(Context context, String id, List<Word> words) {
        try {
            return collections(context, action("add_words").put("id", id).put("entries", personalWords(words)), true);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    public static Result<View> removeWords(Context context, String id, List<Word> words) {
        try {
            return collections(context, action("remove_words").put("id", id).put("entries", personalWords(words)), true);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /**
     * 把一个文件导入成新的拼音词库。
     *
     * @param format client-services 的格式名（来自 {@link View#formats}）
     * @param name 新词库的名字，已经按 {@link #nameFromFile} 收好
     * @param bytes 文件内容；`scel` 这类二进制格式按 base64 传，其余按 UTF-8 文本传。文本格式收到 zip 压缩包时取里面的词库文本（见 {@link #textFromArchive}）
     */
    public static Result<View> importFile(Context context, String format, String name, byte[] bytes) {
        return importFile(context, format, null, name, bytes);
    }

    /** 导入到已有分组时保留其名字、启停状态及共享去重规则。 */
    public static Result<View> importFile(Context context, String format, String id, String name, byte[] bytes) {
        if (bytes == null || bytes.length == 0) return Result.failed(failureMessage("import_empty"));
        if (!binaryFormat(format) && isZipArchive(bytes)) {
            bytes = textFromArchive(bytes);
            if (bytes == null) return Result.failed(failureMessage("import_archive_without_text"));
            if (bytes.length == 0) return Result.failed(failureMessage("import_empty"));
        }
        if (bytes.length > (binaryFormat(format) ? MAX_SCEL_IMPORT_BYTES : MAX_IMPORT_BYTES)) {
            return Result.failed(failureMessage("collections_too_large"));
        }
        try {
            JSONObject request = action("import").put("name", name).put("kind", "pinyin").put("format", format);
            if (id != null) request.put("id", id);
            if (binaryFormat(format)) {
                request.put("bytes_base64", java.util.Base64.getEncoder().encodeToString(bytes));
            } else {
                request.put("text", new String(bytes, java.nio.charset.StandardCharsets.UTF_8));
            }
            return collections(context, request, true);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /**
     * 把一个社区词库装成命名词库。
     *
     * @param resource 社区条目的原始 JSON（`CommunityCatalog.Item#raw`），原样交给 client-services 校验
     */
    public static Result<View> installCommunity(Context context, JSONObject resource) {
        try {
            return collections(context, action("install_community").put("resource", resource), true);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 内置词库（含用户词）的总条数，`dictionary` 的 `count` 操作。 */
    public static Result<Long> builtinCount(Context context, String kind) {
        try {
            JSONObject value = dictionary(context, action("count").put("kind", kind));
            if (value == null) return Result.failed(failureMessage(""));
            Long count = JsonPolicy.strictLong(value.opt("count"));
            return Result.of(count == null || count < 0 ? 0L : count);
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /**
     * 列出词条。`query` 为空时只列用户自己的词；不为空时按编码前缀查，连内置词一起返回，用户词在前。
     *
     * @param kind `pinyin` 之类的词库种类（`msime_client_dictionary` 的写法）
     * @param query 编码前缀，不带撇号
     */
    public static Result<WordPage> words(Context context, String kind, String query, int offset, int limit) {
        try {
            JSONObject request = action("list").put("kind", kind).put("offset", BoundsPolicy.nonNegative(offset))
                .put("limit", BoundsPolicy.bounded(limit, 1, 1000));
            if (query != null && !query.isEmpty()) request.put("query", query);
            JSONObject value = dictionary(context, request);
            if (value == null) return Result.failed(failureMessage(""));
            return Result.of(parseWords(value));
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 整个词库按 `standard`（词、编码、权重，制表符分隔）导出成文本，分页读完再交给调用方写文件。 */
    public static Result<String> export(Context context, String kind) {
        StringBuilder text = null;
        int bytes = 0;
        int offset = 0;
        try {
            while (true) {
                JSONObject value = dictionary(context, action("export").put("kind", kind).put("format", "standard")
                    .put("offset", offset).put("limit", EXPORT_PAGE));
                if (value == null) return Result.failed(failureMessage(""));
                String page = JsonPolicy.strictString(value.opt("text"));
                if (page == null) return Result.failed(failureMessage(""));
                int nextBytes = exportBytesAfterPage(bytes, page);
                if (nextBytes < 0) return Result.failed(failureMessage("collections_too_large"));
                if (text == null) text = new StringBuilder(BoundsPolicy.atLeast(page.length(), 16));
                text.append(page);
                bytes = nextBytes;
                Object rawHasMore = value.opt("has_more");
                if (rawHasMore == null || rawHasMore == JSONObject.NULL) break;
                Boolean hasMore = JsonPolicy.strictBoolean(rawHasMore);
                if (hasMore == null) return Result.failed(failureMessage(""));
                if (!hasMore) break;
                offset += EXPORT_PAGE;
            }
        } catch (JSONException error) {
            return Result.failed(failureMessage(""));
        }
        return Result.of(text == null ? "" : text.toString());
    }

    /** 返回追加一页后的 UTF-8 字节数；超出导出上限时返回负数。 */
    public static int exportBytesAfterPage(int currentBytes, String page) {
        if (currentBytes < 0 || page == null) return -1;
        long next = (long) currentBytes + page.getBytes(java.nio.charset.StandardCharsets.UTF_8).length;
        return next > MAX_EXPORT_BYTES ? -1 : (int) next;
    }

    /** 把一个新词放进个人词库队列（键盘活着时直接编辑会返回 busy），返回队列里还没应用的条数。 */
    public static Result<Integer> queueWord(Context context, Word word) {
        String options = hostOptions(context);
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        try {
            JSONObject action = action("edit").put("previous", JSONObject.NULL)
                .put("replacement", entry(word)).put("request_id", UUID.randomUUID().toString());
            String response = NativeClient.personalDictionaryRequest(new JSONObject()
                .put("options", new JSONObject(options)).put("action", action).toString());
            JSONObject value = value(response);
            if (value == null) return Result.failed(failureMessage(errorOf(response)));
            SyncSignals.markDirty(context, SyncSwitch.DICTIONARY);
            Integer pending = JsonPolicy.nonNegativeInteger(value.opt("pending_count"));
            return Result.of(pending == null ? 0 : pending);
        } catch (JSONException | RuntimeException | LinkageError error) {
            return Result.failed(failureMessage(""));
        }
    }

    private static final LexiconEntryPolicy.Clock SYSTEM_CLOCK = new LexiconEntryPolicy.Clock() {
        @Override public long now() { return System.nanoTime() / 1_000_000L; }
        @Override public void sleep(long millis) throws InterruptedException { Thread.sleep(millis); }
    };

    /**
     * 修改拼音词库、粤语词库里自己加的一个词，`replacement` 为 null 时删除它；规则见 {@link LexiconEntryPolicy}。
     *
     * <p>`previous` 是列表返回的那一行。先直接编辑，词库忙时等一会儿；还忙的话排进个人词库队列，键盘下次启动时应用。
     */
    public static Result<LexiconEntryPolicy.Outcome> editWord(Context context, Word previous, Word replacement) {
        if (!LexiconEntryPolicy.editable(previous)) return Result.failed(failureMessage(""));
        String options = hostOptions(context);
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        String requestId = UUID.randomUUID().toString();
        String error = LexiconEntryPolicy.retryWhileBusy(
            () -> directEdit(options, previous, replacement, requestId), SYSTEM_CLOCK);
        if (error.isEmpty()) {
            SyncSignals.markDirty(context, SyncSwitch.DICTIONARY);
            return Result.of(LexiconEntryPolicy.Outcome.APPLIED);
        }
        if (!LexiconEntryPolicy.BUSY.equals(error)) {
            return Result.failed(LexiconEntryPolicy.failureMessage(error));
        }
        try {
            JSONObject action = action("edit").put("previous", entry(previous))
                .put("replacement", replacement == null ? JSONObject.NULL : entry(replacement))
                .put("request_id", requestId);
            String response = NativeClient.personalDictionaryRequest(new JSONObject()
                .put("options", new JSONObject(options)).put("action", action).toString());
            if (value(response) == null) return Result.failed(LexiconEntryPolicy.failureMessage(errorOf(response)));
            SyncSignals.markDirty(context, SyncSwitch.DICTIONARY);
            return Result.of(LexiconEntryPolicy.Outcome.QUEUED);
        } catch (JSONException | RuntimeException | LinkageError failure) {
            return Result.failed(failureMessage(""));
        }
    }

    /** 直接编辑一次：成功返回空串，失败返回 Rust 的错误（读不出错误时是 `failed`）。 */
    private static String directEdit(String options, Word previous, Word replacement, String requestId) {
        try {
            JSONObject action = action("edit").put("previous", entry(previous).put("source", previous.source()))
                .put("replacement", replacement == null ? JSONObject.NULL : entry(replacement))
                .put("request_id", requestId);
            String response = NativeClient.dictionary(new JSONObject()
                .put("options", new JSONObject(options)).put("action", action).toString());
            if (value(response) != null) return "";
            String error = errorOf(response);
            return error.isEmpty() ? "failed" : error;
        } catch (JSONException | RuntimeException | LinkageError failure) {
            return "failed";
        }
    }

    /** 一次 {@link #queueUnownedWords} 最多送的词数，与 client-services 的 `MAX_QUEUED_WORDS` 一致。 */
    public static final int MAX_QUEUED_WORDS = 20_000;

    /**
     * 把一批不属于任何命名词库的词（`kind` 已是个人词库写法，见 {@link DictionarySnapshotWords#batches}）排进集合的待发送队列（client-services `queue_words`），返回排进去的词数；不合规的词被跳过、不计数。个人词库队列同时只收 128 个未完成的请求，待发送队列先收下全部的词，再由键盘空闲时的同步和词库页一批批送进去。本地备份恢复个人词库时用；调用方负责标记同步改动。
     */
    public static Result<Integer> queueUnownedWords(Context context, List<DictionarySnapshotWords.Word> words) {
        if (words.size() > MAX_QUEUED_WORDS) throw new IllegalArgumentException("too many words in one call");
        String options = hostOptions(context);
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        final String response;
        try {
            JSONArray entries = new JSONArray();
            for (DictionarySnapshotWords.Word word : words) {
                entries.put(new JSONObject().put("kind", word.kind()).put("key", word.key())
                    .put("value", word.value()).put("weight", word.weight()));
            }
            response = NativeClient.dictionaryCollections(new JSONObject().put("options", new JSONObject(options))
                .put("action", action("queue_words").put("entries", entries)).toString());
        } catch (JSONException | RuntimeException | LinkageError error) {
            return Result.failed(failureMessage(""));
        }
        JSONObject value = value(response);
        if (value == null) return Result.failed(failureMessage(errorOf(response)));
        Integer queued = JsonPolicy.nonNegativeInteger(value.opt("queued"));
        return Result.of(queued == null ? 0 : queued);
    }

    /** 集合名能否使用，与 client-services 一致：1–32 个字，首尾没有空白，不含控制字符和换行。 */
    public static boolean validName(String name) {
        if (name == null || name.isEmpty() || !name.equals(TextPolicy.stripped(name))) return false;
        if (!TextPolicy.withinCodePoints(name, MAX_NAME_CHARS)) return false;
        return !TextPolicy.hasControl(name);
    }

    /** 拼音编码能否作为新词的编码：小写字母，音节之间可以用撇号分隔，不以撇号开头或结尾。 */
    public static boolean validPinyin(String code) {
        if (code == null || code.isEmpty() || code.length() > 64) return false;
        if (code.charAt(0) == '\'' || code.charAt(code.length() - 1) == '\'') return false;
        boolean previousApostrophe = false;
        for (int index = 0; index < code.length(); index++) {
            char character = code.charAt(index);
            boolean apostrophe = character == '\'';
            if (!apostrophe && (character < 'a' || character > 'z')) return false;
            if (apostrophe && previousApostrophe) return false;
            previousApostrophe = apostrophe;
        }
        return true;
    }

    /** 粤语编码能否作为新词的编码：每个音节是小写字母，末尾可以带声调数字 1–6，音节之间一个空格。Engine 存之前去掉声调。 */
    public static boolean validCantonese(String code) {
        return code != null && !code.isEmpty() && code.length() <= 512
            && code.matches("[a-z]+[1-6]?( [a-z]+[1-6]?)*");
    }

    /** 把用户输入的粤拼收成编码：去掉首尾空白、转小写，空白和撇号（含中文撇号）都当作一个音节分隔。 */
    public static String normalizeCantonese(String input) {
        if (input == null) return "";
        return TextPolicy.stripped(TextPolicy.lowercase(TextPolicy.stripped(input))
            .replaceAll("[\\s'‘’]+", " "));
    }

    /** 把用户输入的拼音收成编码：去掉空白、转小写，空格和中文撇号都当作音节分隔。 */
    public static String normalizePinyin(String input) {
        if (input == null) return "";
        String lower = TextPolicy.lowercase(TextPolicy.stripped(input))
            .replace('’', '\'').replace('‘', '\'');
        return lower.replaceAll("\\s+", "'");
    }

    /** 编码的展示写法：音节之间用排版撇号（`pin’yin`），与设计一致。 */
    public static String displayCode(String code) {
        return code == null ? "" : code.replace('\'', '’');
    }

    /** 从文件名得到新词库的名字：去掉扩展名（`.dict.yaml` 算一个），截到 32 个字，收不出来时用「导入的词库」。 */
    public static String nameFromFile(String displayName) {
        String name = TextPolicy.stripped(displayName);
        String lower = TextPolicy.lowercase(name);
        if (lower.endsWith(".dict.yaml")) {
            name = name.substring(0, name.length() - ".dict.yaml".length());
        } else {
            int dot = name.lastIndexOf('.');
            if (dot >= 0) name = name.substring(0, dot);
        }
        StringBuilder kept = new StringBuilder(MAX_NAME_CHARS);
        int count = 0;
        for (int index = 0; index < name.length() && count < MAX_NAME_CHARS; ) {
            int codePoint = name.codePointAt(index);
            index += Character.charCount(codePoint);
            if (Character.isISOControl(codePoint)) continue;
            kept.appendCodePoint(codePoint);
            count++;
        }
        String result = TextPolicy.stripped(kept.toString());
        return validName(result) ? result : "导入的词库";
    }

    /** 按文件名推断格式；推不出来时用调用方在来源对话框里选的格式。 */
    public static String formatForFile(String displayName, String chosen) {
        String lower = TextPolicy.lowercase(displayName);
        if (lower.endsWith(".scel")) return "scel";
        if (lower.endsWith(".yaml") || lower.endsWith(".yml")) return "rime";
        return chosen;
    }

    /** 二进制格式按 base64 传。 */
    public static boolean binaryFormat(String format) {
        return "scel".equals(format);
    }

    /** 文件是不是 zip 压缩包：识别本地文件头、空压缩包和分卷文件的标准签名。 */
    public static boolean isZipArchive(byte[] bytes) {
        return bytes != null && bytes.length >= 4 && bytes[0] == 'P' && bytes[1] == 'K'
            && (bytes[2] == 3 && bytes[3] == 4
                || bytes[2] == 5 && bytes[3] == 6
                || bytes[2] == 7 && bytes[3] == 8);
    }

    /** 压缩包里最多看这么多个条目，再多就不是词库导出的包了。 */
    private static final int MAX_ARCHIVE_ENTRIES = 64;

    /**
     * 从 zip 压缩包里取出词库文本。Gboard 的「导出」给的是 `PersonalDictionary.zip`，词条在里面的 `dictionary.txt`；把压缩包直接当文本读，里面全是控制字符，client-services 只能答「无法识别的字符」。
     *
     * <p>有 `dictionary.txt` 就用它，没有时包里只有一个 `.txt` 才用那一个，多个 `.txt` 说不准该用哪个，不猜。解压后超过 {@link #MAX_IMPORT_BYTES} 的条目不读完，按取不到处理，所以压缩炸弹撑不大内存。
     *
     * @return 文本文件的内容；包里没有可用的文本、包已损坏或解压后太大时为 null
     */
    public static byte[] textFromArchive(byte[] archive) {
        byte[] only = null;
        int texts = 0;
        try (java.util.zip.ZipInputStream zip = new java.util.zip.ZipInputStream(new java.io.ByteArrayInputStream(archive))) {
            java.util.zip.ZipEntry entry;
            for (int seen = 0; seen < MAX_ARCHIVE_ENTRIES && (entry = zip.getNextEntry()) != null; seen++) {
                if (entry.isDirectory()) continue;
                String path = TextPolicy.lowercase(entry.getName());
                if (!path.endsWith(".txt")) continue;
                byte[] content = readEntry(zip);
                if (content == null) return null;
                String file = path.substring(path.lastIndexOf('/') + 1);
                if (file.equals("dictionary.txt")) return content;
                only = content;
                texts++;
            }
        } catch (java.io.IOException | IllegalArgumentException error) {
            // 损坏的包，或条目名不是合法编码。
            return null;
        }
        return texts == 1 ? only : null;
    }

    /** 读完当前条目；超过导入上限时返回 null。 */
    private static byte[] readEntry(java.util.zip.ZipInputStream zip) throws java.io.IOException {
        java.io.ByteArrayOutputStream output = new java.io.ByteArrayOutputStream();
        byte[] buffer = new byte[64 * 1024];
        for (int read; (read = zip.read(buffer)) != -1; ) {
            if (output.size() + read > MAX_IMPORT_BYTES) return null;
            output.write(buffer, 0, read);
        }
        return output.toByteArray();
    }

    /**
     * 导入来源对话框的选项：只列 client-services 实际接受的格式，按「文本、搜狗、Rime、纯汉字」排；`standard` 和 `windows` 是文本文件的两种列顺序，由 client-services 在 `txt` 里自动识别，不单独列出。文本一项也让选 zip：Gboard 导出的是压缩包，文件选择器按 `text/plain` 过滤时它是灰的。
     */
    public static List<ImportSource> importSources(List<String> formats) {
        List<ImportSource> sources = new ArrayList<>(formats.size());
        if (formats.contains("txt")) {
            sources.add(new ImportSource("txt", "文本文件（.txt，或 Gboard 导出的 .zip）", new String[] {"text/plain", "application/zip"}));
        }
        if (formats.contains("scel")) {
            sources.add(new ImportSource("scel", "搜狗细胞词库（.scel）", new String[] {"application/octet-stream", "*/*"}));
        }
        if (formats.contains("rime")) {
            sources.add(new ImportSource("rime", "Rime 词典（.dict.yaml）", new String[] {"application/x-yaml", "text/yaml", "text/plain", "*/*"}));
        }
        if (formats.contains("hans")) {
            sources.add(new ImportSource("hans", "纯汉字词表（每行一个词）", new String[] {"text/plain"}));
        }
        return ListPolicy.copyOrEmpty(sources);
    }

    /** 把 client-services 的错误码换成可直接展示的话；不认识的码一律按通用失败处理。 */
    public static String failureMessage(String code) {
        if (code == null) code = "";
        switch (code) {
            case "collections_name_invalid": return "词库名需要 1–32 个字，首尾不能有空格。";
            case "collections_limit": return "词库数量已达上限。";
            case "collections_source_conflict": return "此分组不能接收该来源，请新建分组导入。";
            case "collections_not_found": return "这个词库已经不在了，列表已刷新。";
            case "builtin_locked": return "内置词库始终启用，不能停用或改名。";
            case "unsupported_format": return "暂不支持这种文件格式。";
            case "import_empty": return "文件是空的。";
            case "collections_too_large": return "文件太大，词库存不下。";
            case "import_control_characters": return "文件里有无法识别的字符，请确认是文本格式。";
            case "import_archive_without_text": return "压缩包里没有找到词库文本，请解压后选择里面的 .txt 文件。";
            case "import_no_usable_rows": return "没有读到可用的词条，请检查文件格式。";
            case "import_malformed": return "文件不完整或已损坏，请重新下载。";
            case "collections_corrupt": return "词库文件已损坏，为避免丢失没有改动它。";
            case "personal_dictionary_busy": return "键盘正在整理词库，请稍后再试。";
            case "unavailable": return "词库还没准备好，请先完成首次设置。";
            default: return "词库操作失败，请稍后重试。";
        }
    }

    /** 解析集合视图（`value`）。 */
    static View parseView(JSONObject value) {
        JSONArray raw = value.optJSONArray("collections");
        List<Collection> collections = new ArrayList<>(raw == null ? 0 : raw.length());
        if (raw != null) {
            for (int index = 0; index < raw.length(); index++) {
                JSONObject item = raw.optJSONObject(index);
                if (item == null) continue;
                JSONObject source = item.optJSONObject("source");
                String id = JsonPolicy.strictString(item.opt("id"));
                String name = JsonPolicy.strictString(item.opt("name"));
                String kind = JsonPolicy.strictString(item.opt("kind"));
                Boolean enabled = JsonPolicy.strictBoolean(item.opt("enabled"));
                Integer entryCount = JsonPolicy.nonNegativeInteger(item.opt("entry_count"));
                Integer pending = JsonPolicy.nonNegativeInteger(item.opt("pending"));
                String type = source == null ? "user" : JsonPolicy.strictString(source.opt("type"));
                String resource = source == null || !source.has("resource_id")
                    ? "" : JsonPolicy.strictString(source.opt("resource_id"));
                String sourceFormat = source == null || !"import".equals(type) || !source.has("format")
                    ? "" : JsonPolicy.strictString(source.opt("format"));
                if (id == null || name == null || kind == null || enabled == null
                        || entryCount == null || pending == null || type == null
                        || resource == null || sourceFormat == null) continue;
                collections.add(new Collection(id, name, kind, type, resource, sourceFormat, enabled,
                    entryCount, pending));
            }
        }
        JSONArray rawFormats = value.optJSONArray("formats");
        List<String> formats = new ArrayList<>(rawFormats == null ? 0 : rawFormats.length());
        if (rawFormats != null) {
            for (int index = 0; index < rawFormats.length(); index++) {
                String format = JsonPolicy.strictString(rawFormats.opt(index));
                if (format != null && !format.isEmpty()) formats.add(format);
            }
        }
        JSONObject report = value.optJSONObject("import");
        ImportReport importReport = report == null ? null : new ImportReport(
            JsonPolicy.nonNegativeInteger(report.opt("imported"), 0),
            JsonPolicy.nonNegativeInteger(report.opt("duplicates"), 0),
            JsonPolicy.nonNegativeInteger(report.opt("failed"), 0),
            JsonPolicy.strictTrue(report.opt("truncated")), "");
        Integer outboxPending = JsonPolicy.nonNegativeInteger(value.opt("outbox_pending"), 0);
        return new View(ListPolicy.copyOrEmpty(collections), ListPolicy.copyOrEmpty(formats),
            outboxPending, importReport);
    }

    /** 解析一页词条（`value`）。 */
    static WordPage parseWords(JSONObject value) {
        JSONArray raw = value.optJSONArray("entries");
        List<Word> words = new ArrayList<>(raw == null ? 0 : raw.length());
        if (raw != null) {
            for (int index = 0; index < raw.length(); index++) {
                JSONObject item = raw.optJSONObject(index);
                if (item == null) continue;
                String kind = JsonPolicy.strictString(item.opt("kind"));
                String key = JsonPolicy.strictString(item.opt("key"));
                String word = JsonPolicy.strictString(item.opt("value"));
                Long weight = JsonPolicy.strictLong(item.opt("weight"));
                String source = JsonPolicy.strictString(item.opt("source"));
                if (kind == null || key == null || word == null || weight == null || source == null) continue;
                words.add(new Word(kind, key, word, weight, source));
            }
        }
        return new WordPage(ListPolicy.copyOrEmpty(words), JsonPolicy.strictTrue(value.opt("has_more")));
    }

    /** 解析命名词库分页返回的词条。 */
    private static CollectionWordPage parseCollectionWordPage(JSONObject value) {
        if (value == null) return null;
        String collectionId = JsonPolicy.strictString(value.opt("id"));
        String name = JsonPolicy.strictString(value.opt("name"));
        Integer currentPage = JsonPolicy.nonNegativeInteger(value.opt("page"));
        Integer pageCount = JsonPolicy.nonNegativeInteger(value.opt("page_count"));
        JSONArray raw = value.optJSONArray("entries");
        if (collectionId == null || name == null || currentPage == null || pageCount == null || raw == null) return null;
        List<Word> words = new ArrayList<>(raw.length());
        for (int index = 0; index < raw.length(); index++) {
            JSONObject item = raw.optJSONObject(index);
            if (item == null) return null;
            String kind = JsonPolicy.strictString(item.opt("kind"));
            String key = JsonPolicy.strictString(item.opt("key"));
            String word = JsonPolicy.strictString(item.opt("value"));
            Long weight = JsonPolicy.strictLong(item.opt("weight"));
            if (kind == null || key == null || word == null || weight == null) return null;
            words.add(new Word(kind, key, word, weight, "user"));
        }
        return new CollectionWordPage(collectionId, name, currentPage, pageCount,
            ListPolicy.copyOrEmpty(words));
    }

    /** 解析集合接口的整份返回，词条分页位于 `word_page` 字段。 */
    private static CollectionWordPage parseCollectionWordPageResponse(JSONObject value) {
        return parseCollectionWordPage(value == null ? null : value.optJSONObject("word_page"));
    }

    private static Result<View> collections(Context context, JSONObject action, boolean changesWords) {
        String options = hostOptions(context);
        if (options.isEmpty()) return Result.failed(failureMessage("unavailable"));
        final String response;
        try {
            response = NativeClient.dictionaryCollections(new JSONObject()
                .put("options", new JSONObject(options)).put("action", action).toString());
        } catch (JSONException | RuntimeException | LinkageError error) {
            return Result.failed(failureMessage(""));
        }
        JSONObject value = value(response);
        if (value == null) return Result.failed(failureMessage(errorOf(response)));
        if (changesWords) SyncSignals.markDirty(context, SyncSwitch.DICTIONARY);
        View view = parseView(value);
        if (view.importReport() != null) {
            DictionaryImportSynchronization.Outcome outcome = DictionaryImportSynchronization.run(() -> {
                Result<DictionaryImportSynchronization.Batch> synchronizedWords = synchronize(options, 2000);
                if (!synchronizedWords.ok()) throw new IllegalStateException("dictionary synchronization unavailable");
                return synchronizedWords.value();
            }, System::nanoTime);
            ImportReport report = view.importReport();
            view = new View(view.collections(), view.formats(), view.outboxPending(), new ImportReport(
                report.imported(), report.duplicates(), report.failed(), report.truncated(),
                DictionaryImportSynchronization.notice(outcome)));
        }
        return Result.of(view);
    }

    private static JSONObject dictionary(Context context, JSONObject action) throws JSONException {
        String options = hostOptions(context);
        if (options.isEmpty()) return null;
        try {
            return value(NativeClient.dictionary(new JSONObject()
                .put("options", new JSONObject(options)).put("action", action).toString()));
        } catch (RuntimeException | LinkageError error) {
            return null;
        }
    }

    /** 个人词库队列和集合接口用的词条写法（`PersonalWord`：kind 用驼峰写法）。 */
    private static JSONArray personalWords(List<Word> words) throws JSONException {
        JSONArray entries = new JSONArray();
        for (Word word : words) {
            entries.put(new JSONObject().put("kind", personalKind(word.kind())).put("key", word.key())
                .put("value", word.value()).put("weight", word.weight()));
        }
        return entries;
    }

    /** `msime_client_dictionary` 的 Entry 写法（kind 用下划线写法）。 */
    private static JSONObject entry(Word word) throws JSONException {
        return new JSONObject().put("kind", word.kind()).put("key", word.key())
            .put("value", word.value()).put("weight", word.weight());
    }

    private static String personalKind(String kind) {
        return "quick_phrase".equals(kind) ? "quickPhrase" : kind;
    }

    private static JSONObject action(String operation) throws JSONException {
        return new JSONObject().put("operation", operation);
    }

    private static JSONObject value(String response) {
        if (response == null) return null;
        try {
            JSONObject root = new JSONObject(response);
            return JsonPolicy.objectValue(root);
        } catch (JSONException error) {
            return null;
        }
    }

    /** Compatibility entry point; the shared rule lives in {@link JsonPolicy}. */
    public static Integer nonNegativeInteger(Object value) {
        return JsonPolicy.nonNegativeInteger(value);
    }

    private static String errorOf(String response) {
        if (response == null) return "";
        try {
            return JsonPolicy.strictStringOrEmpty(new JSONObject(response).opt("error"));
        } catch (JSONException error) {
            return "";
        }
    }

    /** runtime-options.json 原文，就是 `msime_client_dictionary` 要的 HostOptions；首次设置之前为空串。 */
    static String hostOptions(Context context) {
        return HostOptionsPolicy.readRuntimeOptions(context.getFilesDir());
    }
}
