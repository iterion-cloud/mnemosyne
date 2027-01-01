# F2 · Perte d’un réplica à pleine charge avec HAProxy

Ces mesures précèdent la [révision du délai de refus](REFUS-F2.md). Le [contrat actuel](OPERATIONS.md#accorder-puis-retirer-une-lecture) exige un accord complet avant trois secondes et accepte un 403 explicite avant quatre secondes.

Cette campagne sert de référence avant l’ajout de la [file d’attente des lectures F2](EQUITE-F2.md).

Essais locaux du 1er janvier 2027. **La limite de cinq secondes sur les décisions F2 a tenu des deux côtés. Le client a obtenu un 403 en moins de cinq secondes pour 84 retraits sur 96.** Un 429, un 503 ou une interruption de connexion ne permet pas de confirmer le retrait.

## Retraits et lectures en cours

| Mesure sur les 16 pannes | Retrait chez A | Retrait chez B |
|---|---:|---:|
| Âge maximal de la décision au premier envoi avec note | 4 950,841 ms | 4 951,028 ms |
| Dernier envoi avec note après confirmation du retrait | 4 260,802 ms | 4 260,657 ms |
| Premier 403 en moins de 5 s | 45 / 48 | 39 / 48 |
| Premier 403 reçu entre 5 et 16 s | 3 | 8 |
| Aucun 403 reçu à 16 s | 0 | 1 |
| Plus long délai observé jusqu’au premier 403 | 6 880,365 ms | 12 425,174 ms |

Les 32 lectures libérées à 4,95 s ont rendu la bonne révision. Les 32 libérées à 5,05 s ont toutes renvoyé un 503 vide. Les 32 lectures suspendues sur le réplica tué ont produit 16 interruptions lors de la perte de A et 16 réponses 503 vides lors de la perte de B. **Aucune nouvelle demande lancée après un retrait confirmé n’a rendu la note.**

Dès la première tentative après retrait, 34 demandes ont reçu un 403, 30 un 429, 5 un 503 et 27 ont été interrompues. Toutes les confirmations au-delà de cinq secondes et la demande sans confirmation concernent les profils à 2 400 ms. La demande sans 403 à 16 s correspond à un retrait chez B après la perte d’un des deux A, avec 5 % de pertes. Une fois la charge et les perturbations retirées, les **672 contrôles directs** sur les 112 couples survivants ont donné un 403, y compris pour cette admission. Les 112 témoins restés autorisés ont reçu la bonne révision.

## Détection et reprise

HAProxy a détecté les 16 pannes **en 437 à 789 ms**. Le dernier retrait a été confirmé au plus tard 44,765 ms après le signal, avant toute détection. Pour chaque panne, le compteur du serveur visé a augmenté de trois contrôles échoués. Chacun des 80 survivants a reçu au moins 66 nouvelles sessions et a échangé des données dans les deux sens après la détection. Aucune nouvelle session n’a été affectée au serveur mort après son passage à `DOWN`. Sur les fenêtres de 18 s, les lecteurs ont reçu 62 099 bonnes révisions. NetEm a supprimé 26 352 paquets sur l’ensemble des essais aboutis, préparation et fin des demandes incluses.

| Site qui perd un réplica | Lecteurs ayant repris à 18 s | Essais avec reprise complète avant 5 s | HTTP 429 | HTTP 503 | Interruptions |
|---|---:|---:|---:|---:|---:|
| A, hébergement de la note | 1 508 / 1 536 | 2 / 8 | 100 998 | 131 | 2 548 |
| B, parrainage | 1 536 / 1 536 | 4 / 8 | 3 947 | 965 | 0 |

Les compteurs de réponses concernent les lectures de fond terminées dans la fenêtre suivant le signal. Un même lecteur peut faire de nombreuses tentatives. Chaque essai compte ses propres lecteurs. Le dernier lecteur a repris en moins de cinq secondes dans 6 essais sur 16 et en plus de cinq secondes dans 8 autres. Deux essais ont encore des lecteurs en attente à 18 s.

La **perte d’un A** ramène la capacité d’admission simultanée de 128 à 64 ou de 256 à 192, tandis que le nombre de lecteurs reste inchangé. À 2 400 ms avec un seul A survivant, le site maintient environ 24 lectures utiles par seconde et de nombreuses demandes obtiennent immédiatement un 429. La détection rapide de la panne ne libère aucune place pour ces lecteurs. Pour dimensionner un site qui doit absorber la perte d’un A, prendre comme point de départ la capacité des survivants et laisser une marge pour le déséquilibre des connexions et les témoins. Une file équitable avec attente bornée serait une piste à mesurer si le délai du 403 compte aussi dans l’objectif de service.

### Détail par configuration

Les temps sont en secondes depuis le signal. Les colonnes « première », « p95 » et « dernière » concernent les lecteurs qui ont réussi une nouvelle lecture avant la fin des 18 s. Quand il reste des lecteurs en attente, la dernière réussite observée donne seulement une borne basse de la reprise complète. Le débit inclut les lectures commencées avant le signal et terminées dans la fenêtre. La dernière colonne donne, pour chacun des deux sites de retrait, le nombre de premiers 403 reçus en moins de cinq secondes sur trois retraits.

| Répl. par site | Panne | Délai (ms) | Perte (%) | Détection | Première | p95 | Dernière | En attente | Lectures/s | 403 A / B |
|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 2 | A | 400 | 1 | 0,597 | 0,413 | 4,086 | 7,103 | 0 | 149,00 | 3 / 3 |
| 2 | A | 400 | 5 | 0,486 | 0,413 | 3,764 | 7,530 | 0 | 143,94 | 3 / 3 |
| 2 | A | 2400 | 1 | 0,519 | 4,481 | 16,546 | 16,690 | 16 | 24,00 | 0 / 0 |
| 2 | A | 2400 | 5 | 0,508 | 2,487 | 14,378 | 17,233 | 12 | 24,06 | 3 / 0 |
| 2 | B | 400 | 1 | 0,612 | 0,491 | 1,093 | 1,313 | 0 | 304,11 | 3 / 3 |
| 2 | B | 400 | 5 | 0,603 | 0,434 | 1,121 | 1,512 | 0 | 290,10 | 3 / 3 |
| 2 | B | 2400 | 1 | 0,437 | 2,459 | 4,904 | 9,350 | 0 | 48,61 | 3 / 3 |
| 2 | B | 2400 | 5 | 0,635 | 2,442 | 7,599 | 9,106 | 0 | 49,00 | 3 / 3 |
| 4 | A | 400 | 1 | 0,498 | 0,420 | 1,727 | 3,224 | 0 | 460,83 | 3 / 3 |
| 4 | A | 400 | 5 | 0,644 | 0,433 | 2,109 | 3,580 | 0 | 441,55 | 3 / 3 |
| 4 | A | 2400 | 1 | 0,471 | 2,419 | 9,994 | 14,216 | 0 | 73,22 | 3 / 3 |
| 4 | A | 2400 | 5 | 0,504 | 2,420 | 10,192 | 16,608 | 0 | 73,17 | 3 / 1 |
| 4 | B | 400 | 1 | 0,754 | 0,420 | 1,213 | 1,603 | 0 | 597,72 | 3 / 3 |
| 4 | B | 400 | 5 | 0,569 | 0,416 | 1,097 | 1,281 | 0 | 575,44 | 3 / 3 |
| 4 | B | 2400 | 1 | 0,789 | 2,449 | 5,115 | 9,355 | 0 | 97,17 | 3 / 2 |
| 4 | B | 2400 | 5 | 0,594 | 2,413 | 5,694 | 9,437 | 0 | 97,99 | 3 / 3 |

Huit préparations ont échoué avant l’envoi du signal et ont été rejouées avec le même profil. Six lectures témoins ont reçu un 503 avant le point de suspension et deux appels vers le processus ciblé se sont terminés prématurément. Les 13 premiers scénarios mesurés ont donc été complétés par trois reprises ciblées réussies sans modifier le protocole. Les 16 coupures effectives de la campagne principale sont toutes incluses. Les résultats décrivent des pannes pendant lesquelles les six témoins étaient en place.

### Deux nouveaux essais de 60 secondes

Les deux profils où des lecteurs attendaient encore à 18 s ont été rejoués avec une nouvelle panne chacun, en repartant de deux réplicas par site et 128 lecteurs. Ces résultats sont séparés des 16 mesures initiales. Une préparation à 5 % de pertes a échoué avant la coupure avec un 503 et a été rejouée.

| Perte par sens | Détection | Lecteurs ayant repris à 60 s | p95 des reprises observées | Dernière reprise observée | Premier 403 le plus tardif, A / B |
|---|---:|---:|---:|---:|---:|
| 1 % | 0,487 s | 127 / 128 | 26,180 s | 57,775 s | 17,169 / 9,360 s |
| 5 % | 0,519 s | 128 / 128 | 20,214 s | 41,031 s | 7,728 / 7,727 s |

**Un lecteur n’avait toujours pas repris à 60 s** lors de la première panne. Le débit du site atteignait pourtant 25,48 lectures/s. L’écart entre les deux essais ne suffit pas pour isoler l’effet du taux de perte.

Les douze retraits ont finalement obtenu un 403 sous charge, dont six avant cinq secondes. Aucune nouvelle demande après retrait n’a reçu de note. L’âge maximal des accords encore utilisés pour émettre une note était de 4 951,112 ms chez A et 4 950,883 ms chez B selon le côté du retrait. Les quatre lectures libérées après expiration ont été refusées sans contenu.

## Ce qui a été mesuré

Le site A héberge la note. Le site B parraine le lecteur. Chaque site a sa propre base FoundationDB sur `tmpfs` de 4 Gio. Le [pilote précédent](PANNE-F2.md) programmait la redistribution dès la fin du processus et gardait une marge de capacité. Ici, un [processus HAProxy 2.8.30](../../admission_haproxy_test.go) reçoit les connexions sur deux ports distincts, un pour chaque site. Il répartit les connexions TCP avec `leastconn`. HTTPS reste de bout en bout, avec les vérifications habituelles du pilote. Le répartiteur n’effectue aucune nouvelle tentative.

1. Démarrer deux ou quatre serveurs HTTPS par site et vérifier un contrôle TCP réussi pour chacun. Le réplica visé tourne dans un [processus distinct](../../admission_crash_process_test.go). Les survivants ont chacun leur gestionnaire et leurs limites F2 dans le processus du banc.
2. Appliquer avec NetEm une perte aléatoire de 1 % ou 5 % dans chaque sens sur chaque port de B. Cela affecte aussi les contrôles TCP vers B. Les 400 ou 2 400 ms de délai aller-retour sont ajoutés en deux moitiés à la consultation applicative de B, dans son budget de trois secondes. Les contrôles de santé ne subissent pas ce délai ajouté.
3. Amorcer la [charge](../../admission_proxy_load_test.go) avec 56 lecteurs indépendants par réplica initial. Attendre des pertes réelles sur chaque trajet. Positionner six lectures témoins en adressant directement les A choisis. Pour une panne de B, les six consultations initiales visent le B qui va disparaître. Deux réponses sont bloquées dans le processus ciblé. Quatre autres ont obtenu l’accord de B et validé leur transaction sur un A survivant.
4. Supprimer le ciblage des témoins, lancer les huit lecteurs supplémentaires par réplica et attendre leur entrée dans le transport HTTP. La charge atteint **64 lecteurs par réplica initial**, soit 128 ou 256, en plus des témoins. Après 250 ms, exiger tous les serveurs `UP`, du trafic sur chacun et au moins 90 % de connexions actives sur A par rapport aux lecteurs lancés. Les délais après erreur et les connexions réutilisées font varier ce nombre. Le palier complet se poursuit sans réduire le nombre de lecteurs pendant les 18 secondes suivant le signal.
5. Suspendre six commandes de retrait avant validation dans FoundationDB, trois par site. Envoyer `SIGKILL` au seul processus ciblé. Vérifier sa terminaison et débloquer les commandes immédiatement. Le [banc](../../admission_proxy_test.go) n’annonce rien à HAProxy, ne change aucune destination et ne vide aucun pool de connexions. Les lectures de fond et toutes les nouvelles demandes après retrait passent par les mêmes entrées HAProxy.
6. Mesurer les refus sous charge, puis laisser les demandes en cours se terminer hors fenêtre de débit. Vérifier les compteurs HAProxy et NetEm. Enlever les perturbations réseau. Avec le réplica toujours absent, vérifier directement chaque couple A–B survivant, six retraits et une lecture témoin valide par couple.

### Horloges et critères

- **Détection** depuis l’envoi du signal jusqu’à la première observation de `DOWN` sur la socket de statistiques en lecture seule. HAProxy vérifie les ports toutes les 200 ms, avec trois échecs pour retirer un serveur et deux succès pour le réadmettre. L’observation commence à la sortie du processus et espace les lectures de 20 ms. Elle donne une borne haute du temps de détection. Les compteurs de sessions et d’octets permettent de vérifier où passe le trafic après la détection.
- **Reprise** depuis le signal jusqu’à la première bonne révision reçue par chaque lecteur sur une demande commencée après le signal. Une lecture sur un survivant peut réussir avant le passage à `DOWN`. Une demande commencée avant le signal compte pour le débit si elle finit dans la fenêtre, jamais pour la reprise. Un échec est suivi d’une attente aléatoire de 60 à 120 ms avant une nouvelle lecture indépendante. Les lecteurs sans nouvelle réussite à la fin de la fenêtre restent comptés à part.
- **Validité de l’accord** selon la [borne haute sur l’âge d’une décision](DELAI-REVOCATION.md#comment-lire-les-mesures) au premier envoi de la réponse par A. Une lecture déjà autorisée est libérée à 4,95 s et une autre à 5,05 s pour chaque côté de retrait. La limite porte sur le début d’émission par A. Elle ne borne pas la réception du dernier octet par le client.
- **Confirmation visible par le client** depuis le retour de la commande de retrait jusqu’à la réception d’un 403 vide. Une série de sondes commence immédiatement, une seconde à 5,1 s. Chaque série s’arrête au premier 403 ou à 16 s du retrait, 58 s pour les fenêtres longues. Exiger l’absence de contenu à chaque tentative et relever les interruptions, les 429 et les 503 séparément. Le tableau historique retient le premier 403 des deux séries pour chaque admission. Aucun autre résultat ne confirme le retrait.

Chaque configuration mesure une seule panne sur une machine. Les paquets circulent sur la boucle locale du conteneur. Le test ne mesure ni la perte du répartiteur ou du stockage, ni un serveur qui accepte encore les connexions TCP sans traiter les requêtes, ni le retour d’un réplica. Les durées observées ne constituent pas une garantie de disponibilité en production.

## Contrôles de régression

Les mesures de débit et de reprise sont réalisées sans le détecteur de courses. Un contrôle distinct avec `-race` a réussi pour la bascule pilotée et la détection HAProxy à deux réplicas, avec perte de A, 400 ms et 1 % de pertes. Les onze scénarios de référence et le [test de la limite exacte à la nanoseconde](../../admission_window_test.go) ont aussi réussi.

Les vérifications ont couvert `go vet`, les tests Go sans base avec le tag `federation`, dix passages d’intégration FoundationDB avec `-race` et le scénario HTTP et MCP à deux réplicas. Le changement porte sur le banc de mesure et sa documentation. Le test de restauration native a été ignoré.

## Rejouer sur Linux x86-64

Préparer une copie figée et suivre la [procédure des deux bases](DELAI-REVOCATION.md#rejouer-sur-linux) et les [prérequis NetEm](CAPACITE-F2.md#reproduire-sur-linux-x86-64). Le script de préparation accepte un binaire HAProxy de la distribution, installé ou extrait du paquet officiel avec ses bibliothèques disponibles. Il copie uniquement les exécutables et leurs dépendances dans le répertoire temporaire. Aucun service HAProxy de l’hôte n’est requis.

```bash
set -euo pipefail
reseau=mnemosyne-pilot-641a_default
[[ $(docker network inspect --format '{{.Internal}}' "$reseau") == true ]]
image=$(docker build --quiet --target build .)
netem=$(PILOT_HAPROXY=$(command -v haproxy) bash experiments/federation/prepare-netem.sh)
test -x "$netem/haproxy"
docker run --rm --network "$reseau" --log-driver none --cap-drop ALL --cap-add NET_ADMIN \
  --security-opt no-new-privileges --mount "type=bind,source=$netem,target=/netem,readonly" \
  -e TEST_FDB=yes -e TEST_F2_PROXY=yes -e TEST_F2_STATUS_IDLE=service -e GOPROXY=off "$image" \
  sh -ec 'export PATH=/netem:$PATH
    exec go test -tags federation -v -count=1 -timeout=35m -run "^TestF2Proxy$" .'
```

Vérifier le code de sortie et les sous-tests. Une préparation interrompue avant le signal ne produit aucune mesure de panne. Pour la rejouer seule, cibler son nom complet avec `-run`, par exemple `^TestF2Proxy$/^R2$/^KillA$/^RTT2400$/^Loss5$`. Conserver tout résultat obtenu après envoi du signal, y compris les refus tardifs et les reprises incomplètes.

Pour 16 pannes, contrôler 16 lignes `F2_LB_DOWN`, 96 `F2_CUT`, 192 `F2_LB_DENY` et 112 `F2_LB_VERIFY`. Dans `F2_LB_DENY`, `confirmed_ms=0` indique l’absence de 403 dans la série. Dans `F2_LB_RESUME`, `censored` dénombre les lecteurs encore en attente. Le banc historique exigeait la validité des réponses et le respect de la limite d’émission. Après le [changement des délais de refus](REFUS-F2.md), le banc a imposé cinq secondes pour la vague immédiate. Il applique désormais cette limite stricte [aux deux vagues](RELECTURES-F2.md). Une confirmation absente ou reçue en cinq secondes ou plus fait échouer le test. Vérifier séparément la reprise de tous les lecteurs.

Dans les mesures actuelles, `start_ms` et `confirmed_ms` sont relatifs à la confirmation du retrait. La durée contrôlée `elapsed_ms` inclut les nouvelles tentatives. Elle part du retrait pour la vague immédiate et du départ effectif de la première tentative de relecture pour la vague à 5,1 s. Avec `TEST_F2_STATUS_IDLE=service`, `F2_LB_OCCUPANCY` décrit les admissions chez A et les pics observés par échantillonnage toutes les 10 ms. `F2_LB_PRESSURE` compte les appels reçus par B, le pic de gestionnaires simultanés et les 429.

Pour les deux essais longs, ajouter `-e TEST_F2_LONG=yes` aux options de `docker run` et sélectionner `-run "^TestF2Proxy$/^R2$/^KillA$/^RTT2400$"`. L’observation des lecteurs dure alors 60 secondes et les sondes de refus s’arrêtent au plus tard 58 secondes après le retrait.

Retirer le seul répertoire temporaire renvoyé par le script et suivre le [nettoyage par identifiants](../../CLAUDE.md#restauration-et-nettoyage).
