import { useState, type FormEvent } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { useAuth } from "../lib/auth";
import { Logo } from "../components/icons";

export function SetupPage() {
  const { setup, health, user } = useAuth();
  const nav = useNavigate();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  if (user) return <Navigate to="/" replace />;
  if (health && !health.needs_setup) return <Navigate to="/login" replace />;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr("");
    if (password !== confirm) {
      setErr("Konfirmasi kata sandi tidak cocok.");
      return;
    }
    setBusy(true);
    try {
      await setup(username.trim(), password);
      nav("/", { replace: true });
    } catch (e: any) {
      setErr(e.message || "Gagal membuat admin.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="center-auth">
      <form className="card auth-card" onSubmit={submit}>
        <div className="auth-brand">
          <Logo size={32} /> Hangar
        </div>
        <div>
          <h1 style={{ fontSize: 20, fontWeight: 600, marginBottom: 4 }}>Siapkan panel</h1>
          <p className="foot">Buat akun admin pertama. Panel ini belum memiliki pengguna.</p>
        </div>
        {err ? <div className="err">{err}</div> : null}
        <label className="field">
          <span>Username</span>
          <input
            className="input"
            autoFocus
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            placeholder="admin"
            required
            minLength={3}
            maxLength={32}
          />
        </label>
        <label className="field">
          <span>Kata sandi</span>
          <input
            className="input"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="Minimal 8 karakter"
            required
            minLength={8}
          />
        </label>
        <label className="field">
          <span>Ulangi kata sandi</span>
          <input
            className="input"
            type="password"
            autoComplete="new-password"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            required
            minLength={8}
          />
        </label>
        <button className="btn pri" type="submit" disabled={busy}>
          {busy ? "Membuat…" : "Buat admin & masuk"}
        </button>
        <p className="foot" style={{ textAlign: "center" }}>
          Open-source · MIT · Docker Engine lokal
        </p>
      </form>
    </div>
  );
}

export function LoginPage() {
  const { login, health, user } = useAuth();
  const nav = useNavigate();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  if (user) return <Navigate to="/" replace />;
  if (health && health.needs_setup) return <Navigate to="/setup" replace />;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      await login(username.trim(), password);
      nav("/", { replace: true });
    } catch (e: any) {
      setErr(e.message || "Gagal masuk.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="center-auth">
      <form className="card auth-card" onSubmit={submit}>
        <div className="auth-brand">
          <Logo size={32} /> Hangar
        </div>
        <div>
          <h1 style={{ fontSize: 20, fontWeight: 600, marginBottom: 4 }}>Masuk</h1>
          <p className="foot">Panel kontrol server game & aplikasi berbasis Docker.</p>
        </div>
        {err ? <div className="err">{err}</div> : null}
        <label className="field">
          <span>Username</span>
          <input
            className="input"
            autoFocus
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            required
          />
        </label>
        <label className="field">
          <span>Kata sandi</span>
          <input
            className="input"
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
        </label>
        <button className="btn pri" type="submit" disabled={busy}>
          {busy ? "Masuk…" : "Masuk"}
        </button>
        {health && !health.docker.connected ? (
          <div className="err">
            Docker tidak terdeteksi: {health.docker.error || "daemon tidak berjalan"}. Panel tetap bisa dibuka,
            tetapi server tidak dapat dibuat sampai Docker aktif.
          </div>
        ) : null}
      </form>
    </div>
  );
}
