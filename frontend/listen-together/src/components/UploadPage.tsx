import { useEffect, useState, type ChangeEvent, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useAuth } from "../hooks/useAuth";
import { API_BASE } from "../lib/config";

const AUDIO_ACCEPT = ".mp3,.wav,.ogg,.oga,.m4a,.aac,.flac,.opus,.webm,audio/*";
const IMAGE_ACCEPT = "image/png,image/jpeg,image/webp,image/gif";
const AUDIO_EXTENSIONS = /\.(mp3|wav|ogg|oga|m4a|aac|flac|opus|webm)$/i;

function isAudioFile(file: File) {
  return file.type.startsWith("audio/") || AUDIO_EXTENSIONS.test(file.name);
}

export function UploadPage() {
  const { token, logout } = useAuth();
  const navigate = useNavigate();
  const [title, setTitle] = useState("");
  const [artist, setArtist] = useState("");
  const [album, setAlbum] = useState("");
  const [audioFile, setAudioFile] = useState<File | null>(null);
  const [coverFile, setCoverFile] = useState<File | null>(null);
  const [coverUrl, setCoverUrl] = useState("");
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState<{ kind: "success" | "error"; text: string } | null>(null);

  useEffect(() => {
    if (!coverFile) { setCoverUrl(""); return; }
    const url = URL.createObjectURL(coverFile);
    setCoverUrl(url);
    return () => URL.revokeObjectURL(url);
  }, [coverFile]);

  function chooseAudio(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file) return;
    if (!isAudioFile(file)) {
      setMessage({ kind: "error", text: "Choose a supported audio file (MP3, WAV, OGG, M4A, AAC, FLAC, OPUS, or WebM)." });
      event.target.value = "";
      return;
    }
    setMessage(null);
    setAudioFile(file);
  }

  function chooseCover(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file) return;
    if (!file.type.startsWith("image/")) {
      setMessage({ kind: "error", text: "Choose a valid image file for the cover." });
      event.target.value = "";
      return;
    }
    setMessage(null);
    setCoverFile(file);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setMessage(null);
    const cleanTitle = title.trim();
    const cleanArtist = artist.trim();
    if (!cleanTitle || !cleanArtist || !audioFile) {
      setMessage({ kind: "error", text: "Add a title, artist, and audio file before uploading." });
      return;
    }
    if (!token) {
      logout();
      navigate("/login", { replace: true });
      return;
    }

    const formData = new FormData();
    formData.append("title", cleanTitle);
    formData.append("artist", cleanArtist);
    formData.append("file", audioFile);
    if (album.trim()) formData.append("album", album.trim());
    if (coverFile) formData.append("cover", coverFile);

    setLoading(true);
    try {
      const response = await fetch(`${API_BASE}/songs`, {
        method: "POST",
        headers: { Authorization: `Bearer ${token}` },
        body: formData,
      });
      if (response.status === 401 || response.status === 403) {
        logout();
        navigate("/login", { replace: true });
        return;
      }
      if (!response.ok) {
        let detail = "";
        try {
          const body = await response.json() as { detail?: string; message?: string; error?: string };
          detail = body.detail ?? body.message ?? body.error ?? "";
        } catch { /* The server may return an empty or non-JSON error body. */ }
        throw new Error(detail || `Upload failed (${response.status}). Please try again.`);
      }
      setTitle("");
      setArtist("");
      setAlbum("");
      setAudioFile(null);
      setCoverFile(null);
      const audioInput = document.getElementById("upload-audio") as HTMLInputElement | null;
      const coverInput = document.getElementById("upload-cover") as HTMLInputElement | null;
      if (audioInput) audioInput.value = "";
      if (coverInput) coverInput.value = "";
      setMessage({ kind: "success", text: "Track uploaded successfully. It’s ready for your listening room." });
    } catch (cause) {
      setMessage({ kind: "error", text: cause instanceof Error ? cause.message : "Upload failed. Please try again." });
    } finally {
      setLoading(false);
    }
  }

  return (
    <main className="upload-page">
      <header className="upload-header">
        <Link className="upload-brand" to="/listen">
          <img
            className="brand-mark"
            src="/favicon.png"
            alt="Music Player"
          />
          Listen Together
        </Link>
        <nav aria-label="Main navigation">
          <Link className="upload-nav-link" to="/songs">♫ Music library</Link>
          <Link className="upload-nav-link" to="/listen">← Back to listening</Link>
          <button type="button" className="upload-logout" onClick={() => { logout(); navigate("/login", { replace: true }); }}>Log out</button>
        </nav>
      </header>
      <section className="upload-content">
        <div className="upload-intro">
          <p className="upload-eyebrow">ADD TO THE COLLECTION</p>
          <h1>Bring a track<br /><span>to the room.</span></h1>
          <p>Share a favorite with everyone listening together.</p>
          <div className="upload-note"><span aria-hidden="true">♫</span><div><strong>Made for the moment</strong><small>Your track will be ready to play in your listening room.</small></div></div>
        </div>
        <form className="upload-card" onSubmit={submit} noValidate>
          <div className="upload-card-heading"><div><h2>Track details</h2><p>Tell us a little about this song.</p></div><span className="upload-step">01 <i>/ 01</i></span></div>
          <div className="upload-fields">
            <label className="upload-field">Song title <span>*</span><input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="e.g. Dreams" autoComplete="off" required /></label>
            <label className="upload-field">Artist <span>*</span><input value={artist} onChange={(e) => setArtist(e.target.value)} placeholder="e.g. Fleetwood Mac" autoComplete="off" required /></label>
            <div className="upload-field-row">
              <label className="upload-field">Album <small className="optional">OPTIONAL</small><input value={album} onChange={(e) => setAlbum(e.target.value)} placeholder="Album name" autoComplete="off" /></label>
            </div>
          </div>
          <div className="upload-file-grid">
            <div className="upload-file-field">
              <span className="upload-label">Audio file <span>*</span></span>
              <label className={`file-drop audio-drop${audioFile ? " has-file" : ""}`} htmlFor="upload-audio">
                <span className="file-icon audio-icon" aria-hidden="true">♫</span>
                <span className="file-copy"><strong>{audioFile ? audioFile.name : "Choose an audio file"}</strong><small>{audioFile ? `${(audioFile.size / 1024 / 1024).toFixed(1)} MB` : "MP3, WAV, OGG, M4A, AAC, FLAC, OPUS, WebM"}</small></span>
                <span className="file-action">{audioFile ? "Replace" : "Browse"}</span>
                <input id="upload-audio" type="file" accept={AUDIO_ACCEPT} onChange={chooseAudio} />
              </label>
              {audioFile && <button type="button" className="remove-file" onClick={() => { setAudioFile(null); const input = document.getElementById("upload-audio") as HTMLInputElement | null; if (input) input.value = ""; }}>Remove audio</button>}
            </div>
            <div className="upload-file-field">
              <span className="upload-label">Cover image <small className="optional">OPTIONAL</small></span>
              <label className={`file-drop cover-drop${coverFile ? " has-file" : ""}`} htmlFor="upload-cover">
                {coverUrl ? <img className="cover-preview" src={coverUrl} alt="Selected cover preview" /> : <span className="file-icon cover-icon" aria-hidden="true">▧</span>}
                <span className="file-copy"><strong>{coverFile ? coverFile.name : "Add cover artwork"}</strong><small>{coverFile ? "Image ready" : "JPG, PNG, WebP · square works best"}</small></span>
                <span className="file-action">{coverFile ? "Replace" : "Browse"}</span>
                <input id="upload-cover" type="file" accept={IMAGE_ACCEPT} onChange={chooseCover} />
              </label>
              {coverFile && <button type="button" className="remove-file" onClick={() => { setCoverFile(null); const input = document.getElementById("upload-cover") as HTMLInputElement | null; if (input) input.value = ""; }}>Remove cover</button>}
            </div>
          </div>
          {message && <p className={`upload-message ${message.kind}`} role={message.kind === "error" ? "alert" : "status"}>{message.kind === "success" ? "✓ " : "! "}{message.text}</p>}
          <button className="upload-submit" type="submit" disabled={loading}>{loading ? <><span className="upload-spinner" aria-hidden="true" />Uploading your track…</> : <>Upload track <span aria-hidden="true">↗</span></>}</button>
          <p className="upload-privacy">Your music stays in your listening room.</p>
        </form>
      </section>
      <footer className="upload-footer"><span>LISTEN TOGETHER</span><span>GOOD MUSIC IS BETTER SHARED</span></footer>
    </main>
  );
}
