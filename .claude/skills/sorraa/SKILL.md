---
name: sorraa
description: Méthode de travail du projet sorraa (gestionnaire unifié séries & films, Go + React + SQLite). À charger avant de concevoir, coder, tester, relire ou planifier quoi que ce soit dans ce dépôt, pour démarrer le dépôt, et pour toute question de suivi ou d'avancement des exigences (EF-, EA-, UI-, NF-, API-, DEP-, MIG-).
---

# sorraa — méthode de travail

Trois sources de vérité, chacune pour une seule chose :

| Quoi | Où |
| --- | --- |
| Ce qu'il faut construire | `Cahier des charges – Gestionnaire unifié séries & films (fusion Sonarr Radarr).md` |
| Où on en est | `.claude/suivi/exigences.json` (le **registre**) |
| Pourquoi c'est construit ainsi | `docs/adr/` (un ADR par décision structurante) |

Le code, ses commentaires, les commits et les ADR s'écrivent en anglais ; le cahier des charges, le registre et les échanges restent en français.

## Le cycle : une exigence à la fois

Tout travail suit ce cycle. Ce que le démarrage du dépôt a laissé ouvert est dans [reference/demarrage.md](reference/demarrage.md).

1. **Ancrer.** Nomme l'exigence servie par son ID et relis sa ligne dans le cahier des charges. Passe-la à `en_cours` dans le registre. Un travail sans ID est soit de l'outillage (dis-le), soit hors périmètre : la section 2 du cahier liste les exclusions de la v1, et un ajout de périmètre se décide avec l'utilisateur avant d'écrire du code.
   *Fait quand* : le registre porte l'ID en `en_cours` et tu peux citer son critère d'acceptation.

2. **Placer.** Situe le changement dans les couches de [reference/architecture.md](reference/architecture.md) et vérifie chaque invariant qu'il touche. Un choix qui engage plus d'un paquet, une dépendance nouvelle ou un format persistant (schéma, API, fichier de config) s'écrit en ADR avant le code.
   *Fait quand* : chaque fichier à créer ou modifier a sa couche, et tout choix structurant a son ADR.

3. **Rouge.** Écris le test qui échoue. Pour l'analyse des noms de release, le test est une ligne ajoutée au corpus ; pour le moteur de décision, un cas de table avec le score attendu et la raison attendue.
   *Fait quand* : le test échoue pour la bonne raison.

4. **Vert, puis propre.** Implémente le minimum qui passe, puis remets le code au niveau de [reference/conventions.md](reference/conventions.md).

5. **Prouver.** Lance la vérification complète du dépôt, `go run ./tools/dev check` (format, lint et couches, dérive du code généré, tests, front). Une fonction visible dans l'interface existe aussi dans l'API et dans `api/openapi.yaml`. Un changement de comportement visible se constate aussi sur le serveur lancé, pas seulement dans les tests.
   *Fait quand* : la commande sort en 0 et sa sortie est sous tes yeux, pas supposée.

6. **Clore.** Mets à jour le registre : statut, `preuves` (chemins des tests qui couvrent l'exigence), `notes` pour ce qui reste. Commit au format de [reference/conventions.md](reference/conventions.md), avec `Refs: <ID>`.
   *Fait quand* : registre et code disent la même chose dans le même commit.

## Le registre

`.claude/suivi/exigences.json` porte une entrée par exigence : `id`, `section`, `titre`, `prio` (M, S, C), `statut`, `preuves`, `notes`.

| Statut | Signifie |
| --- | --- |
| `a_faire` | Rien de livré |
| `en_cours` | Travail ouvert ; garde ce lot petit (une à trois exigences) |
| `fait` | Code et tests automatisés fusionnés, `preuves` rempli |
| `verifie` | Constaté sur une vraie bibliothèque de test (exigence des jalons, section 13) ; seul l'utilisateur prononce ce statut |
| `reporte` | Sorti du lot courant, raison dans `notes` |

Les entrées marquées `"derive": true` (API-, DEP-, MIG-) reprennent les sections 8, 11 et 12, que le cahier ne numérote pas : leur ID et leur priorité sont une lecture, à faire confirmer.

Le mod `sorraa-suivi` affiche ce registre (ligne d'état, commande `/suivi`, volet d'avancement à trois onglets : aperçu, sections, liste) ; le mod `sorraa-garde` refuse les écritures qui cassent un invariant. Un refus de `sorraa-garde` se traite en corrigeant l'approche.

## Ordre de livraison

Parité fonctionnelle (section 4) avec EA-01, EA-03 et EA-04 d'abord : ce sont elles qui justifient la fusion. À l'intérieur d'une phase, M avant S avant C. Le détail des cinq phases et de leurs jalons était un schéma du cahier, absent de l'export Markdown : demande-le à l'utilisateur avant de planifier au-delà du socle.

## Salle blanche

sorraa reproduit des *comportements* de Sonarr et Radarr, observés depuis leur documentation, leur interface et leur API. Leur code source (GPL v3) reste fermé pendant tout le projet : ni lecture pour s'en inspirer, ni traduction, ni reprise de tests ou d'expressions régulières. Les noms Sonarr et Radarr n'apparaissent que dans des mentions factuelles de compatibilité (import, migration).
