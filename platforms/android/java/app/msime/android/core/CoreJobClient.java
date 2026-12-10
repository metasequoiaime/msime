package app.msime.android.core;

import android.content.Context;
import app.msime.android.JsonPolicy;
import java.io.Closeable;
import java.io.IOException;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** Android Core IPC 的任务调用器，负责 job 轮询和进度事件。 */
public final class CoreJobClient implements Closeable {
    public interface Listener {
        void onDelta(String text);

        void onProgress(JSONObject data);
    }

    /** 页面取消把手使用的任务状态，允许在另一个线程发送 job.cancel。 */
    public static final class Call {
        private CoreClient client;
        private long job;
        private boolean cancelled;

        public synchronized void bind(CoreClient value, long id) {
            client = value;
            job = id;
            if (cancelled) cancelLocked();
        }

        public synchronized void cancel() {
            cancelled = true;
            cancelLocked();
        }

        public synchronized boolean cancelled() { return cancelled; }

        private void cancelLocked() {
            if (client == null || job <= 0) return;
            try {
                client.call("job.cancel", "{\"job\":" + job + "}", 5_000L);
            } catch (IOException | RuntimeException ignored) {
                // 任务结果仍会在连接关闭或 Core 取消后回收，页面只保留取消状态。
            }
        }

        private synchronized void clear() {
            client = null;
            job = 0;
        }
    }

    private CoreJobClient() {}

    /** 启动一个 Go 任务，轮询进度直到完成，并返回 job.result 的 envelope。 */
    public static String run(Context context, String method, String params, Call call, Listener listener)
            throws IOException {
        try (CoreClient client = CoreClient.connect(CoreSocketName.forPackage(context.getPackageName()))) {
            String started = client.call("job.start", "{\"method\":" + CoreJson.quote(method)
                + ",\"params\":" + (params == null ? "null" : params) + "}");
            long job = jobId(started);
            if (job <= 0) throw new IOException("core ipc: job.start returned no job");
            if (call != null) call.bind(client, job);
            try {
                long after = 0;
                while (true) {
                    String poll = client.call("events.poll", "{\"after\":" + after
                        + ",\"max\":64,\"wait_ms\":1000}", 5_000L);
                    JSONObject value = envelopeValue(poll);
                    after = value.optLong("next", after);
                    JSONArray events = value.optJSONArray("events");
                    boolean done = false;
                    if (events != null) {
                        for (int index = 0; index < events.length(); index++) {
                            JSONObject event = events.optJSONObject(index);
                            if (event == null || event.optLong("job", 0) != job) continue;
                            String type = event.optString("type", "");
                            JSONObject data = event.optJSONObject("data");
                            if ("job.delta".equals(type) && listener != null && data != null)
                                listener.onDelta(JsonPolicy.strictStringOrEmpty(data.opt("text")));
                            else if ("job.progress".equals(type) && listener != null && data != null)
                                listener.onProgress(data);
                            else if ("job.done".equals(type)) done = true;
                        }
                    }
                    String result = client.call("job.result", "{\"job\":" + job + "}", 5_000L);
                    if (!isPending(result)) return resultValue(result);
                }
            } finally {
                if (call != null) call.clear();
            }
        } catch (JSONException error) {
            throw new IOException("core ipc: invalid job response", error);
        }
    }

    private static long jobId(String envelope) throws JSONException {
        JSONObject value = envelopeValue(envelope);
        return value.optLong("job", 0);
    }

    private static JSONObject envelopeValue(String envelope) throws JSONException {
        JSONObject root = new JSONObject(envelope);
        if (!JsonPolicy.strictTrue(root.opt("ok")))
            throw new JSONException(root.optString("error", "core job failed"));
        JSONObject value = root.optJSONObject("value");
        if (value == null) throw new JSONException("core job value is not an object");
        return value;
    }

    private static boolean isPending(String envelope) {
        try {
            JSONObject root = new JSONObject(envelope);
            return "dispatch_job_pending".equals(root.optString("error"));
        } catch (JSONException error) {
            return false;
        }
    }

    private static String resultValue(String envelope) throws IOException {
        try {
            JSONObject root = new JSONObject(envelope);
            JSONObject value = root.optJSONObject("value");
            if (value == null) throw new JSONException("core job result is not an object");
            return value.toString();
        } catch (JSONException error) {
            throw new IOException("core ipc: invalid job result", error);
        }
    }

    @Override public void close() {}
}
