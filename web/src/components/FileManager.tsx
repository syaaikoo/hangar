import { useCallback, useEffect, useRef, useState } from "react";
import { api, qs } from "../lib/api";
import { bytes, fmtDate } from "../lib/format";
import type { FileEntry } from "../lib/types";
import { useToast } from "./toast";
import { Empty, Field, Modal, Spinner } from "./ui";
import { IconDownload, IconFile, IconFolder, IconTrash, IconUpload } from "./icons";

export function FileManager({ serverId }: { serverId: string }) {
  const { push } = useToast();
  const [path, setPath] = useState("");
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState("");
  const [editor, setEditor] = useState<{ path: string; content: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const [renaming, setRenaming] = useState<FileEntry | null>(null);
  const [newName, setNewName] = useState("");
  const [mkdir, setMkdir] = useState(false);
  const [newDir, setNewDir] = useState("");
  const fileInput = useRef<HTMLInputElement>(null);

  const load = useCallback(
    async (p: string) => {
      setLoading(true);
      setErr("");
      try {
        const r = await api.get<{ path: string; entries: FileEntry[] }>(`/servers/${serverId}/files${qs({ path: p })}`);
        setEntries(r.entries || []);
        setPath(r.path || p);
      } catch (e: any) {
        setErr(e.message || "Gagal membaca direktori");
      } finally {
        setLoading(false);
      }
    },
    [serverId],
  );

  useEffect(() => {
    void load("");
  }, [load]);

  function joinPath(base: string, name: string) {
    return [base, name].filter(Boolean).join("/");
  }

  async function openFile(e: FileEntry) {
    if (e.is_dir) {
      void load(e.path);
      return;
    }
    try {
      const r = await api.get<{ content: string }>(`/servers/${serverId}/files/content${qs({ path: e.path })}`);
      setEditor({ path: e.path, content: r.content });
    } catch (e2: any) {
      push(e2.message || "Gagal membuka berkas", "error");
    }
  }

  async function save() {
    if (!editor) return;
    setSaving(true);
    try {
      await api.put(`/servers/${serverId}/files/content${qs({ path: editor.path })}`, { content: editor.content });
      push("Berkas disimpan.", "success");
      setEditor(null);
      void load(path);
    } catch (e: any) {
      push(e.message || "Gagal menyimpan", "error");
    } finally {
      setSaving(false);
    }
  }

  async function upload(files: FileList | null) {
    if (!files || files.length === 0) return;
    for (const f of Array.from(files)) {
      const fd = new FormData();
      fd.append("file", f);
      try {
        await api.upload(`/servers/${serverId}/files/upload${qs({ path })}`, fd);
      } catch (e: any) {
        push(`${f.name}: ${e.message}`, "error");
      }
    }
    push("Unggahan selesai.", "success");
    if (fileInput.current) fileInput.current.value = "";
    void load(path);
  }

  async function remove(e: FileEntry) {
    if (!confirm(`Hapus "${e.name}"?`)) return;
    try {
      await api.del(`/servers/${serverId}/files${qs({ path: e.path })}`);
      push("Dihapus.", "success");
      void load(path);
    } catch (e2: any) {
      push(e2.message, "error");
    }
  }

  async function doRename() {
    if (!renaming || !newName.trim()) return;
    const to = joinPath(path, newName.trim());
    try {
      await api.post(`/servers/${serverId}/files/rename`, { from: renaming.path, to });
      setRenaming(null);
      void load(path);
    } catch (e: any) {
      push(e.message, "error");
    }
  }

  async function doMkdir() {
    if (!newDir.trim()) return;
    try {
      await api.post(`/servers/${serverId}/files/mkdir`, { path: joinPath(path, newDir.trim()) });
      setMkdir(false);
      setNewDir("");
      void load(path);
    } catch (e: any) {
      push(e.message, "error");
    }
  }

  const parts = path.split("/").filter(Boolean);

  return (
    <div>
      <div className="ch" style={{ paddingLeft: 0, paddingRight: 0, borderBottom: "1px solid #1f1f1f" }}>
        <div className="crumb">
          <button onClick={() => load("")}>volume</button>
          {parts.map((p, i) => (
            <span key={i} style={{ display: "flex", alignItems: "center", gap: 6 }}>
              <span>/</span>
              <button onClick={() => load(parts.slice(0, i + 1).join("/"))}>{p}</button>
            </span>
          ))}
        </div>
        <div style={{ display: "flex", gap: 8 }}>
          <button className="btn sm" onClick={() => setMkdir(true)}>
            + Folder
          </button>
          <button className="btn sm" onClick={() => fileInput.current?.click()}>
            <IconUpload size={14} /> Unggah
          </button>
          <input
            ref={fileInput}
            type="file"
            multiple
            style={{ display: "none" }}
            onChange={(e) => upload(e.target.files)}
          />
        </div>
      </div>
      {err ? <div className="err" style={{ marginTop: 12 }}>{err}</div> : null}
      {loading ? (
        <div className="empty">
          <Spinner /> Memuat…
        </div>
      ) : entries.length === 0 ? (
        <Empty>Folder kosong. Unggah berkas atau buat folder.</Empty>
      ) : (
        <div>
          {entries.map((e) => (
            <div className="file-row" key={e.path}>
              <button
                onClick={() => openFile(e)}
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 10,
                  background: "none",
                  border: 0,
                  color: "#ededed",
                  cursor: "pointer",
                  textAlign: "left",
                  font: "inherit",
                  minWidth: 0,
                }}
              >
                {e.is_dir ? <IconFolder /> : <IconFile />}
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{e.name}</span>
              </button>
              <span className="mono" style={{ color: "#8f8f8f" }}>
                {e.is_dir ? "—" : bytes(e.size)}
              </span>
              <span style={{ display: "flex", gap: 4, justifyContent: "flex-end" }}>
                {!e.is_dir ? (
                  <a
                    className="btn sm"
                    href={`/api/servers/${serverId}/files${qs({ path: e.path, download: "1" })}`}
                    title="Unduh"
                  >
                    <IconDownload size={14} />
                  </a>
                ) : null}
                <button
                  className="btn sm"
                  title="Ubah nama"
                  onClick={() => {
                    setRenaming(e);
                    setNewName(e.name);
                  }}
                >
                  ✎
                </button>
                <button className="btn sm" title="Hapus" onClick={() => remove(e)}>
                  <IconTrash size={14} />
                </button>
              </span>
            </div>
          ))}
        </div>
      )}

      <Modal
        open={!!editor}
        onClose={() => setEditor(null)}
        title={editor?.path || "Editor"}
        wide
        footer={
          <>
            <button className="btn" onClick={() => setEditor(null)}>Batal</button>
            <button className="btn pri" onClick={save} disabled={saving}>
              {saving ? "Menyimpan…" : "Simpan"}
            </button>
          </>
        }
      >
        <textarea
          className="textarea"
          style={{ minHeight: "52vh", fontFamily: "'JetBrains Mono', monospace", fontSize: 12 }}
          value={editor?.content || ""}
          onChange={(e) => setEditor((ed) => (ed ? { ...ed, content: e.target.value } : ed))}
          spellCheck={false}
        />
        <span className="hint">Editor teks dibatasi 2 MB. Berkas biner sebaiknya diunduh.</span>
      </Modal>

      <Modal
        open={!!renaming}
        onClose={() => setRenaming(null)}
        title="Ubah nama"
        footer={
          <>
            <button className="btn" onClick={() => setRenaming(null)}>Batal</button>
            <button className="btn pri" onClick={doRename}>Simpan</button>
          </>
        }
      >
        <Field label="Nama baru">
          <input className="input" value={newName} onChange={(e) => setNewName(e.target.value)} autoFocus />
        </Field>
      </Modal>

      <Modal
        open={mkdir}
        onClose={() => setMkdir(false)}
        title="Folder baru"
        footer={
          <>
            <button className="btn" onClick={() => setMkdir(false)}>Batal</button>
            <button className="btn pri" onClick={doMkdir}>Buat</button>
          </>
        }
      >
        <Field label="Nama folder">
          <input className="input" value={newDir} onChange={(e) => setNewDir(e.target.value)} autoFocus />
        </Field>
        <span className="hint">Dibuat di dalam: /{path || "volume"}</span>
      </Modal>
    </div>
  );
}
