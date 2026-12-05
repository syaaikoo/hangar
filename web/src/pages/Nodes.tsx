import { useEffect, useState } from "react";
import { api } from "../lib/api";
import { bytes, pct } from "../lib/format";
import type { HostResourcesResponse } from "../lib/types";
import { useToast } from "../components/toast";
import { PageHeader, Spinner } from "../components/ui";
import { IconShield } from "../components/icons";

export function NodesPage() {
  const { push } = useToast();
  const [res, setRes] = useState<HostResourcesResponse | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const load = () =>
      api
        .get<HostResourcesResponse>("/host/resources")
        .then(setRes)
        .catch((e) => push(e.message, "error"))
        .finally(() => setLoading(false));
    void load();
    const t = setInterval(() => void load(), 5000);
    return () => clearInterval(t);
  }, [push]);

  return (
    <>
      <PageHeader title="Node" subtitle="MVP berjalan pada satu node lokal. Desain siap untuk multi-node." />
      {loading ? (
        <div className="empty">
          <Spinner /> Memuat…
        </div>
      ) : (
        <section className="card">
          <div className="ch">
            <div>
              <h2>node-lokal</h2>
              <div className="sub mono">Docker Engine lokal</div>
            </div>
            <span className="pill">
              <IconShield size={13} />
              {res?.docker.connected ? "Terhubung" : "Tidak terhubung"}
            </span>
          </div>
          <div className="body" style={{ gap: 0, paddingTop: 6 }}>
            <div className="kv">
              <span>CPU</span>
              <span className="mono">{res?.host.cpu_count ?? "—"} core · {pct(res?.host.cpu_percent ?? 0)}</span>
            </div>
            <div className="kv">
              <span>Memori</span>
              <span className="mono">{res ? `${bytes(res.host.mem_used)} / ${bytes(res.host.mem_total)}` : "—"}</span>
            </div>
            <div className="kv">
              <span>Disk</span>
              <span className="mono">{res ? `${bytes(res.host.disk_used)} / ${bytes(res.host.disk_total)}` : "—"}</span>
            </div>
            <div className="kv">
              <span>Dialokasikan</span>
              <span className="mono">{res ? `${res.allocated_cpu} core · ${res.allocated_mem_mb} MB` : "—"}</span>
            </div>
            <div className="kv">
              <span>Sisa kapasitas</span>
              <span className="mono">{res ? `${res.free_cpu} core · ${res.free_mem_mb} MB` : "—"}</span>
            </div>
            <div className="kv">
              <span>Docker</span>
              <span className="mono">
                {res?.docker.connected
                  ? `${res.docker.version} · ${res.docker.containers} kontainer`
                  : res?.docker.error || "tidak berjalan"}
              </span>
            </div>
          </div>
        </section>
      )}
      <div className="hint">
        Arsitektur engine terpisah per node. Untuk menambah node di masa depan, implementasikan antarmuka engine yang sama
        dan simpan field <code className="mono">node</code> pada server.
      </div>
    </>
  );
}
