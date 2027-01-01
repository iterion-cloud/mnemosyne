# Équité des lectures fédérées F2 sous saturation

Ces mesures précèdent la [révision du délai de refus](REFUS-F2.md). Le [contrat actuel](OPERATIONS.md#accorder-puis-retirer-une-lecture) exige un accord complet avant trois secondes et accepte un 403 explicite avant quatre secondes.

**Résultat du 1er janvier 2027.** Lors des 16 pannes avec HAProxy, l’ensemble des 3 072 lecteurs cumulés a repris avant 18 secondes, contre 3 044 auparavant. Les 96 retraits ont tous donné un 403 sous charge, dont 93 en moins de cinq secondes. Aucune nouvelle lecture lancée après retrait confirmé n’a rendu la note. Les accords déjà obtenus avaient tous moins de cinq secondes au premier envoi avec contenu.

## Point de départ et objectif

Le [diagnostic des trois 403 tardifs](RETARDS-F2.md) reprend les profils concernés avec une mesure par tentative et compare deux plafonds de connexions inactives entre A et B.

Dans le [pilote HAProxy](HAPROXY-F2.md), 128 lecteurs visent un seul A après la perte d’un des deux réplicas. À 2 400 ms de délai intersite, 28 lecteurs sur les deux profils n’ont toujours pas réussi une nouvelle lecture à 18 s. Une réponse rapide ne suffit pas à leur rendre leur tour. Le premier réplica qui libère une des 64 places peut la redonner à un lecteur qui vient de réussir pendant que les autres attendent côté client après un 429. Les retraits chez A et B doivent continuer à bloquer les nouvelles lectures. La décision côté A doit avoir strictement moins de cinq secondes au début de la réponse.

## 1. Donner un tour à chaque demande en attente sur A

- Une file FIFO par gestionnaire de lecture F2 et par réplica, commune à read et search. Ordre de mise en file sous verrou, sans priorité par en-tête ou identité déclarée. L’objectif est l’équité entre demandes pour des lecteurs qui gardent chacun une seule demande en cours. Aucune promesse de partage entre sujets multi-connexions, entre réplicas ou après interruption.
- Garder 64 requêtes actives jusqu’au retour du gestionnaire, écriture comprise. Admettre au plus 80 attentes supplémentaires, soit un second groupe de 64 après panne avec 16 places pour les sondes et la variation du trafic. Elles gardent une connexion, des en-têtes et un gestionnaire. Ne pas lire ni copier leur corps, ne démarrer ni travail FDB ni appel réseau et ne retenir aucune décision dans la file. Au-delà, répondre immédiatement 429 vide et no-store. Compter séparément le coût des connexions, des tampons et des refus extérieurs à la file.
- Attendre au plus 3,5 s ou jusqu’à l’annulation du client. Laisser passer une vague de consultations de B (délai de 3 s) et une marge limitée au traitement local. Pas de promesse de service si le réseau ou les lecteurs bloquent davantage. Un dépassement renvoie 429 vide. Ne pas prolonger les délais HTTP ou client existants.
- Utiliser une liste bornée, un verrou court et une notification privée par attente. Une libération transmet la place directement au plus ancien encore éligible sans la rendre disponible aux nouveaux arrivants. Retirer l’attente dès la notification du contexte ou à son échéance. Si une attribution et une annulation se croisent, restituer la place une seule fois à l’attente suivante. Vérifier contexte et échéance monotone même si le réveil est retardé. Aucun appel de service sous verrou ni goroutine permanente.
- Maintenir la route de statut de B indépendante, 64 places et rejet immédiat. Préserver les plafonds locaux de 16 et 12, les 250 ms, la consultation unique de B et les limites locales HTTP et MCP.

## 2. Garder la révocation indépendante de la file

Ne prendre la place qu’avant le contrôle du témoin de génération et tout accès. Vérifier A à la sortie, consulter B, puis revalider A et les délais dans la transaction de lecture, y compris au rejeu, et avant l’envoi. Aucun cache, transfert de droit, nouvel essai du serveur ou modification de stockage. Le temps de file précède l’autorisation. Ne déplacer ni réinitialiser le départ de l’horloge de cinq secondes. Un refus vide ou une connexion perdue n’est pas une preuve de révocation. Mesurer séparément la réception du premier 403 après confirmation du retrait.

## 3. Prouver les invariants avant les mesures

- Avec une horloge contrôlée, tester ordre et absence de dépassement par un arrivant récent, exactitude des plafonds, refus immédiat et expiration, annulation avant et après transmission, réutilisation des places et indépendance du statut et des routes locales. Tester des lecteurs récurrents et le cas d’un contexte déjà annulé. Conserver les tests de file locale, lecteurs lents et retour de B.
- Bloquer les places de lecture, faire attendre une demande, retirer chez A puis séparément chez B, libérer une place et vérifier 403 vide, absence de note et de nouveau reçu pour la lecture refusée. Contrôler le nombre de consultations. Rejouer la frontière à 5 s moins 1 ns, à 5 s et à 5 s plus 1 ns, et les lectures en vol. Vérifier au détecteur de courses.
- Rejouer sans changer les règles de charge les 16 profils HAProxy à 128 et 256 lecteurs, pannes A et B, 400 ou 2 400 ms et pertes de 1 ou 5 %, puis les deux profils longs de 60 s. Reprendre uniquement les préparations interrompues avant le signal. Compter toutes les pannes effectives, les expirations et les lecteurs sans reprise. Rapporter les résultats des contrôles directs des survivants.
- Comparer aux CSV précédents le nombre de lecteurs sans reprise, les délais de reprise, le débit utile, les erreurs, les 403 sous cinq secondes selon le site et les bornes d’émission. Viser zéro lecteur encore en attente à 18 et 60 s, moins de 429 et de meilleurs délais de reprise sur les deux profils les plus saturés. Examiner toute baisse de débit supérieure à 10 % par profil, sans effacer un résultat défavorable. Toute note issue d’une demande postérieure au retrait ou d’une décision de cinq secondes ou plus est bloquante.

## 4. Exploitation

Mettre à jour README et les consignes opérateur avec les coûts et limites réels, la compatibilité des versions mixtes et le retour arrière. Vérifier les tests rapides, l’intégration sur deux bases locales jetables, les réplicas HTTP et MCP et le format des changements. Aucun déploiement.

## Revue adversariale du plan par Sol

Revue indépendante gpt-6-sol, effort xhigh, avant implémentation. Deux points élevés et trois moyens, vérifiés dans les sources.

- **F1 · élevé · adopté.** En HTTP/1, Go peut attendre la fin de lecture du corps avant de détecter la fermeture du client. Vérifier l’abandon d’une vraie connexion avec corps non lu et le délai maximal côté file. L’annulation immédiate concerne uniquement les contextes déjà signalés.
- **F2 · élevé · ajusté.** Go peut vider ses tampons après le retour du gestionnaire. Couvrir un client TCP lent, le maintien d’une place pendant un appel bloqué à Write et sa restitution. Conserver les délais du serveur et prévoir une limite de connexions au frontal. Forcer le vidage changerait le transport sans garantir la livraison au lecteur.
- **F3 · moyen · adopté.** Relever séparément l’attente et les causes de sortie de file sur les A survivants, les délais client et les lectures valides par lecteur, en plus des 429 et des reprises. Le processus tué ne peut restituer ses compteurs.
- **F4 · moyen · ajusté.** Simuler côte à côte un A qui refuse immédiatement et un A avec file, puis le retour au refus immédiat, sur les mêmes droits. Vérifier la révocation dans les deux modes. Les mesures de performance HAProxy restent homogènes.
- **F5 · moyen · adopté.** Vérifier l’ordre lecture, recherche, lecture, la limite commune et le retrait sur les deux sites pendant l’attente d’une recherche.

## Mise en œuvre et vérifications

La [file de lecture](../../admission_gate.go) garde sous verrou le nombre de places actives et les entrées en attente. Quand une place revient, elle est transférée à la première demande encore éligible. Le compteur ne baisse que si la file n’en a plus. Entre le transfert et le réveil, la demande vérifie à nouveau son contexte et son échéance. Si elle doit abandonner, elle passe la place à la suivante. La [route de lecture](../../federated.go) vérifie ensuite le témoin et les droits en utilisant le contexte du client. L’horloge de la file ne sert jamais à dater un accord.

- Les [tests de concurrence](../../admission_gate_test.go) couvrent le retour immédiat d’un lecteur en fin de file, la saturation, l’expiration, les annulations et la course entre abandon et transmission.
- Les [tests des routes](../../admission_gate_routes_test.go) font alterner 80 lectures et recherches en attente. La libération d’une seule place suffit pour les servir à tour de rôle. Les tests de transition partagent les mêmes droits entre gestionnaires avec et sans file. Ils simulent le refus immédiat de l’ancienne version, sans exécuter deux binaires historiques derrière le répartiteur.
- Les [tests TCP](../../admission_gate_http_test.go) ferment une connexion HTTP/1 dont le corps n’a pas été lu et bloquent réellement une écriture. Ces essais bornent l’occupation de la file et du gestionnaire. Ils ne mesurent pas la livraison complète des octets.
- Le [test à horloge contrôlée](../../admission_window_test.go) vérifie les retraits chez A et B, directement puis avec trois secondes d’attente avant le début de l’autorisation. La réponse peut partir une nanoseconde avant cinq secondes. Elle doit être vide à cinq secondes exactement et une nanoseconde après. La demande suivante doit recevoir un 403.

### Rejouer et interpréter les mesures

Suivre le [protocole HAProxy](HAPROXY-F2.md#rejouer-sur-linux-x86-64) pour les 16 pannes et les deux nouveaux essais de 60 s. Utiliser les mêmes 64 lecteurs par réplica initial et une requête à la fois par lecteur. Conserver les échecs après coupure. Les mesures de la [charge de fond](../../admission_proxy_load_test.go) se lisent de la manière suivante.

- Dans `F2_LB_FAIR`, les trois nombres de lectures par lecteur comptent les nouvelles demandes réussies entre le signal et la fin de la fenêtre. `gap_ms` mesure la plus longue période sans une telle réussite, bords de fenêtre compris. `client_timeouts` compte les interruptions sur expiration du contexte de huit secondes du client.
- Dans `F2_LB_QUEUE`, les compteurs sont propres aux A survivants. Ils incluent l’amorçage, les témoins et la fin des demandes. Le processus tué ne restitue aucun compteur. Les délais de file concernent les attentes suivies de l’attribution d’une place. Un départ de client invisible au serveur peut être classé comme expiration. Les 429 côté client peuvent aussi provenir du budget de traitement local.
- Le débit utile comprend les lectures commencées avant le signal et terminées dans la fenêtre. Les percentiles de reprise portent sur les seuls lecteurs ayant terminé au moins une nouvelle lecture. Vérifier également le nombre de lecteurs encore sans reprise, en particulier dans la référence.

## Comparaison des 16 pannes

La campagne initiale a mesuré 14 pannes. Trois préparations ont été interrompues avant le signal dans les deux profils restants et ont été rejouées à l’identique. Les 16 pannes effectives figurent ci-dessous. Le banc local utilise HAProxy 2.8.30 avec deux entrées TCP et des contrôles actifs, deux bases FoundationDB indépendantes sur tmpfs de 4 Gio, des pertes NetEm par sens et un délai ajouté aux consultations applicatives de B. Il conserve 128 ou 256 lecteurs après la coupure. Un passage par profil permet de repérer des écarts, sans isoler la variabilité du réseau et de l’ordonnancement.

| Indicateur sur les fenêtres de 18 s | Refus immédiat | File FIFO |
|---|---:|---:|
| Lecteurs sans reprise | 28 | 0 |
| Pannes avec reprise de tous les lecteurs avant 5 s | 6 / 16 | 8 / 16 |
| Lectures de fond valides | 62 099 | 62 530 |
| HTTP 429 des lecteurs de fond | 104 945 | 21 |
| HTTP 503 des lecteurs de fond | 1 096 | 1 160 |
| Interruptions sans réponse HTTP des lecteurs de fond | 2 548 | 2 912 |
| Retraits chez A avec un 403 avant 5 s | 45 / 48 | 48 / 48 |
| Retraits chez B avec un 403 avant 5 s | 39 / 48 | 45 / 48 |

Le débit par profil varie de −1,26 % à +2,99 %. Le nombre de 503 et d’interruptions augmente. Les interruptions des lecteurs de fond surviennent lors des pannes de A. La détection par HAProxy prend entre 461 et 796 ms. Le banc vérifie que chaque survivant échange des données et que le réplica marqué indisponible ne reçoit plus de nouvelles sessions après détection.

Sur les A survivants, 38 010 attentes ont débouché sur une place, la plus longue après 2 940 ms. Les 21 expirations se concentrent sur la perte d’un A à deux réplicas avec 2 400 ms de délai. Aucun rejet pour file pleine, aucune annulation signalée en file et aucune interruption sur expiration du délai client n’ont été comptés. Le plafond de 80 attentes est vérifié séparément à horloge contrôlée.

### Reprise et répartition des lectures

Les flèches comparent la référence au nouveau serveur. La reprise est mesurée en secondes depuis le signal. La colonne « dernière » donne la dernière reprise avec la file. Les trois nombres de lectures par lecteur donnent le minimum, la médiane et le maximum avec la file. Les deux derniers nombres indiquent combien des trois retraits chez A puis chez B ont reçu un 403 en moins de cinq secondes.

| Répl. | Panne | Délai (ms) | Perte (%) | Reprise p95 (s) | Dernière (s) | Lectures par lecteur | Lectures/s | 403 A / B |
|---:|---|---:|---:|---:|---:|---:|---:|---:|
| 2 | A | 400 | 1 | 4,09 → 1,54 | 1,56 | 20 / 21 / 22 | 149,00 → 152,50 | 3 / 3 |
| 2 | A | 400 | 5 | 3,76 → 1,39 | 3,24 | 18 / 20 / 21 | 143,94 → 145,38 | 3 / 3 |
| 2 | A | 2400 | 1 | 16,55 → 7,61 | 12,38 | 1 / 3 / 4 | 24,00 → 24,22 | 3 / 3 |
| 2 | A | 2400 | 5 | 14,38 → 9,34 | 12,85 | 2 / 3 / 4 | 24,06 → 24,78 | 3 / 2 |
| 2 | B | 400 | 1 | 1,09 → 1,07 | 1,13 | 40 / 42 / 43 | 304,11 → 300,27 | 3 / 3 |
| 2 | B | 400 | 5 | 1,12 → 1,29 | 3,03 | 31 / 40 / 42 | 290,10 → 288,22 | 3 / 3 |
| 2 | B | 2400 | 1 | 4,90 → 5,23 | 7,64 | 4 / 6 / 6 | 48,61 → 48,55 | 3 / 3 |
| 2 | B | 2400 | 5 | 7,60 → 5,67 | 8,10 | 4 / 6 / 7 | 49,00 → 48,39 | 3 / 2 |
| 4 | A | 400 | 1 | 1,73 → 1,23 | 1,27 | 30 / 32 / 33 | 460,83 → 465,15 | 3 / 3 |
| 4 | A | 400 | 5 | 2,11 → 1,12 | 2,38 | 25 / 31 / 33 | 441,55 → 446,65 | 3 / 3 |
| 4 | A | 2400 | 1 | 9,99 → 6,94 | 11,72 | 2 / 4 / 5 | 73,22 → 72,94 | 3 / 3 |
| 4 | A | 2400 | 5 | 10,19 → 6,98 | 11,75 | 2 / 5 / 5 | 73,17 → 73,66 | 3 / 3 |
| 4 | B | 400 | 1 | 1,21 → 1,22 | 1,38 | 38 / 42 / 43 | 597,72 → 601,10 | 3 / 3 |
| 4 | B | 400 | 5 | 1,10 → 1,09 | 1,86 | 33 / 41 / 43 | 575,44 → 585,93 | 3 / 3 |
| 4 | B | 2400 | 1 | 5,12 → 5,13 | 9,25 | 4 / 6 / 7 | 97,17 → 97,83 | 3 / 3 |
| 4 | B | 2400 | 5 | 5,69 → 5,38 | 7,94 | 4 / 6 / 7 | 97,99 → 98,22 | 3 / 2 |

La reprise au 95ᵉ percentile s’améliore sur les huit pannes de A. Avec les pannes de B, certains lecteurs attendent davantage, notamment à deux réplicas, 400 ms et 5 % de pertes. Une file sur A ne corrige pas l’indisponibilité du parrain. L’ordre garantit le tour de chaque demande encore éligible sur un réplica. Il ne garantit pas une nouvelle réussite sous cinq secondes.

### Validité et confirmation des retraits

Pour les retraits chez A puis B, l’âge maximal d’une décision ayant permis un envoi est de **4 951,154 ms et 4 951,047 ms**. Le dernier envoi avec note après retour de la commande de retrait intervient respectivement à 4 265,881 ms et 4 263,552 ms. Les 32 lectures libérées à 4,95 s ont donné la bonne révision. Les 32 libérées à 5,05 s ont rendu un 503 vide. Les 32 suspendues sur le processus ciblé se sont soldées par 16 interruptions et 16 réponses 503 vides.

Le premier 403 arrive au plus tard à 2,134 s pour un retrait chez A et à 9,987 s pour un retrait chez B. Comme pour la référence, on retient le premier 403 des deux séries de sondes, lancées immédiatement et à 5,1 s. Les trois retards au-delà de cinq secondes concernent B à 2 400 ms et 5 % de pertes. La série immédiate a rencontré un 503 dans chacun de ces cas. Les 192 séries ont fini par recevoir un 403. Après retrait des perturbations, les 112 couples survivants ont rendu 672 refus vides et 112 bonnes révisions pour les témoins autorisés.

## Deux pannes supplémentaires sur 60 secondes

Les deux profils les plus saturés de la référence repartent chacun de deux réplicas par site et de 128 lecteurs. À 2 400 ms de délai, un A disparaît. Une préparation à 5 % de pertes a été rejouée après un 503 avant le signal.

| Perte par sens | Reprise p95 (s) | Tous les lecteurs ont repris (s) | Lectures par lecteur avec file | Lectures/s | HTTP 429 |
|---|---:|---:|---:|---:|---:|
| 1 % | 26,18 → 7,66 | > 60 → 14,15 | 10 / 11 / 12 | 25,48 → 25,32 | 42 444 → 10 |
| 5 % | 20,21 → 8,09 | 41,03 → 9,54 | 10 / 12 / 12 | 25,37 → 25,53 | 42 434 → 8 |

Au total, le débit utile correspond à 3 051 bonnes révisions dans chaque campagne de deux minutes. Avec la file, chaque lecteur a reçu au moins dix bonnes révisions sur des demandes commencées après le signal. La plus longue période sans nouvelle réussite atteint 14,15 s à 1 % et 10,73 s à 5 %. Les 18 rejets de surcharge correspondent à des expirations de file. Les lecteurs ont aussi subi 700 interruptions de connexion et 33 réponses 503, contre 160 et 35 dans la référence.

Les douze retraits ont donné un premier 403 en moins de cinq secondes, contre six dans la référence. Le délai maximal atteint 2,149 s pour A et 4,545 s pour B. L’âge maximal des accords encore utilisés atteint respectivement 4 950,649 et 4 950,519 ms. Les quatre lectures libérées à 5,05 s ont été refusées sans contenu.

La file profite surtout aux lecteurs qui perdaient leur tour lors de la panne d’un A. La mesure ne donne pas une borne de disponibilité par lecteur. Même avec un débit stable, les connexions perdues pendant la détection et les délais de B peuvent retarder une lecture ou la confirmation d’un retrait. Garder une marge de capacité et surveiller ces deux délais séparément de la validité des accords.

## Contrôles de régression

Les 18 mesures utilisent le serveur sans instrumentation de détection des courses. Deux scénarios de panne ciblés ont aussi réussi avec `-race`, l’un en bascule pilotée et l’autre avec HAProxy, à deux réplicas, 400 ms et 1 % de pertes. Les onze essais de référence, les deux variantes du contrôle à cinq secondes et les tests TCP ont réussi avec le détecteur de courses.

Le premier passage a signalé un accès non synchronisé au compteur d’attente dans un test et une avance d’horloge qui faisait expirer les appels de statut dans un autre test. Les deux tests ont été corrigés. Les contrôles finaux ont réussi avec `go vet`, les tests Go sans base, dix passages d’intégration FoundationDB avec `-race` et le scénario HTTP et MCP à deux réplicas. Le registre et le stockage sont inchangés. La restauration native n’a pas été rejouée. La pile jetable a été retirée.
