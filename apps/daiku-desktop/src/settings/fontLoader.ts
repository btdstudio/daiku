import { invoke } from "@tauri-apps/api/core";
import { fontInstalled } from "./fontInstalled";

/** One face the app crate found for a family (`font_faces`). */
interface FaceInfo {
  index: number;
  weight: number;
  style: string;
}

interface FaceLike {
  load(): Promise<unknown>;
}

interface FontSetLike {
  add(face: never): unknown;
  delete(face: never): unknown;
}

/** The browser and IPC pieces, injectable for tests. */
export interface LoaderDeps {
  invoke(cmd: string, args: Record<string, unknown>): Promise<unknown>;
  newFace(family: string, bytes: ArrayBuffer, weight: string, style: string): FaceLike;
  fonts: FontSetLike;
  fontInstalled(family: string): boolean;
}

const realDeps = (): LoaderDeps => ({
  invoke: (cmd, args) => invoke(cmd, args),
  newFace: (family, bytes, weight, style) => new FontFace(family, bytes, { weight, style }),
  fonts: document.fonts as unknown as FontSetLike,
  fontInstalled: (f) => fontInstalled(f),
});

/** The faces this module has added, and the family they are for. */
let added: FaceLike[] = [];
let addedFor: string | null = null;

function removeAdded(fonts: FontSetLike) {
  for (const face of added) fonts.delete(face as never);
  added = [];
  addedFor = null;
}

/** Removes the faces registered for the last family, if any. */
export function unregisterFonts(fonts: FontSetLike = realDeps().fonts) {
  removeAdded(fonts);
}

const notFound = (family: string) => `Terminal font not found: ${family}. Using the bundled font.`;

/**
 * Makes `family` usable by the page (N-0047 D17). WKWebView hides fonts in `~/Library/Fonts`
 * from web content, so a font the page can't see is found by the app crate (CoreText), and
 * its bytes are registered with `FontFace`. Returns a warning when that fails, else null.
 * Faces registered for an earlier family are removed first.
 */
export function registerFont(
  family: string,
  deps: LoaderDeps = realDeps(),
): Promise<string | null> {
  // One at a time, in call order: overlapping calls would share `added` and `addedFor`.
  const run = queue.then(() => doRegister(family, deps));
  queue = run.then(
    () => {},
    () => {},
  );
  return run;
}

let queue: Promise<void> = Promise.resolve();

async function doRegister(family: string, deps: LoaderDeps): Promise<string | null> {
  if (addedFor === family && added.length > 0) return null;
  removeAdded(deps.fonts);
  // A system font the page can already see needs no loading.
  if (deps.fontInstalled(family)) return null;
  try {
    const infos = (await deps.invoke("font_faces", { family })) as FaceInfo[];
    if (infos.length === 0) return notFound(family);
    for (const info of infos) {
      const bytes = (await deps.invoke("font_face", { family, index: info.index })) as ArrayBuffer;
      const face = deps.newFace(family, bytes, String(info.weight), info.style);
      await face.load();
      deps.fonts.add(face as never);
      added.push(face);
    }
    addedFor = family;
    if (!deps.fontInstalled(family)) {
      removeAdded(deps.fonts);
      return notFound(family);
    }
    return null;
  } catch (e) {
    removeAdded(deps.fonts);
    // The app crate's refusals (caps, names) are already worded for the person.
    return typeof e === "string" ? e : notFound(family);
  }
}
