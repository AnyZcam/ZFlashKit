// The line drawings of setup, as the design draws them. They keep their
// left-to-right layout in every language.
import type { ReactNode } from "react";

function Figure({ label, viewBox, maxWidth, children }: { label: string; viewBox: string; maxWidth: number; children: ReactNode }) {
  return (
    <svg
      role="img"
      aria-label={label}
      className="illus"
      viewBox={viewBox}
      fill="none"
      stroke="var(--ink)"
      strokeWidth={2}
      strokeLinejoin="round"
      strokeLinecap="round"
      style={{ maxWidth }}
    >
      {children}
    </svg>
  );
}

/** The back of the camera: the viewfinder hump, the power switch, the body, the screen and its buttons. */
function CameraBack({ power, buttons = true }: { power?: ReactNode; buttons?: boolean }) {
  return (
    <>
      <rect x="70" y="0" width="60" height="18" rx="5" fill="var(--il)" />
      {power ?? <rect x="150" y="4" width="34" height="10" rx="4" fill="var(--il)" />}
      <rect x="0" y="14" width="200" height="112" rx="14" fill="var(--il)" />
      <rect x="22" y="34" width="112" height="76" rx="4" fill="var(--il2)" />
      <circle cx="166" cy="78" r="15" />
      <circle cx="152" cy="40" r="6" />
      {buttons && (
        <>
          <circle cx="176" cy="40" r="6" />
          <circle cx="152" cy="112" r="5" />
          <circle cx="176" cy="112" r="5" />
          <circle cx="12" cy="26" r="4" />
        </>
      )}
    </>
  );
}

interface CardReaderProps {
  label: string;
  /** An SD card rather than a CFexpress Type B. */
  sd: boolean;
  /** No card yet: the card slides in, again and again. */
  waiting: boolean;
  /** The card is out of the reader. */
  out: boolean;
  /** The card is unmounted and still in the reader: it slides out. */
  ejecting: boolean;
}

/** Step 2: a card reader on a cable to the computer, and the card. */
export function CardReaderFigure({ label, sd, waiting, out, ejecting }: CardReaderProps) {
  const busy = !out && !ejecting;
  const led = busy ? "var(--led)" : "var(--ctlbd)";
  const animation = waiting ? "mCard 2400ms ease-in-out infinite" : ejecting ? "mCardOut 2400ms ease-in-out infinite" : "none";
  return (
    <Figure label={label} viewBox="0 0 400 176" maxWidth={330}>
      <g style={{ animation, transform: out ? "translateX(4px)" : "translateX(40px)" }}>
        {sd ? (
          <g transform="translate(0,100)">
            <path d="M0 0H34L44 10V30H0Z" fill="var(--il)" />
            <path d="M7 10h16M7 17h10" />
          </g>
        ) : (
          <g transform="translate(0,99)">
            <rect x="0" y="0" width="42" height="32" rx="3" fill="var(--il)" />
            <path d="M7 10h18M7 17h11" />
          </g>
        )}
      </g>
      {waiting && <path d="M12 82h30M34 75l8 7-8 7" stroke="var(--acc)" strokeWidth={2.5} />}
      {ejecting && <path d="M42 82H12M20 75l-8 7 8 7" stroke="var(--acc)" strokeWidth={2.5} />}
      <rect x="70" y="92" width="52" height="46" rx="7" fill="var(--il)" />
      <rect x="67" y="97" width="6" height="36" rx="3" fill="var(--bd2)" strokeWidth={1.5} />
      {busy && (
        <>
          <circle cx="109" cy="104" r="11" fill={led} opacity={0.2} stroke="none" style={{ animation: "mGlow 900ms ease-in-out infinite" }} />
          <circle cx="109" cy="104" r="6.5" fill={led} opacity={0.3} stroke="none" />
        </>
      )}
      <circle cx="109" cy="104" r="3.5" fill={led} stroke="none" style={{ animation: busy ? "mPulse 900ms ease-in-out infinite" : "none" }} />
      <path d="M122 122C148 122 148 141 177 141" />
      <g transform="translate(170,26)">
        <rect x="20" y="0" width="150" height="98" rx="7" fill="var(--il)" />
        <path d="M0 122H190L176 106H14Z" fill="var(--il)" />
        <path d="M80 114h30" strokeWidth={1.5} />
      </g>
    </Figure>
  );
}

/** Step 3: the card going into its slot behind the card door: slot 2 for an SD card. */
export function SlotFigure({ label, sd }: { label: string; sd: boolean }) {
  return (
    <Figure label={label} viewBox="0 0 360 190" maxWidth={320}>
      <g transform="translate(14,40) scale(0.86)">
        <CameraBack />
        <path d="M200 44L222 36V124L200 116" fill="var(--il)" />
      </g>
      <path d="M206 108H216" stroke="var(--grey)" strokeWidth={1.5} strokeDasharray="3 4" />
      <g transform="translate(218,26)">
        <rect x="0" y="0" width="134" height="140" rx="10" fill="var(--il)" stroke="var(--ctlbd)" strokeWidth={1.5} />
        <text x="16" y="24" fill="var(--ink)" stroke="none" fontSize={12} fontWeight={600}>
          1
        </text>
        <rect x="16" y="32" width="42" height="13" rx="3" stroke={sd ? "var(--grey)" : "var(--acc)"} strokeWidth={2.5} />
        <text x="16" y="88" fill="var(--ink)" stroke="none" fontSize={12} fontWeight={600}>
          2
        </text>
        <rect x="16" y="96" width="42" height="13" rx="3" stroke={sd ? "var(--acc)" : "var(--grey)"} strokeWidth={2.5} />
        <g transform={sd ? "translate(0,64)" : "translate(0,0)"} stroke="var(--acc)">
          <path d="M92 38H66M76 30l-10 8 10 8" strokeWidth={2.5} />
          <rect x="98" y="22" width="24" height="32" rx="3" fill="var(--tint)" />
        </g>
      </g>
    </Figure>
  );
}

/** Step 3: a full battery going into the bottom of the camera. */
export function BatteryFigure({ label, full }: { label: string; full: string }) {
  return (
    <Figure label={label} viewBox="0 0 360 190" maxWidth={320}>
      <g transform="translate(74,6) scale(0.86)">
        <CameraBack />
      </g>
      <path d="M219 132V120M212 126l7-7 7 7" stroke="var(--acc)" strokeWidth={2.5} />
      <rect x="213" y="137" width="12" height="5" rx="1.5" fill="var(--il)" />
      <rect x="204" y="142" width="30" height="42" rx="4" fill="var(--il)" />
      <rect x="209" y="147" width="20" height="8" rx="1.5" fill="var(--ok)" stroke="none" />
      <rect x="209" y="159" width="20" height="8" rx="1.5" fill="var(--ok)" stroke="none" />
      <rect x="209" y="171" width="20" height="8" rx="1.5" fill="var(--ok)" stroke="none" />
      <text x="244" y="168" fill="var(--ok)" stroke="none" fontSize={13} fontWeight={600}>
        {full}
      </text>
    </Figure>
  );
}

/** A callout: a letter in a disc at the end of a leader line. */
function Callout({ line, cx, cy, letter }: { line: string; cx: number; cy: number; letter: string }) {
  return (
    <>
      <path d={line} stroke="var(--acc)" strokeWidth={1.5} />
      <circle cx={cx} cy={cy} r="11" fill="var(--acc)" stroke="none" />
      <text x={cx} y={cy + 4.5} textAnchor="middle" fill="#FFF" stroke="none" fontSize={13} fontWeight={700}>
        {letter}
      </text>
    </>
  );
}

/** Step 4: three fingers hold buttons A, B and C, a fourth switches the camera on, and the lamp blinks three times. */
export function ChordFigure({ label, lamp }: { label: string; lamp: string }) {
  const loop = "5200ms ease-in-out infinite";
  return (
    <Figure label={label} viewBox="0 0 360 214" maxWidth={400}>
      <g transform="translate(80,52)">
        <CameraBack
          buttons={false}
          power={
            <rect x="150" y="4" width="34" height="10" rx="4" fill="var(--tint)" stroke="var(--acc)" strokeWidth={2.5} style={{ animation: `mOn ${loop}` }} />
          }
        />
        <circle cx="152" cy="112" r="5" />
        <circle cx="176" cy="112" r="6" fill="var(--acc)" stroke="var(--acc)" />
        <circle cx="12" cy="26" r="5" fill="var(--acc)" stroke="var(--acc)" />
        <circle cx="176" cy="40" r="6" fill="var(--acc)" stroke="var(--acc)" />
        <circle cx="128" cy="118" r="4" fill="var(--il2)" strokeWidth={1.5} />
        <circle cx="128" cy="118" r="10" fill="var(--ok)" fillOpacity={0.25} stroke="none" style={{ animation: "mLamp3 5200ms linear infinite" }} />
        <circle cx="128" cy="118" r="4.5" fill="var(--ok)" stroke="none" style={{ animation: "mLamp3 5200ms linear infinite" }} />
      </g>
      <Callout line="M262 170L296 186" cx={306} cy={192} letter="A" />
      <Callout line="M88 84L70 100" cx={62} cy={108} letter="B" />
      <Callout line="M262 86L296 70" cx={306} cy={64} letter="C" />
      <text x="277" y="54" textAnchor="middle" fill="var(--acc)" stroke="none" fontSize={12} fontWeight={700}>
        ON
      </text>
      <path d="M206 177L194 196" stroke="var(--grey)" strokeWidth={1.5} />
      <text x="190" y="208" textAnchor="end" fill="var(--ink)" stroke="none" fontSize={12} fontWeight={600}>
        {lamp}
      </text>
      <g style={{ animation: `mF1 ${loop}` }}>
        <path d="M34 68H84a10 10 0 0 1 0 20H34" fill="var(--il)" />
        <path d="M82 71.5a7 6.5 0 0 1 0 13" strokeWidth={1.5} />
      </g>
      <g style={{ animation: `mF2 ${loop}` }}>
        <path d="M314 82H264a10 10 0 0 0 0 20H314" fill="var(--il)" />
        <path d="M266 85.5a7 6.5 0 0 0 0 13" strokeWidth={1.5} />
      </g>
      <g style={{ animation: `mF3 ${loop}` }}>
        <path d="M314 154H264a10 10 0 0 0 0 20H314" fill="var(--il)" />
        <path d="M266 157.5a7 6.5 0 0 0 0 13" strokeWidth={1.5} />
      </g>
      <g style={{ animation: `mF4 ${loop}` }}>
        <rect x="237" y="-14" width="20" height="74" rx="10" fill="var(--il)" />
        <path d="M240.5 48a6.5 7 0 0 0 13 0" strokeWidth={1.5} />
      </g>
    </Figure>
  );
}

/** Step 5: the status lamp beside the screen blinks three times, then pauses. */
export function LampFigure({ label, lamp }: { label: string; lamp: string }) {
  const blink = "mBlink 2400ms steps(1, end) infinite";
  return (
    <Figure label={label} viewBox="0 0 360 190" maxWidth={400}>
      <g transform="translate(80,36)">
        <CameraBack />
        <circle cx="128" cy="118" r="10" stroke="var(--ok)" strokeWidth={1.5} style={{ animation: blink }} />
        <circle cx="128" cy="118" r="4.5" fill="var(--ok)" stroke="none" style={{ animation: blink }} />
      </g>
      <path d="M206 161L194 180" stroke="var(--grey)" strokeWidth={1.5} />
      <text x="190" y="188" textAnchor="end" fill="var(--ink)" stroke="none" fontSize={12} fontWeight={600}>
        {lamp}
      </text>
    </Figure>
  );
}

/** Step 6: the camera on a USB cable to the computer; the cable is dashed until the camera is found. */
export function UsbFigure({ label, found }: { label: string; found: boolean }) {
  const color = found ? "var(--ok)" : "var(--acc)";
  return (
    <Figure label={label} viewBox="0 0 360 170" maxWidth={400}>
      <g transform="translate(18,36) scale(0.8)">
        <CameraBack />
      </g>
      <rect x="178" y="104" width="10" height="8" rx="2" fill={color} stroke={color} />
      <path
        d="M188 108C212 108 208 92 232 92"
        stroke={color}
        strokeWidth={2.5}
        strokeDasharray={found ? "none" : "6 6"}
        style={{ animation: found ? "none" : "mDash 700ms linear infinite" }}
      />
      <g transform="translate(226,36)">
        <rect x="14" y="0" width="100" height="68" rx="6" fill="var(--il)" />
        <path d="M0 86H128L118 74H10Z" fill="var(--il)" />
      </g>
    </Figure>
  );
}
