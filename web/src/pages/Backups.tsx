import { useCallback, useEffect, useMemo, useState } from "react";
import { api } from "../lib/api";
import { bytes, fmtDate } from "../lib/format";
import type { Backup, Server } from "../lib/types";
import { useToast } from "../components/toast";
import { Empty, PageHeader, Spinner } from "../components/ui";
import { IconDownload, IconTrash } from "../components/icons";

export function BackupsPage() {
  const { push } = useToast();
  const [backups, setBackups] = useState<Backup[]>([]);
  const [servers, setServers] = useState<Server[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState("");

  const load = useCallback(async () => {
    try {
      const [b, s] = await Promise.all([api.get<Backup[]>("/backups"), api.get<Server[]>("/servers")]);
      setBackups(b);
      setServers(s);
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => {
    void load();
  }, [load]);

  const names = useMemo(() => Object.fromEntries(servers.map((s) => [s.id, s.name])), [servers]);

  async function restore(b: Backup) {
    if (!confirm(`Pulihkan "${b.name}" ke server ${names[b.server_id] || b.server_id}?`)) return;
    setBusy(b.id);
    try {
      await api.post(`/backups/${b.id}/restore`);
      push("Cadangan dipulihkan.", "success");
      void load();
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setBusy("");
    }
  }

  async function remove(b: Backup) {
    if (!confirm(`Hapus cadangan "${b.name}"?`)) return;
    setBusy(b.id);
    try {
      await api.del(`/backups/${b.id}`);
      push("Cadangan dihapus.", "success");
      void load();
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setBusy("");
    }
  }

  return (
    <>
      <PageHeader title="Cadangan" subtitle="Arsip tar.gz dari volume server. Pulihkan kapan saja." />
      <section className="card">
        <div className="ch">
          <h2>Semua cadangan</h2>
          <span className="foot">{backups.length} arsip</span>
        </div>
        {loading ? (
          <div className="empty">
            <Spinner /> Memuat…
          </div>
        ) : backups.length === 0 ? (
          <Empty>Belum ada cadangan. Buat dari halaman detail server.</Empty>
        ) : (
          <div className="tbl">
            <div className="row h" style={{ gridTemplateColumns: "2fr 1.4fr 100px 150px 160px", minWidth: 720 }}>
              <span className="lbl">Nama</span>
              <span className="lbl">Server</span>
              <span className="lbl">Ukuran</span>
              <span className="lbl">Dibuat</span>
              <span className="lbl">Aksi</span>
            </div>
            {backups.map((b) => (
              <div className="row" key={b.id} style={{ gridTemplateColumns: "2fr 1.4fr 100px 150px 160px", minWidth: 720 }}>
                <div>
                  <div className="nm">{b.name}</div>
                  <div className="sub mono" style={{ fontSize: 11 }}>{b.id}</div>
                </div>
                <span className="mono">{names[b.server_id] || b.server_id}</span>
                <span className="mono">{bytes(b.size)}</span>
                <span className="foot">{fmtDate(b.created_at)}</span>
                <span style={{ display: "flex", gap: 4 }}>
                  <a className="btn sm" href={`/api/backups/${b.id}/download`} title="Unduh">
                    <IconDownload size={14} />
                  </a>
                  <button className="btn sm" onClick={() => restore(b)} disabled={!!busy} title="Pulihkan">
                    ⟲
                  </button>
                  <button className="btn sm" onClick={() => remove(b)} disabled={!!busy} title="Hapus">
                    <IconTrash size={14} />
                  </button>
                </span>
              </div>
            ))}
          </div>
        )}
      </section>
    </>
  );
}
