# F2 · Relectures sous saturation

## Résultats du 1er janvier 2027

**Les 126 relectures ont reçu un 403 vide dès la première tentative, toutes en moins de cinq secondes.** La [référence à 64 lectures actives](REFUS-F2.md) en comptait 102 dans ce délai. Les 126 refus immédiats restent également sous cinq secondes. Les essais ont utilisé HAProxy 2.8.30 en mode TCP, deux bases FoundationDB indépendantes sur tmpfs de 4 Gio chacune et 128 ou 256 lecteurs sur une même machine. Le chiffre du profil donne le nombre initial de réplicas par site et la lettre indique le site où un processus est tué. A héberge la note et B parraine le lecteur.

| Délai client | Dans le délai avant → après | Maximum avant → après |
|---|---:|---:|
| Retrait chez A, depuis sa confirmation | 63 → 63 sur 63 | 2,115 → 2,098 s |
| Retrait chez B, depuis sa confirmation | 63 → 63 sur 63 | 4,725 → 4,501 s |
| Relecture après retrait chez A, depuis son départ | 54 → 63 sur 63 | 6,547 → 1,778 s |
| Relecture après retrait chez B, depuis son départ | 48 → 63 sur 63 | 8,950 → 4,213 s |

Sur les 561 tentatives postérieures au retrait, aucune note n’a été transmise. Les 307 interruptions et les deux 503 ont toutes eu lieu pendant la vague immédiate. Les 252 confirmations sont des 403 vides. Dans la seconde vague, 42 demandes ont attendu en file, au plus 1,804 s, et 84 sont passées immédiatement. Les 132 vérifications directes des couples survivants ont confirmé les refus et la lecture témoin autorisée.

La réussite au premier essai décrit cette campagne. Pour la vérifier, les 126 groupes distincts de la vague `wave_ms=5100` doivent chacun contenir une seule ligne `F2_LB_ATTEMPT` avec `attempt=1` et `http=403`. Le critère de réussite du banc reste la réception d’un 403 vide avant cinq secondes, toutes tentatives et attentes comprises.

**Lectures déjà en cours.** Sur 126 témoins, 42 ont commencé à transmettre une note avec une décision vieille de 4,951 s au maximum, jusqu’à 4,256 s après le retrait. Les 42 témoins libérés à 5,05 s ont tous reçu un 503 vide. Les autres ont connu 22 interruptions et 20 réponses 503. Aucune émission n’a commencé sur une décision âgée de cinq secondes ou plus. Cette limite reste indépendante du temps d’arrivée d’un 403 chez le client. Les résultats client concernent les scénarios mesurés. Un parrain silencieux ou un lien coupé peut toujours empêcher la confirmation.

### Débit utile et coût de la concurrence

La matrice principale atteint **252,48 lectures/s contre 219,04**. Aucun des 16 débits observés n’a reculé. Les gains sont surtout visibles après la perte d’un A. Les petits écarts sur les pannes de B restent difficiles à distinguer de la variabilité des pertes. Les cinq essais 2A à 2 400 ms comprennent deux profils de la matrice, une répétition et deux essais longs. Ils passent de 4 405 lectures en 174,018 s à 6 626 en 174,025 s.

| Groupe | Lectures/s | Écart | Tentatives/s | 429 | 503 | Interruptions |
|---|---:|---:|---:|---:|---:|---:|
| Matrice (16) | 219,04 → 252,48 | +15,27 % | 230,74 → 263,70 | 20 → 0 | 166 → 229 | 3183 → 3001 |
| 2A · 2 400 ms (5) | 25,31 → 38,07 | +50,41 % | 36,50 → 48,27 | 46 → 0 | 3 → 8 | 1898 → 1766 |
| Ensemble (21) | 149,96 → 174,69 | +16,49 % | 159,92 → 183,99 | 46 → 0 | 186 → 257 | 4372 → 4043 |

- **Saturation effective.** Dans les cinq essais 2A à 2 400 ms, le survivant avait ses 96 places actives occupées et des demandes en file sur 17 136 des 17 381 échantillons, soit 98,59 %. Le pic observé est de 138 demandes, dont 42 en attente. Sur les 21 pannes, les compteurs cumulés chez les A survivants indiquent 14 787 admissions après attente et aucune expiration ni file pleine.
- **Pression chez B.** Les 50 observations de réplicas survivants totalisent 81 975 appels de statut, avec un pic de 31 gestionnaires simultanés sur un B et aucun 429. Les 503 de fond ont augmenté de 186 à 257 sur les 21 essais. Les quatre profils où un B tombe à 400 ms cumulent 210 de ces 503 contre 139 auparavant. Les interruptions de transport reculent de 4 372 à 4 043. Les deux campagnes ne reproduisent pas les mêmes pertes de paquets.
- **Connexions.** Les A survivants conservent jusqu’à 64 connexions inactives par parrain. Entre les relevés avant panne et en fin de fenêtre, la part des consultations réutilisant une connexion passe de 99,29 à 97,70 % sur les 21 pannes. Sur les cinq essais saturés elle passe de 99,83 à 85,90 %, avec 974 nouvelles connexions contre 8. Dimensionner les descripteurs et le coût d’établissement des connexions en conséquence.
- **Reprise.** HAProxy a détecté les pannes entre 446 et 713 ms. Les 3 840 lecteurs cumulés ont tous réussi une nouvelle lecture avant la clôture, le dernier en 8,641 s au pire contre 9,416 s précédemment. Aucun délai client de huit secondes sur une tentative de fond n’a expiré dans la fenêtre. La reprise des lectures autorisées et le délai des refus mesurent deux effets différents.

### Témoins contemporains

Deux essais de 18 s avec l’ancien réglage encadrent la campagne. Sur le même profil 2A à 2 400 ms et 5 % de pertes, les six relectures des droits retirés par B dépassaient cinq secondes avec l’ancien réglage, contre aucune sur les deux passages correspondants du nouveau. Les six retraits chez A passent dans les deux cas. Le débit pondéré passe de 24,61 à 37,10 lectures/s, les nouveaux départs de 43,99 à 56,19 par seconde. Ces deux témoins sont exclus des 21 pannes et des comparaisons historiques.

| Ordre | Actives et en file | Lectures/s | Relecture A la plus lente | Relecture B la plus lente | 429 de fond |
|---|---|---:|---:|---:|---:|
| Témoin avant | 64 et 80 | 24,55 | 3,038 s | 5,441 s | 6 |
| Essai 3 | 96 et 48 | 37,16 | 1,748 s | 4,144 s | 0 |
| Essai 17 | 96 et 48 | 37,05 | 1,753 s | 4,155 s | 0 |
| Témoin après | 64 et 80 | 24,66 | 2,762 s | 5,326 s | 7 |

### Détail des mesures

Les temps de retrait, de relecture et de reprise sont les maxima en secondes. Les essais 1 à 16 constituent la matrice, 17 à 19 les répétitions à forte dégradation, 20 et 21 les fenêtres longues. Les RTT indiquent le délai aller-retour ajouté. Sur 22 préparations, une a été interrompue avant signal pour un 503 lors de la mise en place d’un témoin de l’essai 18. Toutes les pannes effectives figurent dans le tableau.

| N° | Profil | RTT ms | Pertes % | Préparation | Retrait A | Retrait B | Relecture A | Relecture B | Lectures/s | Dernière reprise |
|---:|:---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 4B | 2400 | 5 | 1 | 0,008 | 3,093 | 0,013 | 2,417 | 99,92 | 5,957 |
| 2 | 2B | 2400 | 5 | 1 | 0,006 | 2,618 | 0,008 | 2,409 | 50,04 | 5,852 |
| 3 | 2A | 2400 | 5 | 1 | 0,478 | 2,885 | 1,748 | 4,144 | 37,16 | 5,761 |
| 4 | 2A | 400 | 1 | 1 | 0,530 | 1,132 | 0,118 | 0,523 | 225,80 | 1,207 |
| 5 | 2A | 400 | 5 | 1 | 0,477 | 0,882 | 0,110 | 0,722 | 217,13 | 1,521 |
| 6 | 2A | 2400 | 1 | 1 | 0,478 | 2,886 | 1,778 | 4,181 | 36,88 | 6,900 |
| 7 | 2B | 400 | 1 | 1 | 0,006 | 0,409 | 0,012 | 0,415 | 309,85 | 1,002 |
| 8 | 2B | 400 | 5 | 1 | 0,006 | 0,688 | 0,006 | 0,409 | 295,35 | 1,262 |
| 9 | 2B | 2400 | 1 | 1 | 0,006 | 2,414 | 0,009 | 2,411 | 49,88 | 5,703 |
| 10 | 4A | 400 | 1 | 1 | 0,542 | 0,944 | 0,003 | 0,406 | 612,95 | 1,203 |
| 11 | 4A | 400 | 5 | 1 | 0,078 | 0,479 | 0,006 | 0,412 | 586,96 | 1,871 |
| 12 | 4A | 2400 | 1 | 1 | 0,621 | 3,023 | 0,005 | 2,408 | 101,92 | 4,779 |
| 13 | 4A | 2400 | 5 | 1 | 0,475 | 3,076 | 0,009 | 2,408 | 100,46 | 5,753 |
| 14 | 4B | 400 | 1 | 1 | 0,002 | 0,406 | 0,003 | 0,405 | 619,46 | 1,135 |
| 15 | 4B | 400 | 5 | 1 | 0,003 | 0,404 | 0,004 | 0,405 | 596,02 | 1,236 |
| 16 | 4B | 2400 | 1 | 1 | 0,006 | 2,412 | 0,008 | 2,410 | 100,08 | 8,213 |
| 17 | 2A | 2400 | 5 | 1 | 2,095 | 4,495 | 1,753 | 4,155 | 37,05 | 6,981 |
| 18 | 2B | 2400 | 5 | 2 | 0,005 | 2,422 | 0,006 | 2,619 | 49,38 | 8,641 |
| 19 | 4B | 2400 | 5 | 1 | 0,006 | 2,414 | 0,007 | 2,616 | 100,38 | 5,431 |
| 20 | 2A | 2400 | 1 | 1 | 2,098 | 4,501 | 1,767 | 4,171 | 38,74 | 6,890 |
| 21 | 2A | 2400 | 5 | 1 | 0,474 | 2,881 | 1,760 | 4,213 | 38,35 | 6,894 |

Les flèches vont de la référence au candidat. Le débit inclut les lectures valides
terminées après la panne, même si elles avaient commencé avant. Les tentatives/s
comptent les nouveaux départs après la panne, y compris les demandes encore en cours
à la clôture. Les erreurs sont des totaux. Les deux phases partagent la même durée.

| Profil · RTT · pertes | Lectures/s | Écart | Tentatives/s | 429 | 503 | Interruptions |
|---|---:|---:|---:|---:|---:|---:|
| 4B · 2400 ms · 5 % | 98,76 → 99,92 | +1,17 % | 99,65 → 100,42 | 0 → 0 | 16 → 9 | 0 → 0 |
| 2B · 2400 ms · 5 % | 49,71 → 50,04 | +0,66 % | 49,93 → 50,32 | 0 → 0 | 4 → 5 | 0 → 0 |
| 2A · 2400 ms · 5 % | 24,66 → 37,16 | +50,69 % | 44,82 → 57,32 | 10 → 0 | 0 → 0 | 353 → 363 |
| 2A · 400 ms · 1 % | 153,14 → 225,80 | +47,44 % | 173,42 → 245,13 | 0 → 0 | 0 → 0 | 365 → 348 |
| 2A · 400 ms · 5 % | 146,92 → 217,13 | +47,79 % | 166,80 → 236,90 | 0 → 0 | 0 → 0 | 358 → 356 |
| 2A · 2400 ms · 1 % | 24,50 → 36,88 | +50,56 % | 44,83 → 56,94 | 10 → 0 | 0 → 0 | 356 → 361 |
| 2B · 400 ms · 1 % | 305,89 → 309,85 | +1,29 % | 308,95 → 313,46 | 0 → 0 | 55 → 64 | 0 → 0 |
| 2B · 400 ms · 5 % | 293,37 → 295,35 | +0,68 % | 295,59 → 298,63 | 0 → 0 | 40 → 59 | 0 → 0 |
| 2B · 2400 ms · 1 % | 49,10 → 49,88 | +1,58 % | 49,21 → 49,94 | 0 → 0 | 2 → 1 | 0 → 0 |
| 4A · 400 ms · 1 % | 460,68 → 612,94 | +33,05 % | 482,95 → 639,72 | 0 → 0 | 0 → 0 | 401 → 482 |
| 4A · 400 ms · 5 % | 440,03 → 586,96 | +33,39 % | 470,19 → 605,85 | 0 → 0 | 0 → 1 | 543 → 339 |
| 4A · 2400 ms · 1 % | 83,15 → 101,92 | +22,58 % | 107,53 → 126,20 | 0 → 0 | 0 → 0 | 439 → 437 |
| 4A · 2400 ms · 5 % | 74,71 → 100,46 | +34,47 % | 95,42 → 118,05 | 0 → 0 | 5 → 2 | 368 → 315 |
| 4B · 400 ms · 1 % | 611,13 → 619,45 | +1,36 % | 612,91 → 623,12 | 0 → 0 | 32 → 66 | 0 → 0 |
| 4B · 400 ms · 5 % | 590,01 → 596,02 | +1,02 % | 590,67 → 597,19 | 0 → 0 | 12 → 21 | 0 → 0 |
| 4B · 2400 ms · 1 % | 98,76 → 100,08 | +1,34 % | 98,76 → 100,14 | 0 → 0 | 0 → 1 | 0 → 0 |

## Plan avant implémentation

L’[essai de référence](REFUS-F2.md) a confirmé les 126 retraits avant cinq secondes. Dans la vague à 5,1 s, 24 relectures ont dépassé cinq secondes depuis leur propre départ, neuf chez A et quinze chez B. Tous les cas concernent la perte de A à deux réplicas et un délai intersite de 2 400 ms. Seize ont d’abord obtenu un 429, huit un 403 tardif. Avec 128 lecteurs après perte d’un A et six relectures, le dernier arrivé peut attendre derrière 69 autres demandes pour 64 places. Il peut ainsi manquer une vague entière de libérations avant même de consulter B.

1. Garder la borne totale de 144 demandes par gestionnaire de lecture chez A, en passant de 64 actives et 80 en file à 96 actives et 48 en file. Les 128 lecteurs, quatre témoins retenus et six sondes peuvent occuper 138 places sur le A survivant, dont 42 en attente. À la relecture, les quatre témoins sont normalement terminés. Cette répartition augmente de moitié le nombre maximal de consultations en vol et d’écritures potentiellement bloquées chez A. Elle déplace de l’attente vers le travail réseau. Vérifier ce coût et la pression sur B. La non-régression de débit s’évalue à population concurrente identique. Ce changement ne promet pas cinq secondes sous charge arbitraire.
2. Séparer explicitement les plafonds. Garder 64 requêtes de statut chez B avec refus immédiat au-delà, 64 connexions inactives par parrain, 16 transactions locales dont 12 initiales, 250 ms d’attente locale. Ne pas lier la charge du pilote au plafond de A. Ne pas modifier les 3,5 s de file, les délais de 3, 4 et 5 secondes, les validations, les transactions, le protocole, le client, le routage ou les réglages HTTPS. Une file FIFO pour lectures et recherches, aucune priorité fondée sur le contenu ou un en-tête, aucun cache de refus, aucune anticipation de l’appel de statut.
3. Préserver les tests de file, ordre, expiration, abandon, annulation lors du transfert, client lent, routage mixte et retour arrière. Vérifier explicitement les deux plafonds indépendants, 144 demandes admises ou en attente puis rejet de la 145e. Tester B muet à pleine charge, la libération exacte et la récupération. Ajouter une régression déterministe avec des demandes réellement en attente, retrait local et distant, lecture et recherche, consultation de 2,4 s, et vérification de l’absence de contenu ou de reçu. Distinguer une borne de sécurité d’une mesure client.
4. Le banc doit échouer à partir de cinq secondes pour chaque vague. Pour la première, chronométrer depuis la confirmation du retrait. Pour la seconde, conserver les dates relatives à la confirmation et chronométrer aussi depuis le départ réel de la première tentative de cette vague. Inclure toutes les attentes, interruptions et nouvelles tentatives, sans réinitialiser le délai. Conserver la planification à 5,1 s et la clôture actuelle, vérifier les vagues manquantes et l’envoi à la frontière. Continuer les mesures et la vérification des survivants même sur un échec de délai.
5. Rejouer les 21 pannes HAProxy à l’identique, 128 ou 256 lecteurs, six retraits, deux vagues, 16 profils de 18 s, trois répétitions dégradées et deux fenêtres longues. Compter les préparations interrompues séparément. Ne jamais écarter ou remplacer une panne effective. Exiger tous les 403 vides avant cinq secondes dans les deux vagues, aucune note après retrait, aucune décision périmée, reprise de tous les lecteurs, refus directs sur tous les couples survivants. Montrer que le cas à deux A reste saturé après la perte, avec une file utilisée réellement, mesurer les refus de file, la pression sur B et les coûts. En cas d’échec, isoler la cause, conserver la campagne et corriger sans déplacer les seuils.
6. Comparer les lectures valides divisées par le temps effectif sur la matrice principale et sur les cinq essais à deux A, 2 400 ms et perte de A, aux [mesures précédentes](REFUS-F2.md). Ne pas tolérer de recul global sur ces deux ensembles. Présenter également les écarts par profil, le débit, les 429 et 503, les interruptions, la reprise et la réutilisation des connexions afin qu’un gain en saturation ne masque pas un recul ailleurs. Signaler la variance réseau et les écarts sans les attribuer automatiquement au code. Compléter par les contrôles HAProxy avec délai imposé et avec détection des courses, les onze scénarios de référence, go vet, l’intégration FoundationDB et les réplicas HTTP et MCP. Documenter les budgets, le déploiement progressif et le retour arrière, sans publier ni déployer.

## Revue adversariale du plan par Sol

Revue gpt-6-sol, effort xhigh. Deux constats élevés et quatre moyens ont été vérifiés avant implémentation.

| Constat | Gravité | Décision |
|---|---|---|
| F1. Pression sur les 64 places chez B | Élevée | Adopté. Compter les appels, le pic de gestionnaires et les 429 par B survivant. Un 429 de B dans la fenêtre instrumentée fait échouer le contrôle. Les 64 connexions inactives ne limitent pas les appels actifs. |
| F2. Charge en boucle fermée | Élevée | Adopté. Fixer la population, pas le débit d’arrivée. Mesurer aussi les nouvelles tentatives par seconde et préserver les temporisations du lecteur. |
| F3. Campagnes aléatoires | Moyenne | Ajusté. Ajouter deux témoins contemporains de l’ancien réglage sur le profil saturé à 5 %, avant et après les deux passages candidats. Conserver les comparaisons historiques par profil sans prétendre reproduire les mêmes pertes. |
| F4. Quatre témoins déjà en cours | Moyenne | Adopté. Dimensionner pour 138 occupants possibles au premier retrait avec deux A et observer le pic après panne. |
| F5. Preuve de saturation | Moyenne | Adopté. Échantillonner pendant la fenêtre après panne les places actives et la profondeur de file, compter les admissions. Conserver les agrégats historiques séparément. |
| F6. Compatibilité des versions | Moyenne | Ajusté. La simulation vérifie plusieurs répartitions dans un processus. Elle ne démontre pas une flotte de binaires mixtes. Exiger une vérification par réplica lors du déploiement progressif. |

## Mise en œuvre

Le [contrôle d’admission](../../admission_gate.go) utilise deux constructeurs. Le [serveur](../../federated.go) alloue 96 places actives et 48 en file sur la route de lecture de A, 64 places sans file sur la route de statut de B. Le [transport](../../peers.go) conserve son propre réglage de 64 connexions inactives par parrain. Aucun délai, format de donnée, contrat client ou contrôle des droits ne change. Une seule file chez A sert les lectures et recherches dans leur ordre d’arrivée. La 145e demande et celle dont l’attente expire reçoivent un 429 vide.

Le [test déterministe](../../admission_reread_test.go) reproduit l’attente en simulant les 128 lecteurs de fond. Les premiers libèrent leurs places après 600 ms. Chaque lecteur en file les occupe ensuite 2,4 s. Les six relectures alternent lecture et recherche sur les vraies routes, avec une nouvelle décision de chaque site concerné. Dans l’ancien réglage, les 64 lecteurs en attente prennent toute la première vague de places libérées. Leurs successeurs attendent donc encore 2,4 s. Avec 96 places actives, les 32 lecteurs en file et les six sondes passent dès la première vague.

| Retrait | 64 actives et 80 en file | 96 actives et 48 en file |
|---|---:|---:|
| A, décision locale | 3,0 s | 0,6 s |
| B, consultation distante comprise | 5,4 s | 3,0 s |

Ces valeurs dépendent de la distribution des départs. Le [test du parrain silencieux](../../admission_slow_test.go) donne un contre-exemple à une promesse de disponibilité absolue. Les 48 demandes en attente expirent après 3,5 s et les 96 consultations finissent en 503 après quatre secondes. Aucun reçu de lecture n’est créé. Le [test de capacité](../../admission_limits_test.go) sature séparément la vraie route de B. La 65e demande de statut reçoit immédiatement un 429. Les places sont réutilisables après libération.

Le [test de transition](../../admission_gate_routes_test.go) compare dans un processus les comportements sans file, avec la file précédente et avec le nouveau réglage. Après retrait, le retour arrière conserve les refus. En exploitation, [contrôler chaque réplica](OPERATIONS.md#dimensionner-et-mettre-à-jour-les-réplicas) et prévoir jusqu’à 32 consultations ou réponses lentes simultanées de plus par A.

## Protocole reproductible

1. Préparer les deux bases jetables et HAProxy selon la [procédure Linux](HAPROXY-F2.md#rejouer-sur-linux-x86-64). Garder `TEST_F2_STATUS_IDLE=service`. Lancer chaque profil séparément comme dans la [campagne précédente](REFUS-F2.md#rejouer-la-campagne), avec les mêmes 64 lecteurs par réplica initial. Par exemple, `-run "^TestF2Proxy$/^R2$/^KillA$/^RTT2400$/^Loss5$"` sélectionne le profil 2A à 2 400 ms et 5 % de pertes. Utiliser `-e TEST_F2_LONG=yes` uniquement pour les deux fenêtres de 60 s. Une préparation interrompue avant le signal peut être relancée. Conserver toutes les pannes après signal.
2. Chaque lecteur lance une nouvelle requête à la fin de la précédente, avec une pause de 60 à 120 ms en cas d’échec. La population reste fixe. Un lecteur qui reçoit des réponses plus tôt peut donc faire davantage de tentatives. Additionner les lectures de fond valides des phases `cross` et `after` et diviser par la durée commune après signal. Compter les tentatives de la seule phase `after` pour mesurer les nouveaux départs. Exclure les sondes du débit et arrêter le compteur avant le drainage.
3. Vérifier les douze lignes `F2_LB_DENY` par panne, trois retraits par site et deux vagues par retrait. Le [banc](../../admission_proxy_test.go) exige à chaque fois un 403 vide strictement avant cinq secondes. Pour la première vague, la durée court depuis la confirmation du retrait. Pour la seconde, lancée à 5,1 s, elle court depuis sa première tentative réelle. Les interruptions, temporisations et nouvelles tentatives restent incluses. Dans les deux cas, `confirmed_ms` est relatif au retrait et `elapsed_ms` donne la durée contrôlée. Les [traces par tentative](../../admission_proxy_attempt_test.go) permettent de recalculer la seconde durée à partir du premier `start_ms` et du dernier `end_ms`.
4. Contrôler à part les lectures déjà en cours. La limite de validité de cinq secondes porte sur l’âge de la décision à l’envoi de la réponse par A. Une demande admise avant le retrait peut encore transmettre sa note si cette décision est assez récente. Un échec ou un 503 ne confirme jamais un retrait.
5. Le [banc de charge](../../admission_proxy_load_test.go) échantillonne chaque A survivant toutes les 10 ms entre la sortie du processus et la fin de la fenêtre. Un échantillon saturé a 96 demandes actives et au moins une en attente. Les pics échantillonnés peuvent manquer des pointes brèves. Les admissions et les appels de statut de cette période incluent les sondes. Le pic sur B compte les gestionnaires simultanés dès leur arrivée avant contrôle d’admission. Tout 429 de B sur ces appels fait échouer le contrôle, y compris si la réponse intervient après la fenêtre. Les compteurs de file cumulés incluent aussi la préparation et le drainage.
6. Rejouer le contrôle de délai imposé avec `-race -run "^TestF2ProxyBudget$"` sur les mêmes bases. Vérifier une approbation et un refus retardés sur la même connexion. Pour les deux essais témoins, encadrer la campagne avec la copie figée de la version précédente, dans le profil 2A à 2 400 ms et 5 % de pertes pendant 18 s. Recalculer les durées des relectures à partir des tentatives, le champ historique `within5` employant l’heure du retrait.

## Contrôles complémentaires

- La campagne de performance s’est déroulée sans détecteur de courses. Le contrôle avec `-race` a rejoué la bascule pilotée et la panne via HAProxy à deux réplicas, avec perte de A, 400 ms de délai et 1 % de pertes. Les onze scénarios de référence ont tous confirmé le retrait par un 403 à la demande suivante. Les tests de limite à la nanoseconde, la simulation des relectures et le cas du parrain silencieux ont réussi.
- Sur la campagne, une consultation de statut a rendu un refus explicite en 3,085 s. Dans le [contrôle à délai imposé](../../admission_proxy_budget_test.go) de 3,17 s, sur la même connexion, le lecteur a obtenu le 403 vide après 3,236 s et un 503 vide après 3,179 s pour une réponse positive devenue trop tardive. Aucun reçu de lecture n’a été créé.
- `go vet -tags federation ./...` et la suite Go sans base avec `-tags federation -race` ont réussi.
- Dix passages avec FoundationDB sur tmpfs et détection de courses ont réussi, y compris le retrait pendant une lecture fédérée, la migration et le retrait pendant une écriture. Le scénario à deux réplicas HTTP et MCP a réussi. Le registre et le stockage ne changent pas, la restauration native n’a pas été rejouée. Les conteneurs jetables et leur réseau ont été retirés.
