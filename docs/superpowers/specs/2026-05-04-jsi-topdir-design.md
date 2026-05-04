# jsi-topdir — Design

**Date** : 2026-05-04
**Statut** : Draft
**Auteur** : sdejongh

## 1. Vue d'ensemble

`jsi-topdir` est un outil en ligne de commande cross-platform (Linux, macOS, Windows) qui scanne un répertoire et affiche les sous-dossiers les plus volumineux, triés par taille décroissante. Implémenté en Go pour produire un binaire statique standalone distribuable sans runtime.

**Cas d'usage principal** : identifier rapidement quels dossiers consomment le plus d'espace disque, sans dépendre d'utilitaires système (`du`, `ncdu`) qui varient selon la plateforme.

## 2. Interface CLI

```
jsi-topdir [PATH] [options]

Arguments:
  PATH                    Chemin à analyser (défaut: répertoire courant ".")

Options:
  -n, --top N             Nombre d'entrées à afficher (défaut: 10, 0 = toutes)
  -d, --depth N           Profondeur d'analyse (défaut: 1, 0 = illimitée)
  -L, --follow-symlinks   Suivre les liens symboliques (avec détection de boucle)
      --absolute          Afficher les chemins en absolu (défaut: relatif à PATH)
      --bytes             Afficher les tailles en octets bruts
      --color WHEN        auto | always | never (défaut: auto)
  -q, --quiet             Pas de spinner de progression sur stderr
  -h, --help              Aide
  -V, --version           Version
```

### Exemples

- `jsi-topdir` — top 10 des sous-dossiers du répertoire courant.
- `jsi-topdir /var --top 20 --depth 2` — top 20 sur 2 niveaux de `/var`.
- `jsi-topdir ~ -n 0 -L` — tous les sous-dossiers de `~`, en suivant les symlinks.
- `jsi-topdir D:\Projects -d 0` — analyse récursive complète sous Windows.

### Sémantique des options

- `--top 0` : pas de troncature, toutes les entrées affichées.
- `--depth 0` : profondeur illimitée.
- `--depth N` (N ≥ 1) : liste cumulative de tous les dossiers du niveau 1 jusqu'au niveau N inclus, fusionnés dans un même tri par taille. Une colonne `DEPTH` indique le niveau de chaque ligne.
- `PATH` est lui-même de profondeur 0 et n'apparaît pas dans la liste.

## 3. Format de sortie

```
SIZE       ITEMS    DEPTH  PATH
12.4 GB    34521    1      ./node_modules
3.1 GB     842      1      ./videos
≥ 1.7 GB   1203     1      ./backups            (incomplete)
512 MB     12       2      ./data/archives
?          ?        1      ./root_only          [permission denied]

Warnings:
  permission denied: ./backups/secret/
  permission denied: ./root_only/
```

### Détails

- **SIZE** : base 1024, suffixes `B`, `KB`, `MB`, `GB`, `TB`. Préfixe `≥` si scan partiel à cause de permissions. `?` si totalement inaccessible. Format brut en octets si `--bytes`.
- **ITEMS** : nombre de fichiers contenus (récursif, ne compte pas les dossiers). Représentation compacte au-delà de 9999 → `10k`, `1.2M`, `3.4G` (suffixes `k`/`M`/`G` à un chiffre après la virgule). `?` si inaccessible.
- **DEPTH** : niveau dans la hiérarchie depuis `PATH` (1 = enfant direct de PATH).
- **PATH** : relatif à `PATH` par défaut, absolu si `--absolute`.
- **Annotations en fin de ligne** : `(incomplete)` pour un scan partiel (au moins un descendant inaccessible), `[permission denied]` pour un dossier totalement inaccessible.
- **Tri** : taille décroissante. Les entrées totalement inaccessibles (`?`) en bas. Ex-aequo triés par chemin alphabétique.
- **Couleurs** (TTY) : tailles graduées selon ordre de grandeur (vert/jaune/rouge), lignes en erreur en rouge, lignes partielles en jaune.
- **Warnings** : section finale listant les chemins ayant posé problème (permissions, boucles symlinks). Omise si rien à signaler.
- **Spinner de progression** : émis sur stderr uniquement si stderr est un TTY et que `--quiet` n'est pas passé. Format : `Scanning... 12,453 dirs visited` rafraîchi en place ~10 fois/seconde.

### Symlinks dans le tableau

- **Mode default** (sans `--follow-symlinks`) : les symlinks vers des dossiers ne sont **pas listés** dans le tableau. Le focus est sur les dossiers réels qui occupent du disque.
- **Mode `--follow-symlinks`** : les symlinks vers des dossiers sont suivis et les dossiers cibles apparaissent comme s'ils étaient des enfants normaux. En cas de boucle, l'entrée est omise et un warning est émis.

## 4. Architecture

### Découpage en packages

```
cmd/jsi-topdir/main.go     # parsing CLI, orchestration, exit codes
internal/scanner/          # parcours FS récursif, agrégation
internal/scanner/symlinks  # canonicalisation et détection de boucles
internal/format/           # formatage tailles humaines, items compacts
internal/output/           # rendu tableau, couleurs, warnings
internal/progress/         # spinner stderr (no-op si non-TTY ou --quiet)
```

### Flux d'exécution

1. `main` parse les flags, valide `PATH` (existe, est un dossier), instancie un `Scanner` configuré avec `depth`, `followSymlinks`.
2. Le `Scanner` parcourt le FS via un pool de goroutines (taille = `runtime.NumCPU()`). Chaque worker traite un dossier : pour chaque entrée, fichier ou sous-dossier. Les sous-dossiers sont poussés dans une queue de travail.
3. Pour chaque dossier traité, on agrège la taille totale des fichiers directs et les tailles remontées par les sous-dossiers. Le résultat est un arbre `Node{path, size, items, depth, status, children}`.
4. Les erreurs de permission sont collectées dans une liste thread-safe (`sync.Mutex` + slice). Un dossier dont au moins un descendant a échoué est marqué `partial` ; un dossier totalement inaccessible est marqué `denied` (size/items = unknown).
5. À la fin du scan, `main` aplatit l'arbre selon `--depth`, trie par taille décroissante, tronque à `--top`, passe le résultat au module `output`.
6. Le module `output` rend le tableau et la section warnings.

### Détection de boucles symlinks

En mode `--follow-symlinks` :
- Pour chaque dossier visité, on calcule un identifiant canonique :
  - Unix : `(device, inode)` via `syscall.Stat_t`.
  - Windows : chemin canonique via `filepath.EvalSymlinks` + normalisation casse.
- Un `sync.Map[canonicalID]bool` partagé entre workers garde la trace.
- Avant d'entrer dans un dossier, on vérifie son ID. Si déjà vu, on skip et on émet un warning `symlink loop detected: <path>`.

### Cross-platform — points d'attention

- **Permissions** : `os.Lstat` + check `errors.Is(err, fs.ErrPermission)`.
- **Symlinks Windows** : `os.Lstat` détecte correctement `os.ModeSymlink` ; les junction points apparaissent comme `os.ModeIrregular`. Tester les deux.
- **TTY Windows** : utiliser `golang.org/x/term` pour la détection ; sur Windows 10+, activer les escape codes ANSI via `golang.org/x/sys/windows.SetConsoleMode` avec `ENABLE_VIRTUAL_TERMINAL_PROCESSING`.
- **Raccourcis Windows `.lnk`** : ce sont des fichiers normaux du point de vue FS, traités comme tels (pas suivis). Pas de logique spécifique.
- **Tailles** : utiliser `int64` partout (suffisant jusqu'à ~9 EB).

## 5. Gestion d'erreurs et exit codes

| Cas | Comportement | Exit code |
|---|---|---|
| `PATH` n'existe pas | Message stderr, abort | `2` |
| `PATH` n'est pas un dossier | Message stderr, abort | `2` |
| Flag invalide ou parsing CLI échoué | Message stderr + usage, abort | `2` |
| Permission refusée pendant le scan | Collecté en warning, scan continue | `0` |
| Boucle symlink détectée | Collecté en warning, scan continue | `0` |
| Scan terminé (avec ou sans warnings) | Output rendu | `0` |

**Politique** : un scan qui aboutit, même partiellement, est un succès. Les erreurs runtime sont communiquées dans l'output, pas via exit code.

## 6. Tests

- **Tests unitaires** par package :
  - `format` : conversions tailles humaines (boundaries 1023/1024, 999k/1M, etc.), compression items.
  - `output` : rendu tableau avec différentes combinaisons, warnings, troncature.
  - `scanner/symlinks` : canonicalisation, détection de boucle.
- **Tests d'intégration** scanner :
  - Créer une arborescence en code via `t.TempDir()`.
  - Cas couverts : dossier vide, dossier avec fichiers seulement, dossier avec sous-dossiers, symlink simple (mode default → ignoré, mode follow → suivi), symlink en boucle (mode follow → détecté), dossier `chmod 000` (Unix-only, skip sous Windows via `runtime.GOOS`).
- **Tests CLI smoke** : binaire compilé lancé sur une arborescence connue, vérification de l'output (regex sur quelques lignes).
- Tests Windows-spécifiques : symlinks (nécessitent privilège admin ou mode développeur), junction points.

## 7. Distribution

- `go build ./cmd/jsi-topdir` produit un binaire statique.
- Cross-compilation : `GOOS={linux,darwin,windows} GOARCH={amd64,arm64} go build`.
- Cibles initiales : `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`.
- `Makefile` avec cible `release` produisant les 5 binaires dans `dist/`.
- Pas de pipeline CI/CD pour la v1 ; `make release` local suffit.

## 8. Hors scope (v1)

Pour rester focalisé, exclus volontairement :

- Filtres `--include` / `--exclude` par pattern.
- Output JSON / CSV.
- Mode interactif (à la `ncdu`).
- Cache des scans précédents.
- Calcul de hash / déduplication.
- Internationalisation (l'output reste en anglais).
