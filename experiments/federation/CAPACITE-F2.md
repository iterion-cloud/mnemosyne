# F2 · Capacité et retrait sous perte de paquets

Essais du 1er janvier 2027 sur le serveur issu du [chantier de débit](DEBIT-F2.md). Une instance A héberge les notes, une instance B parraine les lecteurs. Les deux serveurs HTTPS tournent dans le même processus de test, chacun sur sa propre base FoundationDB en mémoire. Aucun cache de décision. Les notes synthétiques sont courtes et chaque lecteur utilise une admission indépendante.

La [campagne à deux puis quatre réplicas par site](REPLICAS-F2.md) mesure le débit agrégé et vérifie le retrait en changeant de réplica.

## Capacité d’un réplica

**Sur les deux liaisons ralenties, le meilleur débit observé est à 64 lecteurs.** Avec 96 lecteurs, le réplica renvoie des HTTP 429 et le débit utile diminue sur chacun des sept profils. Sans délai ajouté, le meilleur palier court est à 56 lecteurs. Le passage de 56 à 96 fait alors tomber le débit de 1 264,5 à 389,75 lectures/s.

### Confirmation sur une minute sans pertes

Chaque palier a été choisi d’après le premier balayage. Tous les lecteurs ont été servis sans aucun refus, délai dépassé ni contenu incorrect sur ces trois fenêtres de 60 s.

| Délai ajouté | Lecteurs | Notes reçues | Lectures/s | Latence p95 | Latence p99 |
|---|---:|---:|---:|---:|---:|
| 0 ms | 56 | 83 655 | 1 394,25 | 78,92 ms | 109,09 ms |
| 400 ms | 64 | 9 457 | 157,62 | 409,66 ms | 412,40 ms |
| 2 400 ms | 64 | 1 595 | 26,58 | 2 411,84 ms | 2 414,97 ms |

Ce sont des débits mesurés sur cette machine. Seuls les paliers retenus ont été prolongés. Sans délai ajouté, le débit à 56 lecteurs varie de 10 % entre le balayage et la confirmation. Le classement entre 48, 56 et 64 lecteurs peut donc changer d’une exécution à l’autre.

### Débit et surcharge

Débits utiles du premier balayage en lectures par seconde, arrondis au centième. Le tiret indique un palier non testé. Les deux dernières colonnes concernent uniquement la surcharge à 96 lecteurs.

| Délai ajouté | Perte par sens | 12 | 48 | 56 | 64 | 96 | HTTP 429 à 96 | Lecteurs servis à 96 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 ms | 0 % | 1 077,25 | 1 252,63 | 1 264,50 | 1 187,13 | 389,75 | 3 766 | 96 |
| 400 ms | 0 % | 29,50 | 118,20 | 137,40 | 157,50 | 154,00 | 5 951 | 96 |
| 400 ms | 1 % | — | — | 136,00 | 155,70 | 154,90 | 5 856 | 96 |
| 400 ms | 5 % | — | — | 132,20 | 149,80 | 148,30 | 5 869 | 96 |
| 2 400 ms | 0 % | 5,00 | 19,92 | 23,17 | 26,46 | 26,08 | 14 813 | 96 |
| 2 400 ms | 1 % | — | — | 23,21 | 26,58 | 26,38 | 15 040 | 91 |
| 2 400 ms | 5 % | — | — | 23,04 | 26,17 | 25,92 | 14 994 | 90 |

Au premier passage à 2 400 ms et 5 % de pertes, 64 lecteurs ont reçu 628 notes et un HTTP 503 vide, contre 622 notes et deux HTTP 503 vides à 96 lecteurs. Six de ces 96 lecteurs n’ont reçu aucune note en 24 s. Les autres paliers du balayage n’ont produit aucun HTTP 503. Tous les lecteurs ont obtenu au moins une note jusqu’à 64 inclus, sans HTTP 429.

À 64 lecteurs, le 95e centile du temps de lecture réussie passe de 413 à 613 ms à 400 ms et de 2 425 à 2 615 ms à 2 400 ms entre 0 et 5 % de pertes. À 2 400 ms, le plafond théorique hors traitement est de 64 / 2,4 ≈ 26,67 lectures/s. Les faibles écarts entre 0 et 1 % sont du même ordre que les fluctuations d’une fenêtre courte.

### Quatre passages à 64 lecteurs et 5 % de pertes par sens

Le balayage et trois répétitions indépendantes donnent les résultats suivants. Les moyennes comptent toutes les lectures valides des quatre fenêtres et excluent les HTTP 503. Aucun HTTP 429 à ce palier.

| Délai ajouté | Durée cumulée | Lectures/s par passage | Moyenne | Lectures valides | HTTP 503 vides |
|---|---:|---|---:|---:|---:|
| 400 ms | 4 × 10 s | 149,80 · 147,80 · 150,20 · 146,90 | 148,68 | 5 947 | 0 |
| 2 400 ms | 4 × 24 s | 26,17 · 26,38 · 26,17 · 26,21 | 26,23 | 2 518 | 6 |

Sur la liaison la plus lente, 6 des 2 524 réponses terminées ont échoué, soit 0,24 %. Le débit reste proche du plafond malgré ces échecs. Il ne faut donc pas en déduire une capacité garantie sans erreur.

Pour laisser de la place aux pointes et aux contrôles de retrait, commencer à 56 demandes simultanées par réplica et mesurer les refus avant d’augmenter. Les huit places restantes ne sont pas réservées par le serveur. Au-delà de 64, les clients se disputent les places libérées sans garantie d’équité.

## Révocation pendant les pertes

**Les 288 retraits en cours de lecture ont respecté la fenêtre de cinq secondes, 144 chez A et 144 chez B.** Chaque nouvelle lecture a reçu HTTP 403 sans contenu dès la première demande. Après rétablissement du lien, les 288 admissions ont encore reçu HTTP 403. Les compteurs NetEm totalisent 5 636 paquets supprimés pendant ces quatre séries.

| Délai ajouté | Perte cible par sens | Paquets perdus A → B / B → A | Âge max. avec note, retrait A / B | Premier 403 max. après retrait A / B |
|---|---:|---:|---:|---:|
| 400 ms | 1 % | 445 / 292 | 4 952,062 / 4 951,811 ms | 53,475 / 476,211 ms |
| 400 ms | 5 % | 2 358 / 1 458 | 4 951,155 / 4 951,073 ms | 41,833 / 677,422 ms |
| 2 400 ms | 1 % | 77 / 53 | 4 951,223 / 4 951,228 ms | 23,272 / 2 426,142 ms |
| 2 400 ms | 5 % | 591 / 362 | 4 950,776 / 4 951,317 ms | 24,198 / 2 839,258 ms |

L’âge de la décision commence quand A entreprend de consulter B et s’arrête à la première écriture HTTP de la réponse contenant la note. Le [repérage du départ](DELAI-REVOCATION.md#comment-lire-les-mesures) inclut au plus 1,374 ms d’incertitude dans la borne haute. La dernière colonne mesure une autre durée, du retour de la commande de retrait à la réception complète du premier 403. Le contrat porte sur le début de la réponse du serveur. La livraison des octets peut prendre plus de temps.

Une lecture déjà autorisée peut encore se terminer après la confirmation du retrait. Entre cette confirmation et le début d’une réponse contenant la note, le maximum observé est de **4 542,132 ms pour un retrait chez A et 4 543,355 ms chez B**. Ces maxima proviennent de lectures délibérément retenues jusqu’à 4,95 s. Il faut donc distinguer le refus d’une nouvelle demande de la fin des lectures déjà engagées.

Chaque série comprend six cycles de douze retraits avec 56 lecteurs en continu et le détecteur de courses. Quatre lectures suspendues et leurs quatre vérifications peuvent occuper les huit places restantes. Les 21 420 lectures de fond valides et les cinq délais réseau observés couvrent quatre fenêtres de 65 à 98 s. Les cinq HTTP 503 vides du trafic de fond ont tous eu lieu à 2 400 ms et 5 % de pertes. Sur ce même profil, une sonde supplémentaire a expiré avant d’atteindre son point de retrait. Cette tentative a rendu HTTP 503 sans contenu et a été remplacée par une nouvelle admission. Elle ne figure pas parmi les 288 retraits.

- Les 48 lectures libérées à 4,95 s ont rendu la bonne révision. Les 96 reprises à 5,05 s ont rendu HTTP 503 sans note, y compris les 48 retraits demandés à 4,50 s.
- Les 48 appels dont la réponse de B a été volontairement retardée au-delà de trois secondes ont expiré sans note.
- Quand l’accord de B était déjà en transit, les 24 retraits chez A ont bloqué la lecture et les 24 retraits chez B ont laissé finir la décision encore valide. Les 48 retraits juste avant la validation locale ou avant la décision du parrain ont donné HTTP 403.
- Le contrôle à horloge déterministe vérifie séparément la limite au temps exact de cinq secondes. Les onze scénarios de référence sans perte ont également réussi.

## Méthode de mesure

Le banc utilise un Intel Core i9-14900HX avec 32 processeurs logiques visibles et deux bases jetables sur `tmpfs` limitées à 4 Gio chacune. Les campagnes de capacité et de révocation se sont succédé. Un contrôle Go hors réseau, limité à un processeur, a tourné pendant une partie du balayage à 2 400 ms et 1 % de pertes. La machine n’était pas réservée aux mesures.

Le [banc de capacité](../../admission_peak_test.go) utilise la compilation normale. Chaque lecteur attend une réponse avant sa prochaine demande et patiente 50 ms après un échec. Les démarrages sont répartis sur un aller-retour. Le client vérifie les coordonnées, le texte et la révision de chaque succès, et l’absence de contenu de chaque refus. Le débit utile compte les lectures réussies dont la réponse complète est reçue dans la fenêtre. Les demandes en vol au début peuvent donc y contribuer. Celles encore en vol à la fin sont attendues et validées séparément.

Le premier balayage dure 8 s, 10 s et 24 s par palier pour 0, 400 et 2 400 ms de délai ajouté, après échauffement. La confirmation prolonge le meilleur palier sans perte de chaque latence sur 60 s. Les taux de refus à 96 lecteurs dépendent de la temporisation choisie. Le serveur fixe un plafond de 64 demandes en vol par route et par réplica. Il ne garantit pas un nombre fixe de lectures par seconde.

Le [test de perte](../../admission_loss_test.go) utilise Linux NetEm, avec deux files distinctes sur la boucle locale du conteneur. Deux filtres TCP sur le port HTTPS éphémère de B isolent l’aller et le retour. Les autres flux, y compris les échanges du lecteur avec A et les deux bases, ne subissent aucune perte injectée. Les suppressions incluent les paquets de contrôle TCP. Les compteurs du noyau couvrent l’ensemble d’un profil. Ils ne permettent pas d’attribuer un paquet perdu à une lecture particulière.

Le délai supplémentaire est réparti entre les deux sens dans le transport applicatif, comme dans le [pilote précédent](DELAI-REVOCATION.md). Les pertes sont réelles sur le trafic TCP local. Le temps de retransmission reste celui de cette pile réseau locale. Les résultats ne prédisent donc pas le comportement d’une liaison physique de même latence. Les pertes sont aléatoires et indépendantes. Les coupures prolongées, les pertes en rafale, les recherches volumineuses et la mise à l’échelle de plusieurs réplicas ne sont pas mesurées ici.

Les contrôles complémentaires ont réussi avec `go vet`, les tests des paquets sans base avec `-race`, dix passages d’intégration FoundationDB avec `-race` et le scénario HTTP et MCP à deux réplicas. Le test de restauration n’a pas été relancé. Seuls le banc de test et sa documentation ont changé.

## Reproduire sur Linux x86-64

Partir d’une copie figée, sur la [pile vide à deux bases jetables](DELAI-REVOCATION.md#rejouer-sur-linux). Suivre la préparation de cette pile jusqu’à la construction de l’image `build` incluse. Conserver l’inventaire initial. Les essais suivants supposent le réseau interne `mnemosyne-pilot-641a_default`. Lancer chaque mesure seule et vérifier le code de sortie, la présence de `PASS` et l’absence de test ignoré.

Le [script de préparation](prepare-netem.sh) copie le binaire système `tc` et ses bibliothèques dans un répertoire temporaire. Il nécessite iproute2 et glibc. Le noyau doit prendre en charge les disciplines `prio`, `netem` et les filtres `flower`. Accorder `NET_ADMIN` uniquement au conteneur jetable qui applique les pertes dans son espace réseau privé. Ne jamais utiliser le réseau de l’hôte.

```bash
set -euo pipefail
reseau=mnemosyne-pilot-641a_default
[[ $(docker network inspect --format '{{.Internal}}' "$reseau") == true ]]
image=$(docker build --quiet --target build .)
commun=(--rm --network "$reseau" --log-driver none -e TEST_FDB=yes -e GOPROXY=off)
go_test=(go test -tags federation -v -count=1 -parallel=12 -timeout=18m)
docker run "${commun[@]}" -e TEST_F2_PEAK=yes "$image" "${go_test[@]}" -run '^TestF2Peak$' .

netem=$(bash experiments/federation/prepare-netem.sh)
pertes=(--cap-drop ALL --cap-add NET_ADMIN --security-opt no-new-privileges
  --mount "type=bind,source=$netem,target=/netem,readonly" -e TEST_F2_LOSS=yes)
docker run "${commun[@]}" "${pertes[@]}" -e TEST_F2_WINDOW=yes "$image" \
  "${go_test[@]}" -race -run '^(TestF2PacketLoss|TestAdmissionWindowBoundary|TestF2RevocationTiming)$' .
docker run "${commun[@]}" "${pertes[@]}" "$image" "${go_test[@]}" -run '^TestF2PeakLoss$' .
docker run "${commun[@]}" -e TEST_F2_PEAK=yes -e TEST_F2_PEAK_WINDOW=60s "$image" \
  "${go_test[@]}" -run '^TestF2Peak$/^RTT0$/^N56$|^TestF2Peak$/^RTT(400|2400)$/^N64$' .
docker run "${commun[@]}" "${pertes[@]}" "$image" go test -tags federation -v \
  -count=3 -parallel=12 -timeout=18m -run '^TestF2PeakLoss$/^RTT(400|2400)$/^Loss5$/^N64$' .
```

Les lignes `F2_PEAK` détaillent les paliers. Vérifier que les lectures complètes, refus, erreurs et requêtes non terminées à la borne totalisent les départs plus les demandes déjà en vol. Pour chaque série de retraits, vérifier six cycles, un bilan de charge, les compteurs `F2_PACKETS` dans les deux sens et les 72 refus `F2_RECHECK` après restauration du lien. Un délai avant d’atteindre le point prévu est compté séparément sous `F2_NO_BARRIER`. L’essai utilise alors une autre admission pour atteindre ce point et conserve le décompte des tentatives.

Retirer le seul répertoire temporaire renvoyé par `prepare-netem.sh` après la dernière exécution. Même si un essai est interrompu, suivre le [nettoyage par identifiants](../../CLAUDE.md#restauration-et-nettoyage) pour les deux bases et le réseau.
