import { NavLink } from "react-router-dom";
import { useAuth } from "../lib/auth";
import { initials } from "../lib/format";
import {
  IconActivity,
  IconBackup,
  IconGrid,
  IconLayers,
  IconNode,
  IconServer,
  IconSettings,
  IconUsers,
  Logo,
} from "./icons";

const items = [
  { to: "/", label: "Ikhtisar", icon: IconGrid, end: true, admin: false },
  { to: "/servers", label: "Server", icon: IconServer, end: false, admin: false },
  { to: "/nodes", label: "Node", icon: IconNode, end: false, admin: false },
  { to: "/templates", label: "Image & Template", icon: IconLayers, end: false, admin: false },
  { to: "/backups", label: "Cadangan", icon: IconBackup, end: false, admin: false },
];
const sysItems = [
  { to: "/users", label: "Pengguna", icon: IconUsers, end: false, admin: true },
  { to: "/activity", label: "Log aktivitas", icon: IconActivity, end: false, admin: false },
  { to: "/settings", label: "Pengaturan", icon: IconSettings, end: false, admin: false },
];

export function Sidebar() {
  const { user, health } = useAuth();
  const docker = health?.docker;

  return (
    <aside className="side">
      <div className="brand">
        <Logo />
        Hangar
      </div>
      <div className="lbl sec hide">Kelola</div>
      {items.map((it) => (
        <NavLink
          key={it.to}
          to={it.to}
          end={it.end}
          className={({ isActive }) => `nav ${isActive ? "on" : ""}`}
        >
          <it.icon />
          {it.label}
        </NavLink>
      ))}
      <div className="lbl sec hide">Sistem</div>
      {sysItems
        .filter((it) => !it.admin || user?.role === "admin")
        .map((it) => (
          <NavLink
            key={it.to}
            to={it.to}
            end={it.end}
            className={({ isActive }) => `nav ${isActive ? "on" : ""}`}
          >
            <it.icon />
            {it.label}
          </NavLink>
        ))}
      <div className="sp hide" />
      <div className="dock hide">
        <span className="lbl">Docker Engine</span>
        <span className="mono" style={{ color: "#ededed" }}>
          {docker?.connected
            ? `${docker.version || "?"} · ${docker.containers} kontainer`
            : "Tidak terhubung"}
        </span>
        <span className="foot" style={{ display: "flex", alignItems: "center", gap: 7 }}>
          <i className={`dot ${docker?.connected ? "" : "o"}`} style={{ display: "inline-block" }} />
          {docker?.connected
            ? `Terhubung · ${docker.host.replace(/^unix:\/\//, "").replace(/^npipe:\/\//, "")}`
            : "Docker tidak berjalan"}
        </span>
      </div>
      <div className="user hide">
        <div className="av">{initials(user?.username || "?")}</div>
        <div style={{ minWidth: 0 }}>
          <div style={{ fontWeight: 500, overflow: "hidden", textOverflow: "ellipsis" }}>{user?.username}</div>
          <div className="foot">
            {user?.role === "admin" ? "Admin" : "Pengguna"} · v{health?.version || "1.0.0"} · MIT
          </div>
        </div>
      </div>
    </aside>
  );
}
