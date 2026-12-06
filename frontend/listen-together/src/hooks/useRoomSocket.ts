import { useCallback, useEffect, useRef, useState } from "react";
import { WS_PATH } from "../lib/config";
import { API_BASE } from "../lib/config";
import { useAuth } from "./useAuth";
import type { InboundMessage, OutboundMessage } from "../lib/types";

type Status = "disconnected" | "connecting" | "connected" | "error";

type Handlers = {
  onPlayback?: (msg: any) => void;
  onChat?: (msg: any) => void;
  onSysLog?: (text: string) => void;
  onErrorLog?: (text: string) => void;
};

export function useRoomSocket(handlers: Handlers) {
  const { token, logout } = useAuth();
  const [status, setStatus] = useState<Status>("disconnected");
  const wsRef = useRef<WebSocket | null>(null);
  const handlersRef = useRef(handlers);
  handlersRef.current = handlers;

  const connect = useCallback(async (room: string) => {
    if (!room) return;
    if (!token) {
      setStatus("error");
      handlersRef.current.onErrorLog?.("Sign in again before connecting to a listening room.");
      return;
    }

    wsRef.current?.close();

    setStatus("connecting");
    let ticketResponse: Response;
    try {
      ticketResponse = await fetch(`${API_BASE}/ws-ticket`, {
        method: "POST",
        headers: { Authorization: `Bearer ${token}`, Accept: "application/json" },
      });
    } catch {
      setStatus("error");
      handlersRef.current.onErrorLog?.("Could not reach the server to authenticate the WebSocket.");
      return;
    }
    const ticketData: unknown = await ticketResponse.json().catch(() => null);
    const ticket = ticketData && typeof ticketData === "object"
      ? (ticketData as { ticket?: unknown }).ticket
      : null;
    if (!ticketResponse.ok || typeof ticket !== "string" || !ticket) {
      setStatus("error");
      handlersRef.current.onErrorLog?.(ticketResponse.status === 401
        ? "Your session expired. Please sign in again."
        : "The server could not authorize the WebSocket connection.");
      if (ticketResponse.status === 401) logout();
      return;
    }

    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(
      `${proto}//${location.host}${WS_PATH}?room=${encodeURIComponent(room)}&ticket=${encodeURIComponent(ticket)}`,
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
      if (ev.code === 1008 || ev.code === 4401) {
        handlersRef.current.onErrorLog?.("WebSocket authentication failed. Please sign in again.");
        logout();
      }
      handlersRef.current.onSysLog?.(`disconnected (${ev.code})`);
      if (wsRef.current === ws) wsRef.current = null;
    };

    ws.onerror = () => setStatus("error");
  }, [token, logout]);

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
