# F2 · Augmenter le débit entre sites

Ces mesures précèdent la [révision du délai de refus](REFUS-F2.md). Le [contrat actuel](OPERATIONS.md#accorder-puis-retirer-une-lecture) exige un accord complet avant trois secondes et accepte un 403 explicite avant quatre secondes.

Plan et mesures du 1er janvier 2027. La [mesure initiale](DELAI-REVOCATION.md#charge-soutenue-et-latence-intersite) donne 4,97 lectures/s avec douze lecteurs en boucle et 2,4 s d’aller-retour. Chaque demande exige une décision neuve de B. Même sans aucun autre coût, douze lecteurs séquentiels plafonnent donc à cinq lectures/s. L’objectif est de servir plus de lectures indépendantes avec le même réplica et le même protocole.

La [mesure de capacité et de révocation sous perte de paquets](CAPACITE-F2.md) prolonge ces essais jusqu’à 96 lecteurs par réplica.

## 1. Séparer attente réseau et traitement local

- Dans le [serveur F2](../../federated.go), les seize places par route couvrent toute la durée de la requête. Passer à un plafond de 64 demandes en vol par route et par réplica, avec refus immédiat HTTP 429 au-delà. Les deux routes ont des budgets indépendants. Les routes locales, les clients F1 et les limites des lecteurs restent inchangés.
- Maintenir une limite de seize traitements locaux concurrents par route. Sur la route de lecture, les validations initiales utilisent au plus douze des seize places. Les traitements de retour peuvent utiliser les seize. Libérer les places avant l’appel au pair puis, après la transaction et la sérialisation, avant tout envoi au lecteur. Garder la demande comptée parmi les 64 jusqu’à la fin de l’envoi. Sur la route de statut protéger la transaction locale. Les places en attente restent comptées dans les 64. Aucun service en arrière-plan ni file non bornée.
- Borner l’attente locale à 250 ms par acquisition avec abandon sur annulation. Répondre sans contenu en cas de saturation ou d’indisponibilité. La fin de l’attente ne renouvelle aucune décision. Garder une limite explicite pour les corps de demande et surveiller les ressources lors de rafales et de pannes de pair.

## 2. Conserver les garanties

Conserver l’authentification initiale chez A et une consultation distincte de B pour chaque lecture et page de recherche. Aucun cache de décision, regroupement, nouvel essai automatique ou repli. Aucun appel réseau dans FoundationDB. Conserver la validation finale, le reçu transactionnel et le traitement des rejouages incertains. L’appel HTTPS reste limité à trois secondes. Les cinq secondes partent toujours du début de la consultation de B chez A. L’attente après le retour de B consomme ce délai. Conserver l’échéance absolue de l’accord, le témoin et le contrôle de fraîcheur avant la réponse.

## 3. Prouver le gain et la borne

1. Figer les sources initiales et la version candidate. Utiliser sur les deux le même test de capacité, avec les mêmes douze puis quarante-huit lecteurs, les mêmes rafales synchronisées et des admissions indépendantes. Injecter 400 et 2 400 ms par aller-retour. Mesurer les lectures valides par seconde, latences et codes de refus, sans relancer les refus. Viser au moins le double du débit utile à quarante-huit lecteurs sur les deux profils, sans attribuer un gain à un simple changement du nombre de clients.
2. Tester les plafonds, l’annulation, les places rendues sur erreur, la disponibilité des autres routes pendant l’attente, les contrôles d’identité et une décision qui expire en file. Contrôler aussi les retraits pendant cette attente et le nombre d’appels au pair.
3. Rejouer les [tests de révocation](../../admission_load_test.go) à douze lecteurs aux trois latences puis à quarante-huit lecteurs avec le réseau ralenti. Exiger une charge continue, la bonne révision pour chaque succès, aucune note si la décision atteint cinq secondes, un premier refus HTTP 403 vide après retrait confirmé et les expirations attendues. Un 429 ou 503 sur la nouvelle demande invalide la mesure. Rejouer la frontière exacte, les tests avec détection des courses, les contrôles FoundationDB et les deux réplicas.
4. Documenter les résultats et les limites. Aucun changement de stockage ou de protocole. Pour une activation ultérieure, vérifier chaque réplica B avant de mettre A à jour, surveiller les refus et revenir en arrière sur A avant B si besoin. Aucun déploiement dans ce chantier.

## Revue adversariale avant implémentation

GPT-6 Sol, effort xhigh. Deux constats de gravité haute et trois de gravité moyenne, vérifiés sur le code de départ.

| Avis | Arbitrage |
|---|---|
| F1 · Haute | Adopté. Une écriture HTTP peut rester bloquée jusqu’au délai de 20 s du serveur. Séparer le calcul de l’envoi et vérifier l’effet de lecteurs lents. La mémoire des réponses en attente reste bornée par le plafond global de la route. |
| F2 · Haute | Adopté. Réserver au moins quatre places pour le retour du pair. Tester le chevauchement avec des validations initiales bloquées. |
| F3 · Moyenne | Adopté. Huit rafales de 12 ou 48 lectures, espacées de l’aller-retour ajouté plus 600 ms. Mesurer sur huit périodes fixes, séparer succès complets dans la fenêtre, refus, erreurs et demandes encore en cours à la fin. |
| F4 · Moyenne | Ajusté. En plus du contrôle serveur, exiger dans ces conditions de laboratoire que le premier 403 complet parvienne en moins de 5 s après confirmation du retrait, des deux côtés. Le contrat de production ne garantit pas la livraison au client. |
| F5 · Moyenne | Adopté. Tester le refus d’un ancien parrain saturé, documenter la vérification de chaque réplica et l’ordre inverse pour le retour arrière. |

Une deuxième lecture indépendante du code par GPT-6 Sol n’a relevé aucun défaut concret dans les cinq corrections. Elle a signalé qu’un seul passage du banc de mesure ne pouvait pas vérifier le facteur de gain. Le [comparateur](compare_capacity.py) vérifie désormais les deux séries ensemble.

## Comparaison à trafic identique

**Le débit utile a triplé sur les rafales de 48 lectures.** La référence refusait 32 demandes par rafale. La nouvelle version a servi toutes les demandes. À douze lecteurs, la référence servait déjà toute la charge offerte.

| Aller-retour ajouté | Lectures par rafale | Tentatives | Lectures valides avant → après | HTTP 429 avant → après | Lectures/s avant → après | Latence des succès au 95ᵉ percentile avant → après |
|---|---:|---:|---:|---:|---:|---:|
| 400 ms | 12 | 96 | 96 → 96 | 0 → 0 | 12 → 12 | 478 → 471 ms |
| 400 ms | 48 | 384 | 128 → 384 | 256 → 0 | 16 → 48 | 496 → 529 ms |
| 2 400 ms | 12 | 96 | 96 → 96 | 0 → 0 | 4 → 4 | 2 453 → 2 462 ms |
| 2 400 ms | 48 | 384 | 128 → 384 | 256 → 0 | 5,33 → 16 | 2 568 → 2 544 ms |

Le [banc de capacité](../../admission_capacity_test.go) a été copié à l’identique dans la copie figée avant modification et dans la version candidate. Les deux exécutions se sont succédé sur la même machine, avec deux serveurs HTTPS, deux bases FoundationDB indépendantes sur `tmpfs`, le détecteur de courses et des admissions neuves. Les huit rafales arrivent à intervalles fixes d’une seconde ou de trois secondes selon le profil. Le débit divise le nombre de lectures complètes et vérifiées par huit ou vingt-quatre secondes. Aucune demande inachevée, aucune erreur de contenu ni HTTP 503 dans ces deux séries.

Le délai de chaque lecture inclut toujours la confirmation du parrain. À 400 ms et 48 lecteurs, le 95ᵉ percentile a augmenté de 33 ms en servant trois fois plus de demandes. Les latences portent uniquement sur les succès et les populations diffèrent donc entre les versions. Ce test indique le débit servi pour les arrivées choisies. Il ne détermine pas la capacité maximale.

## Révocation pendant la charge continue

**240 retraits sur des lectures en cours, 120 chez A et 120 chez B.** Les 240 lectures suivantes ont reçu HTTP 403 sans contenu. Les lecteurs de fond ont effectué 53 741 lectures valides sans erreur ni refus de capacité. Les [essais prolongés](../../admission_load_test.go) démarrent après un succès de chaque lecteur et se terminent après quatre cycles de six paires de retraits. Chaque lecteur enchaîne les demandes dès qu’il obtient une réponse. Le débit diffère donc du test à arrivées fixes.

| Lecteurs | Délai ajouté | Durée | Lectures de fond | Lectures/s | Latence p95 | Refus A max. | Refus B max. | Âge max. avec note |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 12 | 0 ms | 74,310 s | 39 518 | 531,799 | 37,088 ms | 18,590 ms | 37,044 ms | 4 951,893 ms |
| 12 | 400 ms | 78,580 s | 2 304 | 29,321 | 411,491 ms | 23,836 ms | 427,157 ms | 4 951,398 ms |
| 12 | 2 400 ms | 111,731 s | 556 | 4,976 | 2 412,350 ms | 29,957 ms | 2 433,214 ms | 4 951,842 ms |
| 48 | 400 ms | 78,546 s | 9 140 | 116,366 | 427,523 ms | 23,436 ms | 439,194 ms | 4 951,167 ms |
| 48 | 2 400 ms | 111,727 s | 2 223 | 19,897 | 2 415,514 ms | 33,156 ms | 2 458,562 ms | 4 951,350 ms |

Les colonnes de refus donnent le temps maximal entre la confirmation du retrait et la réception complète du premier HTTP 403. La dernière colonne majore l’âge de la décision à la première écriture d’une réponse contenant la note. Le [repérage du départ](DELAI-REVOCATION.md#comment-lire-les-mesures) inclut une incertitude maximale de 0,491 ms dans cette borne. Le contrôle porte sur l’émission par A. La livraison réseau au lecteur peut finir plus tard.

- À 4,95 s, les 40 lectures validées ont rendu la bonne révision. À 5,05 s, les 80 reprises ont reçu HTTP 503 sans contenu, y compris les 40 retraits demandés à 4,50 s.
- Quand la réponse de B est restée en attente au-delà du délai de trois secondes, les 40 appels ont expiré sans note.
- Pendant le retour de l’accord de B, les 20 retraits chez A ont bloqué la lecture et les 20 retraits chez B ont laissé finir la décision déjà prise. Les 40 retraits avant la décision de B ou juste avant le commit du reçu chez A ont bloqué la lecture.
- Sans charge, les onze scénarios de référence et le contrôle à horloge déterministe des deux côtés ont aussi réussi.

Les délais sont injectés dans le transport applicatif, répartis à parts égales entre aller et retour. Les mesures portent sur des notes synthétiques de petite taille, sur une même machine. Une forte concurrence de recherches volumineuses, un réseau avec pertes et une flotte de plusieurs réplicas nécessitent des mesures distinctes.

## Vérifications complémentaires

Les [tests des limites](../../admission_limits_test.go) bloquent douze validations, laissent avancer quatre retours, annulent une attente et vérifient la libération des places. Ils placent aussi un retrait pendant l’attente et vérifient que 150 ms d’attente sont comptées dans les cinq secondes, à une nanoseconde près. Soixante-quatre appels simultanés en attente de B laissent accessibles les routes de statut et de disponibilité.

Les [tests des lecteurs lents et du parrain saturé](../../admission_slow_test.go) bloquent seize réponses au premier appel à `Write` et vérifient qu’une dix-septième lecture aboutit. Ils simulent aussi un ancien parrain qui renvoie HTTP 429. Ces contrôles déterministes isolent l’écriture HTTP et le code du pair. Ils ne mesurent ni les tampons TCP ni le routage entre deux versions en production.

Les contrôles `go vet -tags federation ./...`, les tests des paquets avec détection des courses, les dix passages de la suite FoundationDB et le [test des deux réplicas](../../smoke.sh) ont réussi. Seule la restauration native a été ignorée dans la suite d’intégration. Le format du registre et le stockage restent inchangés. Les deux bases jetables sur `tmpfs`, les conteneurs de contrôle et le réseau ont été retirés.

## Reproduire

Utiliser la [pile de test à deux bases](DELAI-REVOCATION.md#rejouer-sur-linux). Garder la copie source initiale sous un chemin distinct. Y copier uniquement `admission_capacity_test.go` depuis la version candidate. Les deux copies doivent déjà contenir le banc de révocation F2. Fournir le chemin de cette référence dans `AVANT` et partir de la racine de la version candidate. Conserver le réseau isolé et les deux bases pendant toute la comparaison.

```bash
set -euo pipefail
reseau=mnemosyne-pilot-641a_default
resultats=$(mktemp -d)
cmp "$AVANT/admission_capacity_test.go" admission_capacity_test.go
for version in avant apres; do
  source_test="$PWD"
  mode=yes
  if [[ $version == avant ]]; then
    source_test="$AVANT"
    mode=reference
  fi
  image=$(docker build --quiet --target build "$source_test")
  docker run --rm --network "$reseau" --log-driver none \
    -e TEST_FDB=yes -e TEST_F2_CAPACITY="$mode" -e GOPROXY=off "$image" \
    go test -tags federation -race -v -count=1 -timeout=4m \
    -run '^TestF2Capacity$' . | grep 'F2_CAPACITY ' > "$resultats/$version.txt"
done
python3 -I experiments/federation/compare_capacity.py "$resultats/avant.txt" "$resultats/apres.txt"
docker run --rm --network "$reseau" --log-driver none \
  -e TEST_FDB=yes -e TEST_F2_WINDOW=yes -e TEST_F2_LOAD=yes -e GOPROXY=off "$image" \
  go test -tags federation -race -v -count=1 -parallel=12 -timeout=15m \
  -run '^(TestAdmissionWindowBoundary|TestF2RevocationTiming|TestF2RevocationUnderLoad|TestF2RevocationHighConcurrency)$' .
```

Le mode `reference` tolère les 429 des rafales de 48 uniquement pour mesurer le comportement de la version de départ. Le candidat doit réussir sans refus de capacité. Vérifier les cinq bilans `F2_LOAD`, les vingt cycles et les onze cas sans charge. Suivre ensuite le [nettoyage de la pile](../../CLAUDE.md#restauration-et-nettoyage). Pour le passage d’une version à l’autre, suivre la [procédure des opérateurs](OPERATIONS.md#dimensionner-et-mettre-à-jour-les-réplicas).
