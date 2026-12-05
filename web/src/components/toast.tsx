import { createContext, useCallback, useContext, useState, type ReactNode } from "react";

type Kind = "info" | "error" | "success";
interface ToastItem {
  id: number;
  message: string;
  kind: Kind;
}

interface ToastAPI {
  push: (message: string, kind?: Kind) => void;
}

const ToastCtx = createContext<ToastAPI>({ push: () => {} });

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const push = useCallback((message: string, kind: Kind = "info") => {
    const id = Date.now() + Math.random();
    setItems((prev) => [...prev, { id, message, kind }]);
    setTimeout(() => {
      setItems((prev) => prev.filter((t) => t.id !== id));
    }, 4200);
  }, []);
  return (
    <ToastCtx.Provider value={{ push }}>
      {children}
      <div className="toast-wrap">
        {items.map((t) => (
          <div key={t.id} className="toast" role="status">
            <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
              <i className={`dot ${t.kind === "error" ? "o" : ""}`} />
              <span>{t.message}</span>
            </div>
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  );
}

export function useToast() {
  return useContext(ToastCtx);
}
