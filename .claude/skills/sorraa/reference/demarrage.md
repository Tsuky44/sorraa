# Démarrage du dépôt

À suivre une seule fois, quand l'utilisateur donne le feu vert pour commencer. Une fois chaque case cochée par un fichier du dépôt, supprime ce fichier et son pointeur dans `SKILL.md`.

## 0. Prérequis de la machine

Go n'était pas installé sur le poste au 2026-10-09 (Node, Git et Docker l'étaient). Vérifie `go version` avant tout.

## 1. Décisions à écrire en ADR avant la première ligne de code

Le cahier tranche Go, React + TypeScript, SQLite en WAL, REST + OpenAPI. Il laisse ouverts les choix ci-dessous. Chaque recommandation est un point de départ à confirmer avec l'utilisateur, puis à figer dans un ADR.

| Sujet | Recommandation | Raison |
| --- | --- | --- |
| Nom du projet et chemin du module Go | À demander | « sorraa » est le nom du dossier ; le cahier exige un nom propre, distinct de Sonarr et Radarr |
| Licence | PolyForm Noncommercial 1.0.0 | Le cahier cite PolyForm ou CC BY-NC ; CC n'est pas faite pour du logiciel. À décider avant le premier partage (NF-10) |
| Pilote SQLite | `modernc.org/sqlite` (Go pur) | Pas de cgo : un seul binaire, compilation croisée amd64/arm64 simple (NF-08). À valider par une mesure sur 10 000 médias (NF-01) |
| Accès aux données | Requêtes SQL écrites à la main, code généré par `sqlc` | SQL lisible et typé, pas d'ORM à contourner |
| Migrations | Fichiers SQL numérotés embarqués dans le binaire, en avant seulement | Section 11 : migration automatique avec sauvegarde préalable |
| Contrat d'API | `api/openapi.yaml` écrit en premier, serveur et client TypeScript générés | L'interface n'est qu'un client de l'API (section 8) ; le contrat ne peut pas dériver |
| Routeur HTTP | `net/http` de la bibliothèque standard | Suffisant depuis Go 1.22, zéro dépendance |
| Temps réel | SSE | Flux serveur → client seulement, traverse les proxys sans réglage (section 11) |
| Front | Vite, React, TypeScript strict, embarqué dans le binaire par `embed` | Un seul conteneur, un seul port (section 11) |
| Configuration en fichier | YAML, appliquée au démarrage | EA-08 |

## 2. Socle de qualité, avant toute fonctionnalité

Dans cet ordre, chaque élément dans son propre commit :

1. `git init`, `.gitignore`, `.editorconfig`, `README.md`, fichier de licence.
2. `go.mod`, arborescence de [architecture.md](architecture.md) avec un `doc.go` par paquet décrivant son rôle et ce dont il a le droit de dépendre.
3. `.golangci.yml` : au minimum `errcheck`, `govet`, `staticcheck`, `revive`, `gosec`, `errorlint`, `contextcheck`, `sqlclosecheck`, `gofumpt`, et **`depguard`** configuré pour faire respecter les couches (invariants 1, 2 et 7 : `core` et `parser` sans E/S, `os.Rename`/`os.Remove`/`os.Link` réservés à `fileops`).
4. `Makefile` : `make check` (format, lint, `go test -race ./...`, validation OpenAPI et absence de dérive du code généré, lint + typecheck + tests + build du front), `make test`, `make build`, `make generate`.
5. Crochets git (`pre-commit` : format et lint des fichiers modifiés ; `commit-msg` : format Conventional Commits) installés par `make hooks`.
6. CI (GitHub Actions) : `make check` sur Linux, Windows et macOS ; build de l'image Docker amd64 et arm64.
7. `docs/adr/` avec les ADR de l'étape 1.
8. `CLAUDE.md` à la racine, trois lignes : charger le skill `sorraa`, la commande `make check`, le chemin du registre.
9. Déplace les mods `sorraa-suivi` et `sorraa-garde` dans le dépôt pour les versionner avec lui.

*Fait quand* : `make check` passe sur un dépôt qui ne contient encore qu'un `main` vide et un test trivial, en local et en CI.

## 3. Première tranche verticale

Avant d'élargir, traverse toutes les couches une fois avec la plus petite fonctionnalité possible : ajouter un film par son identifiant TMDb et le relire par l'API (EF-01, EF-02), de la migration SQL jusqu'à un écran minimal. Cette tranche valide l'arborescence, la génération OpenAPI et le modèle média → unité → version ; corrige la structure maintenant, pendant que c'est bon marché.
