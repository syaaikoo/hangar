import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api } from "../lib/api";
import { num, pct, uptime } from "../lib/format";
import type { Dashboard, Server } from "../lib/types";
import { ConsoleView } from "../components/Console";
import { CreateServerModal } from "../components/CreateServerModal";
import { useToast } from "../components/toast";
import { NewServerButton, SearchInput, StatCard, StatusPill } from "../components/ui";
import { IconShield } from "../components/icons";

function memPair(used: number, limit: number) {
  const usedMB = used / 1024 / 1024;
  const limitMB = limit / 1024 / 1024;
  if (limitMB >= 1024) {
    const usedGB = usedMB / 1024;
    const limitGB = limitMB / 1024;
    return `${usedGB.toLocaleString("id-ID", { maximumFractionDigits: 1 })} / ${limitGB.toLocaleString("id-ID", { maximumFractionDigits: 1 })} GB`;
  }
  return `${usedMB.toLocaleString("id-ID", { maximumFractionDigits: 1 })} / ${Math.round(limitMB).toLocaleString("id-ID")} MB`;
}

/* Cubic interpolation through the sample points, matching the soft curve of
   the reference chart. */
function buildChart(values: number[], w = 600, h = 150) {
  if (values.length === 0) values = [0, 0];
  if (values.length === 1) values = [values[0], values[0]];
  const step = w / (values.length - 1);
  const pts = values.map((v, i) => {
    const y = h - (Math.max(0, Math.min(100, v)) / 100) * h;
    return [i * step, y] as const;
  });
  let line = `M${pts[0][0].toFixed(1)} ${pts[0][1].toFixed(1)}`;
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] || pts[i];
    const p1 = pts[i];
    const p2 = pts[i + 1];
    const p3 = pts[i + 2] || p2;
    const c1x = p1[0] + (p2[0] - p0[0]) / 6;
    const c1y = p1[1] + (p2[1] - p0[1]) / 6;
    const c2x = p2[0] - (p3[0] - p1[0]) / 6;
    const c2y = p2[1] - (p3[1] - p1[1]) / 6;
    line += ` C${c1x.toFixed(1)} ${c1y.toFixed(1)} ${c2x.toFixed(1)} ${c2y.toFixed(1)} ${p2[0].toFixed(1)} ${p2[1].toFixed(1)}`;
  }
  const area = `${line} L${w} ${h} L0 ${h} Z`;
  return { line, area };
}

export function OverviewPage() {
  const { push } = useToast();
  const nav = useNavigate();
  const [dash, setDash] = useState<Dashboard | null>(null);
  const [servers, setServers] = useState<Server[]>([]);
  const [selectedId, setSelectedId] = useState<string>("");
  const [query, setQuery] = useState("");
  const [creating, setCreating] = useState(false);
  const [busy, setBusy] = useState<string>("");
  const [history, setHistory] = useState<{ cpu: number[]; mem: number[] }>({ cpu: [], mem: [] });
  const [rates, setRates] = useState({ rx: 0, tx: 0 });
  const [netSpark, setNetSpark] = useState<number[]>(() => Array.from({ length: 6 }, () => 0));
  const mounted = useRef(true);
  const lastNet = useRef<{ rx: number; tx: number; t: number } | null>(null);

  const load = useCallback(async () => {
    try {
      const [d, s] = await Promise.all([
        api.get<Dashboard>("/dashboard"),
        api.get<Server[]>("/servers?usage=1"),
      ]);
      if (!mounted.current) return;
      setDash(d);
      setServers(s);
      const memPct = d.host?.mem_total ? (d.host.mem_used / d.host.mem_total) * 100 : 0;
      setHistory((h) => ({
        cpu: [...h.cpu, d.host?.cpu_percent ?? 0].slice(-64),
        mem: [...h.mem, memPct].slice(-64),
      }));

      const rx = s.reduce((acc, sv) => acc + (sv.usage?.net_rx || 0), 0);
      const tx = s.reduce((acc, sv) => acc + (sv.usage?.net_tx || 0), 0);
      const now = Date.now();
      const prev = lastNet.current;
      if (prev && now > prev.t && rx >= prev.rx && tx >= prev.tx) {
        const secs = (now - prev.t) / 1000;
        const rxRate = ((rx - prev.rx) * 8) / secs / 1e6;
        const txRate = ((tx - prev.tx) * 8) / secs / 1e6;
        setRates({ rx: rxRate, tx: txRate });
        setNetSpark((spark) => [...spark.slice(-5), rxRate + txRate]);
      }
      lastNet.current = { rx, tx, t: now };

      setSelectedId((prev) => (prev && s.some((x) => x.id === prev) ? prev : s[0]?.id || ""));
    } catch (e: any) {
      if (mounted.current && e?.status !== 401) push(e.message || "Gagal memuat data", "error");
    }
  }, [push]);

  useEffect(() => {
    mounted.current = true;
    void load();
    const t = setInterval(() => void load(), 5000);
    return () => {
      mounted.current = false;
      clearInterval(t);
    };
  }, [load]);

  const selected = useMemo(
    () => servers.find((s) => s.id === selectedId) || null,
    [servers, selectedId],
  );

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return servers;
    return servers.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.image.toLowerCase().includes(q) ||
        s.template_name.toLowerCase().includes(q),
    );
  }, [servers, query]);

  async function action(kind: "start" | "stop" | "restart" | "kill") {
    if (!selected) return;
    setBusy(kind);
    try {
      await api.post(`/servers/${selected.id}/${kind}`);
      push(
        kind === "start"
          ? `Server ${selected.name} dimulai.`
          : kind === "stop"
            ? `Server ${selected.name} dihentikan.`
            : kind === "restart"
              ? `Server ${selected.name} dimulai ulang.`
              : `Server ${selected.name} di-kill.`,
        "success",
      );
      await load();
    } catch (e: any) {
      push(e.message || "Aksi gagal", "error");
    } finally {
      setBusy("");
    }
  }

  const host = dash?.host;
  const total = dash?.servers_total ?? servers.length;
  const running = dash?.servers_running ?? servers.filter((s) => s.status === "running").length;
  const stopped = dash?.servers_stopped ?? total - running;
  const memPct = host && host.mem_total ? (host.mem_used / host.mem_total) * 100 : 0;
  const netRate = rates.rx + rates.tx;
  const netLevels = netSpark.map((v) => {
    const max = Math.max(...netSpark, 0.1);
    return (v / max) * 100;
  });

  const cpuChart = buildChart(history.cpu);
  const memChart = buildChart(history.mem);
  const axis = ["00:00", "06:00", "12:00", "18:00", "Sekarang"];

  return (
    <>
      <div className="top">
        <div>
          <h1>Ikhtisar</h1>
          <p>Semua server berjalan di kontainer Docker yang terisolasi.</p>
        </div>
        <div className="acts">
          <SearchInput value={query} onChange={setQuery} placeholder="Cari server, node, berkas…" kbd="⌘K" />
          <NewServerButton onClick={() => setCreating(true)} />
        </div>
      </div>

      <section className="stats" aria-label="Ringkasan">
        <StatCard
          label="Server aktif"
          value={running}
          suffix={`/ ${total}`}
          bar={total ? (running / total) * 100 : 0}
          foot={`${stopped} berhenti · 0 galat`}
        />
        <StatCard
          label="CPU"
          value={pct(host?.cpu_percent ?? 0)}
          suffix={`dari ${host?.cpu_count ?? "—"} core`}
          bar={host?.cpu_percent ?? 0}
          foot={`${dash?.nodes_online ?? 0} node terhubung`}
        />
        <StatCard
          label="Memori"
          value={host ? (host.mem_used / 1024 ** 3).toLocaleString("id-ID", { maximumFractionDigits: 1 }) : "—"}
          suffix={host ? `/ ${(host.mem_total / 1024 ** 3).toLocaleString("id-ID", { maximumFractionDigits: 1 })} GB` : ""}
          bar={memPct}
          foot="Batas per kontainer ditegakkan"
        />
        <StatCard
          label="Jaringan"
          value={num(netRate, netRate < 10 ? 1 : 0)}
          suffix="Mb/s"
          spark={netLevels}
          foot={`↑ ${num(rates.tx, rates.tx < 10 ? 1 : 0)} · ↓ ${num(rates.rx, rates.rx < 10 ? 1 : 0)} · ${running} server berjalan`}
        />
      </section>

      <div className="grid">
        <div className="col">
          <section className="card" aria-label="Daftar server">
            <div className="ch">
              <h2>Server</h2>
              <Link to="/servers">Lihat semua →</Link>
            </div>
            <div className="tbl">
              <div className="row h">
                <span className="lbl">Nama</span>
                <span className="lbl">Image</span>
                <span className="lbl">Node</span>
                <span className="lbl">CPU</span>
                <span className="lbl">RAM</span>
                <span className="lbl">Status</span>
              </div>
              {filtered.length === 0 ? (
                <div className="empty">
                  Belum ada server.{" "}
                  <button className="btn sm" onClick={() => setCreating(true)} style={{ marginLeft: 8 }}>
                    Buat server pertama
                  </button>
                </div>
              ) : (
                filtered.map((s) => (
                  <div
                    key={s.id}
                    className={`row click ${s.id === selectedId ? "sel" : ""}`}
                    onClick={() => setSelectedId(s.id)}
                    role="button"
                    tabIndex={0}
                    onKeyDown={(e) => e.key === "Enter" && setSelectedId(s.id)}
                  >
                    <div>
                      <div className="nm">{s.name}</div>
                      <div className="sub">{s.template_name}</div>
                    </div>
                    <span className="mono">{s.image}</span>
                    <span className="mono">{s.node}</span>
                    <span className="mono">{s.usage ? pct(s.usage.cpu_percent) : "—"}</span>
                    <span className="mono">
                      {s.usage ? memPair(s.usage.mem_used, s.usage.mem_limit) : "—"}
                    </span>
                    <span>
                      <StatusPill status={s.status} />
                    </span>
                  </div>
                ))
              )}
            </div>
          </section>

          <section className="card" aria-label="Penggunaan sumber daya">
            <div className="ch">
              <h2>Penggunaan sumber daya · 24 jam</h2>
              <div className="legend">
                <em>
                  <svg width="18" height="2" aria-hidden="true">
                    <rect width="18" height="2" fill="#fff" />
                  </svg>
                  CPU
                </em>
                <em>
                  <svg width="18" height="2" aria-hidden="true">
                    <path d="M0 1h18" stroke="#8f8f8f" strokeWidth="2" strokeDasharray="4 3" />
                  </svg>
                  RAM
                </em>
              </div>
            </div>
            <div className="body">
              <svg
                viewBox="0 0 600 150"
                preserveAspectRatio="none"
                style={{ width: "100%", height: 150, display: "block" }}
                role="img"
                aria-label="Grafik penggunaan CPU dan RAM selama 24 jam terakhir"
              >
                <defs>
                  <linearGradient id="g" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0" stopColor="#fff" stopOpacity=".18" />
                    <stop offset="1" stopColor="#fff" stopOpacity="0" />
                  </linearGradient>
                </defs>
                <path d="M0 37.5h600M0 75h600M0 112.5h600" stroke="#1f1f1f" strokeWidth="1" />
                <path d={cpuChart.area} fill="url(#g)" />
                <path d={cpuChart.line} fill="none" stroke="#fff" strokeWidth="1.6" vectorEffect="non-scaling-stroke" />
                <path
                  d={memChart.line}
                  fill="none"
                  stroke="#8f8f8f"
                  strokeWidth="1.4"
                  strokeDasharray="5 4"
                  vectorEffect="non-scaling-stroke"
                />
              </svg>
              <div className="foot" style={{ display: "flex", justifyContent: "space-between" }}>
                {axis.map((label) => (
                  <span key={label}>{label}</span>
                ))}
              </div>
            </div>
          </section>
        </div>

        <div className="col">
          <section className="card" aria-label="Detail server">
            <div className="ch">
              <div style={{ minWidth: 0 }}>
                <h2>{selected ? selected.name : "Tidak ada server"}</h2>
                <div className="sub mono" style={{ color: "#8f8f8f" }}>
                  {selected ? `${selected.id.replace(/^srv_/, "")} · ${selected.port}/${selected.protocol}` : "—"}
                </div>
              </div>
              {selected ? (
                <span className="pill">
                  <i className={`dot ${selected.status === "running" ? "" : "o"}`} />
                  {selected.status === "running" ? `Berjalan · ${uptime(selected.updated_at)}` : "Berhenti"}
                </span>
              ) : null}
            </div>
            <div className="body">
              <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
                <button className="btn sm" disabled={!selected || !!busy} onClick={() => action("restart")}>
                  Mulai ulang
                </button>
                <button className="btn sm" disabled={!selected || !!busy} onClick={() => action("stop")}>
                  Hentikan
                </button>
                <button className="btn sm" disabled={!selected || !!busy} onClick={() => action("kill")}>
                  Kill
                </button>
                <button
                  className="btn sm"
                  disabled={!selected}
                  style={{ marginLeft: "auto" }}
                  onClick={() => selected && nav(`/servers/${selected.id}?tab=files`)}
                >
                  Berkas
                </button>
              </div>
              <ConsoleView serverId={selected?.id} running={selected?.status === "running"} height={220} />
            </div>
          </section>

          <section className="card" aria-label="Isolasi kontainer">
            <div className="ch">
              <h2>Isolasi kontainer</h2>
              <span className="pill">
                <IconShield size={13} /> Terisolasi
              </span>
            </div>
            <div className="body" style={{ gap: 0, paddingTop: 6, paddingBottom: 10 }}>
              <div className="kv">
                <span>Image</span>
                <span className="mono">{selected?.image || "—"}</span>
              </div>
              <div className="kv">
                <span>Batas CPU</span>
                <span className="mono">{selected ? `${num(selected.cpu, 1)} core` : "—"}</span>
              </div>
              <div className="kv">
                <span>Batas memori</span>
                <span className="mono">
                  {selected
                    ? `${selected.memory_mb >= 1024 ? `${num(selected.memory_mb / 1024, 1)} GB` : `${selected.memory_mb} MB`} · swap mati`
                    : "—"}
                </span>
              </div>
              <div className="kv">
                <span>Jaringan</span>
                <span className="mono">bridge · privat</span>
              </div>
              <div className="kv">
                <span>Volume</span>
                <span className="mono" style={{ textAlign: "right", wordBreak: "break-all" }}>
                  {selected?.volume_path || "—"}
                </span>
              </div>
              <div className="kv">
                <span>Pengguna</span>
                <span className="mono">uid 1000 · non-root</span>
              </div>
              <div className="kv">
                <span>Rootfs</span>
                <span className="mono">{selected?.read_only ? "read-only" : "writable"}</span>
              </div>
            </div>
          </section>
        </div>
      </div>

      <CreateServerModal
        open={creating}
        onClose={() => setCreating(false)}
        onCreated={(s) => {
          setSelectedId(s.id);
          void load();
        }}
      />
    </>
  );
}
