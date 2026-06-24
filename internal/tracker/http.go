package tracker

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/zeebo/bencode"
)

type HTTPTracker struct {
	URL     string
	client  *http.Client
	headers map[string]string
}

func NewHTTP(trackerURL string, headers map[string]string) *HTTPTracker {
	return &HTTPTracker{
		URL:     trackerURL,
		headers: headers,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (t *HTTPTracker) Announce(req AnnounceRequest) (*AnnounceResponse, error) {
	u, err := url.Parse(t.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid tracker URL: %w", err)
	}

	// Standard query params (no binary data)
	q := url.Values{}
	q.Set("port", strconv.Itoa(int(req.Port)))
	q.Set("uploaded", strconv.FormatInt(req.Uploaded, 10))
	q.Set("downloaded", strconv.FormatInt(req.Downloaded, 10))
	q.Set("left", strconv.FormatInt(req.Left, 10))
	q.Set("compact", "1")
	q.Set("numwant", strconv.Itoa(int(req.NumWant)))

	if ev := req.Event.String(); ev != "" {
		q.Set("event", ev)
	}

	// info_hash and peer_id are raw binary — must be percent-encoded strictly,
	// not application/x-www-form-urlencoded (which encodes spaces as '+').
	rawQuery := q.Encode()
	rawQuery += "&info_hash=" + percentEncode(req.InfoHash[:])
	rawQuery += "&peer_id=" + percentEncode(req.PeerID[:])

	u.RawQuery = rawQuery

	httpReq, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return nil, err
	}

	for k, v := range t.headers {
		httpReq.Header.Set(k, v)
	}

	resp, err := t.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP announce failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("tracker returned HTTP %d: %s", resp.StatusCode, body)
	}

	return parseHTTPResponse(body)
}

// percentEncode encodes raw binary bytes as required by the BitTorrent tracker
// protocol: all bytes except unreserved chars (RFC 3986) are percent-encoded.
// url.QueryEscape encodes spaces as '+' which some trackers reject.
func percentEncode(b []byte) string {
	const unreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.~"
	var sb strings.Builder
	for _, c := range b {
		if strings.IndexByte(unreserved, c) >= 0 {
			sb.WriteByte(c)
		} else {
			fmt.Fprintf(&sb, "%%%02X", c)
		}
	}
	return sb.String()
}

type httpResponse struct {
	FailureReason string `bencode:"failure reason"`
	Interval      int    `bencode:"interval"`
	Complete      int    `bencode:"complete"`
	Incomplete    int    `bencode:"incomplete"`
	Peers         interface{} `bencode:"peers"`
}

func parseHTTPResponse(data []byte) (*AnnounceResponse, error) {
	var r httpResponse
	if err := bencode.DecodeBytes(data, &r); err != nil {
		return nil, fmt.Errorf("decoding tracker response: %w", err)
	}

	if r.FailureReason != "" {
		return nil, fmt.Errorf("tracker error: %s", r.FailureReason)
	}

	resp := &AnnounceResponse{
		Interval: r.Interval,
		Seeders:  r.Complete,
		Leechers: r.Incomplete,
	}

	switch v := r.Peers.(type) {
	case string:
		resp.PeerCount = len(v) / 6
	case []interface{}:
		resp.PeerCount = len(v)
	}

	if resp.Interval <= 0 {
		resp.Interval = 1800
	}

	return resp, nil
}
