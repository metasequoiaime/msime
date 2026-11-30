//! Extension methods for the account, community and cloud.
//!
//! The settings pages of this domain need no extension method: the account page, the community galleries, the blocked authors and the reply library use the built-in rows `account`, `account_name`, `client_agent`, `community` and `community_resource_library`, and a Google sign-in started as an `account` job is cancelled by the table's `Cancel::AccountGoogleLogin`, which copies `directory`, `session_store`, `legacy_directory` and `client_agent` so the cancel reaches the session the sign-in runs on. What the domain adds to the dispatcher is the other direction: outside Windows the Google sign-in asks the caller to open the browser with `host_call("open_url")` (`ffi::account::open_browser`), tested here.

/// Register this domain's extension methods.
pub(crate) fn register_all() {}

#[cfg(all(test, not(windows)))]
mod tests {
    use super::super::super::events::events;
    use super::super::super::tests::serial;
    use crate::dispatch::call;
    use crate::ffi::account::open_browser;
    use msime_client_services::account::AccountError;
    use serde_json::{json, Value};
    use std::thread;
    use std::time::{Duration, Instant};

    const URL: &str = "https://accounts.google.com/o/oauth2/v2/auth?state=s&redirect_uri=http%3A%2F%2F127.0.0.1%3A41234%2F";

    fn call_json(method: &str, params: Value) -> Value {
        serde_json::from_str(&call(method, params.to_string().as_bytes()))
            .expect("envelope is JSON")
    }

    fn serve(ops: &[&str]) {
        assert_eq!(call_json("host.serve", json!({ "ops": ops }))["ok"], true);
    }

    fn unserve(ops: &[&str]) {
        assert_eq!(call_json("host.unserve", json!({ "ops": ops }))["ok"], true);
    }

    /// The first `host.call` event after `after`, waiting up to five seconds.
    fn next_host_call(after: u64) -> Value {
        let deadline = Instant::now() + Duration::from_secs(5);
        let mut cursor = after;
        loop {
            let polled = call_json(
                "events.poll",
                json!({"after": cursor, "max": 256, "wait_ms": 200}),
            );
            assert_eq!(polled["ok"], true, "{polled}");
            let value = &polled["value"];
            if let Some(event) = value["events"]
                .as_array()
                .expect("events")
                .iter()
                .find(|event| event["type"] == "host.call")
            {
                return event["data"].clone();
            }
            cursor = value["next"].as_u64().expect("next");
            assert!(Instant::now() < deadline, "no host.call arrived");
        }
    }

    #[test]
    fn a_google_sign_in_asks_the_settings_app_that_serves_open_url_to_open_the_browser() {
        let _serial = serial();
        serve(&["open_url"]);
        let after = events().head();
        let opening = thread::spawn(|| open_browser(URL));
        let data = next_host_call(after);
        assert_eq!(data["op"], "open_url");
        assert_eq!(data["data"], json!({ "url": URL }));
        let reply = call_json("host.reply", json!({"call": data["call"], "result": null}));
        assert_eq!(reply["ok"], true, "{reply}");
        assert!(opening.join().expect("open_browser returns").is_ok());
        unserve(&["open_url"]);
    }

    #[test]
    fn a_browser_the_settings_app_could_not_open_fails_the_sign_in_as_unavailable() {
        let _serial = serial();
        serve(&["open_url"]);
        let after = events().head();
        let opening = thread::spawn(|| open_browser(URL));
        let data = next_host_call(after);
        call_json(
            "host.reply",
            json!({"call": data["call"], "error": "open_url_failed"}),
        );
        assert!(matches!(
            opening.join().expect("open_browser returns"),
            Err(AccountError::Unavailable)
        ));
        unserve(&["open_url"]);
    }

    #[test]
    fn without_a_settings_app_serving_open_url_the_sign_in_is_unavailable_at_once() {
        let _serial = serial();
        unserve(&["open_url"]);
        let after = events().head();
        let started = Instant::now();
        assert!(matches!(open_browser(URL), Err(AccountError::Unavailable)));
        assert!(started.elapsed() < Duration::from_secs(1));
        let polled = call_json(
            "events.poll",
            json!({"after": after, "max": 256, "wait_ms": 0}),
        );
        assert!(
            polled["value"]["events"]
                .as_array()
                .expect("events")
                .iter()
                .all(|event| event["type"] != "host.call"),
            "{polled}"
        );
    }
}
