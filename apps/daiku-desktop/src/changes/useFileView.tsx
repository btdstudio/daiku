import type { ReactNode } from "react";
import { useReadArtifact } from "@/data/hooks";
import { FrontMatter } from "@/viewer/FrontMatter";
import { Markdown } from "@/viewer/Markdown";
import { splitFrontMatter } from "@/viewer/splitFrontMatter";

/** Reads one change file and renders it. The caller shows `error` and `warnings` with its
 *  own query feedback, so their order stays the caller's. */
export function useFileView(root: string | null, name: string, path: string | null) {
  const read = useReadArtifact(root, name, path);
  let body: ReactNode;
  if (read.data !== undefined) {
    const { front, body: md } = splitFrontMatter(read.data);
    body = (
      <article className="p-4">
        {front !== null && <FrontMatter text={front} />}
        <Markdown source={md} />
      </article>
    );
  }
  return {
    body,
    warnings: read.warnings,
    error: read.error,
    isPending: read.isPending,
  };
}
