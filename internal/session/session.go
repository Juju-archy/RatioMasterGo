package session

import (
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"ratiomaster/internal/client"
	"ratiomaster/internal/torrent"
	"ratiomaster/internal/tracker"
)

type Config struct {
	Torrent          *torrent.Torrent
	Profile          client.Profile
	Port             uint16
	TargetRatio      float64
	SpeedMBps        float64
	RandomPct        float64
	AnnounceInterval time.Duration
	DryRun           bool
}

type Session struct {
	cfg      Config
	peerID   [20]byte
	uploaded int64
}

func New(cfg Config) *Session {
	if cfg.AnnounceInterval <= 0 {
		cfg.AnnounceInterval = 30 * time.Minute
	}
	return &Session{
		cfg:    cfg,
		peerID: cfg.Profile.PeerID(),
	}
}

func (s *Session) Run() error {
	t := s.cfg.Torrent
	targetUpload := int64(float64(t.TotalSize) * s.cfg.TargetRatio)
	s.uploaded = targetUpload

	log.Printf("Torrent  : %s", t.Name)
	log.Printf("Size     : %s", formatBytes(t.TotalSize))
	log.Printf("Target   : %.2fx (upload %s)", s.cfg.TargetRatio, formatBytes(targetUpload))
	log.Printf("Client   : %s", s.cfg.Profile.Name)
	log.Printf("PeerID   : %s", string(s.peerID[:]))
	log.Printf("Trackers : %d", len(t.Trackers))

	if _, err := s.announce(tracker.EventStarted); err != nil {
		return fmt.Errorf("start announce: %w", err)
	}

	log.Printf("Ratio cible atteint. Envoi du stop announce.")
	_, err := s.announce(tracker.EventStopped)
	return err
}

func (s *Session) Loop(duration time.Duration) error {
	t := s.cfg.Torrent
	interval := s.cfg.AnnounceInterval

	var targetUpload int64
	if s.cfg.TargetRatio >= 1e15 {
		targetUpload = math.MaxInt64
	} else {
		targetUpload = int64(float64(t.TotalSize) * s.cfg.TargetRatio)
	}

	if s.cfg.SpeedMBps > 0 {
		s.uploaded = 0
	} else {
		s.uploaded = targetUpload
	}

	log.Printf("Torrent  : %s", t.Name)
	log.Printf("Size     : %s", formatBytes(t.TotalSize))
	if targetUpload == math.MaxInt64 {
		log.Printf("Target   : illimité (durée seule)")
	} else {
		log.Printf("Target   : %.2fx (upload %s)", s.cfg.TargetRatio, formatBytes(targetUpload))
	}
	log.Printf("Client   : %s", s.cfg.Profile.Name)
	log.Printf("PeerID   : %s", string(s.peerID[:]))
	if s.cfg.SpeedMBps > 0 {
		if s.cfg.RandomPct > 0 {
			minSpeed := s.cfg.SpeedMBps * (1 - s.cfg.RandomPct/100)
			log.Printf("Speed    : %.2f–%.2f MB/s (aléatoire -%d%%)", minSpeed, s.cfg.SpeedMBps, int(s.cfg.RandomPct))
		} else {
			log.Printf("Speed    : %.2f MB/s", s.cfg.SpeedMBps)
		}
	}
	log.Printf("Interval : %s", interval)
	log.Printf("Duration : %s", duration)

	resp, err := s.announce(tracker.EventStarted)
	if err != nil {
		return fmt.Errorf("start announce: %w", err)
	}
	if resp != nil && resp.Interval > 0 {
		trackerInterval := time.Duration(resp.Interval) * time.Second
		if trackerInterval != interval {
			log.Printf("Info tracker : interval recommandé = %s (on utilise %s)", trackerInterval, interval)
		}
	}

	// Ctrl+C → stopped propre avant de quitter.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Printf("\r\033[K")
		log.Printf("Interruption reçue. Envoi du stopped au tracker...")
		s.announce(tracker.EventStopped)
		os.Exit(0)
	}()

	deadline := time.Now().Add(duration)

	for {
		nextAt := time.Now().Add(interval)
		if nextAt.After(deadline) {
			log.Printf("Durée écoulée avant le prochain announce.")
			break
		}
		log.Printf("Prochain announce à %s", nextAt.Format("15:04:05"))

		uploadBefore := s.uploaded
		s.streamDisplay(time.Until(nextAt), targetUpload)
		if delta := s.uploaded - uploadBefore; delta > 0 {
			log.Printf("Uploadé ce cycle : +%s", formatBytes(delta))
		}

		if _, err := s.announce(tracker.EventNone); err != nil {
			log.Printf("Announce error: %v", err)
		}

		ratioNow := float64(s.uploaded) / float64(t.TotalSize)
		log.Printf("Ratio actuel : %.3fx / %.2fx", ratioNow, s.cfg.TargetRatio)

		if s.cfg.SpeedMBps > 0 && s.uploaded >= targetUpload {
			log.Printf("Ratio cible atteint.")
			break
		}
		if time.Now().After(deadline) {
			log.Printf("Durée écoulée.")
			break
		}
	}

	_, err = s.announce(tracker.EventStopped)
	return err
}

const barWidth = 28

// streamDisplay affiche une barre de progression en temps réel et met à jour
// s.uploaded au fil du temps, pour que Ctrl+C envoie la bonne valeur au tracker.
func (s *Session) streamDisplay(d time.Duration, targetUpload int64) {
	if d <= 0 {
		return
	}

	const refresh = 200 * time.Millisecond
	ticker := time.NewTicker(refresh)
	defer ticker.Stop()

	deadline := time.Now().Add(d)

	// Vitesse lissée : nouvelle cible toutes les ~5s, glissement progressif.
	currentSpeed := s.effectiveSpeed()
	speedTarget := currentSpeed
	ticksPerSmooth := int(5 * time.Second / refresh)
	tick := 0

	for range ticker.C {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			fmt.Printf("\r\033[K")
			return
		}

		tick++
		if tick >= ticksPerSmooth {
			tick = 0
			speedTarget = s.effectiveSpeed()
		}
		currentSpeed += (speedTarget - currentSpeed) * 0.08

		// Met à jour s.uploaded en temps réel → Ctrl+C envoie la bonne valeur.
		if s.cfg.SpeedMBps > 0 {
			delta := int64(currentSpeed * 1024 * 1024 * refresh.Seconds())
			s.uploaded += delta
			if s.uploaded > targetUpload {
				s.uploaded = targetUpload
			}
		}

		ratio := float64(s.uploaded) / float64(s.cfg.Torrent.TotalSize)

		if targetUpload < math.MaxInt64 && targetUpload > 0 {
			progress := float64(s.uploaded) / float64(targetUpload)
			if progress > 1 {
				progress = 1
			}
			filled := int(progress * barWidth)
			bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
			fmt.Printf("\r ↑ %6.2f MB/s  [%s]  %s / %s  %.3fx  ETA %s  ",
				currentSpeed, bar,
				formatBytes(s.uploaded), formatBytes(targetUpload),
				ratio,
				remaining.Round(time.Second))
		} else {
			fmt.Printf("\r ↑ %6.2f MB/s  %s uploadés  %.3fx  ETA %s  ",
				currentSpeed,
				formatBytes(s.uploaded),
				ratio,
				remaining.Round(time.Second))
		}
	}
}

func (s *Session) announce(event tracker.Event) (*tracker.AnnounceResponse, error) {
	t := s.cfg.Torrent

	req := tracker.AnnounceRequest{
		InfoHash:   t.InfoHash,
		PeerID:     s.peerID,
		Port:       s.cfg.Port,
		Uploaded:   s.uploaded,
		Downloaded: t.TotalSize,
		Left:       0,
		Event:      event,
		NumWant:    0,
	}

	log.Printf("[%s] uploaded=%s downloaded=%s", event, formatBytes(req.Uploaded), formatBytes(req.Downloaded))

	if s.cfg.DryRun {
		log.Printf("[dry-run] announce non envoyée")
		return nil, nil
	}

	var lastErr error
	for _, trackerURL := range t.Trackers {
		resp, err := s.sendAnnounce(trackerURL, req)
		if err != nil {
			log.Printf("  [%s] FAIL: %v", trackerURL, err)
			lastErr = err
			continue
		}
		log.Printf("  [%s] OK — interval=%ds seeders=%d leechers=%d peers=%d",
			trackerURL, resp.Interval, resp.Seeders, resp.Leechers, resp.PeerCount)
		return resp, nil
	}

	return nil, fmt.Errorf("tous les trackers ont échoué : %w", lastErr)
}

func (s *Session) sendAnnounce(trackerURL string, req tracker.AnnounceRequest) (*tracker.AnnounceResponse, error) {
	switch {
	case strings.HasPrefix(trackerURL, "http://") || strings.HasPrefix(trackerURL, "https://"):
		h := tracker.NewHTTP(trackerURL, s.cfg.Profile.Headers)
		return h.Announce(req)
	case strings.HasPrefix(trackerURL, "udp://"):
		u := tracker.NewUDP(trackerURL)
		return u.Announce(req)
	default:
		return nil, fmt.Errorf("protocole tracker non supporté : %s", trackerURL)
	}
}

func (s *Session) effectiveSpeed() float64 {
	if s.cfg.RandomPct <= 0 {
		return s.cfg.SpeedMBps
	}
	minFactor := 1 - s.cfg.RandomPct/100
	return s.cfg.SpeedMBps * (minFactor + rand.Float64()*(1-minFactor))
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
