/** A change's files for one entry, with the shown one marked. A long list scrolls in a
 *  bounded height; a short one is unbounded. */
export function FileList({
  files,
  file,
  onPick,
}: {
  files: string[];
  file: string | null;
  onPick: (path: string) => void;
}) {
  return (
    <ul
      aria-label="Files"
      className={`flex flex-col px-3 pt-2${files.length > 8 ? " max-h-48 overflow-y-auto" : ""}`}
    >
      {files.map((f) => (
        <li key={f}>
          <button
            type="button"
            onClick={() => onPick(f)}
            aria-current={f === file ? "true" : undefined}
            className={`w-full rounded-md px-2 py-1 text-left font-mono text-list outline-none focus-visible:ring-2 focus-visible:ring-ring ${
              f === file
                ? "bg-surface-selected text-ink"
                : "text-ink-secondary hover:bg-surface-raised"
            }`}
          >
            {f}
          </button>
        </li>
      ))}
    </ul>
  );
}
