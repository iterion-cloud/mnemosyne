# F2 · Conserver les connexions et recevoir le refus avant cinq secondes

La [campagne suivante](RELECTURES-F2.md) traite les délais de la seconde vague en saturation.

## Résultats du 1er janvier 2027

**Les 96 retraits des 16 profils principaux ont donné un 403 vide en moins de cinq secondes, 48 sur chaque site.** Le maximum atteint 2,111 s chez A et 4,512 s chez B. Dans la [campagne avec la file FIFO et le plafond de deux connexions](EQUITE-F2.md), 93 retraits sur 96 tenaient cet objectif. La file, la détection de panne et le réseau restent dans le temps mesuré par le lecteur.

Sur ces 16 pannes, les 3 072 lecteurs cumulés reprennent avant 18 s, le dernier en 9,416 s. Les lectures valides passent de 62 530 à 63 098 et les 503 de fond de 1 160 à 166. Les interruptions sans réponse HTTP passent de 2 912 à 3 183. Les lecteurs reçoivent 20 réponses 429 contre 21 précédemment. Ces comparaisons portent sur des campagnes distinctes avec pertes et ordonnancement aléatoires.

### Les six pannes comparables à 2 400 ms et 5 % de pertes

Deux passages par profil, 18 s à pleine charge après la coupure. Le chiffre de chaque profil indique le nombre de réplicas par site et la lettre indique le site qui en perd un. La référence à 64 provient de [l’essai des connexions inactives](RETARDS-F2.md). La dernière reprise correspond à la première nouvelle lecture réussie par le dernier lecteur. Les 503 du tableau concernent la charge de fond, indépendamment des sondes de retrait.

| Mesure | 2 connexions, ancien délai | 64 connexions, ancien délai | 64 connexions, nouveau délai |
|---|---:|---:|---:|
| Lectures valides | 6 119 | 6 289 | 6 229 |
| HTTP 503 | 313 | 27 | 37 |
| HTTP 429 | 19 | 20 | 20 |
| Interruptions sans réponse | 714 | 738 | 724 |
| Réutilisation des connexions de statut | 27,47 % | 95,71 % | 96,21 % |
| Lecteurs ayant repris | 1 024 | 1 024 | 1 024 |
| Dernière reprise | 12,904 s | 9,514 s | 9,122 s |
| 403 avant 5 s chez A | 18 / 18 | 18 / 18 | 18 / 18 |
| 403 avant 5 s chez B | 18 / 18 | 16 / 18 | 18 / 18 |

| Profil avec 64 connexions | Lectures avant → après | 503 avant → après | Dernière reprise avant → après | 403 le plus lent chez B avant → après |
|---|---:|---:|---:|---:|
| 2A | 893 → 882 | 1 → 0 | 9,514 → 9,122 s | 4,660 → 4,462 s |
| 2B | 1 783 → 1 780 | 11 → 9 | 5,840 → 5,711 s | 3,032 → 3,126 s |
| 4B | 3 613 → 3 567 | 15 → 28 | 7,758 → 9,037 s | 5,581 → 4,244 s |

Le débit utile reste à environ 1 % de la référence à 64. La baisse des 503 face au plafond de deux atteint 88,2 %. Le profil 4B explique l’augmentation nette de dix 503 par rapport à la référence à 64. Sa dernière reprise se dégrade de 1,279 s. Deux passages ne permettent pas d’isoler une cause ni d’estimer une fréquence. Les pertes réelles sur les six fenêtres varient de 4,53 à 5,26 % vers B et de 4,63 à 5,32 % au retour.

Les refus observés sur ces six pannes n’ont pas nécessité la quatrième seconde de consultation. Le recul des retards dans cette campagne seule ne prouve donc pas l’effet du nouveau délai. Les essais à durée imposée ci-dessous vérifient séparément le mécanisme.

### Les 21 pannes et les deux vagues de contrôle

HAProxy 2.8.30 a détecté chaque panne en 324 à 661 ms. Les essais utilisent deux bases FoundationDB indépendantes sur tmpfs de 4 Gio chacune. Une préparation a été interrompue avant signal, faute d’état initial valide pour B0. Les 21 coupures ont été conservées. Les 3 840 lecteurs cumulés ont tous repris. Chaque lecteur a achevé au moins deux nouvelles lectures dans les fenêtres de 18 s, au moins dix dans celles de 60 s.

- **Vague immédiate.** Les 63 retraits de chaque côté donnent tous un 403 en moins de cinq secondes, au plus tard à 2,115 s chez A et 4,725 s chez B. Le délai inclut les nouvelles tentatives du lecteur après 319 interruptions sans réponse et huit 503 vides. Aucun de ces incidents ne compte comme un refus confirmé.
- **Vague à 5,1 s.** Les mêmes 126 droits donnent tous un 403 avant la clôture. Sur cette vague, 24 confirmations ont demandé au moins cinq secondes depuis le départ de leur propre première tentative, neuf chez A et quinze chez B. Le maximum est de 8,950 s. Ces 24 cas concernent la perte de A à deux réplicas et 2 400 ms. Seize ont d’abord obtenu un 429, les huit autres ont attendu en file puis obtenu directement un 403. La première confirmation après retrait et la latence de chaque lecture ultérieure sont deux objectifs distincts.
- **Contenu.** Aucune des 595 tentatives postérieures au retrait n’a livré de note. Sur 126 témoins en vol, 42 ont commencé à envoyer leur note avec une décision âgée d’au plus 4 951,255 ms, 42 bloqués au-delà de 5,05 s ont donné un 503 vide et les 42 liés au processus tué ont échoué sans note. Après retrait des perturbations, les 132 couples de réplicas survivants cumulés ont donné 792 refus et 132 lectures réussies sur un autre droit valide.

Le tableau suit l’ordre d’exécution. Les essais 1 à 16 couvrent la matrice principale, 17 à 19 sont les répétitions à forte dégradation et 20 à 21 les fenêtres de 60 s. « Prépa. » compte les préparations, y compris celle qui a abouti. Les colonnes A et B indiquent le plus tardif des trois premiers 403 de chaque côté. Le débit et les 503 concernent la charge de fond. Les lectures achevées après la clôture sont exclues de la reprise et du débit.

| Ordre | Profil | Délai (ms) | Pertes cibles (%) | Prépa. | A (s) | B (s) | Lectures/s | 503 | Dernière reprise (s) |
|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 4B | 2400 | 5 | 2 | 0,582 | 4,244 | 98,76 | 16 | 6,685 |
| 2 | 2B | 2400 | 5 | 1 | 1,140 | 3,050 | 49,71 | 4 | 5,545 |
| 3 | 2A | 2400 | 5 | 1 | 1,904 | 4,301 | 24,66 | 0 | 9,122 |
| 4 | 2A | 400 | 1 | 1 | 0,526 | 0,928 | 153,14 | 0 | 1,695 |
| 5 | 2A | 400 | 5 | 1 | 0,556 | 0,957 | 146,92 | 0 | 1,752 |
| 6 | 2A | 2400 | 1 | 1 | 2,046 | 4,448 | 24,50 | 0 | 9,272 |
| 7 | 2B | 400 | 1 | 1 | 0,004 | 0,988 | 305,89 | 55 | 1,106 |
| 8 | 2B | 400 | 5 | 1 | 0,050 | 0,736 | 293,37 | 40 | 2,135 |
| 9 | 2B | 2400 | 1 | 1 | 2,029 | 4,439 | 49,10 | 2 | 6,879 |
| 10 | 4A | 400 | 1 | 1 | 0,612 | 0,922 | 460,68 | 0 | 1,204 |
| 11 | 4A | 400 | 5 | 1 | 0,281 | 0,654 | 440,03 | 0 | 1,740 |
| 12 | 4A | 2400 | 1 | 1 | 2,111 | 4,512 | 83,15 | 0 | 4,972 |
| 13 | 4A | 2400 | 5 | 1 | 0,792 | 3,264 | 74,71 | 5 | 9,416 |
| 14 | 4B | 400 | 1 | 1 | 0,058 | 0,726 | 611,13 | 32 | 1,004 |
| 15 | 4B | 400 | 5 | 1 | 0,059 | 0,673 | 590,00 | 12 | 1,551 |
| 16 | 4B | 2400 | 1 | 1 | 2,045 | 2,413 | 98,76 | 0 | 6,894 |
| 17 | 2A | 2400 | 5 | 1 | 2,052 | 4,462 | 24,33 | 0 | 9,086 |
| 18 | 2B | 2400 | 5 | 1 | 0,758 | 3,126 | 49,16 | 5 | 5,711 |
| 19 | 4B | 2400 | 5 | 1 | 0,702 | 2,944 | 99,37 | 12 | 9,037 |
| 20 | 2A | 2400 | 1 | 1 | 1,983 | 4,385 | 25,88 | 0 | 9,240 |
| 21 | 2A | 2400 | 5 | 1 | 2,115 | 4,725 | 25,48 | 3 | 9,294 |

## Plan avant implémentation

L’[essai de référence](RETARDS-F2.md) avec 64 connexions inactives par hôte a mesuré 27 erreurs 503 de fond contre 313 avec deux. Avec quatre réplicas et perte de B, deux refus sont pourtant arrivés en 5,531 et 5,581 s. Les 40 et 77 ms de file étaient modestes. Après environ 770 ms pour obtenir la connexion et 2,4 s de délai simulé, l’échéance de trois secondes a interrompu le retour. Le client a dû recommencer.

1. Appliquer le plafond de 64 uniquement sur le transport des consultations de A vers chaque B. Utiliser le même réglage à la construction dans le service et dans les bancs, y compris le processus enfant. Préserver la limite de durée d’inactivité, les paramètres HTTPS, le client du lecteur, les 64 places actives par route, la file FIFO de 80 et l’attente maximale de 3,5 s. Prévoir le coût en descripteurs pour chaque parrain et chaque réplica. Aucun cache de décision, nouvel appel, envoi anticipé, priorité de sonde ou extension du protocole.
2. Distinguer une validation positive et l’observation d’un refus. Garder trois secondes strictes depuis le départ de décision pour obtenir et valider un accord complet. Permettre au seul refus HTTP 403 explicite de B de revenir jusqu’à quatre secondes strictes sur la même consultation. L’attente des en-têtes peut donc occuper une place une seconde de plus quand B est lent ou silencieux. Le 401 de B conserve sa conversion actuelle dans les trois secondes. Passé trois secondes, tout autre résultat reste indisponible. Aucune expiration, annulation, erreur, saturation, réponse ambiguë ou absence de réponse ne se transforme en refus explicite. À quatre secondes, renvoyer un 503 vide si le statut manque. Interrompre la lecture d’un corps positif dès trois secondes. Propager les annulations et délais plus courts. Ancrer les deux échéances sur la même horloge monotone que la décision. Garder les contrôles de date et l’expiration stricte à cinq secondes, y compris avant le premier envoi de contenu et sur rejeu transactionnel.
3. Couvrir les seuils à la nanoseconde, les numéros de réponse, les corps lents, le pair bloqué, l’annulation du lecteur, les statuts trop tardifs, l’absence de reçu ou de nouvelle consultation sur refus. Reproduire à horloge contrôlée le trajet de 3,17 s, sur lecture et recherche, et garder le contre-exemple d’un délai client supérieur à cinq secondes si la file ou la liaison bloquent. Tester l’isolation des transports et la compatibilité des versions mixtes. Ne jamais exploiter les en-têtes vus prématurément par la simulation.
4. Mesurer les deux côtés avec le réglage de service, sans remplacer ce réglage dans les tests. Même protocole HAProxy, injection sur les ports B, lecteurs, six retraits par panne, vagues immédiate et à 5,1 s. Rejouer les 16 profils de 18 s, les deux profils longs de 60 s et un deuxième passage des trois profils de référence à 2 400 ms et 5 % pour comparer six pannes aux six mesures historiques à 64. Aucun chevauchement de charge. Conserver toute panne et compter séparément toutes les préparations interrompues avant signal. Vérifier les chemins directs. Examiner les tentatives individuelles avec la file, la consultation et les interruptions. Refaire les témoins et une panne avec détection des courses, la suite sans base, l’intégration FoundationDB et les réplicas HTTP et MCP.
5. Critères bloquants de sûreté sur tous les essais. Aucun contenu sur une demande commencée après retrait, aucun accord positif obtenu en trois secondes ou plus, aucune note émise à cinq secondes ou plus, aucun contournement du contrôle des deux sites. Objectif de service distinct pour chaque retrait de la vague immédiate, recevoir un 403 vide strictement avant cinq secondes depuis la confirmation locale du retrait. Toute vague sans confirmation est un échec. Viser tous les lecteurs repris, une réutilisation supérieure à 90 % et des gains maintenus sur les six pannes comparables (débit utile à moins de 5 % de la référence à 64, erreurs 503 au plus un quart des 313 de la référence à deux, dernière reprise sous les 12,904 s de cette référence). Signaler chaque écart, l’effet des interruptions et la variabilité. En cas d’échec, diagnostiquer et retester en conservant les résultats antérieurs. Aucun engagement universel sur la livraison en cas de partition, perte de réponse ou attente en file excessive.
6. Documenter les budgets, le coût d’un pair silencieux, le dimensionnement, le déploiement progressif et le retour arrière. Les anciens A peuvent encore échouer à trois secondes. Aucun changement de stockage, de droits ou de gestion des identités, aucune publication ni mise en production.

## Revue adversariale du plan par Sol

Revue indépendante gpt-6-sol, effort xhigh, avant implémentation. Les cinq constats ont été vérifiés dans le code ou les résultats. Les décisions suivantes précisent les critères du plan.

| Constat | Gravité | Décision |
|---|---|---|
| F1. Comparaison trop indulgente | Élevée | Adopté. Comparer les six pannes aux six mesures à 64 par profil, puis globalement. Les références à préserver sont 6 289 lectures, 27 erreurs 503, 9,514 s pour la dernière reprise et 95,71 % de réutilisation. Chiffrer toute dégradation, même si les objectifs face à deux connexions sont atteints. |
| F2. Une panne peut passer sans refus à temps | Élevée | Adopté. Le test doit échouer sur une première vague à cinq secondes ou plus ou sur une vague sans 403. Conserver les traces, le drainage et la vérification des survivants après cet échec. |
| F3. Occupation des places avec un B silencieux | Moyenne | Adopté. Remplir les 64 places et les 80 attentes sous horloge contrôlée, vérifier les expirations et la reprise avec un droit valide puis retiré. Documenter les descripteurs pour plusieurs parrains. |
| F4. Construction différente du client en essai | Moyenne | Adopté. Partager la construction du transport de statut, contrôler le client de loadPeers et observer sa valeur effective dans le banc, enfant compris. |
| F5. Anciennes attentes à trois secondes | Faible | Adopté. Actualiser les deux tests d’absence de réponse. Conserver les trois secondes pour la validation complète d’un succès et les cinq secondes au premier envoi. |

## Mise en œuvre

[Le client de statut](../../peers.go) utilise le même constructeur que les autres clients HTTPS, puis fixe la limite de connexions inactives par hôte à 64 sur ce seul transport. Le [test du lecteur bilatéral](../../admission_network_test.go) vérifie séparément le transport issu de la configuration de A et celui du lecteur. Chaque demande conserve sa propre consultation. Une connexion existante ne dispense jamais de vérifier l’état de l’accord.

La consultation démarre avec une échéance absolue de quatre secondes ou celle du parent si elle est antérieure. À réception des en-têtes, A rejette toute réponse déjà hors délai ou annulée. Seul un 403 peut encore déterminer la réponse à partir de trois secondes. Pour un succès reçu plus tôt, A programme l’annulation de la lecture du corps à l’échéance positive et contrôle à nouveau le temps après validation. Le [gestionnaire de lecture](../../federated.go) conserve l’horloge initiale pour la transaction, ses rejouages et la première émission.

| État de la consultation chez A | Effet observé par le lecteur |
|---|---|
| 200 complet, valide, avant 3 s | La lecture doit encore passer les contrôles de A et la limite de 5 s. |
| 401 avant 3 s ou 403 avant 4 s | 403 vide |
| 200 ou 401 à partir de 3 s, 403 à partir de 4 s | 503 vide |
| Pair silencieux, saturé, réponse invalide ou transport en erreur | Pas de contenu. Si A peut encore répondre, 503 vide. |

Les [tests d’échéance](../../admission_status_test.go) placent les statuts à une nanoseconde de part et d’autre des limites et sur les limites elles-mêmes. Ils simulent un corps bloqué, un parent annulé et un transport qui répond malgré l’expiration. Le cas de 3,17 s reprend les deux trajets de 1,2 s et les 770 ms d’obtention de connexion. Il vérifie une lecture et une recherche sur le même protocole que B. L’ancienne limite HTTP est simulée sur le client de A pour l’essai de transition et de retour arrière.

### Contrôle HAProxy à durée imposée

Sur les 21 pannes, le plus long appel de statut ayant reçu les en-têtes 403 de B a duré 2,817 s. Pour exercer la quatrième seconde, un [essai complémentaire](../../admission_proxy_budget_test.go) a ajouté 3,17 s de délai aller-retour à deux consultations successives sur une même connexion vers B. Deux bases, deux serveurs HTTPS et le répartiteur TCP sont réels. Cette fois, la durée ajoutée est fixe, sans panne, charge concurrente ou perte de paquets. Cet essai reste en dehors des 21 mesures.

| Droit chez B | Réponse de B | Résultat chez le lecteur | Temps mesuré |
|---|---:|---|---:|
| Retiré | 403 | 403 vide | 3,231 s |
| Valide | 200 | 503 vide | 3,177 s |

Ni note ni reçu de lecture dans les deux cas. Le refus explicite arrivé dans la quatrième seconde évite une nouvelle tentative du client. L’accord arrivé dans cette même seconde ne permet plus de lire.

### Pair indisponible

Le [test du parrain silencieux](../../admission_slow_test.go) bloque 64 appels. Les 80 demandes en attente expirent après 3,5 s et une demande excédentaire reçoit immédiatement un 429. Les 64 appels finissent en 503 à quatre secondes. Aucune lecture n’est validée pendant la panne. La réouverture permet une lecture, puis le retrait de B donne un 403 sur le même gestionnaire. Voir le [dimensionnement et le retour arrière](OPERATIONS.md#dimensionner-et-mettre-à-jour-les-réplicas).

## Rejouer la campagne

Suivre le [banc HAProxy](HAPROXY-F2.md#rejouer-sur-linux-x86-64) avec deux bases jetables et conserver `-e TEST_F2_STATUS_IDLE=service` à la commande Docker. Cette option observe et vérifie le plafond effectif dans chaque A, y compris le processus enfant. Les options numériques 2 et 64 imposent une valeur expérimentale et ne reproduisent pas l’ancien délai de consultation. Le [détail des horodatages](RETARDS-F2.md#rejouer-et-lire-les-mesures) reste applicable.

Exécuter chaque profil séparément. Prévoir un passage de 18 s sur les 16 combinaisons de deux ou quatre réplicas par site, panne de A ou de B, 400 ou 2 400 ms de délai et 1 ou 5 % de pertes. Répéter à 2 400 ms et 5 % les deux pannes à deux réplicas puis la panne de B à quatre réplicas. Rejouer enfin les deux essais longs de 60 s à deux réplicas avec perte de A et 2 400 ms. Les pertes sont appliquées aux paquets sur les ports de B et le délai aux consultations de statut en deux moitiés. Un contrôle de santé TCP ou une ouverture de connexion ne subit pas le délai applicatif ajouté.

Dans cette campagne, le [banc](../../admission_proxy_test.go) marquait un échec si un retrait ne donne pas de 403 strictement avant cinq secondes depuis sa confirmation ou si la vague à 5,1 s ne reçoit aucun 403 avant sa clôture. Les deux vagues portent sur les mêmes droits. Les tentatives qui précèdent le premier 403 comptent dans son délai. Conserver les échecs après signal avec les résultats de charge et le contrôle de tous les chemins survivants. Reprendre uniquement les préparations interrompues avant le signal.

Pour le contrôle à durée imposée, utiliser séparément le sélecteur `-run "^TestF2ProxyBudget$"` avec `-race`, les deux bases et HAProxy. Aucune capacité réseau supplémentaire n’est nécessaire pour ce contrôle.

## Vérifications

- La campagne de charge s’est déroulée sans détecteur de courses. Avec `-race`, la bascule pilotée et la panne détectée par HAProxy ont réussi à deux réplicas avec perte de A, délai de 400 ms et pertes de 1 %. Les onze scénarios de référence et les limites à la nanoseconde avant, à et après cinq secondes, avec et sans attente préalable, ont réussi.
- Dix passages d’intégration FoundationDB ont réussi, y compris les migrations, les retraits en cours d’écriture et la saturation du parrain. L’essai HTTP et MCP à deux réplicas a réussi. Le contrôle de restauration native a été ignoré, le registre et le stockage restent inchangés.
- Les deux ajouts après le lancement de la campagne concernent uniquement les tests de transition et de durée imposée. Sur la copie finale, `go vet` et la suite Go sans base avec le tag `federation` et `-race` ont réussi. Les tests de statut ont aussi réussi cinq fois avec `-race`, ainsi que le contrôle HAProxy à durée imposée. Les conteneurs et le réseau jetables ont été retirés.
