import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { bytes, pct } from "../lib/format";
import type { HostResourcesResponse } from "../lib/types";
import { useToast } from "../components/toast";
import { Field, PageHeader } from "../components/ui";

export function SettingsPage() {
  const { user, health, logout } = useAuth();
  const nav = useNavigate();
  const { push } = useToast();
  const [res, setRes] = useState<HostResourcesResponse | null>(null);
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.get<HostResourcesResponse>("/host/resources").then(setRes).catch(() => undefined);
  }, []);

  async function changePassword() {
    if (next !== confirm) {
      push("Konfirmasi kata sandi tidak cocok.", "error");
      return;
    }
    setBusy(true);
    try {
      await api.post("/me/password", { current_password: current, new_password: next });
      push("Kata sandi diperbarui.", "success");
      setCurrent("");
      setNext("");
      setConfirm("");
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <PageHeader title="Pengaturan" subtitle="Informasi sistem dan akun Anda." />

      <div className="grid">
        <div className="col">
          <section className="card">
            <div className="ch">
              <h2>Akun</h2>
              <span className="pill">{user?.role === "admin" ? "Admin" : "Pengguna"}</span>
            </div>
            <div className="body">
              <div className="kv">
                <span>Username</span>
                <span className="mono">{user?.username}</span>
              </div>
              <div className="kv">
                <span>Peran</span>
                <span className="mono">{user?.role}</span>
              </div>
              <div style={{ display: "flex", justifyContent: "flex-end", paddingTop: 4 }}>
                <button
                  className="btn"
                  onClick={async () => {
                    await logout();
                    nav("/login");
                  }}
                >
                  Keluar dari akun
                </button>
              </div>
            </div>
          </section>

          <section className="card">
            <div className="ch">
              <h2>Ubah kata sandi</h2>
            </div>
            <div className="body">
              <Field label="Kata sandi saat ini">
                <input className="input" type="password" value={current} onChange={(e) => setCurrent(e.target.value)} />
              </Field>
              <Field label="Kata sandi baru" hint="Minimal 8 karakter.">
                <input className="input" type="password" value={next} onChange={(e) => setNext(e.target.value)} />
              </Field>
              <Field label="Ulangi kata sandi baru">
                <input className="input" type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} />
              </Field>
              <div>
                <button className="btn pri" onClick={changePassword} disabled={busy}>
                  {busy ? "Menyimpan…" : "Simpan kata sandi"}
                </button>
              </div>
            </div>
          </section>
        </div>

        <div className="col">
          <section className="card">
            <div className="ch">
              <h2>Sistem</h2>
            </div>
            <div className="body" style={{ gap: 0, paddingTop: 6 }}>
              <div className="kv">
                <span>Versi Hangar</span>
                <span className="mono">v{health?.version}</span>
              </div>
              <div className="kv">
                <span>Lisensi</span>
                <span className="mono">MIT</span>
              </div>
              <div className="kv">
                <span>Data dir</span>
                <span className="mono" style={{ wordBreak: "break-all", textAlign: "right" }}>{health?.data_dir || "—"}</span>
              </div>
              <div className="kv">
                <span>Docker</span>
                <span className="mono">{health?.docker.connected ? `Terhubung · ${health.docker.version}` : "Tidak terhubung"}</span>
              </div>
              <div className="kv">
                <span>Docker host</span>
                <span className="mono" style={{ wordBreak: "break-all", textAlign: "right" }}>{health?.docker.host}</span>
              </div>
              <div className="kv">
                <span>Kontainer</span>
                <span className="mono">{health?.docker.containers ?? 0} total · {health?.docker.containers_running ?? 0} berjalan</span>
              </div>
            </div>
          </section>

          <section className="card">
            <div className="ch">
              <h2>Sumber daya host</h2>
            </div>
            <div className="body" style={{ gap: 0, paddingTop: 6 }}>
              <div className="kv">
                <span>CPU</span>
                <span className="mono">{res?.host.cpu_count ?? "—"} core · {pct(res?.host.cpu_percent ?? 0)} terpakai</span>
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
                <span>Sisa</span>
                <span className="mono">{res ? `${res.free_cpu} core · ${res.free_mem_mb} MB` : "—"}</span>
              </div>
            </div>
          </section>
        </div>
      </div>
    </>
  );
}
