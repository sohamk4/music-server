import { forwardRef } from "react";
import { STREAM_BASE } from "../lib/config";

type Props = { onError: (message: string) => void };

export const AudioPlayer = forwardRef<HTMLAudioElement, Props>(
  function AudioPlayer({ onError }, ref) {
    return (
      <audio
        ref={ref}
        preload="auto"
        controls
        onError={(e) => {
          const code = (e.currentTarget as HTMLAudioElement).error?.code;
          onError(`Audio error (code ${code}). Check the stream URL and server logs.`);
        }}
      />
    );
  },
);

export function streamUrl(songId: number) {
  return `${STREAM_BASE}/${encodeURIComponent(songId)}/stream`;
}