package musicprovider

import (
	"context"
	"fmt"
	"io"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	dtos "github.com/sohamk4/music-server/internal/musicprovider/dto"
	musicpb "github.com/sohamk4/music-server/internal/musicprovider/musicpb"
)

type Provider struct {
	conn     *grpc.ClientConn
	songs    musicpb.SongsServiceClient
	lyrics   musicpb.LyricsServiceClient
	download musicpb.DownloadServiceClient
}

func New(addr string) (*Provider, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(16<<20),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("grpc dial %s: %w", addr, err)
	}
	return &Provider{
		conn:     conn,
		songs:    musicpb.NewSongsServiceClient(conn),
		lyrics:   musicpb.NewLyricsServiceClient(conn),
		download: musicpb.NewDownloadServiceClient(conn),
	}, nil
}

func (p *Provider) Close() error { return p.conn.Close() }

// --- RPC wrappers ---

func (p *Provider) ScrapeSongs(ctx context.Context, query string, limit int32) ([]dtos.Song, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	resp, err := p.songs.ScrapeSongs(ctx, &musicpb.ScrapeSongsRequest{
		Query: query,
		Limit: limit,
	})
	if err != nil {
		return nil, fmt.Errorf("scrape songs: %w", err)
	}

	out := make([]dtos.Song, 0, len(resp.Songs))
	for _, s := range resp.Songs {
		out = append(out, protoSongToDTO(s))
	}
	return out, nil
}

func (p *Provider) GetSongByID(ctx context.Context, videoID string) (*dtos.Song, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	s, err := p.songs.GetSongById(ctx, &musicpb.GetSongByIdRequest{VideoId: videoID})
	if err != nil {
		return nil, fmt.Errorf("get song %s: %w", videoID, err)
	}
	dto := protoSongToDTO(s)
	return &dto, nil
}

func (p *Provider) SearchLyrics(ctx context.Context, query string) ([]*musicpb.SearchResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	resp, err := p.lyrics.SearchLyrics(ctx, &musicpb.SearchRequest{Query: query})
	if err != nil {
		return nil, fmt.Errorf("search lyrics: %w", err)
	}
	return resp.Results, nil
}

func (p *Provider) GetLyricByID(ctx context.Context, id int64) (*dtos.Lyrics, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	l, err := p.lyrics.GetLyricById(ctx, &musicpb.GetLyricRequest{LyricId: id})
	if err != nil {
		return nil, fmt.Errorf("get lyric %d: %w", id, err)
	}
	return &dtos.Lyrics{
		ID:           l.Id,
		TrackName:    l.TrackName,
		ArtistName:   l.ArtistName,
		AlbumName:    l.AlbumName,
		PlainLyrics:  l.PlainLyrics,
		SyncedLyrics: l.SyncedLyrics,
		Duration:     l.Duration,
		Instrumental: l.Instrumental,
	}, nil
}

// --- mapping ---

func protoSongToDTO(s *musicpb.Song) dtos.Song {
	dto := dtos.Song{
		VideoID:      s.VideoId,
		Title:        s.Title,
		Artist:       s.Artist,
		DurationSec:  s.Duration,
		DurationStr:  s.DurationStr,
		ViewCount:    s.ViewCount,
		ViewCountStr: s.ViewCountStr,
		Thumbnail:    s.Thumbnail,
		Link:         s.Link,
		IsExplicit:   s.IsExplicit,
		Year:         s.Year,
	}
	if s.Album != nil {
		dto.AlbumName = s.Album.Name
		dto.AlbumID = s.Album.Id
	}
	return dto
}

func (p *Provider) DownloadAudio(ctx context.Context, videoID string) (io.ReadCloser, *dtos.AudioMeta, error) {
	ctx, cancel := context.WithCancel(ctx)
	stream, err := p.download.DownloadAudio(ctx, &musicpb.DownloadRequest{VideoId: videoID})
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("download audio: %w", err)
	}

	pr, pw := io.Pipe()
	meta := &dtos.AudioMeta{}
	go func() {
		var (
			first = true
			werr  error
		)
		defer func() {
			_ = pw.CloseWithError(werr)
			cancel()
		}()
		for {
			chunk, rerr := stream.Recv()
			if rerr == io.EOF {
				return
			}
			if rerr != nil {
				werr = rerr
				return
			}
			if first {
				meta.Filename = chunk.Filename
				meta.Title = chunk.Title
				meta.Mime = chunk.Mime
				meta.Size = chunk.Total
				first = false
			}
			if _, w := pw.Write(chunk.Data); w != nil {
				werr = w
				return
			}
		}
	}()

	return pr, meta, nil
}
