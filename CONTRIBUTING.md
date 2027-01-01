# Contribuer à ce fork de Merlinus

Ce dépôt est un fork personnel de
[louis49/merlinus](https://github.com/louis49/merlinus). Ces règles ne valent
que pour le fork : les PR se font ici, jamais sur le dépôt d'origine, sauf
demande explicite du propriétaire du fork.

Avec `gh`, toujours préciser `--repo Dams84/merlinus` : dans un clone de fork,
`gh` peut viser le dépôt d'origine par défaut.

## 1. Branches

- **`main`** : uniquement du code livré. Ne reçoit que des merges depuis
  `develop`.
- **`develop`** : branche d'intégration et branche par défaut.
- **Branches de sujet**, une par issue et par PR, coupées de `develop` :
  `feat/#12`, `fix/#31`, `chore/#40`, `docs/#7`, `test/#55`.
- Merge en **squash** dans `develop`, puis suppression de la branche.
- **Release** = PR `develop` → `main`, mergée par un **merge commit**, puis tag
  sur `main`.
- Aucun push direct sur `main` ni `develop`.

## 2. Cycle d'un ticket

1. Ouvrir une issue avant toute modification (`gh issue create`), avec l'un des
   modèles de `.github/ISSUE_TEMPLATE/`. Une issue par changement.
2. Créer la branche `<type>/#<n>` depuis `develop` à jour.
3. Écrire le code et ses tests.
4. Ouvrir la PR vers `develop`, avec le titre `feat(#<n>): …`, `fix(#<n>): …`,
   `chore(#<n>): …`, et le modèle de PR rempli, section « Tests » comprise.
5. Le propriétaire du fork relit et merge lui-même.
6. Avant un commit de suivi, vérifier que la PR n'est pas déjà mergée
   (`gh pr view <n> --json state`) ; sinon, ouvrir une nouvelle PR.

## 3. Tests

Toute correction ou fonctionnalité livre ses tests dans la même PR. Une
correction commence par un test qui reproduit le bug et échoue avant le
correctif.

| Niveau | Où |
|--------|----|
| Unitaire | `*_test.go`, à côté du code modifié |
| Échanges avec la boîte | fausse boîte de `internal/app/fausseboite_test.go` |
| Interface | pas de tests automatiques : décrire la vérification manuelle dans la PR |

À lancer en local avant d'ouvrir la PR, et à rapporter avec leur résultat réel :

    go test ./...        # Linux : go test -tags webkit2_41 ./...
    wails build          # Linux : wails build -tags webkit2_41

`ci.yml` tourne sur les PR vers `main`, pas sur celles vers `develop`. Il se
lance aussi à la main (onglet Actions, « CI », « Run workflow »).

Ne jamais avaler une erreur en silence : la renvoyer, ou l'écrire dans le
journal avec son contexte.

## 4. Versions et tags

SemVer, tag `vX.Y.Z` :

| Incrément | Quand |
|-----------|-------|
| **MAJOR** | rupture pour l'utilisateur ou données incompatibles |
| **MINOR** | nouvelle fonctionnalité compatible |
| **PATCH** | correction de bug uniquement |

- Un tag n'est posé que sur `main`, après le merge de la PR de release.
- Le format est strict : tout tag `v*` lance `release.yml`, qui échoue sur un
  nom comme `v1.1.0-beta`.
- Le dépôt d'origine utilise la même numérotation : vérifier que le numéro
  n'y est pas déjà pris, et ne jamais déplacer ni réutiliser un tag publié.
- Le numéro de version vient du tag : rien à modifier dans `wails.json`.

## 5. Faire une release

1. Lancer le CI sur `develop` et vérifier qu'il est vert.
2. Ouvrir la PR `develop` → `main`, titre `release: vX.Y.Z`, avec la liste des
   changements.
3. CI verte, puis merge commit par le propriétaire du fork.
4. Poser le tag :

       git switch main && git pull
       git tag vX.Y.Z && git push origin vX.Y.Z

5. `release.yml` crée une release en brouillon et y joint les fichiers.
   Vérifier les fichiers, écrire les notes, puis publier.

## 6. Récupérer les nouveautés du dépôt d'origine

Passer par une issue et une branche `chore/#<n>` coupée de `develop` : y merger
`upstream/main`, puis ouvrir une PR vers `develop`. Cette PR se merge par un
**merge commit**, pas en squash, pour garder l'historique commun avec l'origine.
