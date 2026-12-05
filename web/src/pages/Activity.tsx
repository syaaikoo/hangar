import { useCallback, useEffect, useState } from "react";
import { api } from "../lib/api";
import { fmtDate } from "../lib/format";
import type { Activity } from "../lib/types";
import { useToast } from "../components/toast";
import { Empty, PageHeader, Spinner } from "../components/ui";

export function ActivityPage() {
  const { push } = useToast();
  const [items, setItems] = useState<Activity[]>([]);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      setItems(await api.get<Activity[]>("/activity?limit=200"));
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => {
    void load();
    const t = setInterval(() => void load(), 8000);
    return () => clearInterval(t);
  }, [load]);

  return (
    <>
      <PageHeader title="Log aktivitas" subtitle="Jejak audit tindakan pengguna dan server." />
      <section className="card">
        <div className="ch">
          <h2>Aktivitas terbaru</h2>
          <span className="foot">{items.length} entri</span>
        </div>
        {loading ? (
          <div className="empty">
            <Spinner /> Memuat…
          </div>
        ) : items.length === 0 ? (
          <Empty>Belum ada aktivitas.</Empty>
        ) : (
          <div>
            {items.map((a) => (
              <div className="file-row" key={a.id} style={{ gridTemplateColumns: "180px 160px 1fr 170px" }}>
                <span className="mono" style={{ color: "#ededed" }}>{a.action}</span>
                <span className="foot">{a.username || "sistem"}</span>
                <span style={{ overflow: "hidden", textOverflow: "ellipsis" }}>{a.detail}</span>
                <span className="foot" style={{ textAlign: "right" }}>{fmtDate(a.created_at)}</span>
              </div>
            ))}
          </div>
        )}
      </section>
    </>
  );
}
