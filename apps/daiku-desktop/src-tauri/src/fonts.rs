//! User-installed terminal fonts (N-0047, design D15-D16). WKWebView hides fonts in
//! `~/Library/Fonts` from web content, so the app finds the family's files through
//! CoreText and the page registers their bytes with `FontFace`. Only paths CoreText
//! returns for a validated family are read, and the page never sends a path.

// The measure build isolates settings: its commands answer without looking.
#![cfg_attr(feature = "measure", allow(dead_code))]

use std::fs;
use std::path::{Path, PathBuf};

use serde::Serialize;
use serde_json::Value;
use tauri::ipc::Response;

use crate::envelope::shown;
use crate::settings::font_family;

/// The largest font file read.
const FILE_MAX: u64 = 16 * 1024 * 1024;
/// The most bytes read for one family.
const TOTAL_MAX: u64 = 64 * 1024 * 1024;

/// One face of a family: a file and how the page should register it.
#[derive(Debug, Clone, PartialEq)]
pub struct Face {
    pub path: PathBuf,
    /// 400 or 700.
    pub weight: u16,
    /// `normal` or `italic`.
    pub style: &'static str,
}

/// What the page needs to register a face; it asks for the bytes by `index`.
#[derive(Serialize, Debug, PartialEq)]
pub struct FaceInfo {
    pub index: usize,
    pub weight: u16,
    pub style: &'static str,
}

fn font_file(path: &Path) -> bool {
    path.extension()
        .and_then(|e| e.to_str())
        .is_some_and(|e| matches!(e.to_ascii_lowercase().as_str(), "ttf" | "otf" | "ttc"))
}

/// Keeps the first face per (bold, italic) pair. With no upright non-bold face, the
/// first face found stands in as regular. Regular comes first.
fn select(found: Vec<(PathBuf, bool, bool)>) -> Vec<Face> {
    let mut picked: Vec<(PathBuf, bool, bool)> = Vec::new();
    for (path, bold, italic) in found.into_iter().filter(|(p, _, _)| font_file(p)) {
        if !picked.iter().any(|(_, b, i)| *b == bold && *i == italic) {
            picked.push((path, bold, italic));
        }
    }
    if !picked.iter().any(|(_, b, i)| !b && !i) && !picked.is_empty() {
        let (path, _, _) = picked.remove(0);
        picked.insert(0, (path, false, false));
    }
    picked.sort_by_key(|(_, b, i)| (*b, *i));
    picked
        .into_iter()
        .map(|(path, bold, italic)| Face {
            path,
            weight: if bold { 700 } else { 400 },
            style: if italic { "italic" } else { "normal" },
        })
        .collect()
}

/// The faces CoreText has for `family`, at most four. Empty when it has none.
#[cfg(target_os = "macos")]
pub fn faces(family: &str) -> Vec<Face> {
    use std::ffi::c_void;

    use objc2_core_foundation::{
        CFArray, CFDictionary, CFNumber, CFSet, CFString, CFURL, kCFTypeDictionaryKeyCallBacks,
        kCFTypeDictionaryValueCallBacks, kCFTypeSetCallBacks,
    };
    use objc2_core_text::{
        CTFontDescriptor, kCTFontFamilyNameAttribute, kCTFontSymbolicTrait, kCTFontTraitsAttribute,
        kCTFontURLAttribute,
    };

    const ITALIC: i64 = 1 << 0;
    const BOLD: i64 = 1 << 1;

    let name = CFString::from_str(family);
    let key: &CFString = unsafe { kCTFontFamilyNameAttribute };
    let mut keys = [key as *const CFString as *const c_void];
    let mut values = [&*name as *const CFString as *const c_void];
    // SAFETY: one CFString key and value, with the standard CFType callbacks.
    let attrs = unsafe {
        CFDictionary::new(
            None,
            keys.as_mut_ptr(),
            values.as_mut_ptr(),
            1,
            &kCFTypeDictionaryKeyCallBacks,
            &kCFTypeDictionaryValueCallBacks,
        )
    };
    let Some(attrs) = attrs else {
        return Vec::new();
    };
    // SAFETY: `attrs` is a valid attribute dictionary.
    let descriptor = unsafe { CTFontDescriptor::with_attributes(&attrs) };

    // The family is mandatory, so other families don't match loosely.
    let mut set_values = [key as *const CFString as *const c_void];
    let mandatory = unsafe { CFSet::new(None, set_values.as_mut_ptr(), 1, &kCFTypeSetCallBacks) };
    let Some(mandatory) = mandatory else {
        return Vec::new();
    };
    // SAFETY: `mandatory` holds a CFString key.
    let Some(matches) = (unsafe { descriptor.matching_font_descriptors(Some(&mandatory)) }) else {
        return Vec::new();
    };
    let matches: &CFArray = &matches;

    let mut found = Vec::new();
    for i in 0..matches.count() {
        // SAFETY: CoreText returns an array of CTFontDescriptor, and `i` is in range.
        let item = unsafe { matches.value_at_index(i) } as *const CTFontDescriptor;
        let Some(item) = (unsafe { item.as_ref() }) else {
            continue;
        };
        // SAFETY: the keys are CoreText's own attribute names.
        let url = unsafe { item.attribute(kCTFontURLAttribute) };
        let Some(path) = url
            .as_deref()
            .and_then(|u| u.downcast_ref::<CFURL>())
            .and_then(|u| u.to_file_path())
        else {
            continue;
        };
        let traits = unsafe { item.attribute(kCTFontTraitsAttribute) };
        let symbolic = traits
            .as_deref()
            .and_then(|t| t.downcast_ref::<CFDictionary>())
            .and_then(|d| {
                // SAFETY: a traits dictionary maps the symbolic-trait key to a CFNumber.
                let v =
                    unsafe { d.value(kCTFontSymbolicTrait as *const CFString as *const c_void) };
                unsafe { (v as *const CFNumber).as_ref() }.and_then(|n| n.as_i64())
            })
            .unwrap_or(0);
        found.push((path, symbolic & BOLD != 0, symbolic & ITALIC != 0));
    }
    select(found)
}

/// Other systems show installed fonts to the page by name, so there is nothing to load.
#[cfg(not(target_os = "macos"))]
pub fn faces(_family: &str) -> Vec<Face> {
    Vec::new()
}

/// Whether `files` (path and size) are within the caps, or why not.
fn check_caps(files: &[(PathBuf, u64)]) -> Result<(), String> {
    if let Some((path, _)) = files.iter().find(|(_, len)| *len > FILE_MAX) {
        let name = path
            .file_name()
            .map(|n| n.to_string_lossy())
            .unwrap_or_default();
        return Err(format!(
            "{} is over {} MiB",
            shown(&name),
            FILE_MAX / (1024 * 1024)
        ));
    }
    let total: u64 = files.iter().map(|(_, len)| len).sum();
    if total > TOTAL_MAX {
        return Err(format!(
            "its files total over {} MiB",
            TOTAL_MAX / (1024 * 1024)
        ));
    }
    Ok(())
}

/// The refusal for a face whose file turned out over the cap while it was read.
fn too_big(family: &str, path: &Path) -> String {
    let err = check_caps(&[(path.to_path_buf(), FILE_MAX + 1)]).unwrap_err();
    refusal(family, &format!("can't be loaded ({err})"))
}

fn refusal(family: &str, why: &str) -> String {
    format!(
        "Terminal font {} {why}. Using the bundled font.",
        shown(family)
    )
}

/// The family, checked with the settings rules, and its faces within the caps.
fn resolve(family: &str) -> Result<Vec<Face>, String> {
    let family = font_family(&Value::String(family.to_string()))
        .map_err(|why| refusal(&family.chars().take(80).collect::<String>(), why))?;
    let faces = faces(&family);
    let sizes: Vec<(PathBuf, u64)> = faces
        .iter()
        .filter_map(|f| {
            fs::metadata(&f.path)
                .ok()
                .map(|m| (f.path.clone(), m.len()))
        })
        .collect();
    check_caps(&sizes).map_err(|why| refusal(&family, &format!("can't be loaded ({why})")))?;
    Ok(faces)
}

/// The faces to register for `family`: empty when CoreText has none.
#[tauri::command]
pub async fn font_faces(family: String) -> Result<Vec<FaceInfo>, String> {
    #[cfg(feature = "measure")]
    {
        let _ = family;
        Ok(Vec::new())
    }
    #[cfg(not(feature = "measure"))]
    tauri::async_runtime::spawn_blocking(move || {
        Ok(resolve(&family)?
            .iter()
            .enumerate()
            .map(|(index, f)| FaceInfo {
                index,
                weight: f.weight,
                style: f.style,
            })
            .collect())
    })
    .await
    .map_err(|e| e.to_string())?
}

/// One face's bytes. It looks the family up again and reads only that path.
#[tauri::command]
pub async fn font_face(family: String, index: usize) -> Result<Response, String> {
    #[cfg(feature = "measure")]
    {
        let _ = (family, index);
        Err("fonts are not loaded in the measure build".to_string())
    }
    #[cfg(not(feature = "measure"))]
    tauri::async_runtime::spawn_blocking(move || {
        let faces = resolve(&family)?;
        let face = faces
            .get(index)
            .ok_or_else(|| refusal(&family, "has no such face"))?;
        match crate::settings::read_capped(&face.path, FILE_MAX) {
            Ok(Some(bytes)) => Ok(Response::new(bytes)),
            Ok(None) => Err(too_big(&family, &face.path)),
            Err(_) => Err(refusal(&family, "can't be read")),
        }
    })
    .await
    .map_err(|e| e.to_string())?
}

#[cfg(test)]
mod tests {
    use super::*;

    fn p(s: &str) -> PathBuf {
        PathBuf::from(s)
    }

    #[test]
    fn caps_allow_files_at_the_limits() {
        let each = FILE_MAX;
        let files: Vec<_> = (0..4).map(|i| (p(&format!("/f{i}.ttf")), each)).collect();
        assert!(check_caps(&files).is_ok());
        assert!(check_caps(&[]).is_ok());
    }

    #[test]
    fn caps_refuse_a_big_file_and_a_big_total() {
        let err = check_caps(&[(p("/a/Big.ttf"), FILE_MAX + 1)]).unwrap_err();
        assert!(err.contains("Big.ttf") && err.contains("16 MiB"), "{err}");
        let files: Vec<_> = (0..5)
            .map(|i| (p(&format!("/f{i}.ttf")), FILE_MAX))
            .collect();
        let err = check_caps(&files).unwrap_err();
        assert!(err.contains("64 MiB"), "{err}");
    }

    #[test]
    fn a_face_that_grew_past_the_cap_is_refused_with_the_same_wording() {
        let err = too_big("Big", Path::new("/a/Big.ttf"));
        assert_eq!(
            err,
            "Terminal font Big can't be loaded (Big.ttf is over 16 MiB). Using the bundled font."
        );
    }

    #[test]
    fn a_refused_name_gives_a_warning_naming_it() {
        for bad in ["a;b", "a\"b", "", "x\u{1b}[31m"] {
            let err = resolve(bad).unwrap_err();
            assert!(err.contains("Using the bundled font"), "{err}");
            assert!(!err.contains('\u{1b}'), "{err:?}");
        }
        assert!(resolve("a;b").unwrap_err().contains("a;b"));
    }

    #[test]
    fn selection_keeps_the_first_face_per_style_and_puts_regular_first() {
        let got = select(vec![
            (p("/b.ttf"), true, false),
            (p("/r.ttf"), false, false),
            (p("/r2.ttf"), false, false),
            (p("/i.otf"), false, true),
            (p("/bi.ttc"), true, true),
            (p("/x.woff"), false, false),
        ]);
        let paths: Vec<_> = got.iter().map(|f| f.path.to_str().unwrap()).collect();
        assert_eq!(paths, ["/r.ttf", "/i.otf", "/b.ttf", "/bi.ttc"]);
        assert_eq!(got[0].weight, 400);
        assert_eq!(got[1].style, "italic");
        assert_eq!((got[2].weight, got[2].style), (700, "normal"));
    }

    #[test]
    fn with_no_regular_face_the_first_found_stands_in() {
        let got = select(vec![(p("/b.ttf"), true, false), (p("/i.ttf"), false, true)]);
        assert_eq!(
            got[0],
            Face {
                path: p("/b.ttf"),
                weight: 400,
                style: "normal"
            }
        );
        assert_eq!(got.len(), 2);
        assert!(select(vec![]).is_empty());
        assert!(select(vec![(p("/x.woff2"), false, false)]).is_empty());
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn menlo_resolves_through_coretext() {
        let faces = faces("Menlo");
        assert!(!faces.is_empty());
        let regular = faces
            .iter()
            .find(|f| f.weight == 400 && f.style == "normal");
        let regular = regular.expect("a regular face");
        let ext = regular.path.extension().and_then(|e| e.to_str()).unwrap();
        assert!(matches!(ext, "ttc" | "ttf"), "{:?}", regular.path);
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn an_unknown_family_has_no_faces() {
        assert!(faces("No Such Font Family 12345").is_empty());
    }
}
