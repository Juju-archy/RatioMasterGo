package cmd

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"ratiomaster/internal/client"
	"ratiomaster/internal/session"
	"ratiomaster/internal/torrent"
)

var (
	flagTorrent          string
	flagRatio            float64
	flagClient           string
	flagPort             uint16
	flagDryRun           bool
	flagDuration         string
	flagSpeed            float64
	flagRandom           float64
	flagAnnounceInterval string
)

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Announce unique : start+stop avec le ratio cible",
	Example: `  ratiomasterplus run --torrent fichier.torrent --ratio 3.0 --client qbittorrent
  ratiomasterplus run --torrent fichier.torrent --ratio 5.0 --dry-run`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAnnounce(cmd, false)
	},
}

var loopCmd = &cobra.Command{
	Use:   "loop",
	Short: "Announces répétées sur une durée (simule une session de seed)",
	Example: `  # Ratio cible, announces toutes les 30 min pendant 2h
  ratiomasterplus loop --torrent fichier.torrent --ratio 3.0 --duration 2h

  # Stream continu à 10 MB/s ±20% pendant 60 min
  ratiomasterplus loop --torrent fichier.torrent --speed 10 --random 20 --duration 60m --announce-interval 10m`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAnnounce(cmd, true)
	},
}

func init() {
	for _, c := range []*cobra.Command{runCmd, loopCmd} {
		c.Flags().StringVarP(&flagTorrent, "torrent", "t", "", "chemin vers le fichier .torrent (requis)")
		c.Flags().Float64VarP(&flagRatio, "ratio", "r", 0, "ratio cible (arrêt quand atteint ; ignoré si --speed sans --ratio explicite)")
		c.Flags().StringVarP(&flagClient, "client", "c", "qbittorrent", "client à imiter (qbittorrent, deluge, utorrent, transmission)")
		c.Flags().Uint16VarP(&flagPort, "port", "p", 6881, "port local rapporté au tracker")
		c.Flags().BoolVar(&flagDryRun, "dry-run", false, "affiche les announces sans les envoyer")
		c.MarkFlagRequired("torrent")
	}
	loopCmd.Flags().StringVar(&flagDuration, "duration", "1h", "durée de la session (ex: 30m, 2h, 24h)")
	loopCmd.Flags().Float64Var(&flagSpeed, "speed", 0, "vitesse max d'upload en MB/s (0 = ratio instantané)")
	loopCmd.Flags().Float64Var(&flagRandom, "random", 0, "variation aléatoire en %% sous --speed (ex: 20 → entre 80%% et 100%% de la vitesse max)")
	loopCmd.Flags().StringVar(&flagAnnounceInterval, "announce-interval", "30m", "intervalle entre deux announces (ex: 5m, 10m, 30m)")
}

func runAnnounce(cmd *cobra.Command, loop bool) error {
	t, err := torrent.Parse(flagTorrent)
	if err != nil {
		return fmt.Errorf("parsing torrent: %w", err)
	}

	profile, err := client.Get(strings.ToLower(flagClient))
	if err != nil {
		return err
	}

	// Ratio cible : si --speed est actif et --ratio non explicitement fourni,
	// on désactive le plafond ratio (math.MaxFloat64) et c'est --duration qui arrête.
	targetRatio := flagRatio
	if loop && flagSpeed > 0 && !cmd.Flags().Changed("ratio") {
		targetRatio = math.MaxFloat64
	} else if targetRatio <= 0 {
		targetRatio = 2.0
	}

	cfg := session.Config{
		Torrent:     t,
		Profile:     profile,
		Port:        flagPort,
		TargetRatio: targetRatio,
		DryRun:      flagDryRun,
	}

	if loop {
		dur, err := time.ParseDuration(flagDuration)
		if err != nil {
			return fmt.Errorf("durée invalide %q: %w", flagDuration, err)
		}

		announceInterval, err := time.ParseDuration(flagAnnounceInterval)
		if err != nil {
			return fmt.Errorf("intervalle invalide %q: %w", flagAnnounceInterval, err)
		}

		if flagRandom < 0 || flagRandom >= 100 {
			return fmt.Errorf("--random doit être entre 0 et 99")
		}

		cfg.SpeedMBps = flagSpeed
		cfg.RandomPct = flagRandom
		cfg.AnnounceInterval = announceInterval

		return session.New(cfg).Loop(dur)
	}

	return session.New(cfg).Run()
}
