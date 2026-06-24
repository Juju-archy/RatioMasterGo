# RatioMasterPlus

Outil de test d'announces BitTorrent pour la recherche défensive sur les trackers privés.  
Développé dans le cadre d'un projet d'étude en collaboration avec C411.

> **Usage autorisé uniquement.** Cet outil est destiné à aider les administrateurs de trackers à détecter et bloquer les ratiomasters. Ne pas utiliser sans autorisation explicite du tracker ciblé.

---

## Prérequis

- Go 1.22+

## Installation

```bash
git clone <repo>
cd RatioMasterPlus
go build -o ratiomasterplus .
```

---

## Commandes

### `run` — Announce unique

Envoie un announce `started` puis `stopped` avec le ratio cible d'un coup. Utile pour tester la détection d'une inflation instantanée de ratio.

```bash
./ratiomasterplus run --torrent <fichier.torrent> [options]
```

| Flag | Défaut | Description |
|---|---|---|
| `-t, --torrent` | *(requis)* | Chemin vers le fichier `.torrent` |
| `-r, --ratio` | `2.0` | Ratio upload/download cible |
| `-c, --client` | `qbittorrent` | Client à imiter (`qbittorrent`, `deluge`, `utorrent`, `transmission`) |
| `-p, --port` | `6881` | Port local rapporté au tracker |
| `--dry-run` | `false` | Affiche les announces sans les envoyer |

**Exemples :**

```bash
# Simuler un ratio de 3.0 avec qBittorrent
./ratiomasterplus run --torrent fichier.torrent --ratio 3.0

# Tester avec µTorrent, sans envoyer réellement
./ratiomasterplus run --torrent fichier.torrent --ratio 5.0 --client utorrent --dry-run
```

---

### `loop` — Announces répétées

Simule une session de seed longue durée avec announces périodiques.

- **Sans `--speed`** : envoie le ratio cible dès le premier announce (inflation instantanée).
- **Avec `--speed`** : incrémente l'upload graduellement à chaque announce selon la vitesse indiquée, jusqu'à atteindre le ratio cible ou la durée max.

```bash
./ratiomasterplus loop --torrent <fichier.torrent> [options]
```

| Flag | Défaut | Description |
|---|---|---|
| `-t, --torrent` | *(requis)* | Chemin vers le fichier `.torrent` |
| `-r, --ratio` | `2.0` | Ratio upload/download cible |
| `-c, --client` | `qbittorrent` | Client à imiter |
| `-p, --port` | `6881` | Port local rapporté au tracker |
| `--duration` | `1h` | Durée max de la session (ex : `30m`, `2h`, `24h`) |
| `--speed` | `0` | Vitesse max d'upload en MB/s (`0` = ratio instantané) |
| `--random` | `0` | Variation aléatoire en % sous `--speed` (ex : `20` → entre 80% et 100% de la vitesse max) |
| `--announce-interval` | `30m` | Intervalle entre deux announces (ex : `10m`, `30m`, `1h`) |
| `--dry-run` | `false` | Affiche les announces sans les envoyer |

**Exemples :**

```bash
# Inflation instantanée sur 2h (announces toutes les 30 min)
./ratiomasterplus loop --torrent fichier.torrent --ratio 3.0 --duration 2h

# Upload graduel à 10 MB/s fixe, announce toutes les 10 min
./ratiomasterplus loop --torrent fichier.torrent --ratio 5.0 --speed 10 --announce-interval 10m

# Vitesse aléatoire entre 8 et 10 MB/s (±20%), plus réaliste
./ratiomasterplus loop --torrent fichier.torrent --ratio 5.0 --speed 10 --random 20 --announce-interval 10m

# Simuler une connexion domestique variable (max 1 MB/s, fluctue jusqu'à -30%)
./ratiomasterplus loop --torrent fichier.torrent --ratio 2.0 --speed 1 --random 30 --announce-interval 30m --duration 24h

# Dry-run pour voir les announces sans les envoyer
./ratiomasterplus loop --torrent fichier.torrent --ratio 5.0 --speed 10 --announce-interval 1m --dry-run
```

---

## Clients supportés

| Identifiant | Client simulé | User-Agent |
|---|---|---|
| `qbittorrent` | qBittorrent 4.6.5 | `qBittorrent/4.6.5` |
| `deluge` | Deluge 2.1.1 | `Deluge/2.1.1 libtorrent/1.2.19` |
| `utorrent` | µTorrent 3.5.5 | `BitTorrent/7550 uTorrent/3550` |
| `transmission` | Transmission 4.0.5 | `Transmission/4.0.5` |

---

## Protocoles supportés

- **HTTP / HTTPS** — announce GET avec TLS natif (compatible Cloudflare)
- **UDP** — protocole UDP tracker (BEP 15) avec handshake connect + announce

Si un torrent contient plusieurs trackers, l'outil essaie chacun dans l'ordre jusqu'au premier succès.

---

## Signatures détectables (pour les admins C411)

| Pattern | Explication |
|---|---|
| `uploaded` = `size × ratio` dès le premier announce | Ratio atteint instantanément, sans progression |
| `left = 0` sans historique de téléchargement | Seed sans download préalable visible |
| `uploaded` constant entre deux announces | Aucun trafic réel entre deux sessions |
| Upload implicite > vitesse max physique | `total_uploaded / temps_seedé` dépasse ce qu'une connexion peut faire |
| IP ne sert aucun peer réel | Peer visible dans la liste mais injoignable en TCP |
| Peer ID valide mais comportement atypique | Format correct, mais aucune connexion entrante |
