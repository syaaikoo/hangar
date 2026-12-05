import { useEffect, useState } from "react";
import { api } from "../lib/api";
import type { Server, Template } from "../lib/types";
import { useToast } from "./toast";
import { Field, Modal } from "./ui";

const emptyEnv: { k: string; v: string }[] = [];

export function CreateServerModal({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: (s: Server) => void;
}) {
  const { push } = useToast();
  const [templates, setTemplates] = useState<Template[]>([]);
  const [tplId, setTplId] = useState("");
  const [name, setName] = useState("");
  const [port, setPort] = useState("");
  const [cpu, setCpu] = useState("");
  const [mem, setMem] = useState("");
  const [pids, setPids] = useState("");
  const [env, setEnv] = useState(emptyEnv);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    if (!open || loaded) return;
    api
      .get<Template[]>("/templates")
      .then((t) => {
        setTemplates(t);
        setLoaded(true);
        if (t.length) applyTemplate(t[0]);
      })
      .catch((e) => setErr(e.message));
  }, [open, loaded]);

  function applyTemplate(t: Template) {
    setTplId(t.id);
    setName((prev) => prev || `${t.id}-1`);
    setPort(String(t.port.container));
    setCpu(String(t.cpu));
    setMem(String(t.memory_mb));
    setPids(String(t.pids_limit));
    setEnv(Object.entries(t.env || {}).map(([k, v]) => ({ k, v })));
    setErr("");
  }

  function onSelect(id: string) {
    const t = templates.find((x) => x.id === id);
    if (t) {
      setName("");
      applyTemplate(t);
    }
  }

  async function submit() {
    setErr("");
    if (!tplId) {
      setErr("Pilih template.");
      return;
    }
    setBusy(true);
    try {
      const envObj: Record<string, string> = {};
      for (const row of env) {
        if (row.k.trim()) envObj[row.k.trim()] = row.v;
      }
      const s = await api.post<Server>("/servers", {
        name: name.trim(),
        template_id: tplId,
        port: Number(port),
        cpu: Number(cpu),
        memory_mb: Number(mem),
        pids_limit: Number(pids),
        env: envObj,
      });
      push(`Server "${s.name}" dibuat.`, "success");
      onCreated(s);
      onClose();
    } catch (e: any) {
      setErr(e.message || "Gagal membuat server.");
    } finally {
      setBusy(false);
    }
  }

  const selected = templates.find((t) => t.id === tplId);

  return (
    <Modal
      open={open}
      onClose={() => !busy && onClose()}
      title="Server baru"
      wide
      footer={
        <>
          <button className="btn" onClick={onClose} disabled={busy}>
            Batal
          </button>
          <button className="btn pri" onClick={submit} disabled={busy}>
            {busy ? "Menyiapkan…" : "Buat server"}
          </button>
        </>
      }
    >
      {err ? <div className="err">{err}</div> : null}
      <Field label="Template">
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit,minmax(150px,1fr))", gap: 10 }}>
          {templates.map((t) => (
            <button
              key={t.id}
              type="button"
              className="btn"
              onClick={() => onSelect(t.id)}
              style={{
                height: "auto",
                padding: 12,
                flexDirection: "column",
                alignItems: "flex-start",
                gap: 4,
                borderColor: t.id === tplId ? "#4a4a4a" : undefined,
                background: t.id === tplId ? "#1a1a1a" : undefined,
                textAlign: "left",
              }}
            >
              <span style={{ fontWeight: 600 }}>{t.name}</span>
              <span className="foot" style={{ whiteSpace: "normal" }}>
                {t.category} · {t.image}
              </span>
            </button>
          ))}
        </div>
      </Field>
      {selected ? <div className="hint">{selected.description}</div> : null}
      <div className="form-grid">
        <Field label="Nama server">
          <input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="mc-survival" />
        </Field>
        <Field label={`Port host (${selected?.port.protocol || "tcp"})`}>
          <input className="input" type="number" value={port} onChange={(e) => setPort(e.target.value)} />
        </Field>
        <Field label="Batas CPU (core)">
          <input className="input" type="number" step="0.1" min="0.1" value={cpu} onChange={(e) => setCpu(e.target.value)} />
        </Field>
        <Field label="Batas memori (MB)">
          <input className="input" type="number" step="64" min="64" value={mem} onChange={(e) => setMem(e.target.value)} />
        </Field>
        <Field label="Batas PID">
          <input className="input" type="number" step="16" min="16" value={pids} onChange={(e) => setPids(e.target.value)} />
        </Field>
        <Field label="Volume">
          <input className="input" value={selected?.mount_path || ""} readOnly />
        </Field>
      </div>
      <div className="field">
        <label>Environment (opsional)</label>
        <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
          {env.map((row, i) => (
            <div key={i} style={{ display: "grid", gridTemplateColumns: "1fr 1.4fr auto", gap: 8 }}>
              <input
                className="input"
                placeholder="KEY"
                value={row.k}
                onChange={(e) => setEnv(env.map((r, j) => (j === i ? { ...r, k: e.target.value } : r)))}
              />
              <input
                className="input"
                placeholder="value"
                value={row.v}
                onChange={(e) => setEnv(env.map((r, j) => (j === i ? { ...r, v: e.target.value } : r)))}
              />
              <button className="btn sm" type="button" onClick={() => setEnv(env.filter((_, j) => j !== i))}>
                ✕
              </button>
            </div>
          ))}
          <button className="btn sm" type="button" onClick={() => setEnv([...env, { k: "", v: "" }])}>
            + Variabel
          </button>
        </div>
      </div>
      {busy ? (
        <div className="hint">
          Menarik image dan membuat kontainer. Untuk image besar ini bisa memakan waktu beberapa menit.
        </div>
      ) : null}
    </Modal>
  );
}
