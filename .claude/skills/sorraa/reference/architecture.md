# Architecture et invariants

Référence de l'étape **Placer**. Les règles d'import entre couches sont appliquées par `depguard` (`.golangci.yml`) ; le `doc.go` de chaque paquet dit son rôle. Le paquet `arrimport` existe mais est encore vide ; les familles `indexer` (Newznab et Torznab) et `downloader` (qBittorrent) de `connector` ont leur premier service ; `jobs` exécute la file de tâches persistée (ADR 0013), dont les tâches sont déclarées par `app` et enregistrées au câblage ; `fileops` ne contient que le cache de fichiers (ADR 0012) et la vérification d'un dossier.

## Couches

Les dépendances vont vers le bas, jamais l'inverse.

```
web/ (React, TypeScript)        clients tiers (MediaHub…)
            \                        /
             internal/api        HTTP, /api/v1, SSE, auth      ← contrat : api/openapi.yaml
                  |
             internal/app        cas d'usage, orchestration, transactions
              /        \
   internal/core      ports (interfaces déclarées par app/core)
   domaine pur              |
                  internal/store      SQLite, migrations
                  internal/connector  indexer, downloader, metadata, mediaserver, notify
                  internal/fileops    opérations de fichiers journalisées
                  internal/jobs       planificateur, file persistante
```

| Paquet | Contient | Dépend de |
| --- | --- | --- |
| `cmd/sorraa` | `main`, câblage | tout |
| `internal/core` | média, unité, version, qualité, formats personnalisés, moteur de décision | bibliothèque standard, sans E/S |
| `internal/parser` | analyse des noms de release, corpus `testdata/` | bibliothèque standard |
| `internal/app` | services (ajout, recherche, prise, import, upgrade) | `core`, `parser`, ports |
| `internal/store` | dépôts SQLite, `migrations/`, `queries/` ; `sqlcgen/` est généré | `core` |
| `internal/connector/<famille>/<service>` | une implémentation par service | `core`, le port de sa famille |
| `internal/fileops` | lien dur, copie, déplacement, corbeille, journal, simulation ; cache de fichiers refaisables (non journalisé) | `core` |
| `internal/jobs` | planification, file en base, reprise | `core`, `store` |
| `internal/secret` | scellement des secrets au repos (ADR 0014), chargement de la clé | bibliothèque standard |
| `internal/api` | handlers, mapping DTO, flux d'événements ; `apigen/` est généré depuis le contrat | `app` |
| `internal/webui` | l'interface compilée, embarquée dans le binaire | bibliothèque standard |
| `internal/compress` | compression gzip des réponses, autour de tout le serveur (ADR 0044) | bibliothèque standard |
| `internal/arrimport` | migration depuis Sonarr et Radarr | `app`, `core` |
| `web/` | interface, client d'API généré ; `src/layout` (cadre, menu latéral), `src/pages` (un écran par route, ADR 0011) | l'API seulement |

## Invariants

Chacun vient d'une exigence ; un changement qui en touche un se vérifie contre elle.

1. **Le cœur est pur.** `internal/core` et `internal/parser` n'importent ni réseau, ni base, ni système de fichiers, ni horloge globale (le temps arrive en paramètre). C'est ce qui rend NF-09 atteignable.
2. **Un connecteur s'ajoute sans toucher au cœur** (section 7). Le cœur parle à une interface par famille ; chaque service vit dans son propre paquet et s'enregistre au câblage.
3. **L'API d'abord** (section 8). L'interface web consomme uniquement `/api/v1`. `api/openapi.yaml` est le contrat : on le modifie en premier, serveur et client TypeScript en découlent.
4. **Un seul modèle** (EF-01, EA-03). Média → unités (film unique, ou saisons et épisodes) → versions (chacune son profil et son dossier). Film et série partagent tables et code ; une branche `if kind == movie` dans `app` ou `api` signale un modèle à corriger.
5. **Configuration partagée, surcharge locale** (EA-01). Profils, formats et clients se déclarent une fois ; un média porte au plus une surcharge, résolue en un seul endroit.
6. **Toute décision s'explique** (EA-04, EF-13). Le moteur renvoie, pour chaque release, le score par critère et la raison de chaque rejet sous forme de données typées ; l'API les expose telles quelles.
7. **Les fichiers passent par `fileops`** (NF-03, EF-33, EA-09). Aucun autre paquet n'appelle `os.Rename`, `os.Remove` ou `os.Link`. Chaque opération est journalisée avant exécution, supporte la simulation, et une suppression va à la corbeille par défaut.
8. **SQLite, un seul écrivain** (NF-01, NF-03). Mode WAL, clés étrangères actives, transactions courtes, aucune E/S réseau ou disque à l'intérieur d'une transaction, écritures sérialisées, lectures sur un pool séparé. Toute requête de liste est paginée et couverte par un index.
9. **Migrations en avant seulement** (section 11). Une migration versionnée ne se modifie plus : on en ajoute une. Sauvegarde automatique avant application.
10. **Les tâches survivent au redémarrage** (NF-03). Tout travail différé est une ligne de la file en base, idempotent, rejouable.
11. **Les secrets restent secrets** (NF-04, NF-05). Chiffrés au repos, absents des journaux, des réponses d'API (masqués) et des messages d'erreur. Authentification obligatoire dès la première requête : tant qu'elle n'existe pas, le serveur refuse toute adresse d'écoute hors boucle locale (`requireLoopback` dans `cmd/sorraa`), garde à ne lever qu'avec NF-04.
12. **Aucune compatibilité d'API avec Sonarr ou Radarr** (section 15) : l'API est propre au projet.

## Le point fragile : l'analyse des noms

Le cahier la désigne comme le module le plus risqué (sections 6 et 14). Son test est un corpus de vrais noms de release (`internal/parser/testdata/`), une ligne par nom avec le résultat attendu. Tout bug d'analyse commence par une ligne ajoutée au corpus ; aucune ligne n'en sort sans raison écrite dans le commit.
