# Travailler sur Mnémosyne

Ce guide s’adresse aux agents qui modifient le dépôt. Éditer uniquement `CLAUDE.md` pour faire évoluer ces consignes. `AGENTS.md` est un lien symbolique relatif vers ce fichier.

[instructions.md](instructions.md) est le texte embarqué par `handler.go` et envoyé aux clients MCP lors de `initialize`. Garder ces consignes d’utilisation dans ce seul fichier. Si elles changent, préserver le marqueur `{{espaces}}`, vérifier `TestGuide` et reconstruire l’image du service.

## Développer

- Partir du [contrat client](README.md#client-contract) et de la [décision sur les dossiers et l’index](docs/adr/0001-folders-index-and-agent-instructions.md). Examiner `git status --short` avant de modifier les fichiers.
- `handler.go` expose MCP et HTTP. Garder les règles communes dans `Service.Do` (`service.go`), la recherche et l’index dans `notes.go`, l’accès à FoundationDB dans `foundation.go`. Le serveur démarre dans `cmd/mnemosyne/main.go`.
- Sur la version avec registre, `admin.go` gère les droits par la CLI et `access.go` les vérifie. Revalider l’identité et le droit sur l’espace dans la transaction de la note, y compris si FoundationDB la rejoue après une révocation.
- Préserver l’isolation par espace et l’identité de l’auteur fournie par le serveur. Une écriture met à jour la note, l’index, le registre des opérations, l’historique et le flux d’événements dans une même transaction. FoundationDB peut rejouer la transaction. Garder les effets externes hors de celle-ci.
- Pour un changement d’écriture, tester le rejeu exact, la réutilisation incompatible de `op` et les conflits de `base`. Un refus doit laisser la note et son historique intacts. Couvrir HTTP et MCP si la réponse change.
- Ajouter un test de régression près du comportement modifié, passer `gofmt` sur les fichiers Go touchés et vérifier `git diff --check`. Aligner le README et la documentation française si le contrat évolue.

## Tester depuis la racine

Docker Compose fournit Go, CGO et le client natif FoundationDB. Pour une passe rapide sans base, exécuter les deux commandes suivantes. Ajouter par exemple `-test.run '^TestGuide$'` après `-test.count=1` pour cibler un test.

```bash
docker compose -p mnemosyne-pilot-641a build tests &&
docker compose -p mnemosyne-pilot-641a run --rm --no-deps -e TEST_FDB=no tests -test.count=1
```

### Intégration et test des deux réplicas

**Vérifier la révision.** Le test à deux réplicas et la [migration](#migrer-les-droits-vers-foundationdb) exigent la version qui fournit `mnemosyne migrate` dans `admin.go` et lance les réplicas `a` et `b` dans [smoke.sh](smoke.sh). Le test historique avec `AGENTS_FILE` couvre un seul réplica.

Utiliser exclusivement la pile locale isolée `mnemosyne-pilot-641a`. Si le code change en parallèle, figer dans une même copie les sources Go, y compris les nouveaux fichiers, les fichiers de construction, `instructions.md`, `compose.yaml` et les scripts de test. Construire `tests` et `app` et lancer `smoke.sh` **depuis cette copie**. Le client `smoke.py` est monté depuis le répertoire courant. Ne pas l’exécuter seul ni tracer les échanges privés avec `bash -x`.

Choisir la valeur de `stockage` puis exécuter le bloc entier dans Bash. Conserver l’inventaire initial du réseau et des conteneurs pour le nettoyage.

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

**Critères de réussite**

- Vérifier que `TestMigrateInPlace` et `TestRevokeDuringWrite` passent. Le second suspend une écriture avant validation, révoque le droit puis exige un refus HTTP 403 et un espace inchangé.
- `smoke.sh` démarre deux serveurs sur la même base et les interroge directement. Chaque `/readyz` doit répondre 204. Le rejeu sur B de l’écriture MCP faite sur A doit laisser une seule révision. Le client vérifie aussi le guide MCP, l’index et les métriques.
- Sur **les deux réplicas**, le client teste par HTTP et MCP le passage en lecture seule, la révocation (HTTP 403), le rétablissement en lecture puis la désactivation (HTTP 401). Les changements doivent être visibles dès la requête suivante, sans redémarrage, avec une note et un historique inchangés.
- Attendre la ligne `PASS: two replicas` et un code de sortie nul. Sur la base jetable encore active, pour rejouer uniquement ce scénario après modification, lancer `docker compose -p mnemosyne-pilot-641a build tests app && bash smoke.sh` depuis la même copie.

### Restauration et nettoyage

Pour une modification du registre, du stockage, de la reprise ou des curseurs persistés, exécuter `bash recovery.sh` **hors du sous-shell**, avec la configuration Compose d’origine. Relever le nom exact du projet `drill-…` dans la sortie. Sur deux bases jetables distinctes, `TestRecovery` vérifie la cible vide, prépare la source puis contrôle après restauration l’identité d’origine, le maintien d’une désactivation, l’historique, le rejeu et les changements suivants. Attendre la confirmation finale `PASS: native restore`.

Après chaque essai, même interrompu, inventorier séparément chaque réseau. Pour la restauration, remplacer la valeur de `projet` par le nom exact relevé.

```bash
projet=mnemosyne-pilot-641a
docker ps -a --filter "network=${projet}_default" --format '{{.ID}} {{.Names}} {{.Image}} {{.State}}'
```

1. Relever uniquement les identifiants créés par cet essai. Pour l’intégration, inclure la base jetable, les deux réplicas et le client Python. Pour la restauration, inclure les deux bases et les conteneurs des trois phases. Le client Python et la base cible sont lancés hors Compose.
2. Remplacer les identifiants d’exemple par ceux de l’inventaire. Arrêter les conteneurs encore actifs avec `docker stop ID_ACTIF`, puis supprimer tous les conteneurs retenus et leurs volumes anonymes avec `docker rm -v ID1 ID2 ID3`. Ne jamais supprimer une base préexistante. Si elle était arrêtée au départ, la remettre dans cet état.
3. Relancer l’inventaire. Retirer le réseau vide avec `docker network rm "${projet}_default"` uniquement si cet essai l’a créé. Conserver tout réseau préexistant.

Préciser dans le compte rendu le stockage utilisé et les contrôles exécutés ou ignorés.

## Publier et déployer

Avant un push ou un déploiement, actualiser les références distantes et examiner les changements concurrents, les workflows, les scripts exécutés, leurs déclencheurs et leurs sorties. Ne jamais afficher ni publier de secrets, de politiques d’accès, de notes privées ou d’environnements complets. Une erreur MCP peut contenir une note. Voir [SECURITY.md](SECURITY.md).

### Publier la documentation

Modifier uniquement les sources du site dans `docs/`. Tester avec `python3 -m http.server 8000 --bind 127.0.0.1 --directory docs`, vérifier les liens relatifs, les thèmes et le parcours de conflit de la démo. Examiner les fichiers qui deviendront publics à la racine du site.

Un push qui modifie `docs/` sur `main` lance [Publish documentation](.github/workflows/pages.yml). Le workflow extrait les fichiers suivis de `docs/` avec `git subtree split`, vérifie l’arbre et met à jour `gh-pages` en avance rapide. Le lien `AGENTS.md` reste sur `main`. Conserver la source GitHub Pages sur la racine de `gh-pages`. Ne jamais modifier cette branche à la main ni forcer sa mise à jour.

Le workflow demande une reconstruction si Pages n’en signale aucune en cours ou réussie pour le commit publié. Attendre le succès du déploiement Pages pour le commit de `gh-pages`, puis comparer le [site](https://iterion-cloud.github.io/mnemosyne/) à `origin/main:docs`. En cas de publication interrompue, relancer **Publish documentation** sur `main` depuis [Actions](https://github.com/iterion-cloud/mnemosyne/actions/workflows/pages.yml). La relance reprend la dernière version de `main`, même si la branche du site est déjà synchronisée. Cette opération est indépendante de l’API.

Après une modification du workflow, exécuter `actionlint .github/workflows/pages.yml` et `unshare -rn -- python3 -I pages_test.py` sous Linux avec PyYAML. Le test utilise des dépôts jetables et simule la demande de reconstruction.

### Migrer les droits vers FoundationDB

Lors de la première bascule d’une installation qui utilise `agents.json`, **importer la politique avant de remplacer les serveurs**. Réserver `mnemosyne init` à un registre neuf sans droits à reprendre. Un registre déjà créé par `init` refuse l’import.

1. Geler les changements de droits. Confirmer que le fichier protégé (4 Mio maximum) correspond à la politique active sur les deux réplicas. Résoudre tout écart avant l’import.
2. Depuis un environnement d’administration privé, utiliser le **nouveau binaire** avec `FDB_CLUSTER_FILE` pointant sur le même cluster que les serveurs. L’ancien binaire ignore les arguments de commande. Adapter le chemin ci-dessous au fichier protégé, sans en afficher le contenu.

   ```bash
   mnemosyne migrate --agents-file /policy/agents.json
   ```

3. Exiger `OK` et un code de sortie nul avant la bascule. L’import atomique préserve les identités, les jetons existants et l’historique des notes. Si la réponse est perdue, rejouer le fichier identique à l’octet près. Ce rejeu conserve les révocations ultérieures. Un fichier différent est refusé. Ne jamais vider le registre pour forcer un nouvel import.
4. Déployer la version avec registre puis vérifier chaque réplica avec les clients existants. Contrôler `/readyz` (204), les espaces annoncés par MCP, une lecture autorisée et un refus d’écriture avec un client en lecture seule sur une note de test. Un registre absent ou incompatible donne 503. Le serveur ne recharge jamais le fichier comme solution de secours.
5. Retirer les anciens réplicas, le montage de la politique, `AGENTS_FILE` et les automatismes de rechargement. Reprendre ensuite les changements via la CLI privée, sans `SIGHUP`. Reconnecter les clients MCP pour actualiser le guide affiché.

**Retour arrière et restauration.** Une ancienne politique peut rétablir des droits révoqués. Après un changement de droits, isoler le trafic avant tout retour à une version sur fichier et réconcilier la politique avant réouverture. Une sauvegarde native rétablit aussi le registre à la date de la sauvegarde. Réappliquer les changements ultérieurs, notamment les rotations, révocations et désactivations, depuis un relevé indépendant protégé. En cas de doute, garder la base isolée.

### Déployer l’API

Pour un déploiement demandé, lire dans le dépôt de l’instance Matryoshka les consignes de `CLAUDE.md` et la procédure `mnemosyne/README.md`. Suivre cette procédure pour le tunnel et les commandes Helm. Lors de la première bascule, coordonner la [migration des droits](#migrer-les-droits-vers-foundationdb) avec le déploiement. Le retrait du montage et de `AGENTS_FILE` exige une revue distincte de la mise à jour d’image seule.

1. Construire l’image `linux/amd64` depuis le commit testé, la publier et vérifier son digest dans le registre. Reporter ce digest dans `mnemosyne/serve.yaml` de l’instance et versionner la modification.
2. Lancer le mode `plan` de `mnemosyne/check.py`. Conserver la révision Helm précédente. Si l’image change, appliquer uniquement la release `mnemosyne` après vérification du plan. Si elle est déjà installée, passer aux contrôles.
3. Lancer le mode `verify` avec `--pilot-file` et le chemin du fichier du client de test. Vérifier **chaque pod sur son propre port local**. Le digest doit correspondre à la cible, la révision rester stable, `/readyz` répondre 204 et les refus MCP laisser l’historique intact. Sans client pilote, signaler que le comportement MCP reste à vérifier. Fermer uniquement le tunnel ouvert pour cette opération.
