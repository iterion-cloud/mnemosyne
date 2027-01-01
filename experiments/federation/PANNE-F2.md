# F2 · Perte d’un réplica pendant une révocation

Essais du 1er janvier 2027, dans le prolongement des [mesures à deux puis quatre réplicas par site](REPLICAS-F2.md). Le site A héberge les notes. Le site B parraine les lecteurs. Le retrait d’une admission sur un seul des deux sites suffit pour bloquer la prochaine lecture.

La [campagne à pleine charge avec HAProxy](HAPROXY-F2.md) mesure aussi le délai de détection automatique et les effets de la saturation après la panne.

## Résultats

**Aucun dépassement de la fenêtre de révocation sur 16 coupures et 96 retraits**, dont 48 chez A et 48 chez B. Les 240 nouvelles demandes adressées aux A survivants dès la confirmation des retraits ont toutes reçu un 403 vide, 120 pour chaque côté. Après retrait des perturbations réseau, les 672 vérifications ont à nouveau donné un 403 vide. Les 112 contrôles positifs ont rendu la bonne révision.

| Mesure maximale | Retrait chez A | Retrait chez B |
|---|---:|---:|
| Âge d’une décision ayant permis l’envoi de la note | 4 978,086 ms | 4 957,440 ms |
| De la confirmation du retrait au dernier début de réponse avec note | 4 496,579 ms | 4 496,644 ms |
| De la confirmation du retrait à la réception du premier 403 | 142,528 ms | 2 701,504 ms |
| De l’envoi du signal à la réception du premier 403 | 227,500 ms | 2 746,742 ms |

L’incertitude de mesure incluse dans l’âge maximal atteint 0,477 ms. Les 32 lectures libérées à 4,95 s ont rendu la bonne révision. Les 32 reprises à 5,05 s ont renvoyé un 503 vide. Parmi les 32 demandes bloquées sur le processus ciblé, 16 connexions ont été interrompues sans réponse HTTP lors de la perte de A. Les 16 autres demandes ont donné un 503 vide lors de la perte de B. Aucune de ces interruptions ne compte comme une confirmation de révocation.

### Continuité des lectures autorisées

Le changement de routage a pris de 29,319 à 66,822 ms après l’envoi du signal. Les lecteurs de fond ont tous réussi à lire avant et après la bascule. Sur les 16 essais, ils ont reçu 35 711 bonnes révisions, dont 27 225 sur des demandes commencées après la bascule. Il y a eu 280 interruptions de connexion lors de la perte de A, 98 réponses 503 vides dont 11 sur les nouvelles lectures après bascule, et aucun 429. Les compteurs NetEm totalisent 7 725 paquets supprimés.

**La reprise de tous les lecteurs autorisés a dépassé cinq secondes dans trois essais sur seize**, tous à 2 400 ms et 5 % de pertes. Le maximum atteint 6 010,419 ms après la bascule, soit 6 046,392 ms depuis le signal. Il faut suivre séparément le délai de reprise et la validité des décisions. Un seul passage par configuration ne donne pas une borne de disponibilité.

### Détail des 16 essais

Les deux premières colonnes indiquent le nombre initial de réplicas par site et le site qui en perd un. Dans les colonnes A / B, le premier nombre indique un retrait chez A et le second un retrait chez B, quel que soit le processus interrompu. Les durées sont des maxima en millisecondes. La dernière colonne concerne les lecteurs de fond.

| Réplicas | Panne | Délai ajouté | Perte par sens | Premiers 403 | Âge avec note, A / B | Délai du 403, A / B | Dernière reprise |
|---:|---|---:|---:|---:|---:|---:|---:|
| 2 | A | 400 ms | 1 % | 6 | 4 950,475 / 4 950,872 | 21,817 / 430,739 | 1 207,192 |
| 2 | A | 400 ms | 5 % | 6 | 4 951,049 / 4 950,308 | 22,806 / 422,750 | 2 276,130 |
| 2 | A | 2 400 ms | 1 % | 6 | 4 951,394 / 4 951,217 | 12,470 / 2 439,509 | 4 805,276 |
| 2 | A | 2 400 ms | 5 % | 6 | 4 951,380 / 4 950,700 | 39,093 / 2 701,504 | 4 820,565 |
| 2 | B | 400 ms | 1 % | 12 | 4 950,488 / 4 950,826 | 142,528 / 719,095 | 1 188,503 |
| 2 | B | 400 ms | 5 % | 12 | 4 978,086 / 4 957,440 | 23,924 / 577,047 | 1 454,895 |
| 2 | B | 2 400 ms | 1 % | 12 | 4 951,351 / 4 951,057 | 72,546 / 2 454,730 | 4 849,639 |
| 2 | B | 2 400 ms | 5 % | 12 | 4 950,323 / 4 950,415 | 20,170 / 2 439,608 | 5 054,689 |
| 4 | A | 400 ms | 1 % | 18 | 4 950,640 / 4 950,293 | 11,277 / 429,649 | 2 300,749 |
| 4 | A | 400 ms | 5 % | 18 | 4 950,985 / 4 951,067 | 25,861 / 627,182 | 1 430,818 |
| 4 | A | 2 400 ms | 1 % | 18 | 4 950,856 / 4 950,284 | 20,197 / 2 430,471 | 4 816,156 |
| 4 | A | 2 400 ms | 5 % | 18 | 4 950,901 / 4 950,510 | 18,945 / 2 432,829 | 6 010,419 |
| 4 | B | 400 ms | 1 % | 24 | 4 950,298 / 4 950,257 | 44,864 / 447,384 | 1 054,993 |
| 4 | B | 400 ms | 5 % | 24 | 4 950,342 / 4 950,237 | 9,419 / 632,519 | 2 357,489 |
| 4 | B | 2 400 ms | 1 % | 24 | 4 950,299 / 4 950,241 | 23,808 / 2 437,581 | 4 798,014 |
| 4 | B | 2 400 ms | 5 % | 24 | 4 950,194 / 4 950,232 | 18,421 / 2 623,416 | 5 653,521 |

## Déroulement d’une panne

Le [banc de panne](../../admission_crash_test.go) fait tourner le réplica ciblé dans un [processus enfant dédié](../../admission_crash_process_test.go), avec le même gestionnaire F2 et le même transport HTTPS que les survivants. Toutes les autres instances restent sur des serveurs HTTPS distincts dans le processus du banc. Les sites ont chacun une base FoundationDB indépendante sur `tmpfs` de 4 Gio. Le conteneur de test ne partage pas le réseau de l’hôte.

1. Démarrer deux ou quatre réplicas par site. Répartir les lecteurs entre les A, et les vérifications de chaque A entre les B. Attendre une lecture valide par lecteur et au moins un paquet TCP supprimé par NetEm sur chaque sens de chaque port B.
2. Engager six lectures sur des admissions indépendantes. Deux attendent l’écriture de la réponse du processus qui va disparaître. Quatre ont déjà obtenu l’accord de B et validé leur transaction chez un A qui restera disponible. En cas de perte de B, les six lectures dépendent du B ciblé.
3. Engager six commandes de retrait, trois chez A et trois chez B. Suspendre les transactions après la préparation des écritures, avant leur validation. Le pilote envoie alors `SIGKILL` au seul processus enfant et vérifie le signal de terminaison. Le signal est envoyé hors des transactions, une seule fois.
4. Retirer le réplica mort du routage après constat de sa terminaison. Libérer les transactions, attendre chaque confirmation et lancer immédiatement une nouvelle demande sur **chaque A survivant**. Les deux appels interrompus et les quatre lectures autorisées sont observés séparément. Ces dernières reprennent à 4,95 s ou 5,05 s depuis la consultation initiale de B.
5. Maintenir la [charge de fond](../../admission_failover_load_test.go) pendant neuf secondes après la bascule, puis attendre la fin des demandes en cours. Vérifier les accords sur chaque chemin survivant. Enlever les pertes et le délai ajouté, garder le réplica mort et revérifier les six retraits sur chaque couple A–B. Chaque couple doit également servir une note à une admission restée valide.

## Ce que mesurent les délais

- **Validité de la décision.** Les cinq secondes vont du début de la consultation de B chez A au début de la réponse de A. La [mesure encadrée](DELAI-REVOCATION.md#comment-lire-les-mesures) retient la borne haute. Une autorisation déjà acquise peut permettre de finir une lecture après le retrait dans cette limite. La livraison des octets au client peut prendre plus de temps.
- **Refus d’une nouvelle lecture.** L’horloge va du retour de la commande de retrait à la réception complète du refus. Un 403 vide atteste le retrait. Une interruption ou un 503 vide traduit une indisponibilité.
- **Reprise des autres lecteurs.** Pour chaque lecteur, retenir la première lecture valide commencée après la bascule, puis prendre le maximum sur les lecteurs. Un lecteur peut attendre la fin d’une demande précédente avant de repartir. Cette mesure peut dépasser cinq secondes même si la révocation est respectée.

Le banc utilise 56 lecteurs par A qui restera disponible. Lors de la perte d’un A, il répartit initialement 56 ou 168 lecteurs sur deux ou quatre A. Les lecteurs du dernier A basculent à parts égales vers les autres. Lors de la perte d’un B, les 112 ou 224 lecteurs restent sur leurs A et les nouvelles consultations se répartissent entre les B restants. Les demandes en vol gardent leur destination. Le serveur ne rejoue aucune lecture interrompue.

Ce scénario suppose que le répartiteur connaît la mort du réplica dès que le système la confirme. Il n’inclut pas le délai de détection d’un équilibreur externe, la saturation d’un site fonctionnant déjà à plein régime, le redémarrage du réplica ou la perte d’une base. Les paquets sont supprimés sur la boucle locale du conteneur. Le délai intersite est ajouté dans le transport applicatif. Les temps de retransmission restent ceux du réseau local.

## Contrôles complémentaires

Les contrôles ont réussi avec le détecteur de courses sur la campagne de panne, les onze scénarios de référence et le test déterministe à la frontière exacte de cinq secondes. Les vérifications du dépôt ont également réussi avec `go vet`, les tests Go sans base, dix passages d’intégration FoundationDB et le scénario HTTP et MCP à deux réplicas. Seuls les tests et la documentation ont changé. Le test de restauration n’a pas été relancé.

## Rejouer sur Linux x86-64

Utiliser une copie figée et suivre la [préparation des deux bases](DELAI-REVOCATION.md#rejouer-sur-linux) jusqu’à la construction de l’image `build`. Vérifier l’inventaire initial, le réseau interne, les deux montages en mémoire et les [prérequis NetEm](CAPACITE-F2.md#reproduire-sur-linux-x86-64). Le processus enfant reçoit sa configuration synthétique par un tube privé. Il est lancé uniquement par le test parent.

```bash
set -euo pipefail
reseau=mnemosyne-pilot-641a_default
[[ $(docker network inspect --format '{{.Internal}}' "$reseau") == true ]]
image=$(docker build --quiet --target build .)
netem=$(bash experiments/federation/prepare-netem.sh)
docker run --rm --network "$reseau" --log-driver none --cap-drop ALL --cap-add NET_ADMIN \
  --security-opt no-new-privileges --mount "type=bind,source=$netem,target=/netem,readonly" \
  -e TEST_FDB=yes -e TEST_F2_CRASH=yes -e TEST_F2_WINDOW=yes -e GOPROXY=off "$image" \
  go test -tags federation -race -v -count=1 -parallel=12 -timeout=35m \
  -run '^(TestF2Crash|TestF2RevocationTiming|TestAdmissionWindowBoundary)$' .
```

Exiger un code nul, `PASS` et aucun test ignoré. Vérifier 16 lignes `F2_KILL`, 96 lectures en cours `F2_CUT`, 240 demandes `F2_FRESH` et 112 chemins `F2_SURVIVOR`. Dans `F2_FLOW`, l’origine −1 donne le total. La phase 0 regroupe les réponses terminées avant la bascule, la phase 1 les demandes à cheval sur la bascule et la phase 2 les demandes commencées après. La phase 0 peut donc inclure des interruptions entre l’envoi du signal et le changement de routage.

Retirer le seul répertoire temporaire renvoyé par le script de préparation et suivre le [nettoyage par identifiants](../../CLAUDE.md#restauration-et-nettoyage) pour les conteneurs et le réseau.
