import { Navigate, Route, Routes } from "react-router-dom";
import { useAuth } from "./lib/auth";
import { Layout } from "./components/Layout";
import { Spinner } from "./components/ui";
import { LoginPage, SetupPage } from "./pages/Auth";
import { OverviewPage } from "./pages/Overview";
import { ServersPage } from "./pages/Servers";
import { ServerDetailPage } from "./pages/ServerDetail";
import { TemplatesPage } from "./pages/Templates";
import { BackupsPage } from "./pages/Backups";
import { UsersPage } from "./pages/Users";
import { ActivityPage } from "./pages/Activity";
import { SettingsPage } from "./pages/Settings";
import { NodesPage } from "./pages/Nodes";

function RequireAuth({ children }: { children: React.ReactNode }) {
  const { user, health, loading } = useAuth();
  if (loading) {
    return (
      <div className="center-auth">
        <Spinner size={28} />
      </div>
    );
  }
  if (!user) {
    return <Navigate to={health?.needs_setup ? "/setup" : "/login"} replace />;
  }
  return <>{children}</>;
}

export default function App() {
  const { loading } = useAuth();
  if (loading) {
    return (
      <div className="center-auth">
        <Spinner size={28} />
      </div>
    );
  }
  return (
    <Routes>
      <Route path="/setup" element={<SetupPage />} />
      <Route path="/login" element={<LoginPage />} />
      <Route
        element={
          <RequireAuth>
            <Layout />
          </RequireAuth>
        }
      >
        <Route index element={<OverviewPage />} />
        <Route path="/servers" element={<ServersPage />} />
        <Route path="/servers/:id" element={<ServerDetailPage />} />
        <Route path="/templates" element={<TemplatesPage />} />
        <Route path="/backups" element={<BackupsPage />} />
        <Route path="/nodes" element={<NodesPage />} />
        <Route path="/users" element={<UsersPage />} />
        <Route path="/activity" element={<ActivityPage />} />
        <Route path="/settings" element={<SettingsPage />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
