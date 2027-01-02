# F2 à 128 clients directs de statut

## Pilote Matrix à 216 lecteurs et 128 clients de statut

**La correction a été détectée à la reprise. Le premier 403 sur une nouvelle lecture est arrivé en 2,320 s après le retrait par B et en 0,540 s après le retrait par A.** Sur les 21 sondes, aucune réponse n’a livré de contenu. Les 14 réponses 403 confirment un retrait. Les 6 réponses 429 et le 503 indiquent une indisponibilité.

| Site du retrait | Confirmation administrative | Lecture déjà en vol | Premier 403 sur demande fraîche | Sondes sans contenu |
|---|---:|---|---:|---:|
| B, parrain | 262,565 ms | 503 à 678,100 ms | 2 319,962 ms, troisième tentative | 7 sur 7 |
| A, origine | 37,764 ms | 403 à 223,340 ms | 539,951 ms, première tentative | 14 sur 14 |

L’horloge monotone démarre au lancement de chaque commande. Une lecture valide précède chaque retrait. Pour la suivante, le frontal de B retient la consultation avant de la transmettre au service de statut, puis la libère après confirmation du retrait. Sur B, il a fallu deux essais pour suspendre une consultation avant de lancer la commande. Le contrôle suspendu a été rejeté par B avec un 429, d’où le 503 renvoyé par A. **Ce parcours ne démontre pas un 403 de B sur la lecture en vol.** Les deux premières demandes fraîches ont reçu un 429. La troisième a confirmé le retrait par un 403. Lors du retrait par A sur un autre accord, B a répondu 200 au contrôle suspendu et A a refusé la lecture au contrôle final.

La dernière sonde de chaque série est partie plus de 5,1 s après confirmation du retrait et a reçu un 403. Le premier accord restait retiré après l’ouverture du second. Les contrôles, lectures et recherches ont également confirmé le refus des deux accords après drainage et retrait des perturbations. La limite de cinq secondes du service borne l’âge d’une décision au début de la réponse. Une lecture déjà validée peut se terminer. Ces deux mesures de délai client ne garantissent pas la réception d’un 403 dans tous les cas de perte ou de saturation.

### Reprise depuis une seule annonce

Le superviseur des VM de comparaison a été interrompu après les deux séries, avant la passation. Le pilote a donc utilisé deux invités neufs avec le même candidat, chacun avec sa propre base. Les deux agents Codex ont utilisé un salon Synapse privé, non fédéré, sans chiffrement de bout en bout, réservé aux deux comptes fictifs sur un réseau Docker interne. A a écrit la note par MCP et publié seulement sa référence. B a obtenu `same_id` et distingué l’homonyme de sa propre instance. Cette première phase a demandé une nouvelle lecture et deux nouvelles recherches.

A a corrigé sa note avec la première révision comme base, sans autre publication. À la reprise, B a obtenu `different_id` au contrôle puis à la lecture. La recherche a abouti après quatre nouvelles tentatives. B a suspendu sa décision, puis revalidé explicitement la nouvelle révision avant d’en conserver le reçu. L’audit a comparé les identifiants complets, les contenus, la filiation des deux révisions de A, la révision unique de B et l’identité de l’événement Matrix.

### Charge pendant le pilote

| Indicateur sur 315,290 s | Lectures distantes | Statuts directs |
|---|---:|---:|
| Succès validés | 51 429 | 189 391 |
| Succès par seconde | 163,1 | 600,7 |
| HTTP 503 | 24 267 (16,49 %) | 0 |
| HTTP 429 | 71 496 (48,57 %) | 71 180 (27,32 %) |
| Erreurs de transport ou réponses invalides | 0 | 0 |
| Maximum du p99 par seconde des succès | 4,805 s | 3,252 s |
| Plus longue interruption de succès observée pour un client | 16,790 s | 6,745 s |

Le RTT mesuré avant charge avec NetEm était de 127,313 ms. Les pertes observées sous charge étaient de 2,02 % depuis A et 1,99 % depuis B. Sur 13 809 échantillons communs de 20 ms, 13 796 dépassent simultanément 96 lectures sur A et 64 statuts sur B. Les 315 relevés par seconde de chaque population montrent 216 lecteurs et 128 clients directs actifs. Les sondes Matrix et de révocation sont comptées séparément. La disponibilité reste dégradée, avec 65,06 % des tentatives de lecture en échec.

## Comparaisons à 128 clients

**Les 503 diminuent dans chacune des six paires à 128 clients.** Le débit de lecture augmente dans quatre paires et diminue dans deux. Trois paires sur six améliorent le débit des clients directs de B. L’augmentation de la file déplace une partie des refus vers des 429 chez A. Les résultats restent sensibles à la concurrence pour le processeur sur la machine physique.

| Médiane des passages à 128 | Première série, quatre paires | Seconde série, deux paires | Six paires regroupées |
|---|---:|---:|---:|
| HTTP 503 des lectures | 48,36 % → 20,66 % | 28,83 % → 13,10 % | 46,42 % → 19,68 % |
| HTTP 429 des lectures | 33,36 % → 58,56 % | 63,45 % → 41,62 % | 39,10 % → 54,94 % |
| Lectures valides/s | 96,7 → 75,1 | 29,6 → 240,2 | 71,2 → 96,0 |
| Échecs par lecture valide | 4,68 → 5,05 | 13,48 → 1,87 | 5,91 → 3,68 |
| Décisions directes valides/s | 550,8 → 200,2 | 111,2 → 1 155,5 | 301,1 → 281,5 |
| Fréquence CPU médiane, MHz | 1 235 → 1 053 | 800 → 1 575 | 1 000 → 1 053 |

Chaque cellule présente le témoin à 48 places puis le candidat à 112. Les médianes sont calculées séparément par indicateur. Les pourcentages de 429 et 503 ne s’additionnent donc pas pour calculer la médiane des échecs.

**Le critère principal de réduction de moitié des 503 passe dans les deux séries.** Les trois critères complémentaires sur le débit utile, les échecs par succès et la préservation du débit direct échouent dans la première série. La seconde a été ajoutée après observation de la contention, avec 120 s d’arrêt des générateurs avant redémarrage. Les critères complémentaires passent dans cette seconde série et en regroupant les six paires. Le regroupement est descriptif. Le fort écart de fréquence entre certains passages empêche d’attribuer l’ensemble des gains ou des pertes à la seule taille de file.

Les maxima de p99 par seconde des lectures réussies sont restés sous 5 s sur les passages du candidat à 128 clients. En revanche, un lecteur actif a passé jusqu’à 30,037 s sans succès dans la première série. Un client de statut direct est resté jusqu’à 13,031 s sans succès. Ces durées concernent la disponibilité sous saturation. Le seuil d’alerte de 5 s sans succès est franchi. Le partage FIFO n’empêche pas une même origine de remplir la file. Prévoir une limite de concurrence en amont et des ressources suffisantes sur chaque site.

### Les dix paires dans l’ordre d’exécution

Les valeurs se lisent de 48 vers 112 attentes, quel que soit l’ordre réel des passages. La colonne « Départ » indique la première capacité testée. Les pourcentages concernent les lectures chez A. La dernière colonne donne les statuts valides par seconde des clients directs sur B.

| Série · paire | Clients B | Départ | CPU en MHz | 503 en % | 429 en % | Lectures/s | Statuts/s |
|---|---:|---:|---:|---:|---:|---:|---:|
| 1 · 1 | 128 | 48 | 2600 → 2350 | 62,26 → 5,58 | 4,72 → 27,26 | 206,4 → 391,0 | 1838,3 → 1911,9 |
| 1 · 2 | 72 | 48 | 2100 → 2085 | 7,65 → 8,01 | 46,79 → 68,95 | 240,0 → 106,1 | 762,1 → 185,9 |
| 1 · 3 | 128 | 112 | 900 → 1205 | 47,61 → 18,47 | 37,66 → 74,32 | 74,7 → 28,4 | 315,7 → 101,2 |
| 1 · 4 | 192 | 112 | 2101 → 1300 | 68,79 → 46,39 | 9,66 → 35,87 | 134,6 → 82,9 | 1328,1 → 527,6 |
| 1 · 5 | 128 | 48 | 1100 → 900 | 45,22 → 26,15 | 40,54 → 54,29 | 67,6 → 89,9 | 286,4 → 239,7 |
| 1 · 6 | 128 | 112 | 1369 → 750 | 49,10 → 22,85 | 29,06 → 62,84 | 118,7 → 60,3 | 785,8 → 160,7 |
| 2 · 1 | 72 | 48 | 1200 → 950 | 14,14 → 11,50 | 75,89 → 77,31 | 32,5 → 36,8 | 77,4 → 117,7 |
| 2 · 2 | 128 | 48 | 700 → 2300 | 22,64 → 5,30 | 72,15 → 27,65 | 14,3 → 378,3 | 72,5 → 1987,7 |
| 2 · 3 | 128 | 112 | 900 → 850 | 35,03 → 20,89 | 54,75 → 55,59 | 44,8 → 102,1 | 149,8 → 323,3 |
| 2 · 4 | 72 | 112 | 1200 → 1769 | 13,15 → 0,46 | 66,51 → 52,12 | 91,1 → 248,5 | 218,5 → 523,4 |

Sur les vingt passages, les deux générateurs ont enregistré zéro erreur de transport et zéro réponse invalide. À 128 clients, la médiane de la mémoire résidente de B en fin de passage passe de 54,1 à 57,2 Mio. Il ne s’agit pas du pic mémoire.

À 72 clients, les trois paires donnent des résultats dispersés. À 192, l’unique paire donne moins de 503 et moins de lectures réussies par seconde avec la nouvelle file. Aucun de ces contrôles ne suffit à fixer une capacité maximale. La cible de 112 attentes reste expérimentale. Avant une généralisation, répéter les deux ordres sur des ressources CPU réservées et vérifier le débit des deux populations ainsi que les périodes sans succès.

## Changement et contrôles

Le [contrôle d’admission](../../admission_gate.go) porte la capacité totale de la route statut de 112 à 176 requêtes par réplica. Les 64 gestionnaires actifs et les 16 places de transaction restent inchangés. La file accepte 112 attentes au lieu de 48, sans dépasser 150 ms par demande. Le traitement ne reçoit aucune priorité selon l’origine. Le serveur lit le corps et statue sur les droits après attribution de la place. A ne réutilise aucune autorisation et ne renouvelle aucune échéance. Le [guide d’exploitation](OPERATIONS.md) détaille les plafonds et le retour arrière.

- [Vagues à arrivées fixes](../../admission_gate_test.go). Avec 128 demandes directes arrivant juste avant 96 puis 192 demandes distantes et 10 ms de traitement simulé, l’ancienne file sert 112 demandes directes et aucune distante. La nouvelle sert les 128 directes et les 48 premières distantes, puis refuse le reste. Une seconde origine peut n’obtenir aucune place. Le test met en évidence la limite du partage FIFO. Il ne simule ni deux machines d’origine supplémentaires ni leur trafic réseau.
- [Limites et blocages](../../admission_limits_test.go). La 65e demande expire après 150 ms si rien ne se libère. Avec la file pleine, la 177e est immédiatement refusée. Une annulation libère une position. Les 112 demandes en attente voient un retrait survenu à 149 ms. Les limites locales de 16 transactions et 250 ms restent indépendantes.
- [Transaction FoundationDB](../../admission_status_fdb_test.go). Après un contrôle favorable dans le callback, le test annule la demande HTTP et retire l’accord dans une autre transaction. Les places restent occupées jusqu’au retour de la transaction. L’ancienne réponse ne contient aucune permission et la demande suivante reçoit un 403 vide. Le test n’impose aucun rejeu à une transaction en lecture seule.
- Dix passages de la suite avec détection de courses et FoundationDB sur `tmpfs` de 4 Gio. Le test d’annulation renforcé a également été relancé dix fois. `TestMigrateInPlace`, `TestRevokeDuringWrite`, les limites à 3, 4 et 5 secondes et le smoke à deux réplicas ont réussi. Les tests supplémentaires avec le tag `federation` couvrent l’abandon HTTP/1 sur les deux files, le lecteur lent et les deux parcours bilatéraux. La restauration native et les campagnes HAProxy et de panne de réplica restent hors de cette passe.

## Protocole de comparaison

Deux invités KVM sur une machine physique, chacun avec 3 vCPU, 3 Gio, une instance de Mnémosyne et une base FoundationDB indépendante en mémoire. Les 216 lecteurs sur B consultent A, qui demande à B de confirmer l’accord à chaque lecture. Les clients directs sollicitent le statut sur B par la boucle locale avec un accord séparé. Ils partagent les ressources de B. Le lien privé introduit 60 ms et 2 % de perte aléatoire par sens. Les débits utiles ne comptent que les réponses validées.

A conserve le candidat pendant les mesures. B alterne l’image exacte du [pilote précédent](DOUBLE-SATURATION-F2.md) avec le candidat. Avant chaque passage, le banc ramène les deux populations à zéro et attend l’arrêt propre du binaire précédent. Il exige ensuite un 204 local, une décision de statut correcte et un 403 vide sur un autre accord retiré. Il attend 5 s sous charge et vérifie que les deux populations sont actives et progressent. Chaque passage à 128 clients dure 30 s utiles, les paliers de contrôle 15 s. Les pertes sont aléatoires. Le nombre de clients est fixe, le nombre de tentatives varie avec la durée des réponses.

Le frontal compte les files, les demandes traitées et les réponses en cours. Les intervalles communs de 20 ms mesurent la présence simultanée de plus de 96 lectures sur A et de plus de 64 statuts sur B. Ils ne mesurent pas l’occupation exacte des gestionnaires. La mémoire résidente est lue au début et à la fin de chaque passage. Les percentiles de durée portent sur les succès par seconde complète. Le temps écoulé depuis le dernier succès ou l’activation de chaque client est échantillonné chaque seconde. Le maximum échantillonné peut sous-estimer une interruption. La fréquence CPU décrit la machine physique. Elle ne mesure pas directement le temps attribué à chaque VM.

## Plan initial

**Point de comparaison.** L’arbre de départ est la version locale avec 64 statuts actifs et 48 en file sur B, décrite dans [le pilote précédent](DOUBLE-SATURATION-F2.md). Le témoin est l’image effectivement utilisée pour ce pilote, identifiée par son ID local. À 216 lecteurs sur A et 128 clients directs sur B, les deux derniers passages alternés ont donné 239,0 et 248,8 lectures utiles/s et 61,94 % et 59,18 % de 503. Les 128 clients seuls peuvent déborder les 112 places de B. Son 429 devient un 503 côté lecteur. Il peut aussi y avoir d’autres causes de 503.

1. **Changer uniquement la capacité de la file de statut.** Conserver 64 gestionnaires actifs et porter la FIFO de B de 48 à 112 demandes en attente par réplica, donc 176 au total. Hypothèse de dimensionnement pour cet essai, 128 clients directs plus 48 consultations concurrentes. Le frontal de B observait au 99e centile 116 requêtes en vol pour 72 clients directs lors du dernier pilote. L’excédent indicatif de 44 sert à choisir une marge, sans mesurer la concurrence interne. A peut émettre jusqu’à 96 consultations et plusieurs A peuvent solliciter le même B. Il n’y a aucune réservation par origine. Conserver l’attente maximale de 150 ms, sans nouvelle priorité ni allongement des délais. Un excès ou une expiration donne toujours un 429 vide chez B. A conserve ses 96 lectures actives et ses 48 en attente pendant 3,5 s.
2. **Conserver les invariants.** Pas de nouvelle transaction, de décision anticipée ou partagée, de retry serveur ou de cache. Chaque demande sort de file avant authentification et contrôle du registre. Garder les 16 places locales par route et l’attente locale de 250 ms. L’attente chez B consomme le budget du demandeur depuis le début de la consultation chez A. Accord complet avant 3 s, 403 explicite avant 4 s, âge strictement inférieur à 5 s au début de la réponse contenant la note. Une lecture déjà validée peut se terminer. Conserver le contrôle transactionnel final de A.
3. **Tester les limites.** Paramétrer le test FIFO pour distinguer les deux capacités. Sur la vraie route de statut en temps virtuel, vérifier le passage de la 65e demande en file, les 112 attentes, le refus immédiat de la 177e, l’annulation sans fuite, l’expiration à 150 ms et une révocation juste avant libération. Vérifier la file pleine en cas de blocage des transactions et la récupération après expiration. Couvrir les bornes existantes des décisions et des lectures après retrait. Lancer les dix passes Docker avec détection de courses et FoundationDB en mémoire, le smoke sur deux réplicas, puis les tests supplémentaires sous Linux avec `go test -race -count=1 -tags federation -run '^(TestBilateralReader|TestFederatedReaders|TestAdmissionHTTP1.*)$' .`.
4. **Comparer sur les deux VM.** Même hôte physique, 3 vCPU et 3 Gio par invité KVM, une base FoundationDB indépendante sur tmpfs par site, 60 ms et 2 % de perte par sens. Les clients directs tournent en boucle fermée sur B et chargent le statut avec un accord dédié. 216 lecteurs sur B consultent A avec un autre accord. Alterner ancien et nouveau binaire sur le seul site B, même A et mêmes bases, après drainage et contrôle de disponibilité. Trois paires à 128 clients, 30 s utiles chacune par version, ordre inversé sur la seconde paire, stabilisation 5 s. Contrôler aussi 72 et 192 clients pour détecter les régressions et mesurer le débordement. Relever fréquence CPU, débits utiles et codes des deux populations, tentatives totales, refus du frontal de B destinés à A et erreurs. Distinguer les requêtes en vol aux frontaux des places actives. Observer la mémoire de B si possible. Cible sur les médianes à 128, diviser au moins par deux la proportion de 503, augmenter les lectures réussies/s, diminuer les échecs par succès en incluant les 429 et conserver le débit direct à 10 % près. Zéro résultat invalide. Documenter les contre-exemples et ajuster la capacité si les objectifs échouent.
5. **Rejouer le pilote Matrix sur le candidat.** Conserver 216 lecteurs et 128 clients pendant au moins 315 s. Deux agents Codex, deux instances, un salon d’essai privé, une seule annonce. Vérifier le reçu initial et le changement de révision à la reprise après une correction silencieuse, sans confusion avec l’homonyme local. Retirer successivement chez B puis A sur deux accords distincts, pendant une lecture suspendue avant traitement du statut sur B. Une horloge monotone depuis la commande, aucun redémarrage du chronomètre. Zéro contenu pour ces lectures et les nouvelles sondes. Exiger un premier 403 vide sur une nouvelle requête en moins de 5 s de chaque côté, compter séparément les 429 et 503. Sonder au-delà de 5,1 s après confirmation puis après drainage et retrait des perturbations. Ce délai client est une mesure du pilote, pas une garantie en cas de panne.
6. **Exploitation.** Actualiser le README et le guide français. Les réplicas de B peuvent coexister, chacun conserve son plafond. Vérifier les ressources par réplica et la capacité du frontal, notamment pour les 64 attentes supplémentaires, les connexions lentes et les transactions déjà démarrées. Valider tous les B avant montée en charge. Pour revenir en arrière, réduire la charge, drainer les instances puis restaurer le binaire précédent. Pas de changement de protocole ou de migration. Aucune publication ou mise en production dans ce chantier.

## Suite donnée à la revue de Sol

Revue de plan en lecture seule par `gpt-6-sol` en effort `xhigh`, avant implémentation. Ces décisions complètent le protocole initial.

| Point | Décision |
|---|---|
| F1 · élevé | **Ajusté.** Les 48 places de marge ne sont pas réservées. Ajouter des vagues déterministes de 128 demandes directes et de 96 puis 192 consultations, soit un puis deux A à leur maximum, pour vérifier la limite et les refus. Compter les appels par provenance sur le banc. Les deux VM ne simulent pas un déploiement multi-origines complet. |
| F2 · élevé | **Ajusté.** Imposer les mêmes arrivées aux deux files dans un test en temps virtuel, où les réponses rapides ne changent pas la charge. Sur les VM en boucle fermée, ajouter une quatrième paire à 128, deux dans chaque ordre. Publier chaque passage et vérifier le drainage et la dispersion. |
| F3 · élevé | **Adopté.** [La sonde locale](../../handler.go) vérifie le registre. Après chaque démarrage sur B, exiger un statut permis et un 403 sur un accord retiré. Vérifier la coexistence des plafonds et le retour en arrière. |
| F4 · moyen | **Adopté.** Séparer les capacités attendues dans les tests de file et de route. Inclure la voie statut dans [l’essai HTTP/1 de corps abandonné](../../admission_gate_http_test.go). |
| F5 · élevé | **Adopté.** [Le test simulé](../../admission_limits_test.go) bloque avant l’appel à la base. Ajouter un essai FoundationDB pendant le callback de contrôle avec annulation, retrait et récupération. Une transaction en lecture seule peut finir sans rejeu. Ne pas en déduire une mesure du délai natif de 10 s. |
| F6 · moyen | **Adopté.** Attendre zéro requête en vol des deux générateurs, l’arrêt propre du processus précédent et la validation F2 du suivant. Vérifier les populations et la progression des compteurs avant chaque mesure. Garder les mêmes frontaux et connexions des clients. |
| F7 · moyen | **Ajusté.** Relever les latences des succès et les périodes sans succès pour chaque population dans les séries temporelles. À 128 clients, signaler toute fenêtre de 5 s sans succès d’un client actif ou un p99 des lectures utiles atteignant 5 s. Ces seuils d’observation ne constituent pas une garantie d’équité. |
| F8 · moyen | **Adopté.** Après la confirmation, lancer immédiatement une lecture fraîche en parallèle de la lecture débloquée, puis des sondes séquentielles sans pause jusqu’à 4,9 s ou 18 tentatives au total. Reprendre à partir de 5,1 s après confirmation, au plus dix fois jusqu’au premier 403. Tout premier 403 frais reçu à partir de 5 s depuis la commande échoue au critère client, y compris si une tentative a été interrompue. |
