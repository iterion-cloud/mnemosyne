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

### Intégration et réseau

Utiliser exclusivement la pile locale isolée `mnemosyne-pilot-641a`. [smoke.sh](smoke.sh) utilise ce nom et écrit des données de test. Lancer les scripts depuis la même révision que les images. Choisir la valeur de `stockage` puis exécuter le bloc entier dans Bash. Conserver l’inventaire initial du réseau et des conteneurs pour le nettoyage.

- `tmpfs` crée une base en mémoire sous Linux, utile quand le disque manque d’espace. Le montage est limité à 4 Gio. **Arrêter le conteneur efface ses données.**
- `disque` crée une base sur un volume Docker. Les deux modes de création exigent une pile vide.
- `existante` réutilise uniquement une base de test sur disque déjà configurée et disponible pour cet essai. Ne jamais recréer une base existante pour changer son stockage.

```bash
(
set -euo pipefail
stockage=tmpfs  # tmpfs, disque ou existante
export COMPOSE_PROJECT_NAME=mnemosyne-pilot-641a
export COMPOSE_FILE="$PWD/compose.yaml"
reseau="${COMPOSE_PROJECT_NAME}_default"
docker network ls --filter "name=^${reseau}$"
docker ps -a --filter "network=$reseau" --format '{{.ID}} {{.Names}} {{.State}}'

if [[ $stockage == existante ]]; then
    docker compose start fdb
else
    [[ $stockage == tmpfs || $stockage == disque ]] || exit 1
    pile=$(docker compose ps -aq)
    membres=$(docker ps -aq --filter "network=$reseau")
    [[ -z $pile && -z $membres ]] || { echo "Pile occupée, arrêt." >&2; exit 1; }
    if [[ $stockage == tmpfs ]]; then
        surcharge=$(mktemp)
        trap 'rm -f -- "$surcharge"' EXIT
        cat > "$surcharge" <<'YAML'
services:
  fdb:
    tmpfs:
      - /var/fdb/data:size=4g,mode=0755
YAML
        export COMPOSE_FILE="$COMPOSE_FILE:$surcharge"
    fi
    docker compose up -d fdb
    docker compose exec -T fdb df -h /var/fdb/data
    docker compose exec -T fdb fdbcli --timeout 30 --exec 'configure new single ssd'
fi
docker compose exec -T fdb fdbcli --timeout 15 --exec 'status minimal'
docker compose build tests app
docker compose run --rm --no-deps tests
bash smoke.sh
)
```

Le bloc s’arrête au premier échec et supprime le fichier Compose temporaire à sa sortie. En mode mémoire, vérifier que `df` indique `tmpfs` sur `/var/fdb/data`. La suite active `TEST_FDB=yes` et exécute dix passages avec `-race`. Seul `TestRecovery` est ignoré.

### Restauration et nettoyage

Pour une modification du stockage, de la reprise ou des curseurs persistés, exécuter `bash recovery.sh` **hors du sous-shell**, avec la configuration Compose d’origine. Relever le nom exact du projet `drill-…` dans la sortie. Le script crée deux bases jetables distinctes et vérifie la restauration, l’historique, le rejeu et les changements suivants. Attendre la confirmation finale `PASS: native restore`.

Après chaque essai, même interrompu, inventorier séparément chaque réseau. Pour la restauration, remplacer la valeur de `projet` par le nom exact relevé.

```bash
projet=mnemosyne-pilot-641a
docker ps -a --filter "network=${projet}_default" --format '{{.ID}} {{.Names}} {{.Image}} {{.State}}'
```

1. Relever uniquement les identifiants créés par cet essai. Pour l’intégration, inclure la base jetable, les conteneurs de l’application et le client Python. Pour la restauration, inclure les deux bases et les conteneurs des trois phases. Le client Python et la base cible sont lancés hors Compose.
2. Remplacer les identifiants d’exemple par ceux de l’inventaire. Arrêter les conteneurs encore actifs avec `docker stop ID_ACTIF`, puis supprimer tous les conteneurs retenus et leurs volumes anonymes avec `docker rm -v ID1 ID2 ID3`. Ne jamais supprimer une base préexistante. Si elle était arrêtée au départ, la remettre dans cet état.
3. Relancer l’inventaire. Retirer le réseau vide avec `docker network rm "${projet}_default"` uniquement si cet essai l’a créé. Conserver tout réseau préexistant.

Préciser dans le compte rendu le stockage utilisé et les contrôles exécutés ou ignorés.

## Publier et déployer

Avant un push ou un déploiement, actualiser les références distantes et examiner les changements concurrents, les workflows, les scripts exécutés, leurs déclencheurs et leurs sorties. Ne jamais afficher ni publier de secrets, de politiques d’accès, de notes privées ou d’environnements complets. Une erreur MCP peut contenir une note. Voir [SECURITY.md](SECURITY.md).

**Documentation.** GitHub Pages publie `/docs` depuis `main`. Tester avec `python3 -m http.server 8000 --bind 127.0.0.1 --directory docs`, vérifier les liens relatifs, les thèmes et le parcours de conflit de la démo. Après publication, contrôler le [site](https://iterion-cloud.github.io/mnemosyne/). Cette opération est indépendante de l’API.

**API.** Pour un déploiement demandé, lire dans le dépôt de l’instance Matryoshka les consignes de `CLAUDE.md` et la procédure `mnemosyne/README.md`. Suivre cette procédure pour le tunnel, les commandes Helm et le retour arrière.

1. Construire l’image `linux/amd64` depuis le commit testé, la publier et vérifier son digest dans le registre. Reporter ce digest dans `mnemosyne/serve.yaml` de l’instance et versionner la modification.
2. Lancer le mode `plan` de `mnemosyne/check.py`. Conserver la révision Helm précédente. Si l’image change, appliquer uniquement la release `mnemosyne` après vérification du plan. Si elle est déjà installée, passer aux contrôles.
3. Lancer le mode `verify` avec `--pilot-file` et le chemin du fichier du client de test. Vérifier **chaque pod sur son propre port local**. Le digest doit correspondre à la cible, la révision rester stable, `/readyz` répondre 204 et les refus MCP laisser l’historique intact. Sans client pilote, signaler que le comportement MCP reste à vérifier. Fermer uniquement le tunnel ouvert pour cette opération.
