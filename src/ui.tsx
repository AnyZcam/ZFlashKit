// The small parts the pages share: the design's stroke icons, the status
// mark at the start of a row, and the progress bar.
import type { CSSProperties, ReactNode } from "react";

const shapes = {
  camera: (
    <>
      <path d="M3 8h4l2-3h6l2 3h4v11H3z" />
      <circle cx="12" cy="13" r="3.5" />
    </>
  ),
  patch: (
    <>
      <rect x="4" y="4" width="16" height="16" rx="3" />
      <path d="M12 8v8M8 12h8" />
    </>
  ),
  revert: (
    <>
      <path d="M4 5v5h5" />
      <path d="M4.6 10A8 8 0 1 1 6 17.6" />
    </>
  ),
  flash: <path d="M13 2L4 14h7l-1 8 9-12h-7z" />,
  log: (
    <>
      <rect x="3" y="4" width="18" height="16" rx="3" />
      <path d="M7 9l3 3-3 3M13 15h4" />
    </>
  ),
  settings: (
    <>
      <path d="M4 7h10M18 7h2M4 17h2M10 17h10" />
      <circle cx="16" cy="7" r="2" />
      <circle cx="8" cy="17" r="2" />
    </>
  ),
  update: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7.5v8M8.5 12.5l3.5 3.5 3.5-3.5" />
    </>
  ),
  ok: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M8 12.5l3 3 5-6" />
    </>
  ),
  done: (
    <>
      <circle cx="12" cy="12" r="10" />
      <path d="M7.5 12.5l3.2 3.2 5.8-7" />
    </>
  ),
  warn: (
    <>
      <path d="M12 3L2 21h20L12 3z" />
      <path d="M12 10v5" />
      <path d="M12 18v0.5" />
    </>
  ),
  tick: <path d="M5 12.5l4.5 4.5L19 7.5" />,
  copy: (
    <>
      <rect x="9" y="9" width="11" height="11" rx="2" />
      <path d="M5 15V6a2 2 0 0 1 2-2h9" />
    </>
  ),
  bug: (
    <>
      <rect x="8" y="8" width="8" height="12" rx="4" />
      <path d="M9.5 8a2.5 2.5 0 0 1 5 0M4 13h4M16 13h4M5 7l3 3M19 7l-3 3M5 20l3-3M19 20l-3-3" />
    </>
  ),
};

export type IconName = keyof typeof shapes;

interface IconProps {
  name: IconName;
  size?: number;
  /** The stroke color; a class may set it instead. */
  stroke?: string;
  width?: number;
  /** Round line ends, which the design gives most icons. */
  cap?: boolean;
  className?: string;
  style?: CSSProperties;
  children?: ReactNode;
}

/** One of the design's stroke icons, drawn on a 24×24 grid. */
export function Icon({ name, size = 21, stroke = "var(--acc)", width = 1.8, cap = true, className, style, children }: IconProps) {
  return (
    <svg
      aria-hidden="true"
      className={className}
      style={{ flexShrink: 0, ...style }}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke={stroke}
      strokeWidth={width}
      strokeLinecap={cap ? "round" : undefined}
      strokeLinejoin="round"
    >
      {shapes[name]}
      {children}
    </svg>
  );
}

export type StatusKind = "spin" | "ok" | "warn" | "idle";

/** The mark at the start of a row: working, done, needs attention, or waiting. */
export function Status({ kind, warnColor = "var(--warn)" }: { kind: StatusKind; warnColor?: string }) {
  return (
    <span aria-hidden="true" className="status">
      {kind === "spin" && <span className="spinner" />}
      {kind === "ok" && <Icon name="ok" stroke="var(--ok)" width={2} />}
      {kind === "warn" && <Icon name="warn" stroke={warnColor} width={2} cap={false} />}
      {kind === "idle" && <span className="idle-dot" />}
    </span>
  );
}

/** A progress bar. */
export function Bar({ percent, label, style }: { percent: number; label: string; style?: CSSProperties }) {
  return (
    <span
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={percent}
      aria-label={label}
      className="bar"
      style={style}
    >
      <span style={{ width: percent + "%" }} />
    </span>
  );
}
