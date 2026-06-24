package tracker

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"net/url"
	"time"
)

const (
	udpMagic         = int64(0x41727101980)
	udpActionConnect = int32(0)
	udpActionAnnounce = int32(1)
)

type UDPTracker struct {
	URL string
}

func NewUDP(trackerURL string) *UDPTracker {
	return &UDPTracker{URL: trackerURL}
}

func (t *UDPTracker) Announce(req AnnounceRequest) (*AnnounceResponse, error) {
	u, err := url.Parse(t.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid UDP tracker URL: %w", err)
	}

	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "6969")
	}

	conn, err := net.DialTimeout("udp", host, 15*time.Second)
	if err != nil {
		return nil, fmt.Errorf("UDP dial failed: %w", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(30 * time.Second))

	connectionID, err := udpConnect(conn)
	if err != nil {
		return nil, fmt.Errorf("UDP connect: %w", err)
	}

	return udpAnnounce(conn, connectionID, req)
}

func udpConnect(conn net.Conn) (int64, error) {
	txID := randInt32()

	buf := make([]byte, 16)
	binary.BigEndian.PutUint64(buf[0:], uint64(udpMagic))
	binary.BigEndian.PutUint32(buf[8:], uint32(udpActionConnect))
	binary.BigEndian.PutUint32(buf[12:], uint32(txID))

	if _, err := conn.Write(buf); err != nil {
		return 0, err
	}

	resp := make([]byte, 16)
	if _, err := conn.Read(resp); err != nil {
		return 0, err
	}

	action := int32(binary.BigEndian.Uint32(resp[0:]))
	gotTxID := int32(binary.BigEndian.Uint32(resp[4:]))
	connectionID := int64(binary.BigEndian.Uint64(resp[8:]))

	if action != udpActionConnect {
		return 0, fmt.Errorf("unexpected action in connect response: %d", action)
	}
	if gotTxID != txID {
		return 0, fmt.Errorf("transaction ID mismatch")
	}

	return connectionID, nil
}

func udpAnnounce(conn net.Conn, connectionID int64, req AnnounceRequest) (*AnnounceResponse, error) {
	txID := randInt32()
	key := randInt32()

	numWant := req.NumWant
	if numWant == 0 {
		numWant = -1
	}

	buf := make([]byte, 98)
	binary.BigEndian.PutUint64(buf[0:], uint64(connectionID))
	binary.BigEndian.PutUint32(buf[8:], uint32(udpActionAnnounce))
	binary.BigEndian.PutUint32(buf[12:], uint32(txID))
	copy(buf[16:36], req.InfoHash[:])
	copy(buf[36:56], req.PeerID[:])
	binary.BigEndian.PutUint64(buf[56:], uint64(req.Downloaded))
	binary.BigEndian.PutUint64(buf[64:], uint64(req.Left))
	binary.BigEndian.PutUint64(buf[72:], uint64(req.Uploaded))
	binary.BigEndian.PutUint32(buf[80:], uint32(req.Event))
	binary.BigEndian.PutUint32(buf[84:], 0) // ip = default
	binary.BigEndian.PutUint32(buf[88:], uint32(key))
	binary.BigEndian.PutUint32(buf[92:], uint32(numWant))
	binary.BigEndian.PutUint16(buf[96:], req.Port)

	if _, err := conn.Write(buf); err != nil {
		return nil, err
	}

	resp := make([]byte, 1024)
	n, err := conn.Read(resp)
	if err != nil {
		return nil, err
	}
	if n < 20 {
		return nil, fmt.Errorf("UDP announce response too short: %d bytes", n)
	}

	action := int32(binary.BigEndian.Uint32(resp[0:]))
	gotTxID := int32(binary.BigEndian.Uint32(resp[4:]))

	if action != udpActionAnnounce {
		return nil, fmt.Errorf("unexpected action in announce response: %d", action)
	}
	if gotTxID != txID {
		return nil, fmt.Errorf("transaction ID mismatch in announce response")
	}

	interval := int(binary.BigEndian.Uint32(resp[8:]))
	leechers := int(binary.BigEndian.Uint32(resp[12:]))
	seeders := int(binary.BigEndian.Uint32(resp[16:]))
	peerCount := (n - 20) / 6

	if interval <= 0 {
		interval = 1800
	}

	return &AnnounceResponse{
		Interval:  interval,
		Leechers:  leechers,
		Seeders:   seeders,
		PeerCount: peerCount,
	}, nil
}

func randInt32() int32 {
	b := make([]byte, 4)
	rand.Read(b)
	return int32(binary.BigEndian.Uint32(b))
}
