mod commands;
mod env;
mod envelope;
mod terminal;
mod view_state;
mod watch;

use std::sync::Arc;

use tauri::{LogicalSize, Manager, RunEvent, WindowEvent};

use terminal::SessionRegistry;
use view_state::{Size, ViewStateStore};
use watch::{AppEventSink, WatchRegistry};

pub fn run() {
    let builder = tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_clipboard_manager::init())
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
            app.manage(SessionRegistry::default());
            app.manage(WatchRegistry::new(Arc::new(AppEventSink::new(
                app.handle().clone(),
            ))));
            if let Some(window) = app.get_webview_window("main") {
                if let Some(size) = saved {
                    let _ = window.set_size(LogicalSize::new(size.width, size.height));
                }
                window.show()?;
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
                    store.flush();
                    // The shells outlive the window: closing hides it, and
                    // Cmd+Q (or a dock Quit) is what ends the app and them.
                    #[cfg(not(feature = "measure"))]
                    if window.label() == "main" {
                        api.prevent_close();
                        let _ = window.hide();
                    }
                    #[cfg(feature = "measure")]
                    let _ = api;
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
        commands::artifacts,
        commands::read_text,
        commands::idea_list,
        commands::adr_list,
        commands::read_artifact,
        commands::read_ticket,
        commands::measure_root,
        commands::view_state_load,
        commands::view_state_save,
        commands::probe_workspace,
        watch::sync_watchers,
        terminal::term_start,
        terminal::term_write,
        terminal::term_write_bytes,
        terminal::term_resize,
        terminal::term_ack,
        terminal::term_set_hidden,
        terminal::term_end,
        terminal::sync_sessions
    ]);
    #[cfg(feature = "measure")]
    let builder = builder.invoke_handler(tauri::generate_handler![
        commands::status,
        commands::tickets_list,
        commands::next,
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
        commands::view_state_load,
        commands::view_state_save,
        commands::probe_workspace,
        watch::sync_watchers,
        terminal::term_start,
        terminal::term_write,
        terminal::term_write_bytes,
        terminal::term_resize,
        terminal::term_ack,
        terminal::term_set_hidden,
        terminal::term_end,
        terminal::sync_sessions
    ]);

    builder
        .build(tauri::generate_context!())
        .expect("error while building daiku-desktop")
        .run(|app, event| match event {
            // A dock click on a hidden window brings it back.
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
}
