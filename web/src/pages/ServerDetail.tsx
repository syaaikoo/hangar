import { useCallback, useEffect, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { api } from "../lib/api";
import { bytes, pct, uptime } from "../lib/format";
import { openStats } from "../lib/ws";
import type { Server, Stats } from "../lib/types";
import { ConsoleView } from "../components/Console";
import { FileManager } from "../components/FileManager";
import { BackupPanel } from "../components/BackupPanel";
import { useToast } from "../components/toast";
import { Spinner, StatusPill } from "../components/ui";
import { IconChevron, IconKill, IconPlay, IconRestart, IconShield, IconStop } from "../components/icons";

const tabs = [
  { id: "console", label: "Konsol" },
  { id: "stats", label: "Statistik" },
  { id: "files", label: "Berkas" },
  { id: "backups", label: "Cadangan" },
  { id: "isolation", label: "Isolasi" },
];

export function ServerDetailPage() {
  const { id = "" } = useParams();
  const { push } = useToast();
  const [params, setParams] = useSearchParams();
  const tab = params.get("tab") || "console";
  const [server, setServer] = useState<Server | null>(null);
  const [stats, setStats] = useState<Stats | null>(null);
  const [liveStatus, setLiveStatus] = useState("stopped");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState("");

  const load = useCallback(async () => {
    try {
      const s = await api.get<Server>(`/servers/${id}`);
      setServer(s);
      setLiveStatus(s.status);
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setLoading(false);
    }
  }, [id, push]);

  useEffect(() => {
    void load();
    const t = setInterval(() => void load(), 5000);
    return () => clearInterval(t);
  }, [load]);

  useEffect(() => {
    if (!id) return;
    const close = openStats(id, (msg) => {
      setLiveStatus(msg.status);
      setStats(msg.stats);
    });
    return close;
  }, [id]);

  async function act(kind: string) {
    setBusy(kind);
    try {
      await api.post(`/servers/${id}/${kind}`);
      push(`${kind} berhasil.`, "success");
      await load();
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setBusy("");
    }
  }

  if (loading && !server) {
    return (
      <div className="empty">
        <Spinner /> Memuat server…
      </div>
    );
  }
  if (!server) return <div className="empty">Server tidak ditemukan.</div>;

  const running = liveStatus === "running";

  return (
    <>
      <div className="top">
        <div style={{ minWidth: 0 }}>
          <div className="crumb" style={{ marginBottom: 6 }}>
            <Link to="/servers">Server</Link>
            <IconChevron size={12} />
            <span>{server.name}</span>
          </div>
          <h1 style={{ display: "flex", alignItems: "center", gap: 12 }}>
            {server.name} <StatusPill status={liveStatus} />
          </h1>
          <p className="mono" style={{ fontSize: 12 }}>
            {server.id} · {server.port}/{server.protocol} · {server.image}
          </p>
        </div>
        <div className="acts">
          <button className="btn" onClick={() => act("restart")} disabled={!!busy || !running}>
            <IconRestart /> Mulai ulang
          </button>
          <button className="btn" onClick={() => act("stop")} disabled={!!busy || !running}>
            <IconStop /> Hentikan
          </button>
          <button className="btn" onClick={() => act("kill")} disabled={!!busy || !running}>
            <IconKill /> Kill
          </button>
          {!running ? (
            <button className="btn pri" onClick={() => act("start")} disabled={!!busy}>
              <IconPlay /> Mulai
            </button>
          ) : null}
        </div>
      </div>

      <section className="stats">
        <div className="card stat">
          <span className="lbl">CPU</span>
          <div className="num">{stats ? pct(stats.cpu_percent) : "—"}</div>
          <div className="bar">
            <i style={{ width: `${Math.min(100, stats?.cpu_percent || 0)}%` }} />
          </div>
          <span className="foot">Batas {server.cpu} core</span>
        </div>
        <div className="card stat">
          <span className="lbl">Memori</span>
          <div className="num">
            {stats ? bytes(stats.mem_used) : "—"} <small>{stats ? `/ ${bytes(stats.mem_limit)}` : ""}</small>
          </div>
          <div className="bar">
            <i style={{ width: `${stats && stats.mem_limit ? Math.min(100, (stats.mem_used / stats.mem_limit) * 100) : 0}%` }} />
          </div>
          <span className="foot">Batas {server.memory_mb} MB · swap mati</span>
        </div>
        <div className="card stat">
          <span className="lbl">Jaringan</span>
          <div className="num">{stats ? bytes(stats.net_rx + stats.net_tx) : "—"}</div>
          <span className="foot">↑ {stats ? bytes(stats.net_tx) : "—"} · ↓ {stats ? bytes(stats.net_rx) : "—"}</span>
        </div>
        <div className="card stat">
          <span className="lbl">Proses</span>
          <div className="num">
            {stats?.pids ?? "—"} <small>/ {server.pids_limit}</small>
          </div>
          <span className="foot">{running ? `Berjalan · ${uptime(server.updated_at)}` : "Server berhenti"}</span>
        </div>
      </section>

      <div className="tabs">
        {tabs.map((t) => (
          <button key={t.id} className={`tab ${tab === t.id ? "on" : ""}`} onClick={() => setParams({ tab: t.id })}>
            {t.label}
          </button>
        ))}
      </div>

      <section className="card">
        <div className="body">
          {tab === "console" ? <ConsoleView serverId={server.id} running={running} height={460} /> : null}
          {tab === "stats" ? (
            <div className="grid" style={{ width: "100%" }}>
              <div className="col">
                <div className="kv">
                  <span>CPU</span>
                  <span className="mono">{stats ? pct(stats.cpu_percent) : "—"}</span>
                </div>
                <div className="kv">
                  <span>Memori terpakai</span>
                  <span className="mono">{stats ? bytes(stats.mem_used) : "—"}</span>
                </div>
                <div className="kv">
                  <span>Batas memori</span>
                  <span className="mono">{stats ? bytes(stats.mem_limit) : "—"}</span>
                </div>
              </div>
              <div className="col">
                <div className="kv">
                  <span>Jaringan masuk</span>
                  <span className="mono">{stats ? bytes(stats.net_rx) : "—"}</span>
                </div>
                <div className="kv">
                  <span>Jaringan keluar</span>
                  <span className="mono">{stats ? bytes(stats.net_tx) : "—"}</span>
                </div>
                <div className="kv">
                  <span>Proses (PID)</span>
                  <span className="mono">{stats?.pids ?? "—"}</span>
                </div>
              </div>
            </div>
          ) : null}
          {tab === "files" ? <FileManager serverId={server.id} /> : null}
          {tab === "backups" ? <BackupPanel serverId={server.id} /> : null}
          {tab === "isolation" ? (
            <div style={{ display: "grid", gap: 0 }}>
              <div className="kv">
                <span>Image</span>
                <span className="mono">{server.image}</span>
              </div>
              <div className="kv">
                <span>Batas CPU</span>
                <span className="mono">{server.cpu} core</span>
              </div>
              <div className="kv">
                <span>Batas memori</span>
                <span className="mono">{server.memory_mb} MB · swap mati</span>
              </div>
              <div className="kv">
                <span>Batas PID</span>
                <span className="mono">{server.pids_limit}</span>
              </div>
              <div className="kv">
                <span>Jaringan</span>
                <span className="mono">bridge · privat ({server.id})</span>
              </div>
              <div className="kv">
                <span>Volume</span>
                <span className="mono" style={{ wordBreak: "break-all", textAlign: "right" }}>{server.volume_path}</span>
              </div>
              <div className="kv">
                <span>Pengguna</span>
                <span className="mono">uid 1000 · non-root</span>
              </div>
              <div className="kv">
                <span>Capabilities</span>
                <span className="mono">drop ALL · no-new-privileges</span>
              </div>
              <div className="kv">
                <span>Rootfs</span>
                <span className="mono">{server.read_only ? "read-only" : "writable"}</span>
              </div>
              <div className="kv">
                <span>Isolasi</span>
                <span className="pill">
                  <IconShield size={13} /> Terisolasi
                </span>
              </div>
            </div>
          ) : null}
        </div>
      </section>
    </>
  );
}
