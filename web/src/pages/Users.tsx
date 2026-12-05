import { useCallback, useEffect, useState } from "react";
import { api } from "../lib/api";
import { fmtDate, initials } from "../lib/format";
import type { User } from "../lib/types";
import { useAuth } from "../lib/auth";
import { useToast } from "../components/toast";
import { Empty, Field, Modal, PageHeader, Spinner } from "../components/ui";
import { IconPlus, IconTrash } from "../components/icons";

export function UsersPage() {
  const { user: me } = useAuth();
  const { push } = useToast();
  const [users, setUsers] = useState<User[]>([]);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState("user");
  const [busy, setBusy] = useState(false);
  const [resetFor, setResetFor] = useState<User | null>(null);
  const [newPass, setNewPass] = useState("");

  const load = useCallback(async () => {
    try {
      setUsers(await api.get<User[]>("/users"));
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => {
    void load();
  }, [load]);

  if (me?.role !== "admin") {
    return <Empty>Halaman ini hanya untuk admin.</Empty>;
  }

  async function create() {
    setBusy(true);
    try {
      await api.post("/users", { username: username.trim(), password, role });
      push("Pengguna dibuat.", "success");
      setCreating(false);
      setUsername("");
      setPassword("");
      setRole("user");
      void load();
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setBusy(false);
    }
  }

  async function changeRole(u: User) {
    const next = u.role === "admin" ? "user" : "admin";
    try {
      await api.patch(`/users/${u.id}`, { role: next });
      push(`Peran ${u.username} → ${next}.`, "success");
      void load();
    } catch (e: any) {
      push(e.message, "error");
    }
  }

  async function resetPassword() {
    if (!resetFor) return;
    setBusy(true);
    try {
      await api.patch(`/users/${resetFor.id}`, { password: newPass });
      push("Kata sandi direset.", "success");
      setResetFor(null);
      setNewPass("");
    } catch (e: any) {
      push(e.message, "error");
    } finally {
      setBusy(false);
    }
  }

  async function remove(u: User) {
    if (!confirm(`Hapus pengguna ${u.username}?`)) return;
    try {
      await api.del(`/users/${u.id}`);
      push("Pengguna dihapus.", "success");
      void load();
    } catch (e: any) {
      push(e.message, "error");
    }
  }

  return (
    <>
      <PageHeader title="Pengguna" subtitle="Kelola akun dan peran admin/user.">
        <button className="btn pri" onClick={() => setCreating(true)}>
          <IconPlus /> Pengguna baru
        </button>
      </PageHeader>

      <section className="card">
        <div className="ch">
          <h2>{users.length} pengguna</h2>
        </div>
        {loading ? (
          <div className="empty">
            <Spinner /> Memuat…
          </div>
        ) : (
          <div>
            {users.map((u) => (
              <div className="file-row" key={u.id} style={{ gridTemplateColumns: "1fr 120px 150px 220px" }}>
                <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
                  <div className="av">{initials(u.username)}</div>
                  <div>
                    <div className="nm">{u.username}</div>
                    <div className="sub mono" style={{ fontSize: 11 }}>{u.id}</div>
                  </div>
                </div>
                <span className="pill">{u.role === "admin" ? "Admin" : "Pengguna"}</span>
                <span className="foot">{fmtDate(u.created_at)}</span>
                <span style={{ display: "flex", gap: 4, justifyContent: "flex-end" }}>
                  <button className="btn sm" onClick={() => changeRole(u)}>
                    {u.role === "admin" ? "Jadikan user" : "Jadikan admin"}
                  </button>
                  <button className="btn sm" onClick={() => setResetFor(u)}>
                    Reset sandi
                  </button>
                  <button className="btn sm" onClick={() => remove(u)} disabled={u.id === me?.id} title="Hapus">
                    <IconTrash size={14} />
                  </button>
                </span>
              </div>
            ))}
          </div>
        )}
      </section>

      <Modal
        open={creating}
        onClose={() => setCreating(false)}
        title="Pengguna baru"
        footer={
          <>
            <button className="btn" onClick={() => setCreating(false)}>Batal</button>
            <button className="btn pri" onClick={create} disabled={busy}>Buat</button>
          </>
        }
      >
        <Field label="Username">
          <input className="input" value={username} onChange={(e) => setUsername(e.target.value)} />
        </Field>
        <Field label="Kata sandi" hint="Minimal 8 karakter.">
          <input className="input" type="password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <Field label="Peran">
          <select className="select" value={role} onChange={(e) => setRole(e.target.value)}>
            <option value="user">Pengguna</option>
            <option value="admin">Admin</option>
          </select>
        </Field>
      </Modal>

      <Modal
        open={!!resetFor}
        onClose={() => setResetFor(null)}
        title={`Reset sandi: ${resetFor?.username || ""}`}
        footer={
          <>
            <button className="btn" onClick={() => setResetFor(null)}>Batal</button>
            <button className="btn pri" onClick={resetPassword} disabled={busy}>Simpan</button>
          </>
        }
      >
        <Field label="Kata sandi baru">
          <input className="input" type="password" value={newPass} onChange={(e) => setNewPass(e.target.value)} />
        </Field>
      </Modal>
    </>
  );
}
