import type { ReactNode } from "react";
import { FailureError } from "@/data/envelope";
import { useReadArtifact } from "@/data/hooks";
import { FrontMatter } from "@/viewer/FrontMatter";
import { Markdown } from "@/viewer/Markdown";
import { splitFrontMatter } from "@/viewer/splitFrontMatter";
import { JsonView, NoPreview, TextView, viewerFor } from "./viewers";

/** Reads one change file and renders it by extension. A `NotText` or `TooLarge` failure is
 *  "No preview" in `body`, not `error`, even over an earlier read. The caller shows `error`
 *  and `warnings` with its own query feedback, so their order stays the caller's. */
export function useFileView(root: string | null, name: string, path: string | null) {
  const read = useReadArtifact(root, name, path);
  let body: ReactNode;
  let error = read.error;
  const kind = error instanceof FailureError ? error.failure.error.kind : null;
  if (kind === "NotText" || kind === "TooLarge") {
    const b = (error as FailureError).failure.error.bytes;
    body = <NoPreview path={path ?? ""} bytes={typeof b === "number" ? b : undefined} />;
    error = null;
  } else if (read.data !== undefined) {
    const kindOf = viewerFor(path ?? "");
    if (kindOf === "json") body = <JsonView text={read.data} />;
    else if (kindOf === "text") body = <TextView text={read.data} />;
    else {
      const { front, body: md } = splitFrontMatter(read.data);
      body = (
        <article className="p-4">
          {front !== null && <FrontMatter text={front} />}
          <Markdown source={md} />
        </article>
      );
    }
  }
  return {
    body,
    warnings: read.warnings,
    error,
    isPending: read.isPending,
  };
}
