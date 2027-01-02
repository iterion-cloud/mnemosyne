# F2 · Retrouver le débit du statut chez B

**Le débit remonte en comparaison directe. Le pilote continu ne passe pas.** À 2,4 s d’aller-retour avec 2 % de perte par sens, le débit médian des statuts directs de B passe de 4 072,50 à 6 367,94/s et celui des lectures de 39,88 à 40,26/s. La baisse de l’indice de Jain en lecture reste sous la tolérance de 0,001. Les quatre premiers 403 aux deux retraits arrivent en moins de cinq secondes sur des connexions établies, après rétablissement des lectures.

Deux réserves empêchent de conclure à une disponibilité continue. D’abord, les lecteurs autorisés ont cessé de progresser pendant 509 s, jusqu’à une intervention sur la charge. Ensuite, trois des vingt relectures supplémentaires sur des connexions réutilisées ont reçu leur 403 après cinq secondes avec pertes, contre zéro sur vingt sans perte. Aucun de ces refus tardifs n’a livré de contenu.

## Décision

Conserver le changement de B comme candidat local. Les mesures comparatives montrent une baisse du coût du cas courant, un gain de débit et une équité dans la tolérance fixée. **Ne pas valider une livraison à partir de ce pilote.** L’interruption prolongée des lectures et les refus tardifs nécessitent un travail distinct sur la disponibilité et le transport. Le contrat d’une décision de moins de cinq secondes à l’envoi ne borne pas le temps de réception d’un 403 à distance.

Rejouer en priorité une charge longue sur les deux versions de B, avec la même version de A. Suivre sur A le nombre de connexions disponibles, leur réutilisation, les abandons et les échéances. Mesurer la reprise autonome après épuisement des connexions, sans mettre les lecteurs en pause. Conserver les fenêtres actuelles de décision et la vérification individuelle de chaque lecture. Une mesure de disponibilité doit imposer une progression dans le temps en plus de l’indice de Jain.

## Implémentation

Une demande de statut conserve sa propre transaction et son propre identifiant. Sur un accord syntaxiquement identifiable, le serveur de B lance quatre lectures FoundationDB non bloquantes dans la transaction courante. Il vérifie d’abord la version du registre, puis l’incarnation et sa réservation, puis la décision. Les résultats encore inutilisés sont annulés à la sortie. Si le registre indique une autre incarnation, le serveur lit sa véritable réservation. Un identifiant mal formé ne déclenche pas d’anticipation et n’efface pas une erreur antérieure du registre.

La ligne enregistrée contient une empreinte et le JSON de l’accord. Le chemin courant vérifie l’égalité exacte de la partie JSON avec l’accord reçu, sa validité et son échéance dans chaque tentative. Les autres encodages repassent par le décodeur strict. Les lectures du sujet puis de son propriétaire restent postérieures à ces contrôles. Chaque nouvelle tentative FoundationDB recrée ses lectures et réévalue l’heure. Les contrôles finaux du témoin de reprise, du contexte et de l’échéance restent en place.

Pour la requête HTTP de statut, le chemin rapide exige une réémission strictement identique des octets et refuse le caractère de remplacement. Tout écart renvoie au décodeur strict sur l’entrée originale. Les plafonds des deux sites et l’ordre des files restent inchangés. Pour revenir au binaire précédent, drainer les appels d’un réplica de B, le remplacer et vérifier un accord actif et un accord retiré avant de rétablir son trafic.

## Comparaison des versions de B

Les résultats concernent les fenêtres comparatives courtes. Le pilote Matrix plus long et son interruption sont traités séparément.

| RTT | Population | Succès/s | Variation | Jain | Interruption maximale¹ |
|---|---|---:|---:|---:|---:|
| 2,4 s | Statuts directs | 4072,50 → 6367,94 | +56,36 % | 0,9999990 → 0,9999990 | 0,500 → 0,309 s |
| 2,4 s | Lectures | 39,88 → 40,26 | +0,97 % | 0,9927710 → 0,9923545 | 25,900 → 28,198 s |
| 120 ms | Statuts directs | 2655,29 → 2969,54 | +11,83 % | 0,9999920 → 0,9999890 | 1,401 → 1,309 s |
| 120 ms | Lectures | 429,52 → 447,08 | +4,09 % | 0,9983520 → 0,9987210 | 4,000 → 3,902 s |

Sur le lien à 2,4 s, le candidat dépasse de 3,0 % le repère historique de 6 182 statuts/s en médiane. Il le dépasse dans une paire sur deux. Les lectures restent au-dessus de 40/s dans les deux passages. Aucun client n’a été exclu des huit fenêtres et aucune réponse invalide n’a été comptée. L’indice de Jain en lecture baisse de 0,0004165 sur le lien long et progresse de 0,000369 sur le lien court. L’équité des statuts reste à 0,999999 sur lien long et recule de 0,000003 sur lien court. Les écarts défavorables restent sous le seuil de 0,001 défini avant l’essai.

**Les interruptions longues persistent.** À 2,4 s, les relevés individuels sans succès depuis au moins 5 s passent de 3 818 à 3 531. Une même interruption peut compter plusieurs fois, à une seconde d’intervalle. Les quatre passages dépassent le seuil d’examen de 15 s. Le pire intervalle est borné à 28,198 s avec le candidat contre 25,900 s pour le témoin. Une lecture réussie sans attente prend déjà près de 4,8 s et un appel interrompu peut consommer 10 s avant le suivant. Les compteurs ne permettent pas d’attribuer chaque interruption à une cause précise. Les statuts directs et les lectures sur le lien court restent sous les 5 s d’interruption dans les huit fenêtres.

Le gain médian de 56,36 % en statuts sur le profil long est un résultat du banc partagé. Le témoin y a subi une attente CPU plus importante, notamment 46,42 % sur A en première paire, contre 11,03 % pour le candidat. Les processus inchangés du frontal et du générateur consomment aussi moins de temps CPU par succès lors des deux passages du candidat. Le gain total ne peut donc pas être attribué au seul code. Le rapport entre débit sous charge et moyenne des deux mesures sur B seul passe de 80,11 % à 100,68 % à 2,4 s. À 120 ms il recule de 88,10 % à 71,68 %.

À 120 ms, les deux débits progressent en médiane, mais la quatrième paire recule en statuts (2 769 → 2 668/s) et en lectures (455 → 397/s). La médiane de 447 lectures/s reste inférieure aux 658 du pilote précédent. L’attente CPU sur A dépasse 41 % dans les quatre passages de ce profil. Les clients de B et les appels de A se disputent davantage les places disponibles. Les erreurs pour 100 lectures réussies baissent de 8,18 à 6,15 malgré une hausse des 429 directement observés par les lecteurs.

### Échecs sous double charge

| RTT | Population | Succès | 429 | 503 | Transport | Échecs pour 100 succès |
|---|---|---:|---:|---:|---:|---:|
| 2,4 s | Statuts directs | 733045 → 1146767 | 48 → 0 | 0 → 0 | 0 → 0 | 0,0065 → 0,0000 |
| 2,4 s | Lectures | 7177 → 7247 | 0 → 0 | 392 → 331 | 43 → 40 | 6,0610 → 5,1194 |
| 120 ms | Statuts directs | 159592 → 178174 | 8022 → 4679 | 0 → 0 | 0 → 0 | 5,0266 → 2,6261 |
| 120 ms | Lectures | 25862 → 26826 | 331 → 610 | 1785 → 1040 | 0 → 0 | 8,1819 → 6,1507 |

### Consultations envoyées par A au frontal de B

| RTT | Statuts 200 de A | 429 | 503 | Autres | Connexions neuves | Connexions réutilisées |
|---|---:|---:|---:|---:|---:|---:|
| 2,4 s | 7376 → 7415 | 1 → 0 | 0 → 0 | 72 → 71 | 492 → 467 | 6957 → 7019 |
| 120 ms | 25404 → 25916 | 1702 → 1035 | 0 → 0 | 0 → 0 | 0 → 8 | 27106 → 26943 |

Les compteurs des frontaux relèvent des fins de traitement sur une grille d’une seconde. Les consultations en transit, les limites de fenêtre et les abandons empêchent un rapprochement un à un avec les réponses reçues par les lecteurs.

### Dispersion des passages

Les trois colonnes de B indiquent des statuts directs réussis par seconde.

| Paire | Version de B | RTT | B seul avant | B sous charge | B seul après | Lectures/s | Jain lectures |
|---|---|---|---:|---:|---:|---:|---:|
| 1 | témoin | 2,4 s | 5577,08 | 3944,60 | 4682,67 | 39,97 | 0,993713 |
| 1 | candidat | 2,4 s | 6613,22 | 6950,56 | 6568,33 | 40,22 | 0,993556 |
| 2 | candidat | 2,4 s | 6363,75 | 5785,31 | 5701,67 | 40,30 | 0,991153 |
| 2 | témoin | 2,4 s | 5538,58 | 4200,39 | 4543,12 | 39,78 | 0,991829 |
| 3 | témoin | 120 ms | 4284,98 | 2541,48 | 2227,67 | 404,50 | 0,998059 |
| 3 | candidat | 120 ms | 4104,75 | 3270,98 | 4760,69 | 496,98 | 0,998900 |
| 4 | candidat | 120 ms | 4179,67 | 2668,09 | 3490,67 | 397,17 | 0,998542 |
| 4 | témoin | 120 ms | 2172,25 | 2769,10 | 3469,83 | 454,54 | 0,998645 |

| Paire | Version | µs API B | µs base B | µs frontal B | µs générateur statut | Attente CPU A / B | Pression simultanée² |
|---|---|---:|---:|---:|---:|---:|---:|
| 1 | témoin | 310,9 | 76,6 | 149,3 | 85,1 | 46,42 % / 2,70 % | 13,74 % |
| 1 | candidat | 170,2 | 44,0 | 94,3 | 52,4 | 11,03 % / 0,30 % | 12,93 % |
| 2 | candidat | 204,3 | 52,3 | 113,9 | 63,3 | 23,12 % / 1,29 % | 10,22 % |
| 2 | témoin | 288,9 | 69,7 | 138,5 | 79,0 | 28,49 % / 2,88 % | 12,40 % |
| 3 | témoin | 458,8 | 112,4 | 236,1 | 119,4 | 50,79 % / 9,56 % | 99,39 % |
| 3 | candidat | 343,1 | 86,6 | 194,1 | 98,2 | 41,62 % / 6,50 % | 97,45 % |
| 4 | candidat | 413,0 | 101,8 | 242,0 | 123,3 | 48,94 % / 10,82 % | 98,14 % |
| 4 | témoin | 417,3 | 102,5 | 211,4 | 108,1 | 46,37 % / 7,54 % | 98,93 % |

### Protocole de comparaison

Le témoin est le binaire exact du précédent pilote, y compris les 112 lectures actives sur A. Le candidat ne change ni les files ni la taille des pools de connexions. Les deux sites disposent chacun de 3 vCPU, de 3 Gio de mémoire et de leur propre FoundationDB en mémoire. Les six vCPU sont affectés à des cœurs physiques distincts, sans exclusivité. Un frontal HTTPS par site relaie les appels. Le même hôte physique fait tourner les deux invités KVM et les autres processus du poste. Les mesures ne prédisent donc pas une capacité en production.

A reste sur le témoin. Après drainage, le banc change le binaire de B et contrôle son chemin actif, la disponibilité (204), un refus retiré (403 vide), une autorisation (200 avec écho) et une lecture distante. Les frontaux restent en place lors des bascules de B. Ce scénario vérifie la coexistence d’un A ancien avec un B nouveau, puis le retour arrière. Il ne teste pas le routage entre deux versions de B actives simultanément.

Les 128 clients directs de statut sur B et les 216 lecteurs sur B visant A utilisent des accords de fond distincts. A doit obtenir un statut auprès de B pour chaque lecture. Chaque client présente une demande à la fois et en envoie une autre à la fin de la précédente. Le profil long prévoit 1 200 ms de délai et 2 % de perte aléatoire sur chaque sortie. Le profil court prévoit 60 ms et les mêmes pertes par sens. Les lecteurs préchauffent les connexions pendant 6 s sur lien court avant le passage au lien long et sa stabilisation pendant 17 s. Les fenêtres utiles durent respectivement 90 et 30 s. On mesure les clients de statut seuls pendant 12 s avant et après chaque fenêtre, sans les arrêter pendant la fenêtre. La charge est drainée entre deux passages.

Les valeurs vont du témoin au candidat. Les débits et l’indice de Jain utilisent les médianes par version dans chaque profil. L’indice compare les nombres de succès par client, zéros inclus. Il atteint 1 quand tous les clients ont autant de succès. Les décomptes des réponses sont des sommes. La colonne « Transport » comprend les erreurs de requête ou de lecture de réponse, avec une limite de 10 s du générateur.

¹ La borne de la plus longue interruption entre deux succès inclut les bords de chaque fenêtre de mesure. Le banc la calcule par client à partir de compteurs relevés environ toutes les 100 ms. Elle concerne la disponibilité pour les lecteurs autorisés. Elle ne mesure pas la durée d’un refus de révocation.

² La pression simultanée est la part des relevés communs de 20 ms avec plus de 112 demandes au frontal de A et plus de 64 au frontal de B. Les frontaux incluent les attentes et les envois. Les clients en transit ne figurent pas dans ces compteurs. L’attente CPU est le temps des vCPU en attente d’ordonnancement rapporté à leur temps total en exécution ou en attente. Les coûts CPU des processus de B sont exprimés en microsecondes par succès de statut direct. Ces processus exécutent aussi les consultations de A.

### Coûts isolés

Les mesures de décodage comparent le décodeur strict au nouveau chemin de statut, hors réseau et sans détecteur de courses. La médiane de quatre passages donne **62 % de temps en moins** sur le JSON émis par Mnémosyne et 19 allocations au lieu de 126. Pour un objet réordonné ou refusé, la tentative de décodage supplémentaire augmente le coût. La limite HTTP reste de 4 096 octets.

Le second tableau compare les lectures séquentielles et anticipées sur une seconde base FoundationDB initialement vierge. Le client de test utilise le même code de validation du candidat dans les deux cas. Un adaptateur de transaction désactive uniquement l’anticipation pour le témoin local. Chaque cas comporte quatre passages de 4 096 appels avec 16 travailleurs, dans les deux ordres. Les valeurs sont les médianes des résultats par mode. Les temps CPU mesurent ici le processus client Go, y compris le client natif. Aucun des 65 536 appels n’a nécessité une deuxième tentative dans ce test. Les rejouements sont forcés séparément dans les tests de correction.

| JSON | ns/op | octets/op | allocations/op |
|---|---:|---:|---:|
| Canonique | 11154,5 → 4237,5 | 3424,0 → 1163,0 | 126 → 19 |
| Champs réordonnés | 10297,5 → 14875,0 | 3424,0 → 4469,5 | 126 → 144 |
| Clé en double | 10471,0 → 15748,0 | 3568,0 → 4620,0 | 134 → 154 |
| Caractère de remplacement | 6838,0 → 10827,0 | 2616,0 → 3184,0 | 84 → 99 |

| Cas FoundationDB | Opérations/s | CPU client µs/op | p50 µs | p95 µs |
|---|---:|---:|---:|---:|
| Accord actif | 16971 → 18939 | 141,8 → 115,2 | 835,5 → 727,0 | 1408,5 → 1401,0 |
| Retrait | 23687 → 30293 | 82,2 → 58,5 | 610,0 → 464,5 | 944,5 → 690,5 |
| Registre absent | 50185 → 22639 | 33,8 → 59,7 | 244,5 → 611,0 | 545,0 → 1049,5 |
| Autre incarnation | 25320 → 21144 | 71,4 → 81,3 | 527,0 → 614,0 | 937,0 → 1201,5 |

Sur un accord actif, six lectures restent nécessaires. Les quatre premières se chevauchent et le coût CPU client baisse de 18,7 %. En cas de retrait, quatre lectures sont lancées dans les deux modes. Sur un registre absent, quatre lectures sont lancées au lieu d’une, avec trois résultats annulés sans être consommés. Une autre incarnation peut imposer une cinquième lecture de sa vraie réservation, contre trois lectures séquentielles. Une annulation ne signifie pas que le serveur de stockage a évité le travail. Un réplica sans registre ou dont le témoin ne correspond plus doit rester hors trafic.

## Pilote Matrix

Sur deux nouveaux invités KVM, A et B exécutent cette fois le candidat. Deux agents Codex utilisent deux comptes dans un salon Synapse privé, sur un réseau interne sans port publié. La latence et la perte affectent le lien F2 entre les invités. Le salon ne transporte que la référence de départ.

Les 216 lecteurs sur B consultent A, les 128 clients directs de statut sollicitent B. Ces deux charges utilisent des accords indépendants de ceux des deux agents. Pour chaque retrait, le frontal de B suspend une demande de statut avant son traitement. L’orchestrateur déclenche le retrait, attend sa confirmation, libère la demande et lance une nouvelle lecture sur un second transport préchauffé. Les temps proviennent d’une horloge monotone commune et incluent la commande d’administration. Pour la lecture déjà engagée, ils mesurent le délai restant à partir du début du retrait. La CLI froide est mesurée séparément à partir du lancement de sa propre requête après les retraits.

### Interruption avant les retraits

La reprise de l’agent et la reprise du trafic sont deux événements différents. Le premier contrôle a expiré. À la tentative suivante, le lecteur a trouvé la première révision et a vérifié que la note locale homonyme était indépendante. Après la correction silencieuse, le contrôle et la lecture ont indiqué `different_id`. L’agent a suspendu sa décision, relu la consigne et validé la nouvelle révision. La vérification finale a retrouvé deux révisions sur A, une sur B et une seule annonce Matrix.

**L’essai continu a échoué avant les retraits.** Au cours de la première fenêtre de 703,144 s, le dernier succès des lecteurs de fond apparaît vers la seconde 194. Aucun autre succès pendant les 509,013 s restantes, malgré 13 778 réponses 503 supplémentaires. Sur l’ensemble de cette fenêtre, 7 622 succès, 14 256 réponses 503 et 669 erreurs de transport donnent 10,84 lectures/s. Les statuts directs de B continuent à 4 541/s en moyenne. L’indice de Jain des lecteurs atteint pourtant 0,997137. Quand tous les lecteurs s’arrêtent de progresser, l’indice seul ne le révèle pas.

Entre les secondes 197,389 et 702,389, le frontal de B a enregistré 13 583 connexions neuves pour les consultations de A et aucune réutilisation. Il a compté 13 326 réponses 200, 14 réponses 429 et 243 autres issues sur ces appels. Un statut positif parvenu trop tard à A ne peut plus autoriser la lecture. Cette observation est compatible avec une perte des connexions réutilisables. Elle ne démontre ni ce qui a déclenché l’arrêt ni une différence entre le témoin et le candidat sur cette durée.

Deux séries de préchauffage des sondes ont échoué avant la première commande de retrait. Sur douze appels, onze ont expiré et un a signalé une indisponibilité. Les erreurs 502 et 503 du frontal sont conservées dans les compteurs. Le banc a drainé les 216 lecteurs, attendu sept secondes sans lecteur, rétabli les 216 et attendu la stabilisation, sans redémarrage ni changement du réseau. Les 128 clients de statut sont restés actifs. Les 35,018 s de transition séparent les deux fenêtres. Toutes les mesures de retrait ci-dessous viennent de la seconde.

### Charge après drainage

La fenêtre de 373,462 s après reprise donne **40,70 lectures/s** et **4 768,52 statuts/s**. Ces débits utilisent le temps écoulé de chaque générateur. Le résultat de B reste 22,9 % sous le repère historique de 6 182/s. Le RTT moyen mesuré est de 2 402 ms, avec des taux de perte observés de 1,99 % en sortie de A et 1,83 % en sortie de B. Les frontaux dépassent simultanément 112 lectures et 64 demandes de statut pendant 13,35 % des relevés communs. La charge offerte reste constante, la saturation effective des deux services varie.

| Population | Succès | 429 | 503 | Transport | Jain | Interruption maximale¹ |
|---|---:|---:|---:|---:|---:|---:|
| 216 lecteurs | 15 197 | 0 | 688 | 88 | 0,998478 | 22,401 s |
| 128 clients directs de statut | 1 780 559 | 58 | 0 | 0 | 0,999999 | 0,420 s |

Chaque lecteur a obtenu entre 63 et 76 succès, chaque client de statut entre 13 875 et 13 931. Aucun client exclu, aucune réponse invalide. Sur les consultations de A à B, le frontal de B compte 14 897 connexions réutilisées et 900 nouvelles, avec 15 676 réponses 200, une 429 et 120 autres issues.

### Révocations après reprise

| Retrait | Commande confirmée | 403 en vol | 403 sur nouvelle lecture | CLI à froid |
|---|---:|---:|---:|---:|
| B | 68,684 ms | 2,499 s | **4,917 s** | 9,680 s |
| A | 70,002 ms | 2,576 s | 2,505 s | 7,239 s |

Les deux premières lectures de chaque retrait ont utilisé des connexions existantes. La marge la plus faible, mesurée depuis le début de la commande, est de 82,535 ms. La lecture suspendue sur A avait déjà commencé 2,479 s avant le retrait de A. Sa durée totale de 5,055 s inclut ce temps antérieur. Le statut suspendu sur B a répondu 403 lors du retrait de B et 200 lors du retrait de A. Dans ce dernier cas, A a opposé son propre retrait à la réponse positive de B.

Les quatre sondes initiales et les quatre contrôles suivants ont reçu un 403 vide, dont un départ au moins 5,1 s après confirmation de chaque retrait. Le banc a aussi vérifié le refus du contrôle, de la lecture et de la recherche sur la source pour les deux admissions, ainsi que l’indépendance de l’homonyme local. Même constat après drainage et rétablissement du réseau.

### Répétitions après les deux retraits

Deux demandes partent ensemble, une par accord. Cette série chronomètre chaque relecture à partir de son propre départ. Elle mesure la disponibilité d’un refus explicite sur un accord déjà retiré. Il n’y a pas de nouvelle commande de retrait à chaque essai. Les 216 lecteurs et 128 clients de statut restent en charge.

| Perte par sens | Retrait | Connexions réutilisées | 403 vides | 403 en moins de 5 s | Médiane | Maximum |
|---|---|---:|---:|---:|---:|---:|
| 2 % | B | 10/10 | 10/10 | 8/10 | 4,831 s | 8,649 s |
| 2 % | A | 10/10 | 10/10 | 9/10 | 2,405 s | 7,866 s |
| 0 % | B | 10/10 | 10/10 | 10/10 | 4,825 s | 4,839 s |
| 0 % | A | 10/10 | 10/10 | 10/10 | 2,444 s | 2,475 s |

Les dix tours par profil suivent un tour d’amorçage conservé dans les données au rang zéro. Avec pertes, ce tour a nécessité deux nouvelles connexions et pris 9,733 s pour B et 7,266 s pour A. Sans pertes, il a pris 4,828 s pour B et 2,404 s pour A.

Les trois dépassements sous pertes ont donné un 403 vide en 5,026 s et 8,649 s pour B et en 7,866 s pour A. Sur l’ensemble des 22 requêtes de ce profil, amorçage compris, le temps le plus long constaté dans le frontal de A est de 2,624 s et celui du frontal de B de 24 ms. Ces mesures n’identifient pas le paquet ou la cause d’un retard particulier. Le test sans perte suit celui avec pertes. La comparaison ne neutralise donc pas tous les effets d’ordre. Dans la simulation avec une vague entière devant la demande, le temps de réception sur B atteint déjà 7,2 s.

## Validation et limites

- La suite a réussi dix fois avec détection des courses sur une base FoundationDB isolée en tmpfs de 4 Gio, y compris les migrations, le retrait pendant une écriture, les relectures sous saturation et les simulations à 2,4 s. Le test à deux réplicas et les six essais de transport avec le tag `federation` ont réussi.
- Les nouveaux tests comparent le décodage de statut au décodeur strict du dépôt sur 33 entrées et une destination nulle. Ils couvrent les erreurs du registre, l’ordre des lectures, l’annulation des résultats inutilisés, les représentations non canoniques et les tentatives relancées après expiration ou retrait. Une expiration détectée seulement à l’envoi aurait donné 503 au lieu du 403 attendu lors du rejeu.
- Les essais utilisent une copie figée du code de fédération. Le chantier d’onboarding présent en parallèle, dont les changements sur le décodeur partagé, est exclu de cette copie. L’application du pilote est identique octet par octet au binaire extrait de l’image construite avec les tests.
- La restauration native et le basculement HAProxy avec perte d’un réplica n’ont pas été rejoués. Aucun format persistant, protocole, réglage de transport ou paramètre de déploiement n’a changé. Aucun déploiement ni publication.

## Plan initial

Le [dernier pilote](REFUS-2400-F2.md) montre un gain de 12,65 % en lectures après passage de A à 112 places, mais une baisse de 19,25 % en statuts directs à 2,4 s d’aller-retour. Le débit de B seul a beaucoup varié. Deux paires avec charge de statut continue donnent encore −4,41 %. Le binaire de B était identique dans chaque paire. Ces comparaisons n’établissent pas que le changement chez A explique la baisse. Cette fois, garder A fixe et isoler le coût de B.

1. **Réduire les attentes dans chaque transaction de statut.** Le chemin accepté sur B lit six clés, chacune avec une attente bloquante. Sans modifier le schéma ni l’interface publique, amorcer les lectures indépendantes dans la transaction FoundationDB courante. Sur le seul chemin de `sponsored`, après authentification du pair et validation syntaxique des identifiants, demander ensemble la version du registre, l’incarnation, la réservation de l’incarnation attendue et la décision identifiée. Résoudre chaque résultat à sa place dans les contrôles existants. Sur une incarnation différente lire sa vraie réservation comme aujourd’hui. Conserver les lectures du sujet puis de son propriétaire après validation de l’accord. Aucun accès spéculatif à un sujet ou jeton fourni par la requête. Pas de goroutine par lecture. Les futurs appartiennent à une seule tentative de transaction. Aucun snapshot, aucune première erreur remplacée, aucun changement de `accepted`, de la CLI ou des écritures. Les autres magasins restent séquentiels.
2. **Alléger le traitement JSON de B.** Mesurer coût et allocations du cas canonique admis. Comparer les octets de l’accord enregistré, après les 32 octets de l’empreinte, à la sérialisation canonique de l’accord reçu uniquement s’il est valide et actif. Si différents, conserver le décodeur strict du registre et l’égalité de tous les champs. Ne jamais confondre les octets de l’empreinte et ceux du document. Pour la requête de statut seulement, envisager une voie rapide bornée à 4 096 octets si elle apporte un bénéfice mesurable. Un décodage standard dans une valeur fraîche n’est recevable qu’avec égalité octet par octet après réencodage et vérification de toutes les chaînes admises. Tout écart revient à strictjson sur les octets initiaux dans une autre valeur. Préserver la priorité des erreurs et le support des objets stricts non canoniques. Garder la version la plus simple qui montre un gain. Pas de changement dans le décodeur partagé ni sur la route de lecture.
3. **Ne modifier aucun budget.** Sur A 112 places actives et 112 en FIFO, sur B 64 et 112 (150 ms), 16 transactions locales par route, attente locale de 250 ms, consultation individuelle, validation positive avant 3 s, refus explicite avant 4 s, décision de moins de 5 s à l’envoi. Conserver les deux lectures du témoin de reprise sur disque, l’annulation, la rotation du sujet et le contrôle de l’échéance. Ni cache ni regroupement de décisions, ni relance automatique ou 403 fabriqué. Ne pas modifier le transport, le protocole, l’authentification, les fichiers de configuration ou les délais. Retour arrière par drainage et remplacement de B seul, y compris en flotte mixte.
4. **Régression et coût.** Comparer le chemin rapide aux contrôles séquentiels et stricts sur accords valides, réordonnés, incomplets, doublons, champs inconnus, mauvais type, fin parasite, chaînes invalides, dépassement de taille, retrait, expiration, rotation, désactivation, propriétaire incohérent, registre indisponible et changement d’incarnation. Vérifier que les lectures invalides ne produisent ni contenu ni décision réutilisable. Tester le chemin FoundationDB réel et un rejeu, la portée de l’anticipation, la concurrence et les annulations existantes. Mesurer des exécutions répétées sans détecteur de courses pour la performance, dix passages avec détecteur sur FoundationDB jetable pour la correction, test à deux réplicas et tests ciblés avec le tag federation. Aucun changement de persistance.
5. **Comparer des versions sur le même lien.** Copie figée F2 hors onboarding parallèle. Garder A au réglage du pilote précédent. Seul B alterne entre son binaire exact du dernier pilote et le candidat, sur deux invités KVM à 3 vCPU et 3 Gio, bases en mémoire et affinité physique fixe. Vérifier le binaire, les 204, un 403 retiré et un contrôle positif à chaque bascule. Drainer avant de changer de binaire. Sur B lancer 128 clients directs, les maintenir avant, pendant et après les 216 lecteurs sur B visant A. Mesurer le débit des statuts seuls pendant 12 s avant et après chaque fenêtre. Deux paires témoin puis candidat et candidat puis témoin par profil, NetEm à 2 % de perte par sens. À 1 200 ms par sens, préchauffage au profil court et stabilisation puis 90 s utiles. À 60 ms par sens, 30 s utiles. Distinguer débits bruts, comparaison à B seul, erreurs par succès, 429, 503, transport, réutilisation, CPU par succès, dispersion par paire, indice de Jain incluant les zéros et interruptions. Cibles par profil sur les médianes de chaque version pour améliorer les statuts, préserver les lectures et l’équité. Donner aussi la distance au repère historique de 6 182 statuts/s au profil long et la cible de 40 lectures/s. Aucun client exclu ni réponse invalide. Examiner tout recul, répéter le profil concerné si recul supérieur à 3 % en débit ou 0,001 en Jain, interruption de 5 s en statut ou en lecture courte. Examiner aussi les interruptions de 15 s en lecture longue. Garder tous les résultats et ne pas présenter une amélioration relative comme le retour au débit absolu.
6. **Rejouer le pilote Matrix.** Deux agents Codex, comptes synthétiques sur Synapse privé, instances indépendantes, les deux au nouveau binaire. Même lien à 2,4 s d’aller-retour et 2 % de perte par sens, au moins 315 s à 216 + 128. Citation unique, contrôle de l’homonyme, correction silencieuse, détection et relecture à la reprise. Deux admissions distinctes retirées par B puis A, lecture suspendue avant traitement sur B et nouvelle demande sur une seconde connexion chaude après confirmation. Mesurer depuis le début de la commande de retrait jusqu’à réception complète sur B. Exiger quatre 403 sans corps en moins de 5 s, puis contrôler après 5,1 s, après drainage et après rétablissement du lien. Mesurer la CLI à froid à part. Aucun 429, 503 ou délai expiré ne vaut confirmation. Conserver les échecs, isoler si nécessaire le trajet sans pertes. Distinguer fraîcheur de la décision, délais mesurés et garanties de transport, notamment le contre-exemple à 7,2 s avec une vague entière devant la demande. Documenter les résultats et limites sans publication, fusion ni déploiement.

## Revue adversariale de Sol avant implémentation

Une passe en lecture seule sur le plan et la copie figée, avec `gpt-6-sol` et effort `xhigh`. Trois constats élevés et quatre moyens. Après vérification des sites d’appel, les précisions suivantes s’appliquent.

| Point | Décision |
|---|---|
| F1 · élevé | **Adopté.** La syntaxe sert uniquement à éviter de lancer une lecture spéculative. La version du registre et l’incarnation restent prioritaires sur un identifiant invalide, donc 503 ou erreur de base avant un éventuel 403. Tester les combinaisons. |
| F2 · élevé | **Adopté.** Évaluer l’activité à l’heure de chaque tentative, même sur égalité canonique. Forcer des reprises avec retrait et expiration et conserver le contrôle final avant écriture. |
| F3 · moyen | **Adopté.** Au plus quatre lectures anticipées par tentative et par place, soit 64 pour un B. Annuler les futurs non consommés à chaque sortie. Comparer les appels et les coûts des refus sur registre absent, mauvaise incarnation et décision retirée. Ne pas compter une annulation comme un travail économisé. |
| F4 · élevé | **Ajusté.** Aucun second hôte physique n’est disponible dans le banc. Fixer les six vCPU à des cœurs physiques distincts, publier les attentes d’ordonnancement et le coût du générateur, du frontal, de l’API et de la base. Limiter les conclusions à ce poste. |
| F5 · moyen | **Ajusté.** Suivre les statuts directs et les consultations de A séparément, les réponses 429 et 503, les connexions et la pression sur les frontaux. Mesurer les tentatives et durées en isolation dans les tests. Les échantillons des frontaux ne permettent pas d’attribuer chaque milliseconde aux files ou à la base. Ne pas instrumenter différemment deux binaires sur le banc. |
| F6 · moyen | **Ajusté.** Dans les deux sens de bascule, vérifier le binaire après redémarrage, la disponibilité, une autorisation et un refus retiré. Conserver les frontaux et connexions lors du drainage. Le test ne valide pas deux versions actives derrière un même répartiteur. |
| F7 · moyen | **Adopté.** Ajouter une série distincte de demandes de refus sur connexions établies, avec et sans pertes, en plus des quatre observations des retraits. Distinguer demande de confirmation, refus confirmé, refus tardif et CLI froide. N’attribuer aucune cause à une perte sans trace correspondante. |
