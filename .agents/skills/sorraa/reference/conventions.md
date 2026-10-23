# Conventions de code

Référence des étapes **Vert, puis propre** et **Clore**. Ce fichier ne garde que ce qu'aucun outil ne vérifie : ce que le linter, le formateur ou la CI imposent se lit dans leur configuration.

## Go

- **Erreurs.** Enveloppées avec leur contexte (`fmt.Errorf("import %s: %w", path, err)`), comparées par `errors.Is` / `errors.As`. Les erreurs du domaine sont des valeurs ou des types exportés de `core` ; `api` les traduit en statut HTTP en un seul endroit.
- **`context.Context`** en premier paramètre de tout ce qui fait une E/S ou peut durer ; jamais stocké dans une struct.
- **Interfaces déclarées côté consommateur**, petites (une à trois méthodes). Un constructeur renvoie le type concret.
- **Pas d'état global** : ni variable de paquet mutable, ni `init()` qui fait autre chose qu'enregistrer. Les dépendances passent par les constructeurs, câblés dans `cmd/sorraa`.
- **Temps et hasard injectés** (une horloge en paramètre) pour que les tests soient déterministes.
- **Journaux** avec `log/slog`, clés stables en `snake_case`, un identifiant de corrélation par tâche ou requête. Le niveau `Error` est réservé à ce qui demande une action de l'administrateur.
- **Concurrence.** Toute goroutine a un propriétaire qui l'arrête et un `context` qui l'annule.
- **Nommage.** Vocabulaire du domaine tel que défini dans le cahier : `Media`, `Unit`, `Version`, `Release`, `QualityProfile`, `CustomFormat`, `Indexer`, `DownloadClient`, `Grab`, `Import`, `Upgrade`. Un concept, un mot, partout (Go, SQL, API, TypeScript).

## Tests

- Tests de table pour `core` et `parser` ; chaque cas porte un nom lisible.
- Les connecteurs se testent contre des réponses enregistrées (`testdata/`) servies par `httptest`, sans réseau réel.
- `store` se teste sur une vraie base SQLite temporaire, migrations appliquées.
- `fileops` se teste dans `t.TempDir()`, y compris l'arrêt brutal entre journalisation et exécution.
- Un test décrit un comportement de l'exigence, pas l'implémentation ; il survit à un refactoring.

## SQL

- Tables et colonnes en `snake_case`, tables au pluriel, clé `id` entière, horodatages en UTC.
- Une migration = un fichier numéroté, relisible seul, avec les index que ses requêtes exigent.
- Les requêtes vivent dans `store` ; aucun SQL ailleurs.

## API

- Ressources au pluriel, `kebab-case` dans les chemins, `camelCase` dans le JSON.
- Erreurs au format `application/problem+json` (RFC 9457), avec un `code` stable exploitable par un client.
- Listes paginées par curseur, filtrables et triables ; jamais de liste non bornée.
- Toute modification d'un contrat existant sous `/api/v1` est additive.

## TypeScript / React

- `strict` activé, aucun `any` ; les types d'API viennent du client généré.
- État serveur par une bibliothèque de requêtes avec cache ; pas de copie manuelle dans un store global.
- Tout texte visible passe par l'i18n (français et anglais, UI-08) ; tout contrôle est atteignable au clavier et libellé (UI-09).

## Commits

[Conventional Commits](https://www.conventionalcommits.org), en anglais, à l'impératif. Le scope est le paquet principal touché.

```
feat(parser): recognise absolute numbering for anime releases

Daily and absolute-numbered names were parsed as season 1.

Refs: EF-05
```

- Types : `feat`, `fix`, `refactor`, `perf`, `test`, `docs`, `build`, `ci`, `chore`.
- `Refs: <ID>` pour tout commit qui sert une exigence ; plusieurs ID séparés par des virgules.
- Un commit = un changement cohérent qui passe `go run ./tools/dev check`. Le registre se met à jour dans le commit qui change le statut.
- Les crochets git s'exécutent toujours ; un crochet qui échoue se corrige.

## ADR

`docs/adr/NNNN-titre-en-kebab-case.md`, en anglais : *Context*, *Decision*, *Consequences*, *Alternatives considered*. Un ADR accepté ne se réécrit pas : un nouveau le remplace et le cite.
