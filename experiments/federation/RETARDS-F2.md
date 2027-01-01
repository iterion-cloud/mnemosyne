# F2 · Délai du refus quand B est dégradé

Cette campagne précède le [changement du délai de réception des refus](REFUS-F2.md). Elle utilise l’ancienne échéance unique de trois secondes.

**Décision du 1er janvier 2027.** Conserver le réglage de deux connexions inactives par hôte. Sur les douze pannes, les lectures lancées après confirmation du retrait n’ont livré aucune note. Les décisions déjà prises ont toutes respecté la limite d’émission de cinq secondes. Le plafond de 64 améliore la reprise et réduit les erreurs de fond, mais deux des 18 retraits chez B dépassent cinq secondes avant réception du 403. Les deux retards se produisent sur le même profil, dans les deux ordres d’essai.

## Comparaison des deux réglages

Six pannes par réglage avec HAProxy 2.8.30 en mode TCP, deux bases FoundationDB indépendantes sur tmpfs de 4 Gio chacune, 128 ou 256 lecteurs par essai et un délai applicatif de 2 400 ms. Les pertes mesurées autour des fenêtres de panne vont de 4,36 % à 5,58 % vers B et de 4,23 % à 5,21 % au retour. HAProxy a détecté les pannes entre 396 et 826 ms après le signal.

| Indicateur | 2 inactives par hôte | 64 inactives par hôte |
|---|---:|---:|
| Lecteurs ayant repris avant 18 s | 1 024 / 1 024 | 1 024 / 1 024 |
| Dernière reprise, pire essai | 12,904 s | 9,514 s |
| Lectures de fond valides | 6 119 | 6 289 |
| 503 sur la charge de fond | 313 | 27 |
| 429 sur la charge de fond | 19 | 20 |
| Interruptions sans réponse sur la charge de fond | 714 | 738 |
| Part de réutilisation des connexions de statut | 27,47 % | 95,71 % |
| Nouvelles sessions HAProxy vers B après détection jusqu’à la fin du drainage | 6 080 | 339 |
| Retraits chez A avec 403 avant 5 s | 18 / 18 | 18 / 18 |
| Retraits chez B avec 403 avant 5 s | 18 / 18 | 16 / 18 |
| 403 les plus tardifs chez A puis chez B, vague immédiate | 2,334 s et 4,736 s | 2,262 s et 5,581 s |
| Vagues à 5,1 s avec 403 avant la clôture | 36 / 36 | 36 / 36 |
| Préparations interrompues avant panne | 5 / 11 | 0 / 6 |

Les cinq échecs de préparation viennent d’un 503 reçu par un témoin avant d’atteindre sa barrière. Ces essais n’ont subi aucune coupure. Les douze coupures effectives sont toutes comptées. Les 18 retraits de B qui aboutissent avant cinq secondes au plafond de deux ne suffisent pas à garantir ce résultat, comme le montrent les retards de la [campagne initiale](EQUITE-F2.md).

### Détail dans l’ordre d’exécution

Le chiffre du profil indique le nombre initial de réplicas par site et la lettre le site qui en perd un. Les deux colonnes de refus comptent chacune trois retraits. Le délai maximal de B concerne la vague immédiate. Le débit et les 503 concernent la charge de fond pendant les 18 s. La dernière reprise correspond à une nouvelle lecture réussie par le dernier lecteur à reprendre.

| Ordre | Profil | Plafond | Préparations | A < 5 s | B < 5 s | Max. B (s) | Lectures/s | 503 | Dernière reprise (s) |
|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 2A | 2 | 2 | 3 | 3 | 4,736 | 24,05 | 24 | 12,904 |
| 2 | 2A | 64 | 1 | 3 | 3 | 4,660 | 24,72 | 0 | 9,514 |
| 3 | 2B | 2 | 1 | 3 | 3 | 2,907 | 46,88 | 83 | 8,021 |
| 4 | 2B | 64 | 1 | 3 | 3 | 2,704 | 49,71 | 5 | 5,840 |
| 5 | 4B | 2 | 1 | 3 | 3 | 2,696 | 98,97 | 73 | 8,494 |
| 6 | 4B | 64 | 1 | 3 | 2 | 5,531 | 100,19 | 8 | 7,758 |
| 7 | 2A | 64 | 1 | 3 | 3 | 4,471 | 24,88 | 1 | 9,328 |
| 8 | 2A | 2 | 1 | 3 | 3 | 4,277 | 23,94 | 21 | 12,735 |
| 9 | 2B | 64 | 1 | 3 | 3 | 3,032 | 49,33 | 6 | 5,465 |
| 10 | 2B | 2 | 5 | 3 | 3 | 3,069 | 48,10 | 45 | 9,313 |
| 11 | 4B | 64 | 1 | 3 | 2 | 5,581 | 100,37 | 7 | 6,900 |
| 12 | 4B | 2 | 1 | 3 | 3 | 2,491 | 97,93 | 67 | 7,916 |

### Contrôles de révocation

Les 272 tentatives de relecture après retrait donnent 144 réponses 403 vides, deux 503 vides et 126 interruptions sans réponse. Aucune interruption ne vaut confirmation. Les 72 sondes de la deuxième vague obtiennent toutes directement un 403. Après suppression des perturbations, les 64 couples de réplicas survivants cumulés donnent 384 refus et 64 succès sur un droit témoin encore valide.

Les 24 témoins déjà autorisés, retenus jusqu’à 4,95 s, ont commencé à envoyer leur note avec une décision âgée d’au plus 4 951,291 ms. Les 24 retenus jusqu’à 5,05 s ont tous renvoyé un 503 vide. Les 24 lectures liées au processus tué ont été interrompues ou refusées sans contenu. Les mesures d’âge concernent le premier envoi de A. La fin de réception chez le lecteur peut être plus tardive.

## Question

Les [essais avec file FIFO](EQUITE-F2.md) comptent trois premiers 403 après cinq secondes, tous pour des retraits chez B à 2 400 ms et 5 % de pertes. Chaque série immédiate avait reçu un 503 vide. Les seules mesures de file par réplica ne permettent pas d’attribuer un délai à une demande. L’absence de note après retrait et la réception d’un 403 sont deux mesures distinctes.

## Protocole avant décision

1. Rejouer les trois profils concernés à 2 400 ms et 5 % de pertes, en perdant A ou B avec deux réplicas et B avec quatre. Garder les mêmes six retraits, délais, lectures témoins en vol, 128 ou 256 lecteurs, deux séries de sondes, HAProxy, injection NetEm et fenêtre de charge de 18 s. Reprendre uniquement les préparations qui échouent avant la panne.
2. Comparer le plafond actuel de deux connexions HTTP inactives par hôte et un plafond de 64 uniquement sur le transport des consultations de A vers B, y compris dans le processus enfant. Pas de modification du lecteur, du délai de 3 s, du contrôle des droits, du nombre de consultations ou des propriétés HTTPS. Garder la même file et les mêmes contrôles de validité. Pour chaque profil, effectuer deux passages par plafond en inversant l’ordre au second passage. Pas d’exécution simultanée. Noter les pertes réelles et les échecs de préparation.
3. Enregistrer pour chaque tentative de relecture le délai depuis la fin du retrait, l’attente dans la file et le temps de consultation du statut, la réponse intermédiaire éventuelle de B et le résultat client. Distinguer une connexion réutilisée d’une nouvelle connexion. Ne consigner que des durées, compteurs, codes et numéros de cas synthétiques. Ne pas utiliser les données privées pour corréler les demandes. Mesurer séparément la détection TCP et les erreurs avant réponse. Le délai applicatif est simulé autour du transport, les contrôles de santé et les nouvelles connexions ne subissent pas les 2 400 ms ajoutées.
4. Exiger zéro contenu sur chaque nouvelle demande après retrait, une décision de moins de cinq secondes pour tout envoi de note et les vérifications directes de tous les chemins survivants. Comparer les 403 avant cinq secondes, les 503, le débit et les lecteurs sans reprise. Aucune expiration ou erreur réseau ne vaut 403. Rejouer les frontières et la détection des courses.
5. Le candidat reste expérimental. Un plus grand nombre de connexions persistantes peut déséquilibrer le routage TCP et retenir jusqu’à 64 connexions inactives par parrain et par réplica. Écarter une généralisation si l’amélioration ne se répète pas, si une régression apparaît ou si le coût reste incertain. Aucun changement de production ou déploiement sur la seule base de ce pilote.

## Revue du plan par Sol

| Constat | Gravité | Décision avant essai |
|---|---|---|
| 1. Attribution des délais | Élevée | Suivre chaque tentative par un numéro local au test. Étendre l’observateur facultatif de file au contexte et aux entrées immédiates. Dater l’arrivée, la sortie de file, le début de la consultation, chaque demi-trajet, l’obtention de la connexion, les en-têtes de B, le premier envoi de A et la fin client. Le début de consultation approche le début de décision. En cas de 403, A ferme le corps de B sans le lire. |
| 2. Isolation des transports | Élevée | Régler seulement le client de statut de chaque A avant sa première utilisation. Passer le plafond à l’enfant par le canal privé du banc. |
| 3. Exposition à la réutilisation | Moyenne | Mesurer connexions obtenues, remises en réserve acceptées et refusées, sessions par serveur et destination des sondes. Le transport ne donne pas le nombre exact de connexions inactives à un instant donné. Une remise acceptée peut servir directement à une autre requête. |
| 4. Pertes effectives | Moyenne | Échantillonner NetEm par sens et par port avant panne, après les sondes puis à la fin de la charge. Ne pas attribuer une perte précise à une demande à partir des agrégats. |
| 5. Comparabilité | Moyenne | Conserver les deux vagues, les tentatives sans confirmation et les préparations interrompues. Deux passages par réglage et profil permettent un diagnostic exploratoire. Les pertes et les départs des lecteurs restent aléatoires. |
| 6. Preuve de révocation | Moyenne | Conserver les contrôles du premier envoi des témoins, du corps de toutes les relectures et de chaque couple survivant après retrait des perturbations. Mesurer séparément la disponibilité du 403. |

## Rejouer et lire les mesures

Suivre la [préparation HAProxy sur Linux](HAPROXY-F2.md#rejouer-sur-linux-x86-64) dans la pile jetable à deux bases. Laisser `TEST_F2_LONG` désactivé. Ajouter `-e TEST_F2_STATUS_IDLE=2` ou `-e TEST_F2_STATUS_IDLE=64` à la commande Docker. Sans cette variable, le banc garde le transport habituel et désactive la mesure détaillée. Le [réglage expérimental](../../admission_proxy_pool_test.go) ne touche qu’au nombre de connexions inactives par hôte, sans plafond supplémentaire sur les connexions actives. Les deux valeurs sont explicites, 2 étant la valeur par défaut de Go pour ce transport.

Exécuter séparément les trois sélecteurs suivants, chacun avec 2 puis 64. Reprendre la même liste avec 64 puis 2. Vérifier le code de sortie et garder toutes les tentatives. Une préparation échouée avant `F2_LB_SIGNAL` et sans coupure ne remplace aucune mesure.

| Profil | Sélecteur de `go test -run` |
|---|---|
| 2 réplicas, panne A | `^TestF2Proxy$/^R2$/^KillA$/^RTT2400$/^Loss5$` |
| 2 réplicas, panne B | `^TestF2Proxy$/^R2$/^KillB$/^RTT2400$/^Loss5$` |
| 4 réplicas, panne B | `^TestF2Proxy$/^R4$/^KillB$/^RTT2400$/^Loss5$` |

Chaque coupure produit six lignes `F2_CUT`, douze `F2_LB_DENY` et autant de [lignes de tentative](../../admission_proxy_attempt_test.go) que d’appels du client. L’identifiant numérique de tentative est local au sous-test. Les deux vagues visent les mêmes six admissions, avec une date limite commune à 16 s après validation du retrait. Une interruption sans réponse porte le code 0. Une vague sans 403 est censurée à la clôture et garde `confirmed_ms=0`. La seconde vague ne peut jamais rattraper une cible manquée à cinq secondes.

Dans `F2_LB_ATTEMPT`, toutes les dates sont en millisecondes depuis la confirmation du retrait, sauf `wait_ms` qui est une durée. Une date ou un numéro de réplica à −1 indique une observation manquante. Les interruptions peuvent survenir avant l’arrivée sur A.

| Champs | Lecture |
|---|---|
| `start_ms`, `entry_ms`, `gate_ms`, `wait_ms` | Départ client, arrivée sur A, sortie de file, durée passée à attendre une place. La différence entre sortie et durée approche l’entrée en file. |
| `status_ms`, `sent_ms`, `got_ms` | Début du délai aller simulé après le contrôle local, fin de cette attente, obtention d’une connexion. L’horloge de décision du serveur commence légèrement avant `status_ms`. |
| `received_ms`, `headers_ms`, `b_http` | Arrivée sur un B survivant puis réception des en-têtes par le transport de A avant le délai retour simulé. Le code 0 signifie qu’aucun en-tête de B n’a été observé. |
| `status_end_ms`, `timeout`, `write_ms`, `end_ms` | Fin du transport simulé, échéance du contexte de statut, premier envoi de A et fin de lecture chez le client. Une erreur de transport peut interrompre une phase. |

Les [compteurs NetEm](../../admission_loss_test.go) et les compteurs de connexions sont cumulatifs. Utiliser les différences entre `before` et `end` pour approcher la fenêtre de panne. `probed` est relevé au retour des sondes et des témoins. Les sondages et la préparation des retraits ne coïncident pas à la microseconde avec le signal. Le taux de perte par sens est la somme des paquets perdus divisée par celle des paquets transmis ou perdus. Il inclut les contrôles TCP sur les ports de B. Le taux de réutilisation est la part de connexions réutilisées parmi les connexions obtenues par les A survivants. Les tentatives qui échouent avant d’obtenir une connexion en sont exclues.

## Comment un refus peut arriver après cinq secondes

Au sixième essai, quatre réplicas par site et un plafond de 64, HAProxy marque B3 indisponible 573 ms après le signal. La sonde immédiate du retrait chez B associé au témoin de 4 950 ms passe par A0. Les temps suivants partent de la confirmation du retrait, environ 34 ms après le signal.

| Événement | Temps depuis la confirmation |
|---|---:|
| Arrivée sur A0 | 4 ms |
| Attribution de la place après 40 ms en file | 44 ms |
| Fin du délai aller simulé | 1 245 ms |
| Obtention d’une connexion réutilisée | 2 015 ms |
| En-têtes 403 de B0 reçus par le transport du banc | 2 016 ms |
| Échéance de la consultation pendant le délai retour simulé, 503 vide reçu côté client | 3 046 ms |
| Deuxième tentative du client | 3 123 ms |
| 403 vide reçu par le client après consultation de B2 | 5 531 ms |

Les deux demi-trajets de 1 200 ms ne laissent que 600 ms dans la consultation de trois secondes pour obtenir la connexion et échanger avec B. Ici, l’obtention de la connexion a pris 770 ms. La trace établit ce délai sans en déterminer la cause TCP exacte. Le service n’a jamais eu le 403 de la première tentative à sa disposition avant l’échéance. Le banc l’a vu en amont du délai retour. Rien ne permet d’attribuer rétroactivement ce même mécanisme aux trois retards de la campagne précédente.

Au second passage du même profil, l’ordre des plafonds est inversé. Avec 64, une sonde chez B attend 77 ms en file, puis 766 ms pour obtenir une connexion réutilisée. Le transport observe les en-têtes 403 de B0 à 2 053 ms. Le client reçoit un 503 vide à 3 087 ms puis un 403 à 5 581 ms. Les deux retards se reproduisent sur des A différents. La mention « réutilisée » décrit la connexion obtenue et ne garantit pas qu’elle était disponible au début de la consultation.

Les [tests à horloge contrôlée](../../admission_gate_routes_test.go) distinguent deux cas après retrait chez B. Trois secondes en file suivies de 2,4 s de consultation donnent un 403 à 5,4 s. Une première réponse perdue produit un 503 à trois secondes. Le client qui attend ensuite 77 ms puis réussit une consultation de 2,4 s obtient son 403 à 5,477 s. Dans les deux cas, les réponses doivent rester vides et aucun reçu de lecture ne doit être écrit.

## Vérifications et portée

Le seul changement hors banc concerne [l’observateur facultatif de la file](../../admission_gate.go), désactivé en service. Les critères d’admission, la file, le transport utilisé en service, les droits et les échéances restent inchangés. Aucun cache de décision et aucune seconde consultation automatique n’ont été introduits.

Les contrôles suivants ont réussi sur copie figée avec les deux tests de régression ajoutés après le lancement de la campagne.

- Détection des courses sur la panne pilotée et la panne détectée par HAProxy avec le plafond expérimental de 64 pour HAProxy, deux réplicas, perte de A, 400 ms et 1 % de pertes. Onze scénarios de référence et limites à 5 s moins 1 ns, 5 s et 5 s plus 1 ns, avec et sans attente préalable.
- `go vet` et suite Go avec le tag `federation`, sans base et avec détection des courses. Dix passages d’intégration FoundationDB avec détection des courses, dont la migration, la révocation en cours d’écriture et les deux nouveaux tests. Essai HTTP et MCP à deux réplicas réussi.
- Contrôle des tableaux, des liens, du format Go et de la cohérence des horodatages. Retrait des cinq conteneurs et du réseau créés pour le pilote. Restauration native ignorée, car le stockage et le registre restent inchangés.

La campagne porte sur trois profils choisis après observation de retards. Les deux passages ne suffisent pas à estimer la fréquence de ces retards en production. L’objectif mesurable côté serveur reste le blocage des nouvelles lectures et l’expiration des décisions au premier envoi. Un 403 garanti au lecteur en moins de cinq secondes demanderait aussi de borner la file, les délais de transport et les éventuelles nouvelles tentatives du client.
