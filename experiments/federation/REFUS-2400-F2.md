# F2 · Refus avec 2,4 secondes d’aller-retour

**Le délai initial de 5,4 s tombe à 3,0 s sur A.** Le pilote avec 2,4 s d’aller-retour et 2 % de perte par sens confirme la correction à la reprise et quatre 403 en moins de cinq secondes sur connexions établies. La plus petite marge mesurée est de **104 ms**. À froid, les deux refus dépassent cinq secondes. Avec une vague entière devant la demande, le lecteur distant peut aussi attendre 7,2 s sur une connexion déjà ouverte.

**Le réglage reste expérimental.** Sur les quatre paires principales à 2,4 s, le débit médian des lectures gagne 12,65 % et leur équité progresse. Les statuts directs de B perdent 19,25 % en médiane. Le critère de débit sur les deux populations reste donc ouvert. Il serait prématuré d’annoncer un délai de réception universel ou de généraliser le changement.

## Ce que le réglage change

Une demande attendait parfois que **deux** groupes de lectures finissent avant de pouvoir consulter le parrain. Avec 112 places actives et 112 en attente, elle attend au plus la libération d’une vague de 112 places si elle entre dans la file et si les places se libèrent à temps. L’ordre reste FIFO par réplica. Le pool HTTPS de statut conserve jusqu’à 112 connexions inactives par parrain pendant 30 s. Le budget total de 224 demandes et les limites de validité des décisions restent identiques.

### Six relectures derrière 216 demandes

Temps virtuel avec les gestionnaires HTTP, trois lectures et trois recherches. Chaque ligne donne le moment où les six refus vides sont observés. Le retrait intervient en file pour les trois premières lignes et juste avant le départ du lecteur pour la dernière.

| Mesure | Temps restant à l’arrivée sur A | Retrait par A | Retrait par B |
|---|---:|---:|---:|
| Ancien réglage, sortie de A | 0,6 s | 3,0 s | **5,4 s** |
| Nouveau réglage, sortie de A | 0,6 s | 0,6 s | **3,0 s** |
| Nouveau réglage, sortie de A | 2,4 s | 2,4 s | 4,8 s |
| Nouveau réglage, réception sur B | 2,4 s | 4,8 s | **7,2 s** |

Le dernier cas cumule 2,4 s de trajet entre le lecteur et A, 2,4 s de file et 2,4 s pour que A obtienne le refus de B. Sans file, il reste 200 ms pour l’administration du retrait, les contrôles locaux, le traitement sur B et les aléas du réseau. La limite de validité de cinq secondes empêche de servir une décision trop ancienne. Elle ne borne pas le délai de réception du 403. À froid, l’établissement d’une connexion de statut peut à lui seul dépasser le budget. On continue à refuser sans contenu et sans présenter une indisponibilité comme une révocation confirmée.

Sur un réplica survivant, une rafale à 2,4 s par vague sert 216 demandes sur 216 contre 192 auparavant. Pour 256 demandes, elle en sert 224 contre 192. En conservant toujours le même ordre de présentation, les 32 dernières sont systématiquement écartées. Si les places restent prises 4 s, les 112 demandes en attente expirent après 3,5 s. Le test de répartition entre versions simule les arrivées et les deux survivants possibles. La machine de test ne redistribue pas de connexions HAProxy réelles ici.

## Pilote Matrix sur deux hôtes KVM

**La correction a été détectée.** Une seule citation a été envoyée. Le lecteur a contrôlé puis relu la note distante (`same_id`), distingué l’homonyme local et retenu la première décision. L’auteur a corrigé la note sans nouvelle annonce. À la reprise, le contrôle et la lecture ont renvoyé `different_id`. Le lecteur a suspendu sa première décision et revalidé explicitement la seconde. Les identifiants complets, le contenu des reçus et la relation parent-enfant concordent avec les deux révisions de A. B conserve une seule révision de son homonyme.

Le contrôle distingue trois mesures. La première lecture est déjà en cours quand le retrait commence, son appel au parrain est suspendu au frontal de B. Après confirmation, le banc libère cet appel et lance une seconde lecture sur une autre connexion persistante. L’horloge monotone de l’orchestrateur inclut le temps de la commande d’administration et s’arrête au retour du lecteur sur B. La CLI à froid mesure séparément une nouvelle requête après les retraits. Le trajet Matrix sert uniquement au partage de la citation initiale.

Les agents Codex utilisent deux comptes dans un salon privé Synapse de test. Chaque invité KVM dispose de son propre Mnémosyne et de sa propre base. Les deux admissions de la note sont distinctes des accords utilisés pour les 216 lectures et les 128 consultations directes de fond. Même sans retrait, une erreur de transport peut arriver. Seul un HTTP 403 vide, reçu et reconnu par le client, confirme le refus.

| Auteur du retrait | Confirmation administrative | Lecture en vol | Nouvelle lecture | Marge de la nouvelle lecture | CLI à froid |
|---|---:|---:|---:|---:|---:|
| A, site de la note | 30 ms | 2,477 s | 2,452 s | 2,548 s | 7,223 s |
| B, parrain | 57 ms | 2,485 s | 4,896 s | 104 ms | 9,701 s |

Chaque mesure de retrait a été effectuée une fois par site, B puis A. Les deux transports de lecture ont réutilisé leurs connexions dans les deux cas. Avant chaque commande, la lecture avait déjà commencé depuis 2,404 s. Les durées en vol sont donc les durées **restantes** après le début du retrait. Le retrait de B a produit un 403 du parrain. Lors du retrait par A, B a répondu 200 sur l’appel suspendu et A a refusé la lecture lors de son contrôle final. Les neuf sondes, suivis compris, ont reçu un 403 sans corps. Les dernières sont parties 9,694 s et 7,281 s après les confirmations de B et A. L’agent lecteur a vérifié séparément chaque refus pour le contrôle, la lecture et la recherche, avec maintien de l’homonyme. Les refus persistent après drainage et suppression de NetEm.

L’aller-retour moyen sur dix mesures était de 2 400,6 ms. Les compteurs de perte affichent 1,90 % à la sortie de A et 1,80 % à la sortie de B. Pendant 410,292 s, les 216 lecteurs ont produit 16 726 succès (40,77/s), 729 réponses 503, 81 erreurs de transport et aucun 429. Les 128 clients de statut ont obtenu 1 936 679 succès (4 720,15/s), sans erreur. Aucune réponse invalide, aucun client exclu. Les lectures ont entre 69 et 84 succès par client, un indice de Jain de 0,998658 et une interruption maximale bornée à 24 s. Le dépassement simultané des deux seuils de concurrence représente 12,6 % des relevés.

Les contrôles avant retrait ont aussi rencontré des échecs. Le premier contrôle a expiré, puis la recherche de reprise a nécessité une seconde tentative. Au total, le frontal de A a enregistré deux 502 vides et deux 503 vides hors des neuf sondes. Une erreur de transport suspend la décision. Les nouvelles lectures de mesure ne sont jamais remplacées par une tentative ultérieure réussie.

### Première tentative Matrix interrompue

Le premier lecteur de banc avait été compilé en reprenant la bibliothèque de référence sans inclure le fichier `cmd/mnemo-ref/tls_go126.go` du point d’entrée officiel. Les six contrôles persistants ont échoué avant réception HTTP sur A. La CLI de diagnostic a expiré sur le lien long. À 120 ms, cette même CLI a validé la référence tandis que les trois processus persistants ont encore échoué. Aucune première décision ni mesure de retrait issue de cette tentative n’a été retenue. Les accords ont été fermés, le salon et les deux invités retirés.

La seconde construction reprend également le fichier officiel et vérifie que le réglage de compilation du transport est identique. Le service reste strictement le même. Les agents repartent avec des comptes, un salon, des bases et des admissions neufs.

## Débit et équité

### Résultats des 16 passages principaux

| RTT | Population | Succès/s avant → après | Écart | Jain avant → après | Plus longue interruption¹ |
|---|---|---:|---:|---:|---:|
| 2,4 s | Lectures | 35,53 → 40,03 | +12,65 % | 0,9919640 → 0,9930290 | 30,599 → 28,600 s |
| 2,4 s | Statuts | 6182,48 → 4992,28 | -19,25 % | 0,9999990 → 0,9999990 | 0,303 → 0,800 s |
| 120 ms | Lectures | 565,83 → 658,17 | +16,32 % | 0,9982315 → 0,9990120 | 7,200 → 2,800 s |
| 120 ms | Statuts | 4109,52 → 4160,56 | +1,24 % | 0,9999970 → 0,9999980 | 0,301 → 0,304 s |

Le débit de lecture augmente dans **les huit paires**. L’indice de Jain progresse en médiane sur les deux profils. Il baisse de 0,000072 en paire 4 et de 0,000218 en paire 8. Aucun client n’a été exclu des fenêtres mesurées. Aucune réponse invalide n’a été acceptée. À 2,4 s, la pire borne d’interruption passe de 30,599 à 28,600 s. Les relevés individuels sans succès depuis au moins 5 s passent de 13 767 à 7 197. La paire 4 se dégrade sur l’interruption maximale. Les quatre passages longs de chaque version dépassent le seuil d’examen de 15 s. Le double trajet de 4,8 s, les pertes et une nouvelle tentative du générateur après un échec peuvent allonger cet intervalle. Les compteurs seuls ne permettent pas d’en identifier la cause pour chaque lecteur.

À 2,4 s, la part des consultations de A arrivant sur une connexion réutilisée chez B passe de 89,92 à 93,71 %. Les erreurs de transport des lectures passent de 183 à 93. Les lectures sans succès pour 100 lectures réussies passent de 7,23 à 5,81 malgré 744 réponses 503 contre 741. À 120 ms, la dégradation des 503 est nette. Les 340 réponses 503 du candidat correspondent en nombre aux 340 refus 429 des appels de statut de A vers B sur les intervalles des frontaux. Le client de lecture n’observe aucun 429 dans les deux profils. Le goulot du statut mérite une mesure indépendante avant livraison.

Sur le profil long, les deux frontaux dépassent ensemble leurs seuils de 96 puis 112 lectures et 64 statuts pendant respectivement 100,0 % et 14,2 % des relevés. À 120 ms, les proportions sont de 99,4 % et 95,7 %. Les 216 lecteurs sont bien actifs mais peuvent être en transit. La file pleine en permanence est un scénario distinct, couvert par les tests en temps virtuel.

### Comment lire les mesures de charge

Le témoin est le binaire du pilote précédent à 96 places actives, 128 attentes et 64 connexions inactives. Le candidat a 112 places dans chacune des trois catégories. Sur deux invités KVM à 3 vCPU et 3 Gio, chacun avec sa propre base FoundationDB en mémoire, B garde le même binaire. A alterne après drainage, contrôle de disponibilité, contrôle d’un accord retiré et lecture permise. Les deux invités partagent le même hôte physique.

Les 216 lecteurs sur B adressent A. Les 128 clients directs de statut sollicitent B en plus des appels de A. Chacun relance après la fin de sa requête. La charge offerte est constante en nombre de clients, le nombre de demandes en transit varie avec la latence. Sur chaque interface de sortie, NetEm applique 2 % de perte aléatoire et un délai de 60 ou 1 200 ms. Après six secondes de préchauffage au profil court, le profil long bénéficie de 17 s supplémentaires de stabilisation. La fenêtre utile est de 30 s sur lien court et 90 s sur lien long.

Chaque ligne lit le témoin puis le candidat, indépendamment de l’ordre d’exécution. Les débits et indices de Jain sont les médianes par version et par profil. L’indice de Jain compare les nombres de succès par client, zéros inclus. Il vaut 1 quand tous en ont autant. Les tableaux d’incidents cumulent les requêtes. Les erreurs de transport incluent les requêtes interrompues, avec un délai client de 10 s. Un relevé à cinq secondes compte un client sans succès depuis au moins cinq secondes à un instant d’échantillonnage, une fois par seconde. Une interruption peut produire plusieurs relevés.

¹ Borne supérieure calculée par client sur des compteurs relevés environ toutes les 100 ms, avec les bords de la fenêtre. La valeur affichée est le maximum de tous les passages du profil. Cette mesure des intervalles entre deux succès diffère du délai d’un refus. Les pertes sont aléatoires, les échantillons sont courts et les cœurs physiques restent partagés avec les autres processus du poste.

| Paire | Ordre | RTT | Lectures/s | Statuts/s | Jain des lectures | Relevés ≥ 5 s | Interruption¹ des lecteurs |
|---|---|---|---:|---:|---:|---:|---:|
| 3 | témoin puis candidat | 2400 ms | 35,56 → 40,02 | 5966,50 → 6138,15 | 0,990088 → 0,993265 | 3387 → 1829 | 30,599 → 24,100 s |
| 4 | candidat puis témoin | 2400 ms | 35,50 → 39,39 | 6427,23 → 5042,18 | 0,992865 → 0,992793 | 3407 → 1988 | 23,200 → 28,600 s |
| 1 | témoin puis candidat | 120 ms | 557,88 → 671,10 | 3903,10 → 4575,21 | 0,996398 → 0,999050 | 4 → 0 | 7,200 → 1,501 s |
| 2 | candidat puis témoin | 120 ms | 559,47 → 671,87 | 3938,80 → 4466,32 | 0,998988 → 0,999039 | 0 → 0 | 1,901 → 1,701 s |
| 5 | témoin puis candidat | 2400 ms | 35,26 → 40,51 | 4710,89 → 4942,37 | 0,992754 → 0,993464 | 3623 → 1577 | 22,400 → 17,900 s |
| 6 | candidat puis témoin | 2400 ms | 35,72 → 40,03 | 6398,46 → 4720,09 | 0,991174 → 0,991374 | 3350 → 1803 | 25,300 → 24,400 s |
| 7 | témoin puis candidat | 120 ms | 589,22 → 628,03 | 5464,19 → 3854,80 | 0,997475 → 0,998919 | 4 → 0 | 6,701 → 2,800 s |
| 8 | candidat puis témoin | 120 ms | 572,19 → 645,24 | 4280,23 → 3703,20 | 0,999203 → 0,998985 | 0 → 0 | 1,700 → 1,500 s |

| RTT | Population | Essais | 429 | 503 | Transport | Échecs pour 100 succès |
|---|---|---:|---:|---:|---:|---:|
| 2,4 s | Lectures | 13707 → 15233 | 0 → 0 | 741 → 744 | 183 → 93 | 7,2284 → 5,8141 |
| 2,4 s | Statuts | 2115283 → 1876169 | 0 → 349 | 0 → 0 | 0 → 0 | 0,0000 → 0,0186 |
| 120 ms | Lectures | 68495 → 78891 | 0 → 0 | 74 → 340 | 0 → 0 | 0,1082 → 0,4328 |
| 120 ms | Statuts | 528526 → 499573 | 398 → 1200 | 0 → 0 | 0 → 0 | 0,0754 → 0,2408 |

### Contrôle de la variabilité

La première série utilise l’ordonnanceur de l’hôte sans affinité imposée. Sur le profil long, la deuxième paire donne une baisse de 21,55 % sur le statut, après un gain de 2,88 % en première paire. La médiane recule de 9,79 %. Les vCPU de B attendent 3,74 % de leur temps lors du passage en baisse, contre 0,27 % chez le témoin associé. Un processus de mesure de la paire 2 sur lien court s’est interrompu avant de produire un relevé complet. Ce passage témoin a été repris après drainage.

La baisse médiane dépasse le seuil de 3 % défini avec Sol. Pour vérifier le rôle de l’ordonnancement, une seconde série complète affecte chaque vCPU à un cœur physique distinct, sans réservation exclusive. Les deux ordres, les deux profils et les binaires restent les mêmes. Les paires 3, 4, 1 et 2 constituent la première série. Les paires 5 à 8 correspondent à la répétition.

Le maintien de l’affinité ne suffit pas à stabiliser le débit du statut. Sur cette deuxième série longue, les statuts directs gagnent 4,91 % puis perdent 26,23 %, soit une baisse médiane de 13,02 %. À lui seul, le témoin varie de 4 711 à 6 398 statuts/s. Le traitement de B reste identique entre versions, mais le trafic arrivant de A change. Ces mesures ne permettent ni d’attribuer tout l’écart au changement ni de garantir l’absence de recul.

Sur lien court, les statuts gagnent 15,30 % dans la première série et perdent 22,44 % à affinité fixe. Le démarrage du Synapse de test pendant la paire 7 est une source de variation supplémentaire sur le poste. La médiane globale de +1,24 % sur ce profil masque donc des reculs par paire. La première série et sa répétition sont conservées intégralement.

### Contrôle complémentaire du service de statut

Les paires 9 et 10 conservent les 128 clients directs de B pendant les alternances de A, avec l’affinité fixe. Les deux ordres sont rejoués à 2,4 s. Avant et après chaque fenêtre de 90 s, les lecteurs sont drainés et B reste seul pendant une mesure de 12 s. Le rapport compare le débit de statut sous charge à la moyenne des deux mesures sur B seul. Les fenêtres de contrôle sont courtes. L’activité de A et la consommation de CPU de la machine changent pendant le drainage. Ce rapport est un diagnostic de variabilité. Il ne remplace pas le débit brut ni les 16 passages précédents.

| Paire | Version | Lectures/s | Jain | B seul avant | B sous charge | B seul après | Part du débit isolé |
|---|---|---:|---:|---:|---:|---:|---:|
| 9 | témoin | 35,18 | 0,992076 | 6948,50 | 5074,82 | 5322,58 | 82,71 % |
| 9 | candidat | 40,66 | 0,993680 | 5272,83 | 4879,77 | 4864,84 | 96,27 % |
| 10 | candidat | 40,20 | 0,992574 | 5409,08 | 5049,21 | 5030,17 | 96,74 % |
| 10 | témoin | 35,90 | 0,992471 | 4744,00 | 5311,98 | 5474,50 | 103,97 % |

Sur ces deux paires, les lectures passent de 35,54 à 40,43 succès/s (+13,76 %). Les statuts directs passent de 5 193,40 à 4 964,49 succès/s (−4,41 %). Aucun 429 ni 503 sur les statuts directs, aucun client exclu. La médiane du rapport au débit isolé passe de 93,34 % à 96,50 %. Le témoin atteint même 103,97 % dans la dernière fenêtre. Les fluctuations du poste rendent cette normalisation trop incertaine pour annuler le constat sur le débit brut.

**Décision de livraison.** Conserver le candidat pour les essais. L’objectif côté service A est atteint dans le scénario initial et le pilote sur connexions établies. La réception sous cinq secondes n’est pas garantie, en particulier à froid. Le débit brut du service de statut reste en retrait au-delà du seuil de 3 %. Avant une généralisation, isoler les ressources du service de statut et du générateur de charge sur des machines distinctes, puis vérifier les débits et les temps de file à charge offerte identique. Ne pas augmenter automatiquement la capacité de la file de B sur la base de cette baisse. Les quatre passages complémentaires ne montrent aucun refus de statut direct susceptible de l’expliquer.

### Contrôles de régression

Sur la copie figée, la suite avec détection des courses a réussi dix fois sur FoundationDB en mémoire (tmpfs de 4 Gio). Elle couvre notamment `TestAdmissionRereadSaturation`, `TestAdmissionReadBursts`, `TestAdmissionStatusRouteCapacity`, `TestMigrateInPlace` et `TestRevokeDuringWrite`. Le test de fumée à deux réplicas a réussi. Le second groupe sous le tag `federation` a validé les six tests ciblés de transport, dont `TestStatusPoolWaves`. Après une pause de 100 ms, les 112 appels de la seconde vague HTTPS réutilisent les 112 connexions de la première.

Le test de restauration native est resté désactivé. Aucun format persistant n’a changé dans ce périmètre. Le chantier d’onboarding présent dans le répertoire partagé est exclu de la copie figée. Les chiffres portent sur le code local de fédération. Aucune fusion, publication ou mise en production.

## Plan initial

Le [cas précédent](EQUITE-DOUBLE-F2.md) montre six relectures derrière 216 requêtes. Avec 96 gestionnaires, les 120 demandes déjà en file imposent une vague supplémentaire de 2,4 s après les 600 ms de travail restant. Le retrait par B est confirmé après 600 + 2 400 + 2 400 = 5 400 ms. Le contrat porte sur l’âge de la décision avant envoi. Le délai jusqu’au 403 reçu par le lecteur est un deuxième critère, mesuré sur des scénarios précis.

1. **Deux vagues au plus pour 224 places.** Sur A, déplacer 16 places d’attente vers le travail actif, soit 112 actives et 112 en FIFO. C’est le minimum qui donne une place au cours des deux premières vagues à toute la capacité, lorsque chaque vague se termine ensemble. Pas de priorité pour les retraits ou relectures. Conserver 3,5 s d’attente, les budgets locaux à 12 et 16 places avec 250 ms, la vérification initiale et le contrôle transactionnel final. B garde ses 64 places actives et 112 attentes de 150 ms. Conserver l’autorisation complète avant 3 s, le refus explicite avant 4 s et la validité strictement inférieure à 5 s à l’envoi. Pas de cache d’autorisation, de relance ou de conversion des erreurs en 403.
2. **Connexions réutilisables.** Porter de 64 à 112 le plafond des connexions inactives du seul transport de statut par parrain, délai d’inactivité inchangé de 30 s. Une vague de 112 suivie d’une pause doit pouvoir conserver toutes ses connexions pour la vague suivante. Une nouvelle connexion avec établissement TCP et TLS sur un lien à 2,4 s de RTT ne rentre pas dans les 4 s de refus. Vérifier la réutilisation et mesurer le premier appel à froid séparément. Prévoir le coût en descripteurs sur les deux sites et la coexistence des plafonds. Aucun changement de TLS, du protocole, du CLI, de la persistance ou des politiques.
3. **Régression sur les routes.** Conserver le témoin explicite à 96 + 128 et son 403 à 5,4 s. Sur le candidat, tester la même charge à 216 + 6 en temps virtuel, retrait de A et de B pendant l’attente, lectures et recherches, aucun reçu ni contenu, un seul contrôle distant si B retire. Attendre 0,6 s et 3 s. Avec une vague entière de 2,4 s devant la file, vérifier 2,4 s et 4,8 s et documenter les 200 ms de marge. Tester la limite des 224 places, le silence et la surcharge de B, les annulations et les refus tardifs existants. Maintenir les vagues fixes rapides et lentes à 216 et 256 avec répartition déséquilibrée et report sur un survivant. Vérifier le pool de statut et les limites HAProxy sans changer la charge historique. Dix passes avec détection des courses sur FoundationDB en mémoire, smoke sur deux réplicas, puis contrôles HTTP/1 et bilatéraux sous le tag federation.
4. **Débit et équité.** Sur deux invités KVM à 3 vCPU et 3 Gio, bases en mémoire distinctes, 216 lecteurs sur B vers A et 128 clients directs de statut sur B, comparer le binaire du précédent pilote au candidat. B fixe, A seul alterne. Drainer puis valider un 204, un 403 retiré et une lecture permise. Deux paires dans les deux ordres par profil, 30 s utiles à 60 ms par sens et 2 % de perte, puis au moins 45 s utiles avec le lien à 1 200 ms par sens. Préchauffer à faible latence avant le profil long, stabiliser les deux populations. Mesurer les deux débits, les erreurs par succès, les 429 et 503, les succès individuels, l’indice de Jain incluant les zéros, la plus longue interruption, le temps processeur, les pertes et les requêtes en vol. Viser un débit au moins égal sur les deux populations et un indice au moins égal pour chaque profil. Signaler toute baisse, même si les écarts sont petits. Une baisse médiane de débit supérieure à 3 %, de Jain supérieure à 0,001, un client exclu ou une réponse invalide impose de revoir le réglage. Vérifier que les refus ne sont pas simplement remplacés par des erreurs.
5. **Pilote Matrix.** Deux agents Codex, deux invités distincts sur la même machine, salon privé Synapse non fédéré, correction silencieuse après la première décision, détection à la reprise puis relecture explicite et vérification de l’homonyme local. Au moins 315 s à 216 + 128, avec 1 200 ms par sens, pertes de 2 % par sens. Le lecteur de B utilise la bibliothèque Go du dépôt avec deux connexions persistantes distinctes pour le contrôle en vol et la nouvelle sonde. Vérifier séparément la CLI à froid. Chronométrer depuis le début de la commande de retrait avec une horloge monotone. Sur un accord retiré par B puis un autre par A, suspendre une consultation déjà en cours avant traitement de B. Libérer après confirmation et lancer immédiatement une nouvelle lecture. Vérifier un 403 vide en vol et sur nouvelle demande avant 5 s, le code du parrain (403 si B retire, 200 si A retire), une autre vérification au-delà de 5,1 s après confirmation puis après drainage et rétablissement du réseau. Aucun 429, 503 ou timeout ne compte comme un retrait confirmé. Conserver les échecs. Les deux allers-retours d’un lecteur sur B ont un plancher de 4,8 s sur connexions établies. Distinguer une perte en transit, le démarrage à froid et un dépassement imputable à la file. En cas d’échec sur le lien avec perte, isoler aussi le cas à 2,4 s sans perte sans effacer le résultat initial.
6. **Exploitation.** Mettre à jour README et le guide français. Décrire ce qui est mesuré depuis A, depuis B et à quel instant. Distinguer les limites de la décision et du transport. Documenter versions mixtes, capacité de B, coût des connexions et retour à 96 + 128 avec 64 connexions inactives après drainage des instances de A. Pas de fusion ou déploiement.

## Revue du plan par Sol

`gpt-6-sol` en lecture seule, effort `xhigh`. Trois points élevés et quatre moyens. Après vérification des gestionnaires, du client et des scénarios existants, les précisions suivantes s’appliquent avant implémentation.

| Constat | Décision |
|---|---|
| F1 · élevé | **Adopté.** Ajouter une simulation avec le trajet lecteur en plus de la consultation. Le délai vu de A inclut 2,4 s d’attente et 2,4 s pour B. Une même requête partie de B supporte en plus le trajet vers A, soit 7,2 s si elle tombe en deuxième vague. Le pilote réel chronomètre le lecteur depuis la commande, sans retirer le transport. |
| F2 · élevé | **Adopté.** La propriété des deux vagues suppose que les gestionnaires se libèrent avant l’échéance de file. Ajouter des occupations de 4 s, mesurer les expirations à 3,5 s et vérifier la reprise après silence de B. |
| F3 · élevé | **Adopté.** Opposer les 128 statuts directs à des vagues de 112 consultations. Il reste 48 places pour la première origine et aucune pour une seconde. Mesurer les refus du frontal et la confirmation réelle avant de décider s’il faut agrandir la file de B. |
| F4 · moyen | **Ajusté.** Forcer deux vagues de 112 appels sur de vraies connexions locales avec pause entre vagues et compter les réutilisations. Séparer cette vérification de capacité du test de transport. Sur le lien réel, un démarrage entièrement à froid prend plus de temps que le délai de décision. Instrumenter le frontal du pilote pour distinguer les connexions réutilisées pendant le profil long. |
| F5 · moyen | **Ajusté.** Comparer le témoin immédiat 96 + 128 et le candidat 112 + 112 à chaque répartition, y compris les deux survivants possibles. La campagne utilise un seul serveur par site. La détection de panne et la redistribution réelle par HAProxy en flotte mixte restent à mesurer séparément. |
| F6 · moyen | **Adopté.** Zéro client exclu. Échec si la borne d’interruption atteint 5 s sur le profil court ou pour les statuts directs. Sur le profil long, alerte dès 5 s et examen de toute interruption atteignant 15 s, soit un peu plus de trois cycles idéaux des lecteurs. Comparer les bornes par paire et le nombre de relevés individuels sans succès depuis au moins 5 s. |
| F7 · moyen | **Adopté.** Porter les passages longs à 90 s utiles, dans les deux ordres, après stabilisation. Comparer chaque paire. Si l’un des seuils de recul est franchi, analyser les causes et répéter les profils concernés en conservant toutes les mesures. |

Le banc utilise une copie figée du périmètre F2 du pilote précédent. Le chantier d’onboarding concomitant est exclu de la copie de test.
