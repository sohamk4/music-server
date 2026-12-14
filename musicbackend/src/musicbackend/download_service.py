import os
import tempfile
import yt_dlp
import grpc
import anyio

from music_pb import music_pb2, music_pb2_grpc


CHUNK_SIZE = 64 * 1024 


def _ytdl_opts(outdir: str, cookiefile: str | None) -> dict:
    opts = {
        "format": "bestaudio/best",
        "outtmpl": os.path.join(outdir, "%(title)s.%(ext)s"),
        "quiet": True,
        "noplaylist": True,
        "js_runtimes": {"deno": {}}, 
        "postprocessors": [{
            "key": "FFmpegExtractAudio",
            "preferredcodec": "mp3",
            "preferredquality": "192",
        }],
    }
    if cookiefile and os.path.exists(cookiefile):
        opts["cookiefile"] = cookiefile
    return opts


def _download_blocking(video_id: str, cookiefile: str | None) -> tuple[str, str, int]:
    """
    Runs in a worker thread. Returns (filepath, title, size_bytes).
    Caller owns cleanup of the returned file.
    """
    url = f"https://www.youtube.com/watch?v={video_id}"

    tmpdir = tempfile.mkdtemp(prefix="ytdl_")
    opts = _ytdl_opts(tmpdir, cookiefile)

    with yt_dlp.YoutubeDL(opts) as ydl:
        info = ydl.extract_info(url, download=True)
        title = info.get("title") or "song"
        path = ydl.prepare_filename(info)
        if not path.endswith(".mp3"):
            path = os.path.splitext(path)[0] + ".mp3"
        if not os.path.exists(path):
            raise FileNotFoundError(f"yt-dlp produced no mp3 at {path}")
        size = os.path.getsize(path)
        return path, title, size


class DownloadService(music_pb2_grpc.DownloadServiceServicer):
    def __init__(self, cookiefile: str | None = None):
        self.cookiefile = cookiefile or os.getenv("YTDLP_COOKIES", "/data/cookies.txt")

    async def DownloadAudio(self, request, context):
        vid = request.video_id.strip()
        if not vid:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "video_id required")
        if not all(c.isalnum() or c in "-_" for c in vid) or not (5 <= len(vid) <= 20):
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "invalid video_id")

        try:
            path, title, size = await anyio.to_thread.run_sync(
                _download_blocking, vid, self.cookiefile
            )
        except yt_dlp.utils.DownloadError as e:
            await context.abort(grpc.StatusCode.NOT_FOUND, f"yt-dlp: {e}")
        except FileNotFoundError as e:
            await context.abort(grpc.StatusCode.INTERNAL, str(e))
        except Exception as e:
            await context.abort(grpc.StatusCode.INTERNAL, f"download failed: {e}")

        # Stream the file in chunks, clean up no matter what
        try:
            filename = os.path.basename(path)
            index = 0
            with open(path, "rb") as f:
                while True:
                    if context.cancelled():
                        break
                    chunk = await anyio.to_thread.run_sync(f.read, CHUNK_SIZE)
                    if not chunk:
                        break
                    yield music_pb2.AudioChunk(
                        data=chunk,
                        filename=filename if index == 0 else "",
                        title=title if index == 0 else "",
                        mime="audio/mpeg" if index == 0 else "",
                        total=size if index == 0 else 0,
                        index=index,
                    )
                    index += 1
        finally:
            try:
                os.remove(path)
                os.rmdir(os.path.dirname(path))
            except OSError:
                pass