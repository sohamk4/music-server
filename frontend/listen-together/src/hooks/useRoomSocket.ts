import { useCallback, useEffect, useRef, useState } from "react";
import { WS_PATH } from "../lib/config";
import type { InboundMessage, OutboundMessage } from "../lib/types";

type Status = "disconnected" | "connecting" | "connected" | "error";

type Handlers = {
  onPlayback?: (msg: any) => void;
  onChat?: (msg: any) => void;
  onSysLog?: (text: string) => void;
  onErrorLog?: (text: string) => void;
};

export function useRoomSocket(handlers: Handlers) {
  const [status, setStatus] = useState<Status>("disconnected");
  const wsRef = useRef<WebSocket | null>(null);
  const handlersRef = useRef(handlers);
  handlersRef.current = handlers;

  const connect = useCallback((room: string) => {
    if (!room) return;

    wsRef.current?.close();

    setStatus("connecting");
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(
      `${proto}//${location.host}${WS_PATH}?room=${encodeURIComponent(room)}`,
    );
    wsRef.current = ws;

    ws.onopen = () => {
      setStatus("connected");
      handlersRef.current.onSysLog?.(`joined room "${room}"`);
      ws.send(JSON.stringify({ type: "state" }));
    };

    ws.onmessage = (ev) => {
      let msg: InboundMessage;
      try { msg = JSON.parse(ev.data); } catch { return; }

      if (msg.type === "playback") handlersRef.current.onPlayback?.(msg);
      else if (msg.type === "chat") handlersRef.current.onChat?.(msg);
      else if (msg.type === "error")
        handlersRef.current.onErrorLog?.(
          `error: ${(msg as any).error ?? "unknown"}`,
        );
    };

    ws.onclose = (ev) => {
      setStatus("disconnected");
      handlersRef.current.onSysLog?.(`disconnected (${ev.code})`);
      if (wsRef.current === ws) wsRef.current = null;
    };

    ws.onerror = () => setStatus("error");
  }, []);

  const disconnect = useCallback(() => {
    wsRef.current?.close(1000, "user");
    wsRef.current = null;
    setStatus("disconnected");
  }, []);

  const send = useCallback((payload: OutboundMessage) => {
    const ws = wsRef.current;
    if (!ws || ws.readyState !== WebSocket.OPEN) return false;
    ws.send(JSON.stringify(payload));
    return true;
  }, []);

  useEffect(() => () => wsRef.current?.close(), []);
  return { status, connect, disconnect, send };
}