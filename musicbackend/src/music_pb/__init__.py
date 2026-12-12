from . import music_pb2
from . import music_pb2_grpc

from .music_pb2 import (
    Artist,
    Album,
    Thumbnail,
    Song,
    ScrapeSongsRequest,
    ScrapeSongsResponse,
    SearchRequest,
    SearchResult,
    SearchResponse,
    GetLyricRequest,
    LyricResponse,
)
from .music_pb2_grpc import (
    SongsServiceStub,
    LyricsServiceStub,
    SongsServiceServicer,
    LyricsServiceServicer,
    add_SongsServiceServicer_to_server,
    add_LyricsServiceServicer_to_server,
)

__all__ = [
    "music_pb2",
    "music_pb2_grpc",
    "Artist", "Album", "Thumbnail", "Song",
    "ScrapeSongsRequest", "ScrapeSongsResponse",
    "SearchRequest", "SearchResult", "SearchResponse",
    "GetLyricRequest", "LyricResponse",
    "SongsServiceStub", "LyricsServiceStub",
    "SongsServiceServicer", "LyricsServiceServicer",
    "add_SongsServiceServicer_to_server",
    "add_LyricsServiceServicer_to_server",
]