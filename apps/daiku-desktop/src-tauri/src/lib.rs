mod commands;
mod envelope;
mod fonts;
mod nav_guard;
mod settings;
mod sidecar;
mod terminal;
#[cfg(test)]
mod test_support;
mod text;
mod view_state;
mod watch;

use std::sync::Arc;

use tauri::{LogicalSize, Manager, RunEvent, WindowEvent};

use terminal::SessionRegistry;
use view_state::{Size, ViewStateStore};
use watch::{AppEventSink, WatchRegistry};

pub fn run() {
    let builder = tauri::Builder::default()
        .plugin(tauri_plugin_clipboard_manager::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(nav_guard::init())
        .setup(|app| {
            #[cfg(not(feature = "measure"))]
            let store = {
                let dir = app.path().app_config_dir()?;
                ViewStateStore::load(&dir)
            };
            #[cfg(feature = "measure")]
            let store = ViewStateStore::isolated();

            let saved = store.current().window;
            app.manage(store);
            #[cfg(not(feature = "measure"))]
            settings::start_for(app.handle());
            let sidecar = sidecar::Sidecar::resolve();
            app.manage(sidecar.clone());
            app.manage(SessionRegistry::default());
            app.manage(WatchRegistry::new(
                Arc::new(AppEventSink::new(app.handle().clone())),
                sidecar,
            ));
            if let Some(window) = app.get_webview_window("main") {
                if let Some(size) = saved {
                    let _ = window.set_size(LogicalSize::new(size.width, size.height));
                }
                window.show()?;
            }
            #[cfg(feature = "measure")]
            if commands::stay_mode() {
                // A line on stdin toggles the page's frame-time probe.
                let handle = app.handle().clone();
                std::thread::spawn(move || {
                    use std::io::BufRead;
                    use tauri::Emitter;
                    for line in std::io::stdin().lock().lines() {
                        if line.is_err() {
                            break;
                        }
                        let _ = handle.emit_to("main", "measure-probe", ());
                    }
                });
            }
            Ok(())
        })
        .on_window_event(|window, event| {
            let Some(store) = window.try_state::<ViewStateStore>() else {
                return;
            };
            match event {
                WindowEvent::Resized(physical) => {
                    let logical = physical.to_logical::<f64>(window.scale_factor().unwrap_or(1.0));
                    store.set_window(Size {
                        width: logical.width,
                        height: logical.height,
                    });
                }
                WindowEvent::CloseRequested { api, .. } => {
                    // The shells outlive the window: closing hides it, and
                    // Cmd+Q (or a Dock Quit) ends the app and them. The measure
                    // runs exit by closing, so there it stays a real close.
                    #[cfg(not(feature = "measure"))]
                    if window.label() == "main" {
                        api.prevent_close();
                        let _ = window.hide();
                        store.flush();
                        if let Some(sessions) = window.try_state::<SessionRegistry>() {
                            sessions.hide_all();
                        }
                        return;
                    }
                    #[cfg(feature = "measure")]
                    let _ = api;
                    store.flush();
                }
                WindowEvent::Destroyed => store.flush(),
                _ => {}
            }
        });

    #[cfg(not(feature = "measure"))]
    let builder = builder.invoke_handler(tauri::generate_handler![
        commands::status,
        commands::tickets_list,
        commands::next,
        commands::view,
        commands::artifacts,
        commands::read_text,
        commands::idea_list,
        commands::adr_list,
        commands::read_artifact,
        commands::read_ticket,
        commands::measure_root,
        commands::view_state_load,
        commands::view_state_save,
        settings::settings_load,
        fonts::font_faces,
        fonts::font_face,
        commands::probe_workspace,
        watch::sync_watchers,
        terminal::term_start,
        terminal::term_write,
        terminal::term_write_bytes,
        terminal::term_resize,
        terminal::term_ack,
        terminal::term_set_hidden,
        terminal::sync_sessions
    ]);
    #[cfg(feature = "measure")]
    let builder = builder.invoke_handler(tauri::generate_handler![
        commands::status,
        commands::tickets_list,
        commands::next,
        commands::view,
        commands::artifacts,
        commands::read_text,
        commands::idea_list,
        commands::adr_list,
        commands::read_artifact,
        commands::read_ticket,
        commands::measure_root,
        commands::measure_ready,
        commands::measure_shown,
        commands::measure_failed,
        commands::measure_report,
        commands::view_state_load,
        commands::view_state_save,
        settings::settings_load,
        fonts::font_faces,
        fonts::font_face,
        commands::probe_workspace,
        watch::sync_watchers,
        terminal::term_start,
        terminal::term_write,
        terminal::term_write_bytes,
        terminal::term_resize,
        terminal::term_ack,
        terminal::term_set_hidden,
        terminal::sync_sessions
    ]);

    builder
        .build(tauri::generate_context!())
        .expect("error while building daiku-desktop")
        .run(|app, event| match event {
            // A Dock click on a hidden window brings it back. The sessions stay
            // hidden until the page shows its terminal again.
            #[cfg(target_os = "macos")]
            RunEvent::Reopen { .. } => {
                if let Some(window) = app.get_webview_window("main") {
                    let _ = window.show();
                    let _ = window.unminimize();
                    let _ = window.set_focus();
                }
            }
            RunEvent::Exit => {
                if let Some(sessions) = app.try_state::<SessionRegistry>() {
                    sessions.end_all();
                }
                if let Some(watchers) = app.try_state::<WatchRegistry>() {
                    watchers.stop_all();
                }
            }
            _ => {
                let _ = app;
            }
        });
}

#[cfg(test)]
mod tests {
    /// The opener may open `https://*` URLs and nothing else (AC11, N1).
    #[test]
    fn capability_scopes_the_opener_to_https() {
        let text = include_str!("../capabilities/default.json");
        let cap: serde_json::Value = serde_json::from_str(text).unwrap();
        let perms = cap["permissions"].as_array().unwrap();
        let opener: Vec<_> = perms
            .iter()
            .filter(|p| {
                p.as_str()
                    .unwrap_or_else(|| p["identifier"].as_str().unwrap())
                    .starts_with("opener:")
            })
            .collect();
        assert_eq!(
            opener,
            vec![&serde_json::json!({
                "identifier": "opener:allow-open-url",
                "allow": [{ "url": "https://*" }]
            })]
        );
    }

    /// The clipboard manager may read and write text and nothing else (R14, AC20).
    #[test]
    fn capability_limits_the_clipboard_to_text() {
        let text = include_str!("../capabilities/default.json");
        let cap: serde_json::Value = serde_json::from_str(text).unwrap();
        let clipboard: Vec<&str> = cap["permissions"]
            .as_array()
            .unwrap()
            .iter()
            .filter_map(|p| p.as_str())
            .filter(|p| p.starts_with("clipboard-manager:"))
            .collect();
        assert_eq!(
            clipboard,
            vec![
                "clipboard-manager:allow-read-text",
                "clipboard-manager:allow-write-text"
            ]
        );
    }

    /// No window sets `backgroundThrottling`. The setting was dropped because it
    /// does nothing on macOS 13, and hidden sessions are paused anyway (R11,
    /// architecture D8).
    #[test]
    fn tauri_conf_sets_no_background_throttling() {
        let text = include_str!("../tauri.conf.json");
        assert!(!text.contains("backgroundThrottling"));
        let conf: serde_json::Value = serde_json::from_str(text).unwrap();
        for w in conf["app"]["windows"].as_array().into_iter().flatten() {
            assert!(w.get("backgroundThrottling").is_none(), "{w}");
        }
    }
}
