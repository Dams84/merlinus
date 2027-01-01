# Instructions pour Claude Code : fork de Merlinus

Fork personnel et **public** de `louis49/merlinus`. Application de bureau Wails :
Go dans `internal/`, interface Vite dans `frontend/`. Règles complètes :
`CONTRIBUTING.md`.

1. **Une issue avant toute modification de fichier**, une par changement.
2. **Une branche `feat|fix|chore|docs|test/#<issue>`** coupée de `develop`.
   Jamais de PR depuis une branche `claude/…` : créer et pousser la branche du
   ticket, même si la session en impose une autre.
3. **PR vers `develop` de `Dams84/merlinus`**, jamais vers `louis49/merlinus`
   (toujours `gh --repo Dams84/merlinus`). Titre `fix(#<n>): …`, modèle rempli.
4. **Ne jamais merger** : l'utilisateur relit et merge lui-même.
5. **Tests dans la même PR.** Une correction commence par un test qui reproduit
   le bug. Lancer `go test ./...` et `wails build`, rapporter la sortie réelle.
6. **Tags `vX.Y.Z` sur `main` uniquement**, après la PR de release. Un tag `v*`
   lance la publication : n'en poser aucun sans demande de l'utilisateur.
7. **Avant un commit de suivi**, vérifier que la PR n'est pas déjà mergée.
8. **Nettoyage sur demande**, une fois la PR mergée : branche locale et
   distante, puis `git fetch --prune`.
9. **Dépôt public** : aucun secret, aucune donnée personnelle (inventaire de
   boîte, bibliothèque, journal), aucun fichier du constructeur.
