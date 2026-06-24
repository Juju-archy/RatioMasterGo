package torrent

import (
	"crypto/sha1"
	"fmt"
	"os"

	"github.com/zeebo/bencode"
)

type Torrent struct {
	InfoHash  [20]byte
	Trackers  []string
	Name      string
	TotalSize int64
}

type torrentMeta struct {
	Announce     string             `bencode:"announce"`
	AnnounceList [][]string         `bencode:"announce-list"`
	Info         bencode.RawMessage `bencode:"info"`
}

type infoDict struct {
	Name        string `bencode:"name"`
	PieceLength int64  `bencode:"piece length"`
	Length      int64  `bencode:"length"`
	Files       []struct {
		Length int64    `bencode:"length"`
		Path   []string `bencode:"path"`
	} `bencode:"files"`
}

func Parse(path string) (*Torrent, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading torrent file: %w", err)
	}

	var meta torrentMeta
	if err := bencode.DecodeBytes(data, &meta); err != nil {
		return nil, fmt.Errorf("decoding torrent: %w", err)
	}

	if len(meta.Info) == 0 {
		return nil, fmt.Errorf("torrent has no info dict")
	}

	infoHash := sha1.Sum([]byte(meta.Info))

	var info infoDict
	if err := bencode.DecodeBytes([]byte(meta.Info), &info); err != nil {
		return nil, fmt.Errorf("decoding info dict: %w", err)
	}

	trackers := collectTrackers(meta.Announce, meta.AnnounceList)
	if len(trackers) == 0 {
		return nil, fmt.Errorf("no trackers found in torrent")
	}

	var totalSize int64
	if info.Length > 0 {
		totalSize = info.Length
	} else {
		for _, f := range info.Files {
			totalSize += f.Length
		}
	}

	return &Torrent{
		InfoHash:  infoHash,
		Trackers:  trackers,
		Name:      info.Name,
		TotalSize: totalSize,
	}, nil
}

func collectTrackers(announce string, list [][]string) []string {
	seen := make(map[string]bool)
	var result []string

	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			result = append(result, u)
		}
	}

	for _, tier := range list {
		for _, u := range tier {
			add(u)
		}
	}
	add(announce)

	return result
}
