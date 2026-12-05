import type { ReactNode } from "react";
import { useEffect } from "react";
import { IconPlus } from "./icons";

export function Dot({ kind }: { kind?: "on" | "off" | "starting" }) {
  if (kind === "off") return <i className="dot o" />;
  if (kind === "starting") return <i className="dot h" />;
  return <i className="dot" />;
}

export function statusKind(status: string): "on" | "off" | "starting" {
  if (status === "running") return "on";
  if (status === "starting" || status === "restarting" || status === "created") return "starting";
  return "off";
}

const statusLabel: Record<string, string> = {
  running: "Berjalan",
  starting: "Memulai",
  restarting: "Memulai ulang",
  created: "Siap",
  stopped: "Berhenti",
  exited: "Berhenti",
  paused: "Jeda",
};

export function StatusPill({ status }: { status: string }) {
  return (
    <span className="pill">
      <Dot kind={statusKind(status)} />
      {statusLabel[status] || status}
    </span>
  );
}

export function Bar({ value, max = 100 }: { value: number; max?: number }) {
  const w = Math.max(0, Math.min(100, (value / (max || 100)) * 100));
  return (
    <div className="bar">
      <i style={{ width: `${w}%` }} />
    </div>
  );
}

export function Spark({ levels }: { levels: number[] }) {
  return (
    <div className="spark" style={{ height: 4 }}>
      {levels.map((v, i) => (
        <i key={i} style={{ height: 4, background: v > 60 ? "#ededed" : undefined }} />
      ))}
    </div>
  );
}

export function StatCard({
  label,
  value,
  suffix,
  bar,
  foot,
  spark,
}: {
  label: string;
  value: ReactNode;
  suffix?: ReactNode;
  bar?: number;
  foot?: ReactNode;
  spark?: number[];
}) {
  return (
    <div className="card stat">
      <span className="lbl">{label}</span>
      <div className="num">
        {value} {suffix ? <small>{suffix}</small> : null}
      </div>
      {bar !== undefined ? <Bar value={bar} /> : null}
      {spark ? <Spark levels={spark} /> : null}
      {foot ? <span className="foot">{foot}</span> : null}
    </div>
  );
}

export function Spinner({ size = 16 }: { size?: number }) {
  return (
    <svg className="spin" width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <circle cx="12" cy="12" r="9" stroke="#2a2a2a" strokeWidth="3" />
      <path d="M21 12a9 9 0 00-9-9" stroke="#ededed" strokeWidth="3" strokeLinecap="round" />
    </svg>
  );
}

export function Empty({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <div className="empty">
      <div style={{ marginBottom: action ? 14 : 0 }}>{children}</div>
      {action}
    </div>
  );
}

export function Modal({
  open,
  onClose,
  title,
  children,
  footer,
  wide,
}: {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
  wide?: boolean;
}) {
  useEffect(() => {
    if (!open) return;
    const h = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", h);
    return () => window.removeEventListener("keydown", h);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <div className="modal-backdrop" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className={`card modal ${wide ? "wide" : ""}`} role="dialog" aria-modal="true">
        <div className="modal-head">
          <h3>{title}</h3>
          <button className="btn sm" type="button" onClick={onClose} aria-label="Tutup">
            ✕
          </button>
        </div>
        <div className="modal-body">{children}</div>
        {footer ? <div className="modal-foot">{footer}</div> : null}
      </div>
    </div>
  );
}

export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="field">
      <label>{label}</label>
      {children}
      {hint ? <span className="hint">{hint}</span> : null}
    </div>
  );
}

export function SearchInput({
  value,
  onChange,
  placeholder = "Cari…",
  kbd,
}: {
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  kbd?: string;
}) {
  return (
    <label className="search">
      <svg className="ic" viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="11" cy="11" r="6.5" />
        <path d="M20 20l-4-4" />
      </svg>
      <input
        type="text"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        aria-label={placeholder}
      />
      {kbd ? <span className="kbd">{kbd}</span> : null}
    </label>
  );
}

export function PageHeader({
  title,
  subtitle,
  children,
}: {
  title: string;
  subtitle?: string;
  children?: ReactNode;
}) {
  return (
    <div className="top">
      <div>
        <h1>{title}</h1>
        {subtitle ? <p>{subtitle}</p> : null}
      </div>
      <div className="acts">{children}</div>
    </div>
  );
}

export function NewServerButton({ onClick }: { onClick: () => void }) {
  return (
    <button className="btn pri" type="button" onClick={onClick}>
      <IconPlus />
      Server baru
    </button>
  );
}
