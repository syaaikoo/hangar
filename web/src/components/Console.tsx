import { useEffect, useRef, useState } from "react";
import { openConsole } from "../lib/ws";

export function ConsoleView({
  serverId,
  running,
  height = 220,
  compact = false,
}: {
  serverId?: string;
  running: boolean;
  height?: number;
  compact?: boolean;
}) {
  const [lines, setLines] = useState<string[]>([]);
  const [cmd, setCmd] = useState("");
  const [connected, setConnected] = useState(false);
  const ctl = useRef<{ send: (c: string) => void; close: () => void } | null>(null);
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setLines([]);
    if (!serverId) return;
    const c = openConsole(serverId, {
      onLine: (line) => {
        const chunk = line.replace(/\r/g, "");
        if (!chunk.trim()) return;
        setLines((prev) => [...prev.slice(-1500), chunk]);
      },
      onSystem: (text) => {
        setLines((prev) => [...prev.slice(-1500), `[Hangar] ${text}`]);
      },
      onOpen: () => setConnected(true),
      onClose: () => setConnected(false),
    });
    ctl.current = c;
    return () => {
      c.close();
      ctl.current = null;
      setConnected(false);
    };
  }, [serverId, running]);

  useEffect(() => {
    if (boxRef.current) boxRef.current.scrollTop = boxRef.current.scrollHeight;
  }, [lines]);

  function send() {
    const v = cmd.trim();
    if (!v || !ctl.current) return;
    ctl.current.send(v);
    setLines((prev) => [...prev.slice(-1500), `> ${v}`]);
    setCmd("");
  }

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
      <div className="con" ref={boxRef} style={{ height }} role="log" aria-label="Konsol live">
        {lines.length === 0 ? (
          <div style={{ color: "#8f8f8f" }}>
            {running
              ? connected
                ? "Menunggu keluaran konsol…"
                : "Menghubungkan konsol…"
              : "Server tidak berjalan. Mulai server untuk melihat konsol."}
          </div>
        ) : (
          lines.map((l, i) => <div key={i}>{l}</div>)
        )}
      </div>
      <label className="search" style={{ maxWidth: "none" }}>
        <span className="mono" style={{ color: "#fff" }}>
          &gt;
        </span>
        <input
          type="text"
          value={cmd}
          onChange={(e) => setCmd(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") send();
          }}
          placeholder={running ? "Ketik perintah…" : "Server tidak berjalan"}
          aria-label="Perintah konsol"
          disabled={!running}
        />
        {!compact ? <span className="kbd">Enter</span> : null}
      </label>
    </div>
  );
}
