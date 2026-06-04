import { useEffect } from "react";

interface WsEvent {
  event: string;
  payload: unknown;
  timestamp: string;
}

export function useWs(onEvent: (event: WsEvent) => void) {
  useEffect(() => {
    const protocol = window.location.protocol === "https:" ? "wss" : "ws";
    const socket = new WebSocket(`${protocol}://${window.location.host}/ws`);

    socket.onmessage = (msg) => {
      try {
        const parsed = JSON.parse(msg.data) as WsEvent;
        onEvent(parsed);
      } catch {
        // ignore malformed payloads
      }
    };

    return () => {
      socket.close();
    };
  }, [onEvent]);
}
