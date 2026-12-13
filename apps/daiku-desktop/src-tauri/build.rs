use std::env;
use std::path::PathBuf;
use std::process::Command;

/// `GOOS`/`GOARCH` and the file suffix for a Rust target triple.
fn go_target(triple: &str) -> (&'static str, &'static str, &'static str) {
    let arch = if triple.starts_with("aarch64-") {
        "arm64"
    } else if triple.starts_with("x86_64-") {
        "amd64"
    } else {
        panic!("daiku-desktop build.rs: unsupported target {triple}");
    };
    if triple.ends_with("-apple-darwin") {
        ("darwin", arch, "")
    } else if triple.contains("-linux-") {
        ("linux", arch, "")
    } else if triple.contains("-windows-") {
        ("windows", arch, ".exe")
    } else {
        panic!("daiku-desktop build.rs: unsupported target {triple}");
    }
}

/// True when `v` matches `^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`, the
/// release regex. go splits `-ldflags` on spaces, so nothing else gets through.
fn is_release_version(v: &str) -> bool {
    let Some(rest) = v.strip_prefix('v') else {
        return false;
    };
    let (core, pre) = match rest.split_once('-') {
        Some((c, p)) => (c, Some(p)),
        None => (rest, None),
    };
    let parts: Vec<&str> = core.split('.').collect();
    let digits = |s: &&str| !s.is_empty() && s.bytes().all(|b| b.is_ascii_digit());
    parts.len() == 3
        && parts.iter().all(digits)
        && pre.is_none_or(|p| {
            !p.is_empty() && p.bytes().all(|b| b.is_ascii_alphanumeric() || b == b'.')
        })
}

/// Builds the Go CLI as the app's sidecar (`binaries/daiku-<target>`), the file
/// Tauri's `externalBin` expects.
fn build_sidecar() {
    let manifest = PathBuf::from(env::var("CARGO_MANIFEST_DIR").unwrap());
    let root = manifest.join("../../..").canonicalize().unwrap();
    let triple = env::var("TARGET").unwrap();
    let (goos, goarch, ext) = go_target(&triple);
    let out = manifest
        .join("binaries")
        .join(format!("daiku-{triple}{ext}"));
    std::fs::create_dir_all(out.parent().unwrap()).unwrap();

    for p in ["go.mod", "go.sum", "apps/daiku", "internal"] {
        println!("cargo:rerun-if-changed={}", root.join(p).display());
    }
    println!("cargo:rustc-env=DAIKU_SIDECAR={}", out.display());

    // Build beside the target and swap it in only when the bytes differ. Tauri
    // watches the sidecar's mtime, so rewriting an identical file would make
    // every cargo run dirty.
    let fresh = out.with_file_name(format!(".new-daiku-{triple}{ext}"));
    // DAIKU_SIDECAR_VERSION stamps the sidecar's version; unset leaves the dev one.
    println!("cargo:rerun-if-env-changed=DAIKU_SIDECAR_VERSION");
    let mut args: Vec<String> = ["build", "-trimpath", "-buildvcs=false"]
        .map(String::from)
        .to_vec();
    if let Ok(v) = env::var("DAIKU_SIDECAR_VERSION") {
        if !is_release_version(&v) {
            panic!(
                "daiku-desktop build.rs: DAIKU_SIDECAR_VERSION={v:?} is not a release version like v1.2.3 or v1.2.3-rc.1"
            );
        }
        args.push("-ldflags".into());
        args.push(format!(
            "-X github.com/btdstudio/daiku/internal/core/version.Version={v}"
        ));
    }
    args.extend(["-o", fresh.to_str().unwrap(), "./apps/daiku"].map(String::from));
    let shown = format!("go {}", args.join(" "));
    let result = Command::new("go")
        .args(args)
        .current_dir(&root)
        .env("GOWORK", "off")
        .env("CGO_ENABLED", "0")
        .env("GOOS", goos)
        .env("GOARCH", goarch)
        .output();
    match result {
        Ok(o) if o.status.success() => {
            let same = std::fs::read(&out).ok() == std::fs::read(&fresh).ok();
            if same {
                std::fs::remove_file(&fresh).unwrap();
            } else {
                std::fs::rename(&fresh, &out).unwrap();
            }
        }
        Ok(o) => panic!(
            "daiku-desktop build.rs: `{shown}` failed in {} ({}):\n{}",
            root.display(),
            o.status,
            String::from_utf8_lossy(&o.stderr)
        ),
        Err(e) => panic!(
            "daiku-desktop build.rs: could not run `go` ({e}); the app builds its sidecar with `{shown}` in {}",
            root.display()
        ),
    }
}

fn main() {
    build_sidecar();
    tauri_build::build()
}
