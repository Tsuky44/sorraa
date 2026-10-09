# Restes du démarrage

Le dépôt a été créé le 2026-10-09 : socle de qualité, ADR 0001 à 0010 et première tranche verticale (ajout d'un film par identifiant TMDb, relu par l'API et l'interface). Ce fichier ne garde que ce qui n'a pas pu être fait ce jour-là. Supprime chaque ligne quand elle est réglée, puis ce fichier et son pointeur dans `SKILL.md`.

- **CI jamais exécutée.** `.github/workflows/ci.yml` existe mais le dépôt n'a pas de distant. Au premier push, vérifie que `go run ./tools/dev check` passe sur Linux, Windows et macOS, détecteur de courses compris (il ne tourne pas sur le poste de développement, faute de compilateur C).
- **Image Docker** amd64 et arm64 : pas commencée (DEP-01, NF-08).
- **Mods non versionnés.** `sorraa-suivi` et `sorraa-garde` vivent dans `~/.claude/dev-mods/<session>/` ; décide avec l'utilisateur où les ranger pour qu'ils survivent à la session.
- **Mesure NF-01.** L'ADR 0004 retient le pilote SQLite en Go pur sous réserve d'une mesure sur 10 000 médias. `ListMedia` fait aujourd'hui deux requêtes par média pour charger unités et versions : à remplacer par des requêtes groupées avant la mesure.
- **ESLint 9 et TypeScript 5** sont épinglés dans `web/` parce que `eslint-plugin-jsx-a11y`, `typescript-eslint` et `openapi-typescript` ne supportaient pas encore ESLint 10 ni TypeScript 7. À relever quand ils suivront.
