# F2 · Capacité et révocation à deux puis quatre réplicas par site

Ces mesures précèdent la [révision du délai de refus](REFUS-F2.md). Le [contrat actuel](OPERATIONS.md#accorder-puis-retirer-une-lecture) exige un accord complet avant trois secondes et accepte un 403 explicite avant quatre secondes.

Essais du 1er janvier 2027 sur le même serveur que la [mesure à un réplica](CAPACITE-F2.md). Le site A héberge les notes et le site B parraine les lecteurs. Une demande de lecture passe par un seul A. A consulte B pour chaque demande admissible, sans cache ni nouvelle tentative du serveur.

Le [test de perte brutale d’un réplica](PANNE-F2.md) reprend ces configurations en interrompant un processus pendant les retraits et en redistribuant son trafic.

## Capacité du site

**Passer de deux à quatre réplicas par site multiplie le débit utile par 1,97 à 2,02 sur les six profils avec latence.** Sans délai ajouté, le gain au même nombre de lecteurs par réplica est de 21 %. Le matériel et les deux bases sont partagés. Ces mesures ne permettent pas d’isoler le coût du générateur de charge, du traitement local ou du stockage.

Le tableau compare **64 lecteurs par réplica**, soit 128 puis 256 lecteurs au total. Le débit est celui de l’ensemble du site. Les deux dernières colonnes donnent les valeurs pour deux puis quatre réplicas. Aucun HTTP 429 à ce palier.

| Délai ajouté | Perte par sens | 2 répl. (lectures/s) | 4 répl. (lectures/s) | Rapport | Latence p95, 2 / 4 | HTTP 503, 2 / 4 |
|---|---:|---:|---:|---:|---:|---:|
| 0 ms | 0 % | 2 144,90 | 2 597,60 | × 1,21 | 68,2 / 112,7 ms | 0 / 0 |
| 400 ms | 0 % | 314,40 | 620,30 | × 1,97 | 410,2 / 426,1 ms | 0 / 0 |
| 400 ms | 1 % | 307,60 | 619,50 | × 2,01 | 427,8 / 417,7 ms | 0 / 0 |
| 400 ms | 5 % | 284,71 | 575,00 | × 2,02 | 630,4 / 625,6 ms | 1 / 2 |
| 2 400 ms | 0 % | 52,92 | 106,25 | × 2,01 | 2 422,9 / 2 416,1 ms | 0 / 0 |
| 2 400 ms | 1 % | 53,00 | 105,92 | × 2,00 | 2 418,4 / 2 419,2 ms | 0 / 0 |
| 2 400 ms | 5 % | 52,61 | 105,28 | × 2,00 | 2 613,8 / 2 616,5 ms | 4 / 7 |

À 2 400 ms et 5 % de pertes, les A ont livré 944 à 950 notes chacun à deux réplicas et 945 à 950 chacun à quatre. Les 503 vides représentent 4 réponses sur 1 898 (0,21 %) puis 7 sur 3 797 (0,18 %). Une seule fenêtre par palier ne permet pas de conclure à une différence de fiabilité. Sans pertes, le débit est proche des plafonds de 53,33 et 106,67 lectures/s obtenus en ne comptant que l’attente intersite.

### Autres paliers et surcharge

Tous les lecteurs ont reçu au moins une note sur chacun des 24 paliers. À 400 ms et 5 % de pertes, passer de 64 à 80 lecteurs par réplica diminue le débit et produit des refus. Les nombres de 429 dépendent de la pause de 50 ms après chaque échec.

| Délai ajouté | Perte par sens | Lecteurs par A | Lectures/s à 2 | Lectures/s à 4 | HTTP 429, 2 / 4 | HTTP 503, 2 / 4 |
|---|---:|---:|---:|---:|---:|---:|
| 0 ms | 0 % | 12 | 1 771,90 | 2 206,50 | 0 / 0 | 0 / 0 |
| 0 ms | 0 % | 24 | 1 706,90 | 1 844,80 | 0 / 0 | 0 / 0 |
| 0 ms | 0 % | 56 | 2 082,70 | 2 418,60 | 0 / 0 | 0 / 0 |
| 400 ms | 5 % | 56 | 261,70 | 516,50 | 0 / 0 | 0 / 1 |
| 400 ms | 5 % | 80 | 272,50 | 547,40 | 5 770 / 11 720 | 1 / 1 |

## Révocation sous charge

**La fenêtre de cinq secondes a été respectée pour les 1 728 retraits**, dont 576 à deux réplicas et 1 152 à quatre. Il y a eu 864 retraits chez A et 864 chez B. La première demande sur l’autre réplica a toujours reçu un HTTP 403 vide. Les 5 760 contrôles après rétablissement ont donné le même résultat. Les 24 contrôles avec une nouvelle admission valide ont réussi.

Dans les colonnes A / B, le premier nombre correspond au retrait chez A et le second au retrait chez B. L’âge porte sur la décision à l’émission d’une note. Le délai du premier 403 va de la confirmation du retrait à la réception complète du refus sur le réplica suivant.

| Réplicas par site | Délai ajouté | Perte par sens | Premiers 403, A / B | Âge max. avec note en ms, A / B | Premier 403 max. en ms, A / B | 403 après rétablissement |
|---:|---:|---:|---:|---:|---:|---:|
| 2 | 400 ms | 1 % | 72 / 72 | 4 951,667 / 4 952,569 | 62,167 / 636,644 | 288 |
| 2 | 400 ms | 5 % | 72 / 72 | 4 951,165 / 4 950,923 | 25,246 / 635,218 | 288 |
| 2 | 2 400 ms | 1 % | 72 / 72 | 4 951,519 / 4 951,400 | 42,664 / 2 454,989 | 288 |
| 2 | 2 400 ms | 5 % | 72 / 72 | 4 951,367 / 4 951,233 | 43,857 / 2 648,838 | 288 |
| 4 | 400 ms | 1 % | 144 / 144 | 4 961,608 / 4 963,418 | 251,423 / 1 325,228 | 1 152 |
| 4 | 400 ms | 5 % | 144 / 144 | 4 964,088 / 4 955,342 | 103,195 / 682,379 | 1 152 |
| 4 | 2 400 ms | 1 % | 144 / 144 | 4 951,337 / 4 951,401 | 42,172 / 2 634,635 | 1 152 |
| 4 | 2 400 ms | 5 % | 144 / 144 | 4 951,286 / 4 951,528 | 39,128 / 2 849,259 | 1 152 |

Pour les lectures déjà engagées, le délai maximal entre confirmation du retrait et début d’une réponse contenant la note a été de 4 544,954 ms chez A et 4 544,538 ms chez B. La borne haute de l’âge de la décision intègre déjà l’incertitude de mesure, de 20,673 ms au plus. Les valeurs proches de cinq secondes proviennent de suspensions délibérées.

- Les 288 lectures libérées à 4,95 s ont rendu la bonne révision. Les 576 reprises à 5,05 s ont toutes renvoyé un 503 vide, dont 288 après un retrait tardif à 4,50 s.
- Les 288 appels volontairement retardés au-delà de trois secondes ont expiré sans note. Les 432 autres refus en cours de lecture sont des 403. Les 144 accords de B déjà en transit lors d’un retrait chez B ont permis la fin de la lecture dans la fenêtre.
- Le contrôle déterministe a vérifié la limite à cinq secondes et à une nanoseconde de part et d’autre. Les onze scénarios de référence sans perte ont aussi réussi.

Les séries ont duré de 66 à 97 s avec 112 puis 224 lecteurs de fond. NetEm a supprimé 26 342 paquets dans les deux sens cumulés. Les 124 209 lectures de fond réussies s’accompagnent de 40 HTTP 503 vides, tous à 5 % de pertes, et d’aucun 429. Aucune sonde n’a expiré avant d’avoir pu déclencher son retrait. Les 503 du trafic de fond sont comptés séparément des réponses des sondes.

Pour le dimensionnement, 56 demandes simultanées par A ont laissé assez de place pour réaliser ces contrôles. Cette marge dépend de la distribution des demandes entre les réplicas. Le serveur ne réserve pas ces huit places.

## Banc de mesure

Chaque réplica dispose de son propre serveur HTTPS, de ses limites de concurrence et d’un accès à la base FoundationDB de son site. Les deux sites ont des bases distinctes sur `tmpfs` de 4 Gio. Les quatre puis huit serveurs et le générateur de charge tournent dans un processus Go sur une machine à 32 processeurs logiques. La limite est de 64 requêtes en vol par route et par réplica, soit 128 puis 256 lectures pour A.

Le [banc multi-réplicas](../../admission_replicas_test.go) répartit les lecteurs à parts égales entre les A. Chaque A distribue les consultations à tour de rôle entre les B. Le test exige des réponses positives de B sur **chacun** des quatre ou seize chemins. Les connexions passent par le transport HTTPS du pilote. Le délai ajouté est partagé entre l’aller et le retour, dans le budget de trois secondes de l’appel au parrain.

Linux NetEm supprime aléatoirement des paquets TCP avec un taux cible par sens. Deux files par port de B isolent l’aller et le retour. Le test exige des paquets transmis et supprimés dans chaque file. Les échanges des lecteurs avec A et les accès à FoundationDB restent hors de ces files. La retransmission TCP s’effectue sur la boucle locale. Ces essais ne mesurent ni un réseau physique longue distance, ni un répartiteur externe, ni des machines distinctes, ni une panne de réplica.

### Débit utile

Chaque lecteur a sa propre admission et lit une note synthétique courte. Il attend la réponse avant la demande suivante et patiente 50 ms après un échec. La [mesure commune](../../admission_peak_test.go) compte les bonnes révisions entièrement reçues dans la fenêtre après échauffement, y compris les demandes déjà en vol au début. Les réponses terminées après la fin sont contrôlées séparément. Les centiles de latence portent sur les lectures réussies. Les 429 et 503 doivent être vides.

La compilation normale sert à mesurer la capacité. Les fenêtres durent 10 s sans délai et à 400 ms, puis 24 s à 2 400 ms. À 64 lecteurs par réplica et 5 % de pertes, elles sont prolongées à 24 et 36 s respectivement. Les contrôles de distribution des accords de B incluent l’échauffement et la fin des demandes en cours. Seules les réponses complètes du lecteur dans la fenêtre entrent dans le débit.

### Révocation

La [campagne distincte](../../admission_loss_test.go) active le détecteur de courses. Chaque A garde 56 lecteurs en continu. Quatre lectures suspendues et quatre contrôles peuvent occuper les huit autres places. Pour chaque délai et chaque taux de perte, chaque réplica réalise six cycles de douze retraits, autant chez A que chez B.

1. Une sonde emprunte Aᵢ et Bᵢ. Un retrait intervient avant la décision de B, pendant le retour de son accord, avant la validation locale ou après validation. Les [barrières de mesure](../../admission_timing_test.go) permettent notamment de reprendre la réponse à 4,95 s ou 5,05 s.
2. À la confirmation du retrait, une nouvelle demande part sur le A suivant, avec retour au premier après le dernier. Un retrait local doit arrêter la demande chez A. Pour un retrait distant, la vérification passe par le B suivant. Le test impose une réponse vide en moins de cinq secondes. Un 503 réseau reste distinct d’un refus 403.
3. Après la fin du trafic et le rétablissement du lien, le banc vérifie **chaque admission retirée sur chaque A**. Chaque B doit refuser le nombre exact de retraits distants. Une nouvelle admission valide sur chaque paire doit encore permettre la lecture de la bonne note.

La fenêtre de cinq secondes commence au début de la consultation de B chez A et se termine au début de la réponse HTTP émise par A. Une réponse déjà autorisée peut encore partir après un retrait si sa décision reste fraîche. L’[encadrement du départ](DELAI-REVOCATION.md#comment-lire-les-mesures) majore l’âge observé. La livraison réseau finale au lecteur peut prendre plus longtemps.

### Contrôles complémentaires

Les contrôles ont réussi avec `go vet`, les tests Go sans base avec `-race`, dix passages d’intégration FoundationDB avec `-race` et le scénario HTTP et MCP à deux réplicas. Les deux campagnes ont utilisé des copies figées du même serveur. Seule l’instrumentation de test a évolué entre les mesures de capacité et de révocation. Le test de restauration n’a pas été relancé, le stockage et la reprise restant inchangés.

## Rejouer sur Linux x86-64

Utiliser une copie figée et suivre la [préparation des deux bases](DELAI-REVOCATION.md#rejouer-sur-linux) jusqu’à la construction de l’image `build`. Vérifier l’inventaire initial et les deux montages en mémoire. Les [prérequis NetEm](CAPACITE-F2.md#reproduire-sur-linux-x86-64) s’appliquent à ces deux essais. Réserver `NET_ADMIN` au conteneur de test jetable sur son réseau interne.

```bash
set -euo pipefail
reseau=mnemosyne-pilot-641a_default
[[ $(docker network inspect --format '{{.Internal}}' "$reseau") == true ]]
image=$(docker build --quiet --target build .)
netem=$(bash experiments/federation/prepare-netem.sh)
options=(--rm --network "$reseau" --log-driver none --cap-drop ALL --cap-add NET_ADMIN
  --security-opt no-new-privileges --mount "type=bind,source=$netem,target=/netem,readonly"
  -e TEST_FDB=yes -e TEST_F2_REPLICAS=yes -e GOPROXY=off)
docker run "${options[@]}" "$image" go test -tags federation -v -count=1 -timeout=28m \
  -parallel=12 -run '^TestF2ReplicaCapacity$' .
docker run "${options[@]}" -e TEST_F2_WINDOW=yes "$image" go test -tags federation \
  -race -v -count=1 -timeout=28m -parallel=24 \
  -run '^(TestAdmissionWindowBoundary|TestF2RevocationTiming|TestF2ReplicaWithdraw)$' .
```

Pour les deux passages, exiger un code nul, `PASS` et aucun test ignoré. Vérifier 24 paliers `F2_PEAK`, le détail par origine `F2_ORIGIN`, les chemins `F2_PATH` et les compteurs par parrain `F2_NETEM`. Pour les huit profils de retrait, vérifier six cycles chacun, `F2_LOAD`, les contrôles par réplica `F2_CROSS` et le total `F2_RECHECK`. Les onze mesures de référence à un seul réplica ne portent pas les champs `origin` et `follow`. Isoler les sondes expirées avant le retrait sous `F2_NO_BARRIER`.

Retirer le seul répertoire temporaire renvoyé par le script de préparation. Suivre le [nettoyage par identifiants](../../CLAUDE.md#restauration-et-nettoyage) pour les conteneurs et le réseau, même après interruption.
