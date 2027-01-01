# F2 · Retrait pendant une lecture

Ces mesures précèdent la [révision du délai de refus](REFUS-F2.md). Le [contrat actuel](OPERATIONS.md#accorder-puis-retirer-une-lecture) exige un accord complet avant trois secondes et accepte un 403 explicite avant quatre secondes.

**Le 1er janvier 2027, les 110 lectures de référence et les [144 lectures sous charge](#charge-soutenue-et-latence-intersite) ont respecté la [fenêtre de cinq secondes](OPERATIONS.md).** Toutes les premières demandes après retrait ont reçu HTTP 403 sans contenu.

A héberge la note. B parraine le lecteur. Le délai de cinq secondes commence quand A entreprend de vérifier le statut chez B. Retirer l’accord ne relance pas le compteur. Une réponse commencée à temps peut encore être en transit à l’échéance.

## Délais sans trafic de fond

| Site du retrait | Essais | Commande de retrait, médiane | Nouvelle lecture refusée, médiane | Maximum du délai de refus | Dernier début de réponse avec note après retrait |
|---|---:|---:|---:|---:|---:|
| A | 50 | 1,77 ms | 16,10 ms | 21,411 ms | 4 930,124 ms |
| B | 60 | 1,75 ms | 19,18 ms | 41,328 ms | 4 932,775 ms |

Le repère du retrait est le retour réussi de `federation withdraw` après validation par FoundationDB. La commande est exécutée dans le processus du test. Le délai de refus va de ce repère à la réception complète du premier HTTP 403 par un client qui relit immédiatement. Il inclut l’ordonnancement et HTTPS. La dernière colonne inclut une pause volontaire de la lecture en cours pour approcher l’échéance.

| Moment du retrait ou de la reprise | Résultat pour la lecture déjà engagée |
|---|---|
| Chez A, après préparation du reçu, avant validation de la transaction | 10/10 HTTP 403. Le refus commence entre 2,542 et 10,719 ms après confirmation du retrait. |
| Chez B, avant sa décision | 10/10 HTTP 403, entre 0,936 et 2,352 ms après confirmation. |
| Chez B après son accord mais avant validation chez A, ou chez A juste après validation | 20/20 HTTP 200 avec la révision attendue. La décision est encore valable. |
| Lecture validée chez A puis libérée à 4,95 s | 20/20 HTTP 200. Âge maximal majoré à 4 951,304 ms pour A et 4 951,283 ms pour B. |
| Même essai à 5,05 s | 20/20 HTTP 503 sans contenu. |
| Retrait demandé à 4,50 s puis lecture libérée à 5,05 s | 20/20 HTTP 503 sans contenu, entre 546,565 et 548,777 ms après confirmation. |
| Réponse de B retardée au-delà de 3 s | 10/10 HTTP 503 sans contenu vers 3 s. L’appel au pair a son propre délai. |

Un [test à horloge contrôlée](../../admission_window_test.go) vérifie séparément les deux sites à la nanoseconde près. À 5 s moins 1 ns, la note peut encore partir. À 5 s exactement et à 5 s plus 1 ns, le serveur rend HTTP 503 sans contenu. La demande suivante reçoit HTTP 403 dans les six cas.

## Comment lire les mesures

Le [test en temps réel](../../admission_timing_test.go) utilise le code F2 de la copie de travail, deux serveurs HTTPS locaux et deux bases FoundationDB indépendantes sur `tmpfs`. Chacun des onze scénarios de référence a été répété dix fois avec une admission neuve et le détecteur de courses. Les pauses longues interviennent après la transaction, pour distinguer l’échéance F2 de la durée maximale d’une transaction. Les mesures portent sur les services, indépendamment de la reprise d’un agent dans le [pilote Matrix](PILOTE-MATRIX.md).

Une même horloge monotone encadre le départ de la décision entre la fin de la vérification locale initiale et l’entrée dans le transport vers B. L’intervalle entre les deux repères (`bracket_ms`) a atteint au plus 1,353 ms. L’âge au premier appel à `Write` ou `WriteHeader` (`age_ms`) part du repère le plus ancien, ce qui donne une borne haute. Les pauses ciblent le repère le plus tardif.

La trace `F2_TIMING` indique la durée de la commande (`withdraw_ms`), le délai du nouveau refus (`next_ms`), le délai avant réponse à la lecture suspendue (`pending_ms`) et le temps entre le début de cette réponse et sa réception complète (`delivery_ms`). `http` concerne la lecture suspendue et `next_http` la nouvelle demande. `ack_age_ms` mesure le temps écoulé depuis le premier repère à la confirmation du retrait. Le test vérifie la révision de chaque succès et l’absence de contenu de chaque refus.

## Charge soutenue et latence intersite

**Les 144 retraits du 1er janvier 2027 ont respecté la fenêtre de cinq secondes, 72 chez A et 72 chez B.** Les 144 demandes suivantes ont reçu HTTP 403 sans contenu. Les lecteurs de fond ont effectué 35 531 lectures valides, sans erreur ni saturation.

| Aller-retour ajouté | Durée mesurée | Lectures de fond | Lectures/s | Latence au 95ᵉ percentile | Plus long intervalle par lecteur |
|---|---:|---:|---:|---:|---:|
| 0 ms | 74,701 s | 32 676 | 437,425 | 44,834 ms | 79,222 ms |
| 400 ms | 78,531 s | 2 300 | 29,288 | 411,331 ms | 436,242 ms |
| 2 400 ms | 111,660 s | 555 | 4,970 | 2 411,778 ms | 2 432,157 ms |

Le délai du premier refus inclut le trajet jusqu’au lecteur. Le retrait chez A est vérifié sur place. Pour celui de B, A doit consulter B. La dernière colonne mesure l’âge de la décision quand A commence à répondre avec la note. L’incertitude maximale sur le départ est de 0,993 ms, déjà incluse dans cette borne haute.

| Aller-retour ajouté | Retrait | Premier refus, médiane | 95ᵉ percentile | Maximum | Âge maximal avec note |
|---|---|---:|---:|---:|---:|
| 0 ms | A | 8,837 ms | 22,899 ms | 27,668 ms | 4 951,193 ms |
| 0 ms | B | 23,517 ms | 43,923 ms | 48,873 ms | 4 951,667 ms |
| 400 ms | A | 14,278 ms | 21,679 ms | 22,341 ms | 4 951,298 ms |
| 400 ms | B | 422,266 ms | 440,348 ms | 446,794 ms | 4 951,302 ms |
| 2 400 ms | A | 19,762 ms | 24,898 ms | 24,955 ms | 4 951,345 ms |
| 2 400 ms | B | 2 422,853 ms | 2 429,142 ms | 2 449,880 ms | 4 951,344 ms |

- Les 12 retraits chez B avant sa décision et les 12 retraits chez A juste avant la validation du reçu ont entraîné un HTTP 403.
- Quand **l’accord de B était en transit**, les 12 retraits chez A ont encore bloqué la lecture. Les 12 retraits chez B ont laissé finir la lecture déjà autorisée.
- **À 4,95 s**, les 24 lectures ont rendu la bonne révision. **À 5,05 s**, les 48 lectures ont rendu HTTP 503 sans contenu. Dans les 24 cas de retrait demandé à 4,50 s, le refus a commencé entre 530,976 et 548,420 ms après confirmation.
- Quand la réponse de B a été retenue au-delà de trois secondes, les 24 appels ont expiré sans transmettre la note. A a commencé à émettre un HTTP 503 entre 3 000,270 et 3 001,248 ms après le premier repère. Ce délai reste indépendant de la fenêtre de cinq secondes.

### Protocole de charge

Le [test de charge](../../admission_load_test.go) maintient douze lecteurs indépendants en boucle. Ils partagent les mêmes deux serveurs, le même transport HTTPS et les mêmes bases que les sondes. Après un premier succès de chaque lecteur, quatre cycles de six paires de retraits se succèdent. Chaque paire utilise deux admissions neuves, une pour le retrait chez A et une pour le retrait chez B. Lors de cette première mesure, les deux demandes en cours et les deux nouvelles lectures pouvaient occuper les quatre places restantes sur les seize de la route F2. La [comparaison de débit](DEBIT-F2.md) reprend ce scénario après séparation des places de traitement local et des demandes en vol, puis passe à 48 lecteurs.

Chaque profil ajoute la moitié du délai sur le trajet aller vers B et l’autre moitié sur le retour, dans les trois secondes imparties à la consultation du statut. Le test retarde les échanges applicatifs sur une même machine. Il ne simule ni perte de paquets ni ralentissement de la négociation TLS. Le débit mesuré en boucle fermée inclut le coût du détecteur de courses. Il ne donne pas la capacité maximale du service.

Chaque sonde exige un vrai HTTP 403 pour la nouvelle demande. Un HTTP 429 ou 503 sur cette demande fait échouer le test. Le trafic de fond doit rester actif au moins une minute par profil, sans erreur ni intervalle de cinq secondes entre les réponses d’un même lecteur. Une reprise programmée à 4,95 s peut manquer son créneau si la machine est surchargée. Un refus vide dans ce cas mérite de vérifier les horodatages avant de conclure à un dépassement.

## Rejouer sur Linux

Partir de la racine d’une copie figée avec Docker Compose et de la [pile locale vide](../../CLAUDE.md#intégration-et-test-des-deux-réplicas). Conserver l’inventaire initial. La [surcharge de test](mesure.compose.yaml) ajoute la seconde base au réseau interne. Les deux bases sont jetables.

```bash
set -euo pipefail
export COMPOSE_PROJECT_NAME=mnemosyne-pilot-641a
export COMPOSE_FILE="$PWD/compose.yaml:$PWD/experiments/federation/mesure.compose.yaml"
reseau="${COMPOSE_PROJECT_NAME}_default"
docker network ls --filter "name=^${reseau}$"
docker ps -a --filter "network=$reseau" --format '{{.ID}} {{.Names}} {{.State}}'
[[ -z $(docker compose ps -aq) && -z $(docker ps -aq --filter "network=$reseau") ]] || exit 1
docker compose up -d fdb fdbb
for base in fdb fdbb; do
  docker compose exec -T "$base" df -h /var/fdb/data
  docker compose exec -T "$base" fdbcli --timeout 30 --exec 'configure new single ssd'
  docker compose exec -T "$base" fdbcli --timeout 15 --exec 'status minimal'
done
image=$(docker build --quiet --target build .)
docker run --rm --network "${COMPOSE_PROJECT_NAME}_default" --log-driver none \
  -e TEST_FDB=yes -e TEST_F2_WINDOW=yes -e GOPROXY=off "$image" \
  go test -tags federation -race -v -count=10 -parallel=12 -timeout=5m \
  -run '^(TestAdmissionWindowBoundary|TestF2RevocationTiming)$' .
```

Pour la référence, exiger 110 lignes `F2_TIMING` et les six cas de frontière à chaque passage. Sur la même pile et avec la même image, lancer ensuite la charge seule, sans autre essai concurrent.

```bash
docker run --rm --network "$reseau" --log-driver none \
  -e TEST_FDB=yes -e TEST_F2_LOAD=yes -e GOPROXY=off "$image" \
  go test -tags federation -race -v -count=1 -parallel=12 -timeout=12m \
  -run '^TestF2RevocationUnderLoad$' .
```

Exiger 144 lignes `F2_TIMING`, douze `F2_CYCLE` et trois bilans `F2_LOAD`. Dans les deux essais vérifier qu’aucun test n’a été ignoré et que le code de sortie est nul. Même en cas d’interruption, suivre le [nettoyage par identifiants](../../CLAUDE.md#restauration-et-nettoyage) pour les deux bases et le réseau.
