import { useEffect, useState } from "react";
import { api } from "../lib/api";
import type { Template } from "../lib/types";
import { CreateServerModal } from "../components/CreateServerModal";
import { useToast } from "../components/toast";
import { Empty, PageHeader, Spinner } from "../components/ui";
import { IconPlus } from "../components/icons";

export function TemplatesPage() {
  const { push } = useToast();
  const [templates, setTemplates] = useState<Template[]>([]);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    api
      .get<Template[]>("/templates")
      .then(setTemplates)
      .catch((e) => push(e.message, "error"))
      .finally(() => setLoading(false));
  }, [push]);

  return (
    <>
      <PageHeader title="Image & Template" subtitle="Blueprint YAML untuk membuat server baru.">
        <button className="btn pri" onClick={() => setCreating(true)}>
          <IconPlus /> Server baru
        </button>
      </PageHeader>

      <div className="hint">
        Tambahkan template kustom sebagai berkas <code className="mono">.yaml</code> di{" "}
        <code className="mono">DATA_DIR/templates</code>. Template dengan id sama akan menimpa bawaan.
      </div>

      {loading ? (
        <div className="empty">
          <Spinner /> Memuat…
        </div>
      ) : templates.length === 0 ? (
        <Empty>Belum ada template.</Empty>
      ) : (
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill,minmax(300px,1fr))", gap: 16 }}>
          {templates.map((t) => (
            <section className="card" key={t.id}>
              <div className="ch">
                <div>
                  <h2>{t.name}</h2>
                  <div className="sub mono" style={{ fontSize: 11 }}>{t.id}</div>
                </div>
                <span className="pill">{t.category}</span>
              </div>
              <div className="body" style={{ gap: 10 }}>
                <p className="foot">{t.description}</p>
                <div className="kv">
                  <span>Image</span>
                  <span className="mono">{t.image}</span>
                </div>
                <div className="kv">
                  <span>Port</span>
                  <span className="mono">
                    {t.port.container}/{t.port.protocol}
                  </span>
                </div>
                <div className="kv">
                  <span>CPU · RAM</span>
                  <span className="mono">
                    {t.cpu} core · {t.memory_mb} MB
                  </span>
                </div>
                <div className="kv">
                  <span>Mount</span>
                  <span className="mono">{t.mount_path}</span>
                </div>
                <div className="kv">
                  <span>Pengguna</span>
                  <span className="mono">{t.user || "1000:1000"}</span>
                </div>
                <details>
                  <summary className="foot" style={{ cursor: "pointer" }}>
                    {Object.keys(t.env || {}).length} variabel environment
                  </summary>
                  <div style={{ marginTop: 8 }}>
                    {Object.entries(t.env || {}).map(([k, v]) => (
                      <div className="kv" key={k}>
                        <span className="mono" style={{ fontSize: 11 }}>{k}</span>
                        <span className="mono" style={{ fontSize: 11, textAlign: "right", wordBreak: "break-all" }}>
                          {v || "—"}
                        </span>
                      </div>
                    ))}
                  </div>
                </details>
              </div>
            </section>
          ))}
        </div>
      )}

      <CreateServerModal open={creating} onClose={() => setCreating(false)} onCreated={() => undefined} />
    </>
  );
}
