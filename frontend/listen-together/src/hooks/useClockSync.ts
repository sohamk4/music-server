import { useCallback, useRef, useState } from "react";

export function useClockSync() {
  const offsetRef = useRef(0);
  const [offsetMs, setOffsetMs] = useState(0);

  const updateFromServerNow = useCallback((serverNowRFC3339?: string) => {
    if (!serverNowRFC3339) return;
    const serverNow = Date.parse(serverNowRFC3339);
    if (!Number.isFinite(serverNow)) return;
    const next = serverNow - Date.now();
    offsetRef.current = next;
    setOffsetMs(next); // for display; audio path reads offsetRef synchronously
  }, []);

  const serverNowMs = useCallback(() => Date.now() + offsetRef.current, []);

  return { offsetMs, updateFromServerNow, serverNowMs };
}