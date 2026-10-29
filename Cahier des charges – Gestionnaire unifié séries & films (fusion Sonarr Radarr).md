# Cahier des charges – Gestionnaire unifié séries & films (fusion Sonarr/Radarr)

Oct 9, 2026 · @mathis

## 1. Contexte et objectifs

Le projet vise une application unique qui automatise l'acquisition, l'import et la gestion d'une bibliothèque de séries **et** de films, là où il faut aujourd'hui faire tourner deux outils distincts, Sonarr et Radarr.

**Constat.** Sonarr et Radarr reposent sur le même principe : surveiller des sorties via des indexeurs, choisir la meilleure release selon un profil de qualité, l'envoyer à un client de téléchargement, puis importer et renommer le fichier. Cette logique est dupliquée dans deux applications, avec deux interfaces, deux bases de données et deux jeux de réglages à maintenir en parallèle.

**Problèmes à résoudre :**

- configuration en double (profils de qualité, formats personnalisés, clients, notifications, règles de renommage) à garder synchronisée à la main ou avec des outils tiers ;
- aucune vue d'ensemble de la bibliothèque, du stockage ni des téléchargements en cours ;
- deux processus, deux ports, deux sauvegardes, deux mises à jour à gérer ;
- peu de logique commune entre les médias (espace disque, priorités, qualité cible globale, doublons).

**Objectifs :**

1. Un seul service, une seule interface, une seule base de données pour séries, films et, à terme, d'autres types de médias.
2. Une configuration partagée : un profil de qualité, un format personnalisé ou un client se déclare une fois et s'applique à tous les médias.
3. Faire mieux que Sonarr et Radarr sur tous les points : la parité fonctionnelle (section 4) est le plancher, livré en premier, pas le but ; sorraa n'est ni un clone ni une couche de compatibilité, il a son propre modèle et sa propre API (section 5).
4. Une migration sans perte depuis les deux outils existants.
5. Une utilisation fluide sur un petit serveur (Docker, NAS, Unraid) avec une consommation raisonnable.

## 2. Périmètre

La première version couvre uniquement la gestion automatisée de séries et de films ; le reste est volontairement laissé à d'autres outils.

|  | Inclus (v1) | Exclu de la v1 |
| --- | --- | --- |
| Médias | Séries TV, films, animes (en tant que séries) | Musique, livres, jeux |
| Acquisition | Recherche automatique, RSS, recherche manuelle, upgrades de qualité | Hébergement ou fourniture de contenu |
| Sources | Indexeurs Usenet (Newznab) et torrent (Torznab), gestion intégrée des indexeurs | Moteur de téléchargement interne (le client reste externe) |
| Bibliothèque | Import, renommage, déplacement, suivi des fichiers manquants | Lecteur vidéo, transcodage |
| Interface | Application web responsive, API REST | Application mobile native |
| Utilisateurs | Un compte administrateur ; les demandes passent par un outil externe (MediaHub) via l'API | Multi-tenant complet, gestion des demandes intégrée, recherche de sous-titres |

**Hypothèses :**

- l'outil est auto-hébergé et destiné à gérer des contenus dont l'utilisateur a le droit de disposer ;
- les clients de téléchargement (qBittorrent, SABnzbd, etc.) et le serveur média (Plex, Jellyfin, Emby) restent des applications indépendantes ;
- une base de métadonnées publique (TMDb, TheTVDB) fournit les fiches, les saisons et les épisodes.

## 3. Utilisateurs et cas d'usage

Trois profils sont visés, du plus technique au plus occasionnel.

| Profil | Besoin principal | Cas d'usage type |
| --- | --- | --- |
| Administrateur (hébergeur) | Tout contrôler, automatiser, superviser | Configure indexeurs, clients et profils une fois ; surveille l'espace disque et les erreurs |
| Utilisateur avancé | Qualité précise, règles fines | Définit des formats personnalisés (codec, langue, groupe de release) et des upgrades automatiques |
| Demandeur (famille, amis) | Demander un titre simplement | Demande un titre dans MediaHub, qui transmet la demande à l'API ; suit l'état |

**Cas d'usage principaux :**

1. Ajouter une série ou un film depuis une recherche unique, avec le profil et le dossier racine appropriés.
2. Surveiller les nouvelles sorties (épisodes, films) et télécharger automatiquement la meilleure release.
3. Remplacer un fichier existant quand une meilleure version apparaît (upgrade).
4. Importer une bibliothèque déjà présente sur disque et la réconcilier avec les métadonnées.
5. Rechercher une release manuellement quand l'automatique échoue, avec le détail des rejets.
6. Obtenir une vue unique : calendrier, activité, espace disque et santé du système.

## 4. Exigences fonctionnelles du socle fusionné

Ce socle reprend ce que font déjà Sonarr et Radarr, dans un modèle unique. Priorités : **M** = indispensable, **S** = important, **C** = souhaitable.

### 4.1 Bibliothèque et métadonnées

| ID | Exigence | Prio |
| --- | --- | --- |
| EF-01 | Modèle de données commun : un « média » (film ou série) avec des « unités » (film unique, ou saisons et épisodes) | M |
| EF-02 | Recherche et ajout d'un titre via la base de métadonnées, avec affiche, résumé, dates de sortie | M |
| EF-03 | Suivi (monitoring) par média, saison ou épisode, avec état clair : manquant, téléchargé, à améliorer | M |
| EF-04 | Plusieurs dossiers racine, avec choix par défaut selon le type de média | M |
| EF-05 | Gestion des séries spéciales : animes (numérotation absolue), épisodes spéciaux, séries quotidiennes | S |
| EF-06 | Collections et listes (suites de films, listes publiques) avec ajout automatique | S |
| EF-07 | Rafraîchissement périodique des métadonnées et détection des changements (nouveaux épisodes, dates modifiées) | M |

### 4.2 Recherche et sélection des releases

| ID | Exigence | Prio |
| --- | --- | --- |
| EF-10 | Lecture périodique des flux RSS des indexeurs et recherche ciblée à l'ajout | M |
| EF-11 | Profils de qualité : liste ordonnée de qualités acceptées, seuil d'upgrade, qualité désirée | M |
| EF-12 | Formats personnalisés : règles avec score (codec, langue, source, groupe de release, mots interdits) | M |
| EF-13 | Recherche manuelle interactive avec la raison de rejet de chaque release | M |
| EF-14 | Délais configurables (attendre une meilleure release avant de prendre la première) | S |
| EF-15 | Liste noire de releases échouées, pour ne pas les reprendre | M |
| EF-16 | Prise en compte de la taille minimale et maximale par minute ou par Go | S |

### 4.3 Indexeurs et clients de téléchargement

| ID | Exigence | Prio |
| --- | --- | --- |
| EF-20 | Gestion intégrée des indexeurs (Newznab et Torznab), sans application séparée : test, priorité, limites d'appels | M |
| EF-21 | Clients Usenet et torrent (qBittorrent, SABnzbd, NZBGet, Transmission, Deluge) | M |
| EF-22 | Catégories et dossiers distincts par type de média, avec priorité par client | M |
| EF-23 | Suivi de la file : progression, erreurs, échecs et nouvelle tentative automatique avec autre release | M |
| EF-24 | Mappage de chemins distants (Docker, NAS) entre client et application | M |

### 4.4 Import, renommage et maintenance

| ID | Exigence | Prio |
| --- | --- | --- |
| EF-30 | Import automatique des téléchargements terminés (lien dur, copie ou déplacement) | M |
| EF-31 | Modèles de renommage configurables pour films et épisodes, avec aperçu | M |
| EF-32 | Import manuel d'un dossier existant, avec correspondance proposée et corrigeable | M |
| EF-33 | Remplacement propre lors d'un upgrade, avec corbeille récupérable | M |
| EF-34 | Analyse des fichiers (codec, résolution, langues, sous-titres) avec ffprobe ou équivalent | M |
| EF-35 | Suppression de fichiers : corbeille ou suppression définitive, au choix de l'utilisateur | S |

### 4.5 Suivi et notifications

| ID | Exigence | Prio |
| --- | --- | --- |
| EF-40 | Calendrier unifié des sorties, exportable en iCal | M |
| EF-41 | Historique complet par média (recherche, prise, import, upgrade, erreur) | M |
| EF-42 | Notifications : Discord, Telegram, e-mail, Gotify, webhook générique, selon des événements choisis | M |
| EF-43 | Connexion aux serveurs média (Plex, Jellyfin, Emby) pour déclencher un scan ciblé après import | M |

## 5. Améliorations par rapport à Sonarr et Radarr

La valeur du projet tient moins à la fusion elle-même qu'à ce qu'elle permet : mutualiser la configuration, et intégrer des fonctions aujourd'hui assurées par des applications annexes.

| ID | Limite actuelle | Amélioration proposée | Prio |
| --- | --- | --- | --- |
| EA-01 | Profils, formats et clients à dupliquer dans deux outils | Configuration unique, partagée entre tous les médias, avec surcharge possible par média | M |
| EA-02 | Formats personnalisés à recopier ou à synchroniser par un outil tiers | Import et mise à jour de jeux de règles communautaires (par exemple les guides TRaSH) depuis l'interface, avec aperçu des changements | S |
| EA-03 | Une seule version d'un média par instance, d'où des doubles installations (1080p et 4K) | Plusieurs versions d'un même média dans une seule installation, chacune avec son profil et son dossier | M |
| EA-04 | Rejets parfois peu lisibles | Explication détaillée et chiffrée du choix : score de chaque critère, raison de chaque rejet | M |
| EA-05 | Peu de contrôle sur l'espace disque | Estimation avant téléchargement, seuils d'alerte, règles de nettoyage et vue de l'occupation par média | S |
| EA-06 | Pas d'API pensée pour des outils de demandes | API de demandes (créer, suivre, annuler une demande, webhooks d'état) permettant de brancher MediaHub ou un outil similaire | M |
| EA-07 | Pas de gestion des sous-titres (application séparée) | Hors v1 : le modèle de données garde la place des pistes de sous-titres détectées (EF-34), la recherche de sous-titres viendra plus tard | C |
| EA-08 | Configuration surtout via l'interface | Configuration exportable en fichier texte versionnable (YAML ou JSON), applicable au démarrage | S |
| EA-09 | Pas de mode simulation | Mode « essai » : montre ce qui serait téléchargé, renommé ou supprimé, sans rien écrire | S |
| EA-10 | Limites de bande passante gérées côté client | Plages horaires et priorités (nouveautés avant le rattrapage de la bibliothèque) | C |
| EA-11 | Détection de doublons limitée | Détection de doublons et de fichiers de qualité identique sur toute la bibliothèque | C |
| EA-12 | Authentification locale simple | Connexion SSO via OpenID Connect, à côté des comptes locaux | S |
| EA-13 | Supervision limitée | Santé détaillée et métriques au format Prometheus | C |
| EA-14 | Extension difficile | Système de plugins pour indexeurs, notifications et sources de métadonnées (voir section 8) | C |

**Recommandation de séquence :** livrer d'abord la parité fonctionnelle (section 4) avec EA-01, EA-03 et EA-04, qui justifient à elles seules la fusion ; les autres améliorations arrivent par phases (section 13).

## 6. Architecture technique proposée

Un service unique expose une API ; l'interface web et les outils tiers sont des clients de cette même API, et toutes les intégrations passent par des connecteurs.

&#91;embedded content: architecture · 4 couches\]

L'interface web et les outils tiers passent par la même API ; le cœur appelle des connecteurs qu'on peut remplacer ou ajouter sans le modifier.

Choix de stack proposés, la réécriture complète est décidée, la base SQLite avec WAL aussi, le langage Go est confirmé (section 15) :

| Brique | Proposition | Alternative | Raison |
| --- | --- | --- | --- |
| Serveur | Go | .NET, Rust | Un seul binaire, faible mémoire, déploiement simple |
| Interface | TypeScript, React | Vue, Svelte | Écosystème large, composants prêts pour tableaux et grilles |
| Base de données | SQLite optimisée (mode WAL, index, transactions courtes) | PostgreSQL (écarté pour la v1) | Zéro installation ; réglages pensés pour un gros volume de données |
| Tâches | Planificateur interne, file persistante en base | File externe | Pas de dépendance supplémentaire ; reprise après redémarrage |
| Analyse des noms de release | Module dédié, testé sur un corpus réel | — | C'est le point le plus fragile : il doit être isolé et testé en continu |
| Analyse des fichiers | ffprobe | MediaInfo | Outil standard, déjà présent dans la plupart des images |

## 7. Intégrations externes

Chaque intégration passe par une interface commune (un « connecteur ») pour qu'un nouveau service s'ajoute sans toucher au cœur.

| Famille | Services visés en v1 | Remarque |
| --- | --- | --- |
| Métadonnées | TMDb (films, séries), TheTVDB (séries, numérotation) | Clé d'API de l'utilisateur, cache local, repli si un service est indisponible |
| Indexeurs | Newznab, Torznab | Protocoles ouverts ; compatibilité avec les indexeurs déjà utilisés |
| Clients de téléchargement | qBittorrent, SABnzbd, NZBGet, Transmission, Deluge | Test de connexion et lecture de la file |
| Serveurs média | Plex, Jellyfin, Emby | Scan ciblé du dossier importé |
| Notifications | Discord, Telegram, e-mail, Gotify, webhook | Événements au choix |
| Listes | Listes TMDb, Trakt, IMDb | Ajout automatique avec filtres |
| Authentification | Comptes locaux, OpenID Connect | SSO pour hébergement derrière un proxy |

MediaHub, l'outil de demandes développé par l'utilisateur (OnyxHub, qui devait le remplacer, est abandonné : ADR 0028), se branche sur l'API de demandes décrite en section 8. Les conditions d'utilisation de chaque service (clés d'API, quotas, usage commercial) sont à vérifier avant le développement ; la section 14 les liste parmi les risques.

## 8. API, webhooks et plugins

Toute fonction de l'interface doit exister dans l'API : l'interface web n'est qu'un client parmi d'autres.

- **API REST** la plus complète et performante possible, documentée (OpenAPI), authentifiée par clé d'API ou jeton de session, versionnée (`/api/v1`).
- **Temps réel** : flux d'événements (WebSocket ou SSE) pour la file de téléchargement, l'activité et les notifications dans l'interface.
- **Webhooks sortants** : événements ajout, recherche, prise, import, upgrade, échec, avec signature de la charge utile.
- **Plugins** (phase ultérieure) : interface stable pour ajouter un indexeur, un client, une source de métadonnées ou une notification, exécutés de façon isolée du cœur.
- **API de demandes** : points d'accès pour créer, suivre et annuler une demande de film ou de série, avec notification des changements d'état par webhook. Ils sont conçus pour MediaHub et servent aussi à tout outil de demandes similaire. Aucune compatibilité avec l'API de Sonarr et Radarr : l'API est propre au projet et se dessine pour ce que sorraa sait de plus (versions, scores, état par unité, fichiers), pas pour imiter ce que l'API des deux autres sait transporter. Les clients s'adaptent à sorraa, pas l'inverse ; MediaHub garde Sonarr et Radarr en option, derrière le choix de son administrateur.

## 9. Interface utilisateur

L'interface doit rendre l'état de la bibliothèque lisible d'un coup d'œil et réduire le nombre de clics pour les gestes courants.

| ID | Exigence | Prio |
| --- | --- | --- |
| UI-01 | Application web responsive (ordinateur, tablette, téléphone), thèmes clair et sombre | M |
| UI-02 | Tableau de bord unique : activité en cours, prochaines sorties, santé, espace disque | M |
| UI-03 | Bibliothèque unifiée avec filtres (type, état, qualité, profil) et tri, en grille ou en liste | M |
| UI-04 | Recherche globale avec raccourci clavier, couvrant films, séries et ajout de nouveaux titres | M |
| UI-05 | Fiche détaillée par média : fichiers, historique, versions, sous-titres, actions en un clic | M |
| UI-06 | Actions groupées (changer de profil, relancer une recherche, supprimer) sur une sélection | S |
| UI-07 | Assistant de premier démarrage : dossiers, indexeurs, client, profil de qualité | S |
| UI-08 | Interface en français et en anglais dès la v1, structure prête pour d'autres langues | S |
| UI-09 | Accessibilité : navigation au clavier, contrastes suffisants, libellés pour lecteurs d'écran | S |

## 10. Exigences non fonctionnelles

Les chiffres ci-dessous sont des cibles de départ, à valider par des mesures sur une vraie bibliothèque.

| ID | Domaine | Exigence | Cible proposée |
| --- | --- | --- | --- |
| NF-01 | Performance | Affichage de la bibliothèque fluide sur de grosses collections | 10 000 médias, liste affichée en moins de 2 s |
| NF-02 | Ressources | Consommation réduite au repos, adaptée à un petit serveur | Moins de 300 Mo de mémoire au repos |
| NF-03 | Fiabilité | Aucune perte de données après un arrêt brutal ; tâches reprises au redémarrage | Base transactionnelle, opérations de fichiers journalisées |
| NF-04 | Sécurité | Authentification obligatoire, mots de passe hachés, clés d'API révocables, protection CSRF | Défaut sûr dès l'installation |
| NF-05 | Sécurité | Secrets (clés d'API, mots de passe de clients) chiffrés au repos | Clé de chiffrement configurable |
| NF-06 | Sauvegarde | Sauvegarde et restauration complètes en un clic, planifiées | Archive unique, restauration testée |
| NF-07 | Observabilité | Journaux structurés, niveaux réglables, écran de santé | Journal consultable dans l'interface |
| NF-08 | Portabilité | Fonctionne sous Linux, Windows et macOS, en image Docker multi-architecture | amd64 et arm64 |
| NF-09 | Maintenabilité | Tests automatisés sur la logique de sélection et d'import | Couverture élevée du cœur métier |
| NF-10 | Licence et code | Projet personnel, ouvert plus tard à quelques personnes ; licence de code source ouvert interdisant l'usage commercial | Décision avant le premier partage du code |

## 11. Déploiement

Le mode de livraison principal est une image Docker unique, pensée pour les installations domestiques.

- **Image Docker** multi-architecture, un seul conteneur, un seul port, un volume de configuration et des volumes pour les médias et les téléchargements.
- **Variables d'environnement** pour l'identifiant utilisateur et de groupe (PUID/PGID), le fuseau horaire, l'URL de base (pour un proxy inverse en sous-chemin) et les secrets.
- **Gestion des chemins** : respect des liens durs entre dossier de téléchargement et bibliothèque, avec avertissement si les deux sont sur des systèmes de fichiers différents.
- **Compatibilité proxy inverse** : en-têtes standard, WebSocket, URL de base configurable.
- **Binaires natifs** pour Linux, Windows et macOS en complément, et modèle d'installation pour NAS (par exemple Unraid).
- **Mises à jour** : migrations de base automatiques, avec sauvegarde préalable et retour arrière possible.

## 12. Migration depuis Sonarr et Radarr

La migration doit se faire sans retraiter la bibliothèque ni perdre l'historique.

1. **Lecture seule d'abord** : l'outil se connecte à l'API de chaque instance existante (ou lit sa base) sans rien modifier.
2. **Import des réglages** : profils de qualité, formats personnalisés, indexeurs, clients, notifications, modèles de renommage, dossiers racine.
3. **Import de la bibliothèque** : séries, films, état de suivi, fichiers déjà présents rattachés sans déplacement.
4. **Import de l'historique** : prises, imports et échecs, pour éviter de retélécharger.
5. **Rapport de migration** : ce qui a été repris, fusionné, ignoré ou à vérifier (par exemple deux profils identiques fusionnés en un).
6. **Période de cohabitation** : possibilité de laisser les anciens outils en lecture seule le temps de vérifier, avant de les arrêter.

Critère d'acceptation : sur une bibliothèque de test, aucun fichier n'est déplacé, aucun doublon n'est créé, et le rapport liste chaque écart.

## 13. Roadmap par phases

Le développement avance par phases, chacune fermée par un jalon avec un critère d'acceptation clair. Les durées ne sont pas fixées : le projet avance quand le temps le permet.

&#91;embedded content: roadmap · 5 phases, 4 jalons\]

Chaque jalon se vérifie sur une bibliothèque de test réelle, pas seulement par des tests automatiques.

## 14. Risques et points légaux

Le risque principal est l'ampleur : Sonarr et Radarr représentent des années de cas particuliers, que la parité fonctionnelle doit reprendre.

| Risque | Impact | Mesure prévue |
| --- | --- | --- |
| Sous-estimation des cas limites (numérotation des animes, releases mal nommées, formats exotiques) | Élevé | Jeu de tests construit à partir de vrais noms de releases ; phase bêta avec de vraies bibliothèques |
| Dépendance aux services de métadonnées (quotas, conditions, indisponibilité) | Moyen | Cache local, connecteurs remplaçables, lecture des conditions d'utilisation avant le développement |
| Licences : copier du code de Sonarr ou Radarr imposerait de respecter leur licence (à vérifier, probablement GPL v3) | Moyen | Réécriture complète décidée : ne reprendre que leurs comportements, pas leur code |
| Marques : les noms Sonarr et Radarr appartiennent à leurs projets | Faible | Nom propre au projet ; mention de compatibilité factuelle seulement |
| Perte de fichiers lors d'un import ou d'un upgrade | Élevé | Opérations journalisées, corbeille par défaut, mode simulation (EA-09) |
| Sécurité : l'application manipule des clés d'API et peut être exposée sur Internet | Élevé | Authentification obligatoire, secrets chiffrés, revue de sécurité avant la v1 |
| Usage du logiciel sur des contenus non autorisés | Moyen | L'outil ne fournit aucun contenu ni indexeur par défaut ; la documentation rappelle que l'utilisateur est responsable des contenus qu'il gère |
| Charge de maintenance pour un projet personnel | Élevé | Périmètre v1 maîtrisé (section 2), plugins pour déléguer l'extension |

## 15. Décisions prises et points restants

Les choix ci-dessous ont été tranchés ; ils s'appliquent à tout le document.

&#32;oui pour go&#32;

&#32;open sources mais pas la possibiliter de l'utiliser a des fin commercial&#32;

&#32;non pour le coup le projet a pas de durer je fais sa quand j'ai du temps&#32;

&#32;je veux que l'api du projet sois le plus éfficase et complet possible et en api rest c'est tout&#32;

| Sujet | Décision |
| --- | --- |
| Nature du projet | Projet personnel, ouvert plus tard à quelques personnes |
| Approche | Réécriture complète, sans fork de Sonarr ni de Radarr |
| Langage du serveur | Go |
| API | REST, propre au projet, la plus efficace et la plus complète possible, sans compatibilité avec Sonarr et Radarr |
| Demandes | Pas de gestion intégrée en v1 ; l'API couvre les demandes pour brancher MediaHub, l'outil de demandes de l'utilisateur, qui gagne un client natif de sorraa |
| Sous-titres | Pas indispensables en v1 (priorité C) |
| Base de données | SQLite seule, optimisée pour un gros volume de données, en mode WAL au minimum ; PostgreSQL écarté pour la v1 |
| Licence | Code source ouvert mais usage commercial interdit (licence « non commerciale », par exemple PolyForm Noncommercial ou CC BY-NC) ; ce n'est donc pas de l'open source au sens strict |
| Calendrier | Pas de durées fixées : le projet avance quand l'utilisateur a du temps |
