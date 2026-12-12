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
    let args = [
        "build",
        "-trimpath",
        "-buildvcs=false",
        "-o",
        fresh.to_str().unwrap(),
        "./apps/daiku",
    ];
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
