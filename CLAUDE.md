# Travailler sur Mnémosyne

Ce guide s’adresse aux agents qui modifient le dépôt. Éditer uniquement `CLAUDE.md` pour faire évoluer ces consignes. `AGENTS.md` est un lien symbolique relatif vers ce fichier.

[instructions.md](instructions.md) est le texte embarqué par `handler.go` et envoyé aux clients MCP lors de `initialize`. Garder ces consignes d’utilisation dans ce seul fichier. Si elles changent, préserver le marqueur `{{espaces}}`, vérifier `TestGuide` et reconstruire l’image du service.

## Développer

- Partir du [contrat client](README.md#client-contract) et de la [décision sur les dossiers et l’index](docs/adr/0001-folders-index-and-agent-instructions.md). Examiner `git status --short` avant de modifier les fichiers.
- `handler.go` expose MCP et HTTP. Garder les règles communes dans `Service.Do` (`service.go`), la recherche et l’index dans `notes.go`, l’accès à FoundationDB dans `foundation.go`. Le serveur démarre dans `cmd/mnemosyne/main.go`.
- Préserver l’isolation par espace et l’identité de l’auteur fournie par le serveur. Une écriture met à jour la note, l’index, le registre des opérations, l’historique et le flux d’événements dans une même transaction. FoundationDB peut rejouer la transaction. Garder les effets externes hors de celle-ci.
- Pour un changement d’écriture, tester le rejeu exact, la réutilisation incompatible de `op` et les conflits de `base`. Un refus doit laisser la note et son historique intacts. Couvrir HTTP et MCP si la réponse change.
- Ajouter un test de régression près du comportement modifié, passer `gofmt` sur les fichiers Go touchés et vérifier `git diff --check`. Aligner le README et la documentation française si le contrat évolue.

## Tester depuis la racine

Docker Compose fournit Go, CGO et le client natif FoundationDB. Pour une passe rapide sans base, exécuter les deux commandes suivantes. Ajouter par exemple `-test.run '^TestGuide$'` après `-test.count=1` pour cibler un test.

```bash
docker compose -p mnemosyne-pilot-641a build tests &&
docker compose -p mnemosyne-pilot-641a run --rm --no-deps -e TEST_FDB=no tests -test.count=1
```

Pour l’intégration, utiliser exclusivement la pile locale isolée `mnemosyne-pilot-641a`. [smoke.sh](smoke.sh) utilise ce nom et écrit dans `demo`. Vérifier l’état de la pile avec `docker compose -p mnemosyne-pilot-641a ps -a`. Si la base existe, la démarrer si nécessaire et sauter l’initialisation.

Uniquement pour créer une **base jetable neuve** sur un projet vide, exécuter une fois ce bloc.

```bash
docker compose -p mnemosyne-pilot-641a up -d fdb &&
docker compose -p mnemosyne-pilot-641a exec -T fdb fdbcli --timeout 30 --exec 'configure new single ssd'
```

Avec la base configurée, vérifier sa disponibilité, lancer la suite avec détection des accès concurrents non synchronisés (`-race`) puis tester les échanges réseau.

```bash
docker compose -p mnemosyne-pilot-641a exec -T fdb fdbcli --timeout 15 --exec 'status minimal' &&
docker compose -p mnemosyne-pilot-641a build tests app &&
docker compose -p mnemosyne-pilot-641a run --rm --no-deps tests &&
bash smoke.sh
```

Arrêter au premier échec. La suite Compose active `TEST_FDB=yes` et tourne dix fois. Pour une modification du stockage, de la reprise ou des curseurs persistés, compléter par `bash recovery.sh`. Ce test de restauration crée deux bases jetables distinctes. Préciser dans le compte rendu les contrôles exécutés et ceux qui ont été ignorés.

## Publier et déployer

Avant un push ou un déploiement, actualiser les références distantes et examiner les changements concurrents, les workflows, les scripts exécutés, leurs déclencheurs et leurs sorties. Ne jamais afficher ni publier de secrets, de politiques d’accès, de notes privées ou d’environnements complets. Une erreur MCP peut contenir une note. Voir [SECURITY.md](SECURITY.md).

**Documentation.** GitHub Pages publie `/docs` depuis `main`. Tester avec `python3 -m http.server 8000 --bind 127.0.0.1 --directory docs`, vérifier les liens relatifs, les thèmes et le parcours de conflit de la démo. Après publication, contrôler le [site](https://iterion-cloud.github.io/mnemosyne/). Cette opération est indépendante de l’API.

**API.** Pour un déploiement demandé, lire dans le dépôt de l’instance Matryoshka les consignes de `CLAUDE.md` et la procédure `mnemosyne/README.md`. Suivre cette procédure pour le tunnel, les commandes Helm et le retour arrière.

1. Construire l’image `linux/amd64` depuis le commit testé, la publier et vérifier son digest dans le registre. Reporter ce digest dans `mnemosyne/serve.yaml` de l’instance et versionner la modification.
2. Lancer le mode `plan` de `mnemosyne/check.py`. Conserver la révision Helm précédente. Si l’image change, appliquer uniquement la release `mnemosyne` après vérification du plan. Si elle est déjà installée, passer aux contrôles.
3. Lancer le mode `verify` avec `--pilot-file` et le chemin du fichier du client de test. Vérifier **chaque pod sur son propre port local**. Le digest doit correspondre à la cible, la révision rester stable, `/readyz` répondre 204 et les refus MCP laisser l’historique intact. Sans client pilote, signaler que le comportement MCP reste à vérifier. Fermer uniquement le tunnel ouvert pour cette opération.
