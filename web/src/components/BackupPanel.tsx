import { useCallback, useEffect, useState } from "react";
import { api } from "../lib/api";
import { bytes, fmtDate } from "../lib/format";
import type { Backup } from "../lib/types";
import { useToast } from "./toast";
import { Empty, Field, Modal, Spinner } from "./ui";
import { IconBackup, IconDownload, IconTrash } from "./icons";

export function BackupPanel({ serverId }: { serverId?: string }) {
  const { push } = useToast();
  const [items, setItems] = useState<Backup[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const q = serverId ? `?server_id=${serverId}` : "";
      setItems(await api.get<Backup[]>(`/backups${q}`));
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setLoading(false);
    }
  }, [serverId, push]);

  useEffect(() => {
    void load();
  }, [load]);

  async function create() {
    if (!serverId) return;
    setBusy(true);
    try {
      await api.post(`/servers/${serverId}/backups`, { name: name.trim() });
      push("Cadangan dibuat.", "success");
      setOpen(false);
      setName("");
      void load();
    } catch (e: any) {
      push(e.message || "Gagal membuat cadangan", "error");
    } finally {
      setBusy(false);
    }
  }

  async function restore(b: Backup) {
    if (!confirm(`Pulihkan cadangan "${b.name}"? Server akan dihentikan dan data saat ini ditimpa.`)) return;
    setBusy(true);
    try {
      await api.post(`/backups/${b.id}/restore`);
      push("Cadangan dipulihkan. Server dalam keadaan berhenti.", "success");
      void load();
    } catch (e: any) {
      push(e.message || "Gagal memulihkan", "error");
    } finally {
      setBusy(false);
    }
  }

  async function remove(b: Backup) {
    if (!confirm(`Hapus cadangan "${b.name}"?`)) return;
    try {
      await api.del(`/backups/${b.id}`);
      push("Cadangan dihapus.", "success");
      void load();
    } catch (e: any) {
      push(e.message, "error");
    }
  }

  return (
    <div>
      <div className="ch" style={{ paddingLeft: 0, paddingRight: 0 }}>
        <h2>Cadangan</h2>
        {serverId ? (
          <button className="btn sm" onClick={() => setOpen(true)} disabled={busy}>
            <IconBackup size={14} /> Buat cadangan
          </button>
        ) : null}
      </div>
      {loading ? (
        <div className="empty">
          <Spinner /> Memuat…
        </div>
      ) : items.length === 0 ? (
        <Empty>Belum ada cadangan.</Empty>
      ) : (
        <div>
          {items.map((b) => (
            <div className="file-row" key={b.id}>
              <div>
                <div className="nm">{b.name}</div>
                <div className="sub mono" style={{ fontSize: 11 }}>
                  {fmtDate(b.created_at)}
                </div>
              </div>
              <span className="mono" style={{ color: "#8f8f8f" }}>{bytes(b.size)}</span>
              <span style={{ display: "flex", gap: 4, justifyContent: "flex-end" }}>
                <a className="btn sm" href={`/api/backups/${b.id}/download`} title="Unduh">
                  <IconDownload size={14} />
                </a>
                <button className="btn sm" onClick={() => restore(b)} disabled={busy} title="Pulihkan">
                  ⟲
                </button>
                <button className="btn sm" onClick={() => remove(b)} title="Hapus">
                  <IconTrash size={14} />
                </button>
              </span>
            </div>
          ))}
        </div>
      )}
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="Buat cadangan"
        footer={
          <>
            <button className="btn" onClick={() => setOpen(false)}>Batal</button>
            <button className="btn pri" onClick={create} disabled={busy}>
              {busy ? "Mengarsipkan…" : "Buat"}
            </button>
          </>
        }
      >
        <Field label="Nama cadangan" hint="Kosongkan untuk nama otomatis berdasarkan waktu.">
          <input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="backup-2026…" />
        </Field>
      </Modal>
    </div>
  );
}
