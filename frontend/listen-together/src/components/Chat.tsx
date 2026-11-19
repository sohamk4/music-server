import { useEffect, useRef, useState } from "react";

export type ChatEntry = { id: number; kind: "user" | "sys" | "err"; text: string };

type Props = {
  entries: ChatEntry[];
  disabled: boolean;
  onSend: (text: string) => void;
};

export function Chat({ entries, disabled, onSend }: Props) {
  const [text, setText] = useState("");
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    boxRef.current?.scrollTo({ top: boxRef.current.scrollHeight });
  }, [entries]);

  const submit = () => {
    const t = text.trim();
    if (!t) return;
    onSend(t);
    setText("");
  };

  return (
    <>
      <div className="chat" ref={boxRef}>
        {entries.map((e) => (
          <div key={e.id} className={`msg ${e.kind}`}>{e.text}</div>
        ))}
      </div>
      <div className="row">
        <input
          type="text" value={text} disabled={disabled}
          placeholder="say something…"
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && submit()}
        />
        <button disabled={disabled} onClick={submit}>Send</button>
      </div>
    </>
  );
}