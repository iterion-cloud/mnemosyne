# Équité des lectures sous double saturation F2

## Effet de la file à 216 lecteurs et 128 clients directs

**Aucun 429 sur les 68 075 tentatives de lecture avec le candidat.** Le témoin en a renvoyé 8 245 sur 74 960 tentatives. Chaque version a été mesurée quatre fois pendant 30 s, dans les deux ordres sur les mêmes VM. Le taux médian de 429 passe de 8,77 % à 0 %. Les échecs passent de 96,56 à 0,47 pour 1 000 lectures valides en médiane. Le débit médian des lectures recule de 0,98 % et celui des statuts directs de 0,09 %. Ces deux variations restent dans la tolérance fixée avant les mesures. Le débit des lectures augmente dans deux paires et diminue dans deux.

**L’amélioration de la répartition des succès reste modeste.** L’indice de Jain progresse dans trois paires sur quatre. Les deux versions servent les 216 lecteurs à chaque passage. La borne supérieure de la plus longue interruption individuelle sur les quatre fenêtres du candidat atteint 1,899 s, contre 2,098 s pour le témoin. La médiane de ces bornes passe de 1,85 s à 1,70 s. La médiane du pire p99 par seconde des succès augmente de 969 à 1 008 ms.

Les 503 passent de 0,032 % à 0,047 % en médiane. Les clients directs de B voient aussi une légère hausse du taux médian de 429. Les totaux racontent une autre partie de l’histoire. Le premier passage du témoin concentre 248 de ses 260 réponses 503, contre 40 réponses 503 sur l’ensemble des quatre passages du candidat. L’attente CPU des vCPU de A a atteint 5,16 % lors de ce premier passage. Aucune paire ne dépasse les dix points d’écart déclenchant une répétition. Les mesures de la première paire se sont superposées aux tests locaux. La machine était bien moins chargée que pendant le pilote précédent. Les valeurs absolues des deux campagnes ne sont pas directement comparables.

Les contrôles à 128 et 256 lecteurs ne comportent qu’une paire de 15 s par effectif. À 128, les deux versions ont évité les 429 de lecture. À 256, le taux passe de 31,72 % à zéro. Le frontal de A a observé en moyenne 178 demandes en vol avec la nouvelle file à 256 lecteurs. Le réseau et les réponses en cours ont étalé les arrivées. Le débit des statuts directs recule de plus de 10 % dans ces deux contrôles courts. Ces mesures n’établissent pas une capacité durable à 256 lecteurs.

| Médiane des quatre passages par version | 48 en attente | 128 en attente |
|---|---:|---:|
| Lectures HTTP 429 en % | 8,772 | 0,000 |
| 429 par seconde | 55,00 | 0,00 |
| Lectures HTTP 503 en % | 0,032 | 0,047 |
| 503 par seconde | 0,20 | 0,27 |
| 503 pour 1 000 lectures valides | 0,35 | 0,47 |
| Tous échecs pour 1 000 lectures valides | 96,56 | 0,47 |
| Lectures valides par seconde | 571,55 | 565,97 |
| Indice de Jain des lecteurs | 0,998889 | 0,999116 |
| Borne maximale sans lecture réussie en ms | 1 850 | 1 700 |
| Plus grand p99 par seconde des succès en ms | 969 | 1 008 |
| Statuts directs valides par seconde | 4 284,6 | 4 280,5 |
| Statuts directs HTTP 429 en % | 0,012 | 0,039 |
| Indice de Jain des clients directs | 0,999999 | 0,999998 |
| Consultations intersites reçues par B avec réponse 429 en % | 0,036 | 0,049 |
| Mémoire résidente de A en fin de passage en Mio | 71,1 | 73,8 |

### Détail des passages

Chaque ligne suit l’ordre d’exécution. Les bornes d’interruption sont arrondies à la milliseconde. L’attente CPU représente la part du temps d’attente dans l’ordonnanceur de l’hôte parmi le temps d’exécution et d’attente cumulé des trois vCPU de chaque invité.

| Paire | Lecteurs | File A | 429 en % | 503 en % | Lectures/s | Jain | Interruption max. en ms | Exclus | Statuts/s | Attente CPU A / B en % |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 216 | 48 | 20,40 | 1,33 | 486,5 | 0,998632 | 2098 | 0 | 2 959,2 | 5,2 / 2,2 |
| 1 | 216 | 128 | 0,00 | 0,14 | 555,9 | 0,999126 | 1801 | 0 | 3 999,3 | 0,1 / 0,0 |
| 2 | 216 | 128 | 0,00 | 0,09 | 564,2 | 0,999051 | 1899 | 0 | 4 304,2 | 0,3 / 0,1 |
| 2 | 216 | 48 | 9,13 | 0,06 | 572,9 | 0,998787 | 1600 | 0 | 4 449,4 | 0,1 / 0,0 |
| 3 | 128 | 48 | 0,00 | 0,00 | 433,1 | 0,997706 | 1700 | 0 | 4 953,1 | 0,1 / 0,0 |
| 3 | 128 | 128 | 0,00 | 0,02 | 420,9 | 0,997041 | 3300 | 0 | 4 238,5 | 0,4 / 0,1 |
| 4 | 216 | 128 | 0,00 | 0,00 | 567,7 | 0,999111 | 1600 | 0 | 4 256,8 | 0,1 / 0,1 |
| 4 | 216 | 48 | 6,09 | 0,00 | 581,7 | 0,999141 | 1800 | 0 | 4 569,8 | 0,1 / 0,0 |
| 5 | 216 | 48 | 8,42 | 0,00 | 570,2 | 0,998991 | 1900 | 0 | 4 119,7 | 0,1 / 0,1 |
| 5 | 216 | 128 | 0,00 | 0,00 | 578,1 | 0,999120 | 1499 | 0 | 4 553,4 | 0,1 / 0,0 |
| 6 | 256 | 128 | 0,00 | 0,00 | 580,5 | 0,998365 | 1501 | 0 | 4 545,2 | 0,0 / 0,0 |
| 6 | 256 | 48 | 31,72 | 0,00 | 591,4 | 0,995743 | 2200 | 0 | 5 194,6 | 0,1 / 0,0 |

## Pilote Matrix sur deux sites

**Le lecteur a détecté la correction à la reprise. Les 22 sondes de révocation ont reçu un 403 vide.** Les deux premières lectures lancées après confirmation administrative ont abouti en moins de cinq secondes depuis la commande, tout comme les deux lectures déjà en cours.

| Retrait | Confirmation de la commande | 403 en vol | Premier 403 sur une nouvelle requête | Sondes |
|---|---:|---:|---:|---:|
| B, parrain | 35,757 ms | 189,335 ms | 1 575,096 ms | 9 sur 9 |
| A, origine | 23,398 ms | 185,118 ms | 468,104 ms | 13 sur 13 |

Les délais partent d’une horloge monotone au lancement de la commande, sans remise à zéro après confirmation. Chaque retrait concerne un accord distinct, vérifié par une lecture autorisée juste avant la commande. Le frontal de B a suspendu le contrôle de statut avant de le transmettre au serveur, puis l’a libéré après confirmation. Lors du retrait par B, B a répondu 403. Lors du retrait par A, B a répondu 200, puis A a bloqué la lecture à la dernière vérification. La dernière sonde de chaque série a démarré plus de 5,1 s après confirmation. Aucun 429 ni 503 n’a été compté comme refus confirmé.

Les deux agents Codex ont utilisé un salon Synapse privé réservé à leurs comptes de test, non fédéré et sans chiffrement de bout en bout, sur un réseau Docker interne. Chaque site possédait son propre serveur Mnémosyne et sa propre base. A a écrit par MCP puis envoyé uniquement la référence. B a contrôlé la révision, distingué son homonyme local par recherche et conservé un reçu après relecture. Le contrôle et la lecture ont tous deux renvoyé `same_id`. A a ensuite corrigé la note avec la révision d’origine comme base, sans nouvelle annonce. À la reprise, B a obtenu `different_id` au contrôle puis à la lecture, suspendu l’ancienne décision et revalidé la révision courante. L’audit a confirmé un seul événement Matrix, deux révisions liées sur A et une seule sur B. Les deux étapes ont réussi sans nouvelle tentative.

Après drainage et retrait des perturbations réseau, les deux accords sont restés refusés au contrôle, à la lecture et à la recherche. Les deux sites ont ensuite fermé les admissions restantes.

### Charge maintenue pendant le pilote

| Mesure sur 315,242 s | 216 lecteurs | 128 clients de statut |
|---|---:|---:|
| Tentatives | 182 907 | 1 500 674 |
| Succès validés | 182 752 | 1 500 039 |
| Succès par seconde | 579,8 | 4 759,0 |
| HTTP 429 | 0 (0,000 %) | 635 (0,042 %) |
| HTTP 503 | 155 (0,085 %) | 0 (0,000 %) |
| Indice de Jain | 0,999921 | 1,000000 |
| Clients sans succès | 0 | 0 |
| Borne maximale sans succès en ms | 1 900 | 400 |
| Maximum des p99 par seconde en ms | 1 115 | 227 |
| Erreurs de transport et réponses invalides | 0 | 0 |

Chaque lecteur a obtenu entre 819 et 868 succès. Le générateur a observé un maximum de 1,791 s sans succès de lecture. La borne prudente de 1,900 s inclut les extrémités de la mesure. Chaque client direct a obtenu entre 11 705 et 11 731 succès. Son indice collectif est arrondi à six décimales.

Sur les 314 secondes complètes observées au frontal de B, 146 consultations de statut issues de A ont reçu un 429. Les 635 refus de statut du tableau concernent uniquement les clients directs. Les deux décomptes sont indépendants.

Le RTT moyen mesuré avec NetEm avant la charge était de 121,091 ms. Les pertes observées sous charge étaient de 1,96 % depuis A et 2,01 % depuis B. Sur 15 762 échantillons communs de 20 ms, 15 761 dépassaient simultanément les deux seuils de concurrence aux frontaux (99,99 %). Ces observations portent sur une paire de VM et deux retraits. Elles ne garantissent pas la réception d’un 403 en cinq secondes sous toute charge ou panne.

## Ce qui a changé

Le [contrôle d’admission](../../admission_gate.go) de A laisse les requêtes en attente avant lecture du corps et avant décision. La file comporte 128 places au lieu de 48. Les 96 gestionnaires, les 3,5 s d’attente maximale, le budget de travail local et les contrôles d’autorisation sont inchangés. La route de statut de B conserve 64 places actives et 112 attentes. Le [guide d’exploitation](OPERATIONS.md) précise les ressources à prévoir et le retour arrière.

### Vérifications à arrivées fixes

Les [tests de vagues](../../admission_burst_test.go) reproduisent trois arrivées identiques à cinq secondes d’intervalle, avec les mêmes lecteurs en tête à chaque fois. Le traitement est simulé en temps virtuel. Une admission ici signifie l’obtention d’un gestionnaire. Les réponses aux lectures réelles sont mesurées séparément.

| Lecteurs sur un réplica | Durée simulée | Admis avec 48 attentes | Admis avec 128 attentes | Expirations avec 128 | Refus immédiats avec 128 |
|---|---:|---:|---:|---:|---:|
| 216 | 10 ms | 144 | 216 | 0 | 0 |
| 216 | 2,4 s | 144 | 192 | 24 | 0 |
| 256 | 10 ms | 144 | 224 | 0 | 32 |
| 256 | 2,4 s | 144 | 192 | 32 | 32 |

Le test couvre aussi les répartitions 75/25 et 25/75 entre deux files de tailles différentes et le report de toute la vague vers chaque version. Les comptes individuels montrent que les mêmes lecteurs peuvent être exclus à chaque vague au-delà de la capacité disponible. Aucun équilibrage entre origines ne s’ajoute à la FIFO.

Le [test de relecture](../../admission_reread_test.go) fait patienter six lectures et recherches derrière 216 demandes, puis retire l’accord. Avec 600 ms de travail restant sur les 96 premières et un aller-retour de 1,8 s, les 403 arrivent à 2,4 s pour un retrait local et à 4,2 s pour un retrait distant. Avec 2,4 s d’aller-retour, les refus arrivent à 3 s et **5,4 s**. Aucun contenu ni reçu de lecture dans les deux cas. Un B silencieux provoque [128 expirations en file à 3,5 s et 96 indisponibilités à 4 s](../../admission_slow_test.go). Les [tests de décision](../../admission_limits_test.go) vérifient que l’autorisation est encore utilisable une nanoseconde avant la limite et refusée à cinq secondes.

### Conditions et calculs

Chaque invité KVM dispose de trois vCPU, de 3 Gio et de sa propre base FoundationDB sur tmpfs. Les deux invités partagent une machine physique. La charge part de B. Les lectures traversent le lien vers A, qui consulte B à chaque demande admise. Les 128 clients de statut passent par le frontal HTTPS de B en boucle locale avec un accord distinct. Chaque client exécute une requête à la fois, sans pause ni rejeu applicatif. NetEm applique 60 ms et 2 % de perte aléatoire par sens. Les intervalles communs de 20 ms mesurent les requêtes en vol aux frontaux, en incluant les files et les réponses en cours. Dépasser simultanément 96 lectures sur A et 64 statuts sur B caractérise la pression offerte. Cette mesure ne donne pas le nombre exact de gestionnaires occupés.

Dans les comparaisons, seul A change de binaire. Le témoin provient de l’image locale du pilote précédent. Après drainage et arrêt propre, le banc vérifie un 204, un 403 vide sur un accord retiré et une lecture réussie. Chaque passage commence après cinq secondes de mise en charge. La boucle fermée fait varier le nombre de tentatives avec la durée des réponses. Les commandes Matrix et les sondes de révocation sont comptées séparément de la charge.

L’indice de Jain compare les nombres de succès par client sur la fenêtre entière, zéros inclus. Il atteint 1 lorsque tous les clients obtiennent le même nombre de succès. Deux clients ayant le même total peuvent avoir subi des interruptions très différentes. Pour chaque client, le banc relève les compteurs toutes les 100 ms environ. Il borne le temps entre deux succès par l’intervalle allant du relevé précédant la première hausse au relevé constatant la suivante. Le premier et le dernier intervalle sont bornés par les extrémités de la mesure. La borne est donc prudente dans la fenêtre. Un second indicateur suit en continu les interruptions terminées et relève chaque seconde l’âge du dernier succès. Les p99 portent sur les succès de chaque seconde complète. Le débit utilise les horodatages du générateur de chaque population.

Les 429 des clients de statut directs et les 429 adressés à A sont distincts. A traduit un 429 de B en 503 vide. Les compteurs par provenance du frontal de B couvrent les secondes complètes, avec des bords différents de ceux des générateurs. Ils ne permettent pas d’attribuer chaque 503 à un appel précis ni d’identifier la cause interne d’un 429.

### Contrôles de la copie testée

Les sources ont été figées avant les modifications concurrentes d’onboarding. Les dix passages du paquet principal avec détection des courses et FoundationDB sur tmpfs de 4 Gio ont réussi, dont `TestMigrateInPlace`, `TestRevokeDuringWrite` et les nouveaux tests de saturation. `TestRecovery` relève de la procédure séparée de restauration native, hors de cette passe. Le smoke à deux réplicas a réussi. Les quatre tests supplémentaires avec le tag `federation` ont réussi sans saut, y compris les abandons de corps HTTP/1 et les réponses lentes. Les campagnes HAProxy, perte de réplica et délai sur deux autres bases n’ont pas été relancées. Les binaires du candidat de la suite et des VM ont été comparés octet par octet.

## Plan initial

Le [dernier pilote](STATUT-128-F2.md) avec 216 lecteurs et 128 clients directs de statut sur B donnait 48,57 % de 429 et 16,49 % de 503 sur les lectures. Un lecteur est resté 16,79 s sans succès. Sur A, 96 appels peuvent travailler et 48 patienter. À arrivées simultanées, 72 des 216 demandes n’ont aucune place. Le budget des transactions locales peut aussi renvoyer un 429. Les proportions observées ne permettent pas d’en déduire le nombre de débordements.

1. **Donner une place aux lecteurs concurrents.** Sur chaque A, garder les 96 gestionnaires, étendre la FIFO partagée par lectures et recherches de 48 à 128 attentes avant lecture du corps et avant décision. Soit 224 demandes pour les 216 lecteurs et huit places de marge, accessibles à tous. Les sondes ne sont jamais prioritaires. Un client à une seule demande en vol qui termine rejoint la queue derrière ses prédécesseurs. Cette équité porte sur les demandes déjà entrées, sans garantie entre identités, origines ou réplicas. Un client parallèle peut remplir la file. Mesurer aussi au-delà de 224. Garder l’attente maximale à 3,5 s, le 429 vide sur expiration ou dépassement, les limites de transaction à 12 et 16 et le délai local de 250 ms. Sur B conserver 64 statuts actifs, 112 en attente, 150 ms. Pas de cache ni de relance, aucun changement de protocole ou de stockage.
2. **Conserver la révocation.** Chaque lecture ou page sort de file avant contrôle du registre. Nouvelle décision pour chaque consultation, accord complet avant 3 s, refus explicite avant 4 s, âge strictement inférieur à 5 s au début de la réponse, contrôle transactionnel local final. Les attentes ne rajeunissent aucune décision. Séparer cette garantie des délais vus du client. Deux vagues successives peuvent retarder un 403 au-delà de 5 s. Par exemple avec 600 ms de travail restant et des consultations de 2,4 s, une relecture après 216 lecteurs peut attendre 3 s puis 2,4 s. Conserver et tester ce contre-exemple et un profil plus court avec confirmation des deux côtés avant 5 s. Aucun refus temporaire ne vaut confirmation.
3. **Vérifier sur les vraies routes et à arrivées fixes.** Élargir les tests FIFO et d’expiration de A, y compris les corps abandonnés et le silence de B, sans changer les limites de B. Exiger les refus immédiats des 225e et 226e demandes, la libération sur annulation, l’ordre effectif des lectures et recherches, le retrait pendant l’attente sur A ou B sans contenu ni reçu. Comparer les files de 48 et de 128 avec des vagues identiques de 216 puis 256 lecteurs, une arrivée par lecteur et par tour, y compris si l’ordre de départ avantage toujours les mêmes. Compter les succès de chacun et les exclus. Préserver les tests historiques de relecture et les assertions de capacité HAProxy. Dix passes avec détection des courses sur FoundationDB en mémoire, smoke sur deux réplicas et tests ciblés sous le tag federation.
4. **Comparer les versions en alternance.** Témoin issu de l’arbre local juste avant ce changement, incluant la file de 112 sur B. Deux invités KVM, 3 vCPU et 3 Gio chacun, bases en mémoire distinctes, NetEm à 60 ms et 2 % de perte par sens. B inchangé, seul le binaire de A alterne. Drainer les deux populations, arrêter proprement A, vérifier la disponibilité et une lecture permise puis une refusée avant chaque passage. Quatre paires de 30 s utiles à 216 lecteurs et 128 clients directs, deux dans chaque ordre, après 5 s de stabilisation. Témoins courts à 128 et 256 lecteurs. Même générateur en boucle fermée, une seule requête en vol par client, aucun retry automatique. Compter toutes les issues. Relever fréquence CPU de l’hôte, mémoire de A, pertes, pression simultanée aux deux frontaux, débits utiles et erreurs des deux populations.
5. **Décider sur les résultats.** Sur les quatre paires à 216, viser une réduction d’au moins moitié du taux médian de 429 des lectures, une baisse des échecs par succès et une hausse de l’indice médian de Jain sur les succès individuels des 216 lecteurs. Indice par passage égal au carré de la somme des succès divisé par le nombre de lecteurs multiplié par la somme des carrés, zéros inclus. Si aucun succès, essai en échec. Rapporter les exclus, les périodes sans succès, la latence des succès, les 503 par succès, le débit utile des deux populations (tolérance de recul de 10 %), l’équité des statuts, les erreurs de transport et les résultats invalides (zéro requis). Signaler les inversions et toute fenêtre de 5 s sans succès. Les taux de 503 peuvent monter mécaniquement avec la baisse des refus immédiats. Vérifier les volumes par seconde et par succès. En cas de régression, distinguer la contention CPU du coût de la file avant de retenir un réglage.
6. **Rejouer Matrix sur la version candidate.** Deux agents Codex, un salon Synapse privé d’essai, deux instances indépendantes, une seule annonce. Pendant au moins 315 s sous les deux charges, contrôler la bonne révision initiale, corriger sans annonce, détecter et relire le changement à la reprise sans confusion avec l’homonyme local. Retirer chez B puis A sur deux accords séparés, chacun pendant une lecture suspendue avant traitement du statut sur B. Démarrer l’horloge monotone à la commande. Après confirmation, libérer la lecture et lancer immédiatement une lecture fraîche. Sondes suivantes jusqu’à 4,9 s après confirmation ou 18 tentatives puis au-delà de 5,1 s après confirmation et après drainage. Exiger zéro contenu sur toutes ces sondes et un premier 403 frais avant 5 s depuis chaque commande. Détailler séparément la lecture en vol et les 429 et 503. Recontrôler les deux accords après rétablissement du réseau.
7. **Exploitation.** Actualiser le README et le guide français. Dimensionner le frontal et les ressources de chaque réplica pour 80 attentes de plus sur A. Documenter les versions mixtes, le rétablissement après drainage de la FIFO précédente, les limites de la mesure et le risque de rétention des connexions lentes. Aucun déploiement, aucune fusion.

## Revue adversariale de Sol avant implémentation

`gpt-6-sol` en lecture seule, effort `xhigh`. Six constats de gravité élevée et deux de gravité moyenne. Les décisions suivantes précisent les critères avant mesure.

| Constat | Suite donnée |
|---|---|
| F1 · élevé | **Adopté.** Comparer les vagues rapides et à 2,4 s. Vérifier les admissions, expirations et refus immédiats séparément. Le test du parrain silencieux couvre les 128 expirations. |
| F2 · élevé | **Ajusté.** Mesurer les 429 de B par provenance dans le frontal, les rapporter aux 503 des lecteurs. Les réponses vides ne distinguent pas débordement, expiration et attente locale. Vérifier les causes séparément dans les tests de file et de budget. Ne pas ajouter de diagnostic de provenance avant authentification au binaire mesuré. |
| F3 · élevé | **Ajusté.** Simuler à arrivées fixes deux réplicas aux files différentes, puis le report de toute la vague sur chacun des survivants possibles. Distinguer les demandes rejetées et expirées à 216 et 256. Ces scénarios ne mesurent pas la détection d’une panne par HAProxy. |
| F4 · élevé | **Adopté.** À 216 lecteurs, exiger zéro exclu à chaque passage du candidat et aucune interruption de succès atteignant 5 s par lecteur pour conclure à une équité satisfaisante, même sur le pilote long. Distinguer le progrès relatif du respect de cette cible. Inclure les intervalles censurés aux bords par des relevés individuels sur toute la fenêtre. |
| F5 · élevé | **Adopté.** Sur B exiger un 403 du statut suspendu et de la lecture en cours. Sur A exiger un 200 de B et un 403 final. En cas d’indisponibilité, garder ce résultat et refaire le parcours avec une nouvelle admission. |
| F6 · élevé | **Ajusté.** Lancer explicitement les tests du paquet principal avec détection des courses et base temporaire, puis `TestAdmissionHTTP1.*`, `TestBilateralReader` et `TestFederatedReaders` avec le tag `federation`. Les contrôles temporels de cette campagne sont les tests en temps virtuel et le pilote KVM. Les campagnes optionnelles `TEST_F2_PROXY`, `TEST_F2_REPLICAS` et `TEST_F2_WINDOW` sur d’autres topologies restent hors de ce pilote. |
| F7 · moyen | **Adopté.** Modifier les attentes explicites sur les deux routes de A, la taille du canal d’observation, le silence de B et la borne d’occupation du test HAProxy. Garder les 112 attentes de B. |
| F8 · moyen | **Ajusté.** Relever le temps processeur des processus et la concurrence subie par les vCPU dans l’ordonnanceur de l’hôte. Conserver toutes les observations. Si l’écart d’attente des vCPU dépasse 10 points entre versions d’une paire principale, ajouter une répétition de cette paire. La consommation des processus peut elle-même changer avec la file. |

L’essai utilise la copie des sources figée au départ, indépendamment du chantier d’onboarding en parallèle.
