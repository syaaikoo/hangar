import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { api } from "../lib/api";
import { bytes, pct, uptime } from "../lib/format";
import type { Server } from "../lib/types";
import { CreateServerModal } from "../components/CreateServerModal";
import { useToast } from "../components/toast";
import { Empty, Modal, NewServerButton, SearchInput, Spinner, StatusPill } from "../components/ui";
import { IconKill, IconPlay, IconRestart, IconStop, IconTrash } from "../components/icons";

export function ServersPage() {
  const { push } = useToast();
  const nav = useNavigate();
  const [servers, setServers] = useState<Server[]>([]);
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState("");
  const [creating, setCreating] = useState(false);
  const [busy, setBusy] = useState("");
  const [toDelete, setToDelete] = useState<Server | null>(null);

  const load = useCallback(async () => {
    try {
      setServers(await api.get<Server[]>("/servers?usage=1"));
    } catch (e: any) {
      if (e?.status !== 401) push(e.message, "error");
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => {
    void load();
    const t = setInterval(() => void load(), 5000);
    return () => clearInterval(t);
  }, [load]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return servers;
    return servers.filter(
      (s) => s.name.toLowerCase().includes(q) || s.image.toLowerCase().includes(q) || s.template_name.toLowerCase().includes(q),
    );
  }, [servers, query]);

  async function act(s: Server, kind: string) {
    setBusy(s.id + kind);
    try {
      await api.post(`/servers/${s.id}/${kind}`);
      push(`${s.name}: ${kind} berhasil.`, "success");
      await load();
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setBusy("");
    }
  }

  async function del() {
    if (!toDelete) return;
    setBusy(toDelete.id + "delete");
    try {
      await api.del(`/servers/${toDelete.id}`);
      push(`Server ${toDelete.name} dihapus.`, "success");
      setToDelete(null);
      await load();
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setBusy("");
    }
  }

  return (
    <>
      <div className="top">
        <div>
          <h1>Server</h1>
          <p>Kelola kontainer server game dan aplikasi Anda.</p>
        </div>
        <div className="acts">
          <SearchInput value={query} onChange={setQuery} placeholder="Cari server…" />
          <NewServerButton onClick={() => setCreating(true)} />
        </div>
      </div>

      <section className="card">
        <div className="ch">
          <h2>{servers.length} server</h2>
          <span className="foot">{servers.filter((s) => s.status === "running").length} berjalan</span>
        </div>
        <div className="tbl">
          <div
            className="row h"
            style={{ gridTemplateColumns: "minmax(180px,2fr) minmax(110px,1.1fr) 64px 64px 120px 110px 190px", minWidth: 900 }}
          >
            <span className="lbl">Nama</span>
            <span className="lbl">Image</span>
            <span className="lbl">Port</span>
            <span className="lbl">CPU</span>
            <span className="lbl">RAM</span>
            <span className="lbl">Status</span>
            <span className="lbl">Aksi</span>
          </div>
          {loading ? (
            <div className="empty">
              <Spinner /> Memuat…
            </div>
          ) : filtered.length === 0 ? (
            <Empty
              action={
                <button className="btn sm" onClick={() => setCreating(true)}>
                  Buat server
                </button>
              }
            >
              Tidak ada server.
            </Empty>
          ) : (
            filtered.map((s) => (
              <div
                key={s.id}
                className="row click"
                style={{ gridTemplateColumns: "minmax(180px,2fr) minmax(110px,1.1fr) 64px 64px 120px 110px 190px", minWidth: 900 }}
                onClick={() => nav(`/servers/${s.id}`)}
              >
                <div>
                  <div className="nm">{s.name}</div>
                  <div className="sub">{s.template_name}</div>
                </div>
                <span className="mono">{s.image}</span>
                <span className="mono">{s.port}</span>
                <span className="mono">{s.usage ? pct(s.usage.cpu_percent) : "—"}</span>
                <span className="mono">{s.usage ? `${bytes(s.usage.mem_used)} / ${bytes(s.usage.mem_limit)}` : "—"}</span>
                <span>
                  <StatusPill status={s.status} />
                </span>
                <span style={{ display: "flex", gap: 4 }} onClick={(e) => e.stopPropagation()}>
                  <button className="btn sm" title="Mulai" disabled={!!busy || s.status === "running"} onClick={() => act(s, "start")}>
                    <IconPlay size={14} />
                  </button>
                  <button className="btn sm" title="Hentikan" disabled={!!busy || s.status !== "running"} onClick={() => act(s, "stop")}>
                    <IconStop size={14} />
                  </button>
                  <button className="btn sm" title="Mulai ulang" disabled={!!busy || s.status !== "running"} onClick={() => act(s, "restart")}>
                    <IconRestart size={14} />
                  </button>
                  <button className="btn sm" title="Kill" disabled={!!busy || s.status !== "running"} onClick={() => act(s, "kill")}>
                    <IconKill size={14} />
                  </button>
                  <button className="btn sm" title="Hapus" disabled={!!busy} onClick={() => setToDelete(s)}>
                    <IconTrash size={14} />
                  </button>
                </span>
              </div>
            ))
          )}
        </div>
      </section>

      <CreateServerModal open={creating} onClose={() => setCreating(false)} onCreated={() => void load()} />

      <Modal
        open={!!toDelete}
        onClose={() => setToDelete(null)}
        title="Hapus server"
        footer={
          <>
            <button className="btn" onClick={() => setToDelete(null)}>Batal</button>
            <button className="btn pri" onClick={del} disabled={!!busy}>
              Hapus permanen
            </button>
          </>
        }
      >
        <p>
          Hapus server <strong>{toDelete?.name}</strong> beserta kontainer, volume, dan cadangannya? Tindakan ini tidak
          bisa dibatalkan.
        </p>
      </Modal>
    </>
  );
}
