package client

import (
	"crypto/rand"
	"fmt"
)

type Profile struct {
	Name    string
	PeerID  func() [20]byte
	Headers map[string]string
}

var Profiles = map[string]Profile{
	"qbittorrent": {
		Name:   "qBittorrent 4.6.5",
		PeerID: makePeerID("-qB4650-"),
		Headers: map[string]string{
			"User-Agent":      "qBittorrent/4.6.5",
			"Accept-Encoding": "gzip",
			"Connection":      "close",
		},
	},
	"deluge": {
		Name:   "Deluge 2.1.1",
		PeerID: makePeerID("-DE211-"),
		Headers: map[string]string{
			"User-Agent":      "Deluge/2.1.1 libtorrent/1.2.19",
			"Accept-Encoding": "gzip",
			"Connection":      "close",
		},
	},
	"utorrent": {
		Name:   "µTorrent 3.5.5",
		PeerID: makePeerID("-UT3550-"),
		Headers: map[string]string{
			"User-Agent":      "BitTorrent/7550 uTorrent/3550",
			"Accept-Encoding": "gzip",
			"Connection":      "close",
		},
	},
	"transmission": {
		Name:   "Transmission 4.0.5",
		PeerID: makePeerID("-TR4050-"),
		Headers: map[string]string{
			"User-Agent":      "Transmission/4.0.5",
			"Accept-Encoding": "gzip",
			"Connection":      "close",
		},
	},
}

func makePeerID(prefix string) func() [20]byte {
	return func() [20]byte {
		var id [20]byte
		copy(id[:], prefix)
		n := 20 - len(prefix)
		if n > 0 {
			random := make([]byte, n)
			rand.Read(random)
			// Use printable alphanumeric chars like real clients
			const chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
			for i, b := range random {
				random[i] = chars[int(b)%len(chars)]
			}
			copy(id[len(prefix):], random)
		}
		return id
	}
}

func Get(name string) (Profile, error) {
	p, ok := Profiles[name]
	if !ok {
		return Profile{}, fmt.Errorf("unknown client %q (available: qbittorrent, deluge, utorrent, transmission)", name)
	}
	return p, nil
}

func List() []string {
	names := make([]string, 0, len(Profiles))
	for k := range Profiles {
		names = append(names, k)
	}
	return names
}
