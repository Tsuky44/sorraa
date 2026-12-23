# sorraa

Films et séries dans une seule application : sorraa cherche ce qui manque, l'envoie au client de téléchargement, puis range et renomme les fichiers. Un seul conteneur, là où il faut d'habitude Sonarr et Radarr.

![La bibliothèque](docs/images/bibliotheque.png)

## Comment ça marche

1. **Tu ajoutes un titre.** Les infos et l'affiche viennent de TMDb.
2. **sorraa interroge tes indexeurs** (Prowlarr) et classe les releases selon ton profil : qualité, langue, taille, sources.
3. **La meilleure part dans qBittorrent**, et sa progression se suit en direct.
4. **Le fichier est importé** par lien dur : renommé, rangé, sans copie, et le torrent continue de partager.

Les nouveaux épisodes et les meilleures versions sont ensuite pris tout seuls.

| Recherche : chaque release est classée et expliquée | Activité : les téléchargements en cours |
| --- | --- |
| ![Recherche de releases](docs/images/recherche.png) | ![Activité](docs/images/activite.png) |
| **Série : l'état de chaque épisode** | **Indexeurs branchés sur Prowlarr** |
| ![Fiche d'une série](docs/images/serie.png) | ![Indexeurs](docs/images/indexeurs.png) |

## Compatible avec

| Rôle | Services |
| --- | --- |
| Indexeurs | Prowlarr, Jackett, ou tout service Torznab / Newznab |
| Téléchargement | qBittorrent 4 et 5 |
| Métadonnées | TMDb |
| Notifications | Discord, Telegram, Slack, Signal, ntfy, Gotify, Pushover, e-mail, webhook |
| Fichiers distants (seedbox, NAS) | SFTP, FTP, FTPS, SMB |
| Formats personnalisés | import des exports JSON de Sonarr et Radarr |
| Autres outils | API REST avec clés, calendrier iCal |

## Installation

Il faut Docker, qBittorrent, Prowlarr et une clé TMDb gratuite ([à créer ici](https://www.themoviedb.org/settings/api)).

1. Mets [`docker-compose.yml`](docker-compose.yml) et [`.env.example`](.env.example) dans un dossier, et renomme le second en `.env`.
2. Dans `.env`, colle ta clé TMDb.
3. Dans `docker-compose.yml`, adapte `PUID` / `PGID` et le dossier des médias.
4. Lance :

   ```bash
   docker compose up -d
   ```

5. Ouvre `http://<ip-du-serveur>:8787` et crée ton compte tout de suite : le premier venu peut le faire.

**Le point important : un seul dossier monté**, avec les téléchargements et la bibliothèque dedans, et le même chemin dans qBittorrent. Avec deux montages séparés, chaque import devient une copie et prend deux fois la place.

```
/srv/media            monté sur /media dans sorraa ET dans qBittorrent
├── downloads         dossier de téléchargement de qBittorrent
├── films
└── series
```

### Premiers réglages

Dans **Réglages** :

1. **Dossiers racine** : `/media/films` et `/media/series`. « Importer l'existant » reprend une bibliothèque déjà là.
2. **Indexeurs** : protocole Torznab, l'adresse de l'indexeur dans Prowlarr (`http://prowlarr:9696/1`) et la clé d'API de Prowlarr.
3. **Clients de téléchargement** : l'adresse de qBittorrent et ses identifiants.
4. **Profils de qualité** : HD 1080p par défaut, à ajuster si besoin.

Chaque connexion a un bouton **Tester**.

### Bon à savoir

- **Mise à jour** : `docker compose pull && docker compose up -d`.
- **Sauvegarde** : le dossier `data`, qui contient la base et `secret.key`, la clé qui déchiffre les mots de passe enregistrés.
- **Accès extérieur** : passe par un VPN ou un reverse proxy en HTTPS, n'ouvre pas le port directement sur Internet.

## Développement

Go 1.27+ et Node 24+.

```bash
npm ci --prefix web         # dépendances de l'interface, une fois
go run ./tools/dev build    # construit l'interface et bin/sorraa
go run ./tools/dev check    # format, lint, tests, contrat d'API, interface
```

Contrat d'API : [`api/openapi.yaml`](api/openapi.yaml). Décisions d'architecture : [`docs/adr/`](docs/adr/).

## Licence

[PolyForm Noncommercial 1.0.0](LICENSE.md) : code ouvert, usage commercial interdit.

sorraa ne fournit ni contenu ni indexeur : il gère ce que tu as le droit d'utiliser. Ce produit utilise l'API TMDB mais n'est ni approuvé ni certifié par TMDB. Les titres des captures sont inventés.
