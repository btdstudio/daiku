//! Refuses navigation away from the app's own origin (N-0054).
//!
//! A CSP does not govern top-level navigation, so script in the page could send
//! a window to a remote page. This guard allows only `tauri://localhost`,
//! `http(s)://tauri.localhost` and, under `tauri dev`, the dev server.

use tauri::plugin::{Builder, TauriPlugin};
use tauri::{Manager, Runtime, Url};

/// (scheme, host, port) of the app's own origins.
const OWN: [(&str, &str, Option<u16>); 3] = [
    ("tauri", "localhost", None),
    ("http", "tauri.localhost", Some(80)),
    ("https", "tauri.localhost", Some(443)),
];

fn tuple(url: &Url) -> (&str, Option<&str>, Option<u16>) {
    (url.scheme(), url.host_str(), url.port_or_known_default())
}

/// Whether a navigation to `url` may proceed. Compares scheme, host and port,
/// never a string prefix, and refuses userinfo.
pub fn navigation_allowed(url: &Url, dev_url: Option<&Url>) -> bool {
    if !url.username().is_empty() || url.password().is_some() {
        return false;
    }
    let t = tuple(url);
    if OWN.iter().any(|&(s, h, p)| t == (s, Some(h), p)) {
        return true;
    }
    dev_url.is_some_and(|d| tuple(d) == t)
}

/// Scheme and host only, for the log line. Never path, query, fragment or userinfo.
fn refused_label(url: &Url) -> String {
    match url.host_str() {
        Some(host) => match url.port() {
            Some(port) => format!("{}://{host}:{port}", url.scheme()),
            None => format!("{}://{host}", url.scheme()),
        },
        None => format!("{}:", url.scheme()),
    }
}

/// The plugin: its navigation hook runs for every webview the app builds.
pub fn init<R: Runtime>() -> TauriPlugin<R> {
    Builder::new("nav-guard")
        .on_navigation(|webview, url| {
            let dev = if tauri::is_dev() {
                webview.config().build.dev_url.clone()
            } else {
                None
            };
            if navigation_allowed(url, dev.as_ref()) {
                return true;
            }
            eprintln!(
                "daiku-desktop: refused navigation to {}",
                refused_label(url)
            );
            false
        })
        .build()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn u(s: &str) -> Url {
        Url::parse(s).unwrap()
    }

    #[test]
    fn decides_navigation() {
        let dev = u("http://localhost:1420/");
        let allowed: [(&str, Option<&Url>); 5] = [
            ("tauri://localhost/", None),
            ("tauri://localhost/index.html#x", None),
            ("http://tauri.localhost/", None),
            ("https://tauri.localhost/a?b", None),
            ("http://localhost:1420/", Some(&dev)),
        ];
        for (s, d) in allowed {
            assert!(navigation_allowed(&u(s), d), "should allow {s}");
        }
        let refused: [(&str, Option<&Url>); 16] = [
            ("https://example.com/", None),
            ("https://example.com/p?q=1#f", None),
            ("http://localhost:1420/", None),
            ("http://localhost:1421/", Some(&dev)),
            ("tauri://localhost.evil.example/", None),
            ("tauri://evil.localhost/", None),
            ("tauri://user@localhost/", None),
            ("https://u:p@tauri.localhost/", None),
            ("http://tauri.localhost:8080/", None),
            ("about:blank", None),
            ("blob:tauri://localhost/uuid", None),
            ("data:text/html,x", None),
            ("file:///etc/passwd", None),
            ("javascript:alert(1)", None),
            ("https://u@example.com/", Some(&dev)),
            ("http://localhost:1420/", Some(&u("http://other:1420/"))),
        ];
        for (s, d) in refused {
            assert!(!navigation_allowed(&u(s), d), "should refuse {s}");
        }
    }

    #[test]
    fn labels_scheme_and_host_only() {
        assert_eq!(
            refused_label(&u("https://example.com/p?q#f")),
            "https://example.com"
        );
        assert_eq!(
            refused_label(&u("https://u:p@example.com:8443/p?q#f")),
            "https://example.com:8443"
        );
        assert_eq!(refused_label(&u("data:text/html,x")), "data:");
        assert_eq!(refused_label(&u("javascript:alert(1)")), "javascript:");
    }
}
