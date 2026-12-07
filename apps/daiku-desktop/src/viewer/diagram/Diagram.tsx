import { useEffect, useState } from "react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { useSettings } from "@/settings/settings";
import { MAX_DIAGRAMS, MAX_SOURCE, renderDiagram, type Rendered } from "./render";

const PRE =
  "my-3 overflow-x-auto rounded-md bg-surface-raised p-3 text-list text-ink [&>code]:bg-transparent [&>code]:p-0";

function Source({ source }: { source: string }) {
  return (
    <pre className={PRE}>
      <code className="font-mono text-list">{source}</code>
    </pre>
  );
}

function Note({ text, source }: { text: string; source: string }) {
  return (
    <div>
      <p className="my-2 text-list text-ink-muted">{text}</p>
      <Source source={source} />
    </div>
  );
}

/** One mermaid block: its source while waiting, the note and source on failure or over a
 *  bound, otherwise an image that opens larger in a dialog. */
export function Diagram({ source, index }: { source: string; index: number }) {
  const { themeKey } = useSettings();
  const overCount = index >= MAX_DIAGRAMS;
  const overSize = source.length > MAX_SOURCE;
  const [result, setResult] = useState<{ source: string; themeKey: number; r: Rendered } | null>(null);

  useEffect(() => {
    if (overCount || overSize) return;
    let current = true;
    void renderDiagram(source, themeKey).then((r) => {
      if (current) setResult({ source, themeKey, r });
    });
    return () => {
      current = false;
    };
  }, [source, themeKey, overCount, overSize]);

  if (overCount) {
    return <Note text={`Diagram not rendered: this file has more than ${MAX_DIAGRAMS}`} source={source} />;
  }
  if (overSize) {
    return (
      <Note
        text={`Diagram not rendered: over ${MAX_SOURCE.toLocaleString("en-US")} characters`}
        source={source}
      />
    );
  }
  const r = result && result.source === source && result.themeKey === themeKey ? result.r : null;
  if (!r) return <Source source={source} />;
  if (r.kind === "skipped") return <Note text={r.note} source={source} />;
  if (r.kind === "failed") {
    return <Note text={`Diagram couldn't be rendered: ${r.message}`} source={source} />;
  }
  const { url, width, height } = r;
  const label = `Diagram ${index + 1}`;
  return (
    <Dialog>
      <DialogTrigger asChild>
        <button
          type="button"
          aria-label={`${label}, open larger`}
          className="my-3 block max-w-full cursor-zoom-in rounded-md bg-surface-window focus-visible:outline-2 focus-visible:outline-prompt"
        >
          <img src={url} alt="" width={width} height={height} className="h-auto max-w-full" />
        </button>
      </DialogTrigger>
      <DialogContent className="max-h-[94vh] max-w-[96vw]">
        <DialogTitle className="sr-only">{label}</DialogTitle>
        <DialogDescription className="sr-only">Press Escape to close</DialogDescription>
        <img
          src={url}
          alt=""
          style={{
            width: `min(92vw, calc(88vh * ${width} / ${height}))`,
            aspectRatio: `${width} / ${height}`,
          }}
        />
      </DialogContent>
    </Dialog>
  );
}
