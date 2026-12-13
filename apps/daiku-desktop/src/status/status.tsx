import {
  Circle,
  CircleCheck,
  CircleDashed,
  CircleSlash,
  Contrast,
  type LucideIcon,
} from "lucide-react";

// The one place a status colour is spelled (ADR-0014). Colour sits on icons and header
// labels, never on row or card body text. Amber (`--attention`) is also named only in
// StatusBar.tsx and ListRail.tsx: it means "ready for you".

export type StatusKind = "inBuild" | "ready" | "draft" | "done";

/** The status mark of each kind (design.md, Screens/Build). */
export const STATUS_ICON: Record<StatusKind, LucideIcon> = {
  inBuild: Contrast,
  ready: Circle,
  draft: CircleDashed,
  done: CircleCheck,
};

/** The icon names core sends (`icon` on a row or a strip step), as lucide icons. No
 *  prototype, so a name like `constructor` is unknown. */
const ICON_BY_NAME: Record<string, LucideIcon | undefined> = Object.assign(Object.create(null), {
  half: Contrast,
  open: Circle,
  dashed: CircleDashed,
  check: CircleCheck,
  slashed: CircleSlash,
});

/** The lucide icon for a core icon name; an unknown name reads as `dashed`. */
export function iconFor(name: string): LucideIcon {
  return ICON_BY_NAME[name] ?? CircleDashed;
}

/** A core kind as a `StatusKind`; an unknown one reads as `draft`. */
export function kindOf(kind: string): StatusKind {
  return Object.hasOwn(STATUS_INK, kind) ? (kind as StatusKind) : "draft";
}

/** Full literal classes, so Tailwind sees them. */
export const STATUS_INK: Record<StatusKind, string> = {
  inBuild: "text-status-in-build",
  ready: "text-status-ready",
  draft: "text-status-draft",
  done: "text-status-done",
};

/** A status icon in its colour. Always beside text, so it is hidden from readers. */
export function StatusIcon({
  kind,
  icon,
  className = "",
}: {
  kind: StatusKind;
  /** A core icon name; without one, the kind's own icon. */
  icon?: string;
  className?: string;
}) {
  const Icon = icon === undefined ? STATUS_ICON[kind] : (ICON_BY_NAME[icon] ?? CircleDashed);
  return <Icon aria-hidden className={`size-3.5 shrink-0 ${STATUS_INK[kind]} ${className}`.trim()} />;
}

/** The neutral mark of the item `daiku next` suggests: text, no status colour. */
export function NextBadge() {
  return (
    <span className="rounded-pill border border-ink-faint px-1.5 text-label text-ink-secondary">
      Next
    </span>
  );
}
