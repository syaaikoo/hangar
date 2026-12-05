export function wsURL(path: string): string {
  const proto = location.protocol === "https:" ? "wss" : "ws";
  return `${proto}://${location.host}${path}`;
}

export interface ConsoleHandlers {
  onLine: (line: string) => void;
  onSystem: (text: string) => void;
  onOpen?: () => void;
  onClose?: () => void;
}

export function openConsole(serverID: string, h: ConsoleHandlers): { send: (cmd: string) => void; close: () => void } {
  const ws = new WebSocket(wsURL(`/api/servers/${serverID}/console`));
  ws.onopen = () => h.onOpen?.();
  ws.onmessage = (ev) => {
    const raw = typeof ev.data === "string" ? ev.data : "";
    // Backend sends either raw log chunks or JSON system notices.
    if (raw.startsWith("{")) {
      try {
        const msg = JSON.parse(raw);
        if (msg.type === "system") {
          h.onSystem(msg.data);
          return;
        }
      } catch {
        /* fallthrough to line */
      }
    }
    h.onLine(raw);
  };
  ws.onclose = () => h.onClose?.();
  ws.onerror = () => h.onClose?.();
  return {
    send: (cmd: string) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(cmd);
    },
    close: () => ws.close(),
  };
}

export function openStats(
  serverID: string,
  onMsg: (msg: { status: string; stats: any }) => void,
): () => void {
  const ws = new WebSocket(wsURL(`/api/servers/${serverID}/stats`));
  ws.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data);
      onMsg(msg);
    } catch {
      /* ignore */
    }
  };
  return () => ws.close();
}
