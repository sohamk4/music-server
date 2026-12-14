import asyncio
import re
import signal
import sys
import grpc
import httpx
import anyio
from concurrent import futures
from musicbackend.download_service import DownloadService
from ytmusicapi import YTMusic
from music_pb import music_pb2, music_pb2_grpc
from helpers import parse_views
import os

LRCLIB_BASE = "https://lrclib.net/api"

_yt = YTMusic()


def _clean(text: str) -> str:
    return re.sub(r"[^a-zA-Z0-9]", "", text or "").lower()


def _best_thumb(thumbs: list, vid: str) -> str:
    if thumbs:
        return max(
            thumbs,
            key=lambda t: (t.get("width") or 0) * (t.get("height") or 0),
        ).get("url") or f"https://i.ytimg.com/vi/{vid}/hqdefault.jpg"
    return f"https://i.ytimg.com/vi/{vid}/hqdefault.jpg"


# ---------------- songs (sync — will be called via thread) ----------------

def fetch_songs(query: str, limit: int = 10) -> list[dict]:
    try:
        raw = _yt.search(query, filter="songs", limit=limit)
    except Exception as e:
        print(f"[WARN] ytmusic search failed: {e}")
        return []

    out = []
    for r in raw[:limit]:
        vid = r.get("videoId")
        if not vid:
            continue

        artists = [
            {"name": a.get("name"), "id": a.get("id") or ""}
            for a in (r.get("artists") or [])
            if a.get("name")
        ]
        artist_names = ", ".join(a["name"] for a in artists) or "Unknown Artist"

        album = r.get("album") or {}
        album_obj = (
            {"name": album.get("name"), "id": album.get("id") or ""}
            if album.get("name") else None
        )

        duration_str = r.get("duration")
        duration_sec = r.get("duration_seconds") or 0
        views_str    = r.get("views")
        views_num    = parse_views(views_str)

        thumbs = r.get("thumbnails") or []
        thumbnails = [
            {
                "url": t.get("url") or "",
                "width": t.get("width") or 0,
                "height": t.get("height") or 0,
            }
            for t in thumbs
        ]

        out.append({
            "id": vid,
            "video_id": vid,
            "title": r.get("title") or "",
            "artist": artist_names,
            "artists": artists,
            "album": album_obj,
            "duration": int(duration_sec),
            "duration_str": duration_str or "",
            "view_count": views_num,
            "view_count_str": views_str or "",
            "is_explicit": bool(r.get("isExplicit", False)),
            "category": r.get("category") or "",
            "result_type": r.get("resultType") or "",
            "video_type": r.get("videoType") or "",
            "is_available": bool(r.get("isAvailable", True)),
            "year": int(r.get("year") or 0),
            "thumbnail": _best_thumb(thumbs, vid),
            "thumbnails": thumbnails,
            "link": f"https://www.youtube.com/watch?v={vid}",
        })
    return out


def _song_to_proto(d: dict) -> music_pb2.Song:
    return music_pb2.Song(
        id=d["id"],
        video_id=d["video_id"],
        title=d["title"],
        artist=d["artist"],
        artists=[music_pb2.Artist(name=a["name"], id=a["id"]) for a in d["artists"]],
        album=music_pb2.Album(name=d["album"]["name"], id=d["album"]["id"]) if d["album"] else None,
        duration=d["duration"],
        duration_str=d["duration_str"],
        view_count=d["view_count"],
        view_count_str=d["view_count_str"],
        is_explicit=d["is_explicit"],
        category=d["category"],
        result_type=d["result_type"],
        video_type=d["video_type"],
        is_available=d["is_available"],
        year=d["year"],
        thumbnail=d["thumbnail"],
        thumbnails=[
            music_pb2.Thumbnail(url=t["url"], width=t["width"], height=t["height"])
            for t in d["thumbnails"]
        ],
        link=d["link"],
    )


# ---------------- services ----------------

class SongsService(music_pb2_grpc.SongsServiceServicer):
    async def ScrapeSongs(self, request, context):
        q = request.query.strip()
        if not q:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "query is required")

        limit = request.limit or 10
        if limit < 1 or limit > 30:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "limit must be 1..30")

        # ytmusicapi is blocking → run in a thread
        raw = await anyio.to_thread.run_sync(fetch_songs, q, limit)

        return music_pb2.ScrapeSongsResponse(
            query=q,
            limit=limit,
            songs=[_song_to_proto(s) for s in raw],
        )
    
    async def GetSongById(self, request, context):
        vid = request.video_id.strip()
        if not vid:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "video_id required")
        raw = await anyio.to_thread.run_sync(fetch_songs, vid, 10)
        match = next((s for s in raw if s["video_id"] == vid), None)
        if not match:
            await context.abort(grpc.StatusCode.NOT_FOUND, "song not found")
        return _song_to_proto(match)

class LyricsService(music_pb2_grpc.LyricsServiceServicer):

    async def SearchLyrics(self, request, context):
        q = request.query.strip()
        if not q:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "query is required")

        try:
            async with httpx.AsyncClient() as client:
                resp = await client.get(
                    f"{LRCLIB_BASE}/search",
                    params={"q": q},
                    timeout=10.0,
                )
                resp.raise_for_status()
                data = resp.json()
        except httpx.HTTPStatusError as e:
            await context.abort(
                grpc.StatusCode.INTERNAL,
                f"LRCLib API error {e.response.status_code}: {e.response.text[:200]}",
            )
        except httpx.HTTPError as e:
            await context.abort(grpc.StatusCode.UNAVAILABLE, f"LRCLib unreachable: {e}")

        cleaned_input = _clean(q)
        results = []
        for item in data:
            cleaned_name = _clean(item.get("name", ""))
            score = (len(cleaned_input) / len(cleaned_name)) if cleaned_name else 0.0
            results.append(
                music_pb2.SearchResult(
                    id=int(item["id"]),
                    name=item.get("name", "") or "",
                    artist=item.get("artistName", "") or "",
                    album_name=item.get("albumName", "") or "",
                    match_score=float(score),
                )
            )

        if not results:
            await context.abort(grpc.StatusCode.NOT_FOUND, "No results found")

        return music_pb2.SearchResponse(results=results)

    async def GetLyricById(self, request, context):
        lyric_id = request.lyric_id
        if lyric_id <= 0:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "lyric_id must be > 0")

        try:
            async with httpx.AsyncClient() as client:
                resp = await client.get(f"{LRCLIB_BASE}/get/{lyric_id}", timeout=10.0)
                if resp.status_code == 404:
                    await context.abort(grpc.StatusCode.NOT_FOUND, "lyric not found")
                resp.raise_for_status()
                item = resp.json()
        except httpx.HTTPStatusError as e:
            await context.abort(
                grpc.StatusCode.INTERNAL,
                f"LRCLib API error {e.response.status_code}: {e.response.text[:200]}",
            )
        except httpx.HTTPError as e:
            await context.abort(grpc.StatusCode.UNAVAILABLE, f"LRCLib unreachable: {e}")

        return music_pb2.LyricResponse(
            id=int(item.get("id", 0)),
            track_name=item.get("trackName", "") or "",
            artist_name=item.get("artistName", "") or "",
            album_name=item.get("albumName", "") or "",
            plain_lyrics=item.get("plainLyrics", "") or "",
            synced_lyrics=item.get("syncedLyrics", "") or "",
            duration=float(item.get("duration", 0.0) or 0.0),
            instrumental=bool(item.get("instrumental", False)),
        )


# ---------------- bootstrap ----------------

async def serve(port: int = 50051, cookiefile: str | None = "cookies.txt"):
    if cookiefile is None:
        cookiefile = os.getenv("YTDLP_COOKIES", "/data/cookies.txt")
    server = grpc.aio.server(futures.ThreadPoolExecutor(max_workers=10))
    music_pb2_grpc.add_SongsServiceServicer_to_server(SongsService(), server)
    music_pb2_grpc.add_LyricsServiceServicer_to_server(LyricsService(), server)
    music_pb2_grpc.add_DownloadServiceServicer_to_server(DownloadService(cookiefile), server)
    server.add_insecure_port(f"[::]:{port}")
    await server.start()
    print(f"gRPC music server on :{port}")

    stop = asyncio.Event()

    def _request_stop(*_):
        stop.set()

    if sys.platform != "win32":
        loop = asyncio.get_running_loop()
        for sig in (signal.SIGINT, signal.SIGTERM):
            try:
                loop.add_signal_handler(sig, _request_stop)
            except NotImplementedError:
                # Fallback in case the loop type still refuses (rare)
                signal.signal(sig, lambda s, f: _request_stop())

    try:
        await stop.wait()
    except asyncio.CancelledError:
        pass
    finally:
        await server.stop(grace=5.0)


if __name__ == "__main__":
    try:
        asyncio.run(serve())
    except KeyboardInterrupt:
        pass