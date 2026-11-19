type Props = {
  room: string; onRoomChange: (v: string) => void;
  status: "disconnected" | "connecting" | "connected" | "error";
  onConnect: () => void; onDisconnect: () => void;
};

export function ConnectionBar(p: Props) {
  const connected = p.status === "connected" || p.status === "connecting";
  return (
    <div className="row">
      <input
        type="text" value={p.room} placeholder="room name"
        onChange={(e) => p.onRoomChange(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && p.onConnect()}
      />
      <button onClick={p.onConnect} disabled={connected}>Connect</button>
      <button onClick={p.onDisconnect} disabled={!connected}>Disconnect</button>
    </div>
  );
}