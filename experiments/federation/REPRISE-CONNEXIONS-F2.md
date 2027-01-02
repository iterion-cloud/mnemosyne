# F2 · Reprise des consultations de A après perte des connexions

**Les lectures reprennent sans drainage après les trois fermetures imposées. La disponibilité sous charge et le délai des 403 restent insuffisants.** Le témoin n’a pas rétabli le débit en 87 s lors des deux essais comparatifs. Le candidat a confirmé la reprise en 25,9 et 21,7 s, puis en 26,7 s pendant le pilote Matrix. Le seuil de reprise comprend quinze secondes de confirmation.

Le pilote Matrix a duré 715 s à charge continue. Les deux agents ont pu se transmettre la référence et détecter la correction silencieuse. Les lectures autorisées ont connu plusieurs interruptions plus courtes. Un seul des quatre contrôles au moment des retraits a reçu un 403 en moins de cinq secondes. Aucun contenu de note observé sur les sondes après retrait.

**Décision proposée.** Garder le candidat en expérimentation. Avant toute livraison, isoler la variabilité CPU, comparer sur plusieurs séquences alternées à charge identique et suivre le débit minimum sur des fenêtres glissantes après la reprise. En particulier, mesurer séparément l’attente d’une connexion sur A, le délai de confirmation de la commande et le transport du refus jusqu’au lecteur. Le plafond de cinq secondes sur l’âge d’une décision à l’envoi ne borne pas le temps de réception d’un 403 par le lecteur.

## Ce qui change sur A

Pendant une ouverture lente, le délai de la consultation continue à courir. À 2,4 s d’aller-retour, une connexion qui arrive 800 ms après le début du contrôle ne laisse déjà plus le temps d’obtenir un 200 en moins de trois secondes. Sous charge, la demande suivante peut rencontrer le même problème.

Le transport de statut conserve jusqu’à 112 connexions par parrain et par réplica, désormais ouvertures comprises. Si une tentative d’ouverture échoue sans connexion obtenue après au moins trois secondes, A passe en reprise pour ce parrain. Il fait de même si une connexion **neuve** a pris au moins 500 ms et que la consultation échoue ou reçoit un 200 hors budget. Une attente sans tentative d’ouverture, une connexion réutilisée, un refus explicite ou une annulation du parent ne suffisent pas à déclencher cet état.

Pendant 15 s, les nouveaux contrôles qui attendent encore une connexion à 400 ms reçoivent un 503 vide. Le transport HTTP de Go peut achever une ouverture pour une autre demande. Chaque lecture refait les deux validations sous ses propres droits. L’état partagé par les copies du pair ne contient qu’une échéance locale. Aucun POST supplémentaire n’est émis par le mécanisme de reprise. Les bases, les files d’admission et la configuration des pairs restent identiques.

**Compromis.** La reprise peut augmenter brièvement les 503, y compris pour un autre accord du même parrain. Une demande isolée sur un lien lent ne bénéficie pas forcément d’une connexion réutilisable. Une ouverture TCP et la négociation peuvent durer jusqu’à six secondes chacune. Ces limites n’allongent aucune fenêtre de décision. Le contrôle positif reste limité à trois secondes, le 403 distant à quatre, la décision à moins de cinq secondes au moment de l’envoi.

## Banc de comparaison

Deux paires successives d’invités KVM sur un même poste, trois vCPU placés sur des cœurs physiques distincts par invité, 3 Gio de mémoire et une base FoundationDB en mémoire par site. B conserve le binaire du pilote précédent. Seul A change de version. Les deux versions sont mesurées successivement, témoin puis candidat. Les cœurs ne sont pas exclusifs et d’autres travaux, dont la compilation et les tests, ont partagé le poste. Les variations de disponibilité CPU limitent les comparaisons de capacité.

Le générateur situé sur B utilise 216 lecteurs visant A et 128 clients de statut visant directement B. Une demande à la fois par client. Les deux charges concernent des accords distincts. Les 128 clients directs restent sur la boucle locale de B. Le délai et les pertes concernent le trajet des lecteurs vers A et celui des consultations de A vers B.

- Démarrage à froid à 1 200 ms par sens, sans perte, sur 42 s. Les deux transports des lectures commencent à froid.
- Profil court à 60 ms et 2 % de perte par sens, sur 30 s après stabilisation.
- Deux passages à 1 200 ms et 2 % de perte par sens. Retour intermédiaire au lien court. À chaque passage, 32 s de référence après stabilisation puis fermeture simultanée des connexions entrantes de A au frontal de B. L’injection sélectionne les sockets par l’adresse de A sur le lien privé, y compris celles en cours d’ouverture. Les connexions locales sur B et le frontal des lecteurs sur A restent en place. Observation pendant 87 s sans changement de charge, dont une fenêtre finale de 41 s à partir de la seconde 46.

La cible de 45 s inclut la confirmation du retour à au moins 32 lectures/s en moyenne pendant 15 s avec au moins un succès par intervalle d’environ une seconde. La reprise est datée à la fin de la fenêtre. Un succès isolé peut appartenir à une lecture déjà en vol. L’indice de Jain compare les succès de tous les clients, y compris ceux à zéro. Il est indéfini lorsque tous sont à zéro. Les interruptions individuelles sont bornées à partir de relevés espacés d’environ 100 ms et incluent les bords. Les mesures de disponibilité globale utilisent les relevés d’environ une seconde.

## Résultats des fermetures

La colonne « Fermées » compte les sockets effectivement fermées au frontal de B. Les 112 places de lecture de A ne bornaient pas les ouvertures détachées du témoin. Les fermetures ont donc touché des nombres différents de sockets selon le passage. Le seuil est mesuré depuis la fermeture. Les quatre dernières colonnes décrivent les 41 dernières secondes, les deux dernières comptent les consultations vues par le frontal de B sur connexion neuve ou réutilisée.

| Version | Essai | Fermées | Seuil de reprise | Lectures/s | Lecteurs sans succès | Nouvelles | Réutilisées |
|---|---:|---:|---:|---:|---:|---:|---:|
| Témoin | 1 | 187 | > 87 s | 0,00 | 216 | 1073 | 0 |
| Témoin | 2 | 114 | > 87 s | 0,00 | 216 | 1076 | 0 |
| Candidat | 1 | 98 | 25,86 s | 38,51 | 0 | 73 | 1556 |
| Candidat | 2 | 57 | 21,71 s | 27,13 | 0 | 187 | 1166 |

Les deux mesures du témoin sont censurées à 87 s. Elles montrent une absence de reprise pendant l’observation. Les deux reprises du candidat satisfont le critère de 45 s. **Ce critère ne signifie pas que le débit reste à ce niveau.** Le second passage redescend à zéro par moments et se termine pendant un de ces creux. La borne du plus long silence collectif sur les 87 s atteint 9,0 puis 11,0 s avec le candidat. Le pire débit sur une fenêtre d’au moins quinze secondes est respectivement de 9,53 et 7,60 lectures/s.

Sur la totalité des 87 s après chaque fermeture, les erreurs de transport des lecteurs restent dans les résultats. Pour la dernière colonne, la durée est en secondes.

| Version | Essai | Lectures valides | 429 | 503 | Erreurs lecteur | Erreurs statut direct | Interruption max./lecteur |
|---|---:|---:|---:|---:|---:|---:|---:|
| Témoin | 1 | 124 | 1 | 2287 | 110 | 0 | 87,101 |
| Témoin | 2 | 97 | 0 | 2297 | 113 | 0 | 87,199 |
| Candidat | 1 | 2951 | 0 | 690 | 46 | 0 | 27,700 |
| Candidat | 2 | 2038 | 0 | 1655 | 46 | 0 | 34,503 |

Les deux passages du candidat cumulent 4 989 succès et 2 345 réponses 503 contre 221 succès et 4 584 réponses 503 pour le témoin. Les deux clients de charge vérifient le contenu attendu avant de comptabiliser un succès. Aucun contenu invalide. Les 128 clients directs restent actifs sans erreur de transport pendant les fermetures.

### Débit et équité

| Version | Fenêtre | Lectures/s | Jain lectures | Statuts/s | Jain statuts | Attente CPU A / B |
|---|---|---:|---:|---:|---:|---:|
| Témoin | Froid | 5,69 | 0,571164 | 1868,38 | 0,999979 | 68,2 % / 34,2 % |
| Témoin | 120 ms | 474,10 | 0,997558 | 2752,47 | 0,999988 | 34,0 % / 10,1 % |
| Témoin | 2,4 s avant 1 | 35,59 | 0,971392 | 1568,98 | 0,999974 | 71,2 % / 30,3 % |
| Témoin | 2,4 s après 1 | 0,00 | — | 3013,58 | 0,999994 | 51,1 % / 13,5 % |
| Témoin | 2,4 s avant 2 | 39,91 | 0,977810 | 2759,77 | 0,999989 | 42,0 % / 13,0 % |
| Témoin | 2,4 s après 2 | 0,00 | — | 4102,98 | 0,999994 | 52,3 % / 6,9 % |
| Candidat | Froid | 17,57 | 0,979604 | 5521,75 | 0,999997 | 58,2 % / 2,6 % |
| Candidat | 120 ms | 591,18 | 0,998584 | 4877,04 | 0,999991 | 35,8 % / 4,0 % |
| Candidat | 2,4 s avant 1 | 32,16 | 0,967445 | 6310,75 | 0,999995 | 50,4 % / 1,2 % |
| Candidat | 2,4 s après 1 | 38,51 | 0,980112 | 5389,45 | 0,999995 | 50,1 % / 2,3 % |
| Candidat | 2,4 s avant 2 | 26,25 | 0,956844 | 4566,92 | 0,999992 | 57,0 % / 2,2 % |
| Candidat | 2,4 s après 2 | 27,13 | 0,974711 | 3028,13 | 0,999987 | 65,2 % / 19,3 % |

Sur lien court, les lectures et les statuts progressent avec une équité au moins comparable. À froid, le témoin laisse 74 lecteurs sans succès, le candidat aucun. Sur lien long **avant les fermetures**, les fenêtres de 32 s sont moins bonnes pour les lectures du candidat, avec un recul de 9,6 % puis 34,2 % et des pertes d’équité supérieures à 0,001. Les écarts dépassent les seuils d’examen. Le second passage se dégrade avant même l’injection. L’attente d’ordonnancement de A atteint 57 % sur cette fenêtre et 65 % dans les 41 dernières secondes. Cette attente mesure la fraction du temps de vCPU passé à attendre parmi le temps exécuté ou attendu. La première paire montre aussi un recul alors que l’attente de A baisse. Ces résultats ne permettent pas d’affirmer que le débit et l’équité en régime établi sont préservés.

## Pilote Matrix

Sur deux nouveaux invités KVM, les deux instances exécutent le candidat. Une autre session utilisant le réseau d’intégration après son nettoyage, Synapse a fonctionné sur sa seule boucle locale dans un conteneur sans réseau externe. Deux agents Codex utilisent deux comptes dans un salon privé. Le parcours des lectures F2 entre les invités est soumis à 2 % de perte par sens et 2,4 s d’aller-retour. Les messages Matrix restent locaux. Tous les accords et toutes les notes sont synthétiques.

Les 216 lecteurs et 128 clients de statut restent en activité du début à la fin de la fenêtre continue. La fermeture ciblée intervient après l’enregistrement du premier reçu. Le point de départ de la seconde fenêtre est fixé environ 45 s après la fermeture, indépendamment du débit à cet instant. Cette seconde fenêtre fait partie de la première.

### Correction

A a publié une unique référence. Avant le succès du contrôle initial, le client sur B a observé sept indisponibilités et un délai expiré. Le premier contrôle et la lecture réussis ont indiqué `same_id`. Après la correction silencieuse, le contrôle et la lecture ont indiqué `different_id`. Cette phase a nécessité de nouvelles tentatives après un contrôle et quatre lectures indisponibles. L’agent a suspendu sa décision, relu la consigne modifiée et validé un nouveau reçu. Les deux reçus correspondent aux deux révisions de A, avec la bonne filiation. L’homonyme de B conserve sa seule révision. Le salon contient toujours une seule référence.

### Progression sous charge

Le RTT moyen mesuré sur le profil dégradé est de 2402,6 ms. La fenêtre continue de 715,25 s a subi 1,97 % de perte en sortie de A et 1,91 % en sortie de B. L’attente CPU des vCPU atteint 60,4 % sur A et 15,9 % sur B. Les frontaux dépassent à la fois 112 lectures et 64 consultations de statut sur 44,71 % des relevés communs de 20 ms. Les deux charges restent actives sans que les deux services soient constamment saturés.

| Fenêtre | Population | Succès/s | 429 | 503 | Transport | Jain | Interruption max./client |
|---|---|---:|---:|---:|---:|---:|---:|
| Continue | Lectures | 27,05 | 80 | 11040 | 199 | 0,998292 | 99,600 s |
| Continue | Statuts directs | 2928,14 | 7402 | 0 | 0 | 1,000000 | 2,101 s |
| Après 45 s | Lectures | 30,45 | 32 | 4282 | 95 | 0,997241 | 50,199 s |
| Après 45 s | Statuts directs | 3189,17 | 555 | 0 | 0 | 0,999999 | 1,116 s |

Chaque lecteur a obtenu de 81 à 99 succès sur les 715 s. Après fermeture de 109 connexions, le seuil est confirmé en 26,744 s. Les 373,0 s finales comportent encore des rechutes. La borne du plus long silence collectif sur ces 373 s atteint 10,000 s, et le débit minimum sur une fenêtre d’au moins quinze secondes descend à 6,40 lectures/s. Sur les 715 s, la borne du plus long silence collectif est de 11,003 s. Les compteurs ne montrent aucune réponse de contenu invalide. L’indice de Jain de la fenêtre complète ne reflète pas ces interruptions simultanées.

Sur quinze épisodes d’environ cinq secondes ou plus sans succès collectif, huit précèdent la fermeture imposée. Ces épisodes cumulent 106 s et 5 773 réponses 503. Le frontal de B y compte 1 559 consultations sur une nouvelle connexion et 31 sur une connexion réutilisée, soit 1,9 % de réutilisation, contre 82,9 % sur l’ensemble de la fenêtre. Cette coïncidence donne une piste pour étudier les rechutes, sans en établir la cause. La borne individuelle la plus élevée atteint 99,6 s alors que la borne collective est de 11 s.

### Révocations

Pour chaque retrait, le frontal de B a suspendu une demande de statut avant son traitement. Après confirmation du retrait, le banc a libéré la demande et lancé une nouvelle lecture sur une seconde connexion établie. Les deux temps vont du début de la commande de retrait à la réception de la réponse sur B, sur la même horloge monotone. Pour la lecture en vol, le temps antérieur au retrait est donc exclu. La CLI sur connexion neuve part du début de sa propre requête, après les deux retraits.

| Retrait | Confirmation de la commande | Lecture en vol | Nouvelle lecture | CLI froide |
|---|---:|---|---|---|
| B | 257 ms | Expiration, 7,403 s après le retrait | 403 en 5,320 s | 403 en 9,696 s |
| A | 56 ms | 503 en 2,510 s | 403 en 3,486 s | 403 en 7,246 s |

**Une seule des quatre sondes a confirmé le refus avant cinq secondes.** Pour B, la commande elle-même a pris 257 ms. Un parcours de deux allers-retours de 2,4 s après sa confirmation consommerait donc déjà plus de cinq secondes, même sans autre attente. La lecture en vol a commencé 2,610 s avant le retrait et a expiré après 10,013 s de durée totale. Pour A, le 503 vide correspond à une indisponibilité. Une réponse explicite de B arrivée à temps ne garantit pas la réception d’un 403 par le lecteur.

L’automate a arrêté sa séquence de validation lorsque le décompte des 403 de B n’a pas concordé. Sur les sept tentatives du lecteur, contrôles ultérieurs compris, le frontal de A a inscrit cinq 403 vides. Le lecteur a confirmé deux refus, avec trois expirations et deux indisponibilités. Les données ne permettent pas d’associer chaque événement du frontal à une tentative expirée. Le retrait de B a été conservé et le second accord retiré séparément sur A. Pour A, les quatre réponses du frontal, un 503 et trois 403 vides, concordent avec les contrôles du lecteur. Aucun 200 ni corps de note observé sur les lectures de ces accords après retrait.

Le contrôle sponsor suspendu a rendu 403 pour le retrait de B et 200 pour le retrait de A. Les deux CLI à froid ont confirmé un refus après plus de cinq secondes. Pour les deux accords, une lecture partie plus de 5,1 s après confirmation de la commande a reçu un refus explicite.

### Contrôles répétés sur les accords déjà retirés

Après un tour d’amorçage par profil, dix demandes par site sont chronométrées depuis le départ de chaque lecture. Le banc n’a pas émis de nouvelle commande de retrait. Les colonnes de durée n’incluent que les 403 confirmés. Les indisponibilités comptent dans le dénominateur de dix essais.

| Perte par sens | Retrait | Connexions réutilisées | 403 vides | 403 en moins de 5 s | Médiane | Maximum |
|---|---|---:|---:|---:|---:|---:|
| 2 % | B | 10/10 | 5/10 | 3/10 | 4,946 s | 5,187 s |
| 2 % | A | 10/10 | 10/10 | 10/10 | 2,423 s | 2,602 s |
| 0 % | B | 10/10 | 10/10 | 10/10 | 4,843 s | 4,985 s |
| 0 % | A | 10/10 | 10/10 | 10/10 | 2,408 s | 2,512 s |

Avec pertes, les cinq indisponibilités sur l’accord retiré par B ont donné cinq 503 au frontal de A. Les deux 403 tardifs de ce groupe ont pris 5,187 et 5,036 s. Au frontal de B, on relève aussi un 502 vide, sans preuve suffisante pour l’associer à une tentative particulière. À latence identique sans perte, les vingt relectures ont reçu un 403 en moins de cinq secondes, avec seulement 15 ms de marge au pire. Cette comparaison dans un seul ordre ne suffit pas à isoler l’effet de la perte de paquets.

Après le drainage et le retour au lien initial, le banc a confirmé le refus du contrôle, de la lecture et de la recherche pour les deux accords, puis vérifié de nouveau les historiques, l’annonce unique et l’indépendance de l’homonyme.

## Contrôles de correction

- Revue du plan par Sol avant l’implémentation. Les sept points et leur traitement figurent à la fin de cette note.
- Dix passages avec détection des courses, sur FoundationDB isolée en tmpfs de 4 Gio. Migrations, révocation pendant une écriture, relectures sous saturation et nouveaux tests de reprise réussis. Test à deux réplicas réussi.
- Les tests en temps virtuel vérifient les arrivées tardives, le cas sans en-têtes, la priorité des annulations, les délais de la requête d’origine, les refus, la durée de l’état par parrain et la consultation suivante après retrait.
- Sept essais de transport avec le tag `federation` et le détecteur de courses sous Go 1.26. Le nouvel essai tient 112 ouvertures en attente, annule leurs demandes, vérifie le plafond puis laisse une demande distincte utiliser une connexion. Une seule consultation atteint le serveur. Cet essai et les tests ciblés de reprise ont également réussi avec Go 1.25.0 et le profil hybride compatible.
- Copie figée de la branche de travail F2, hors chantier parallèle d’onboarding. Les fichiers Go modifiés concordent avec la copie testée. L’essai utilise le binaire extrait de l’image construite avec les tests. La restauration native et le basculement HAProxy avec perte d’un réplica n’ont pas été rejoués. Aucun changement de format, aucune publication ni livraison.

## Plan initial

Le [pilote précédent](DEBIT-STATUT-B-F2.md) a connu 509 s sans lecture valide sous 216 lecteurs sur B visant A et 128 clients de statut directs sur B. B voyait des ouvertures sans réutilisation et renvoyait de nombreux 200. Un drainage des lecteurs a rétabli les lectures. Il reste à déterminer si A épuise sa réserve de connexions chaudes et ne peut pas la reconstituer. Ne pas attribuer l’incident au seul transport sans le reproduire.

1. **Reproduire.** Sur KVM, avec un B fixe au dernier binaire optimisé et le même binaire sur A comme témoin, passer à un lien à 2,4 s d’aller-retour, 2 % de perte par sens. Après stabilisation, forcer la fermeture des connexions de consultation A vers B au frontal de B, sans fermer les connexions des lecteurs ni des clients de statut locaux. Maintenir les deux charges sans drainage. Mesurer par seconde nouvelles connexions, réutilisations, 200 du frontal de B, lectures valides, erreurs, premier succès, pire interruption globale et individuelle, délai de retour à au moins 32 lectures/s sur 15 s. Contrôler le mécanisme aussi par un démarrage à froid sans perte.
2. **Borner les ouvertures de A.** Sur le transport de statut dédié par parrain, fixer MaxConnsPerHost à 112, comme le plafond des appels et de l’inactivité. Donner des limites explicites aux ouvertures TCP (8 s) et négociations TLS (8 s). En Go 1.26 Transport.getConn sépare déjà l’ouverture de l’annulation de la requête et dialConnFor remet dans le pool une connexion terminée quand son demandeur a disparu. Aucune ouverture manuelle, relance de POST, requête de préchauffage, modification du transport du lecteur, du protocole ou de TLS.
3. **Réserver du temps aux connexions en cours de création.** Chaque parrain sur A peut garder une seule échéance de reprise locale, partagée entre les copies de sponsorPeer, fondée sur une horloge monotone. Déclencher dix secondes de reprise si une consultation a attendu au moins trois secondes sans obtenir de connexion avant son échec, ou si une ouverture lente (plus de 500 ms) est suivie d’un 200 hors budget. Le détecter via httptrace.GotConn, y compris si le transport est instrumenté. Pas de réaction à un 403, une annulation du parent, des erreurs applicatives immédiates ni au seul délai du serveur sur connexion chaude. Pendant la reprise, annuler les nouvelles consultations toujours en attente de connexion à 400 ms depuis le début de la décision. Retourner 503. Le transport peut livrer ensuite la connexion à une autre demande partie plus récemment, avec son propre contrôle complet. Ni temporisation ni relance dans le gestionnaire. Aucun droit, élément d’accord ou contenu conservé. Pas de stock de demandes ou de goroutine persistante. Le mode expire, même sur service silencieux. Traiter les courses entre temporisateur, obtention de la connexion, annulation et retour de la requête. Ne pas pénaliser une connexion obtenue avant la limite par un temporisateur tardif.
4. **Invariants.** Décision positive toujours avant 3 s, 403 explicite avant 4 s, décision de moins de 5 s à l’envoi, sans déplacer l’origine des chronomètres. Aucun corps positif arrivé en retard ne sera consommé. Ne jamais fabriquer de 403. Conserver les fenêtres des parents, les contrôles de révocation, l’admission FIFO et les bornes locales sur les deux sites. La durée jusqu’au 403 reçu sur B reste une mesure séparée sous pertes. Les cas de 7,2 s avec attente et les aléas réseau interdisent de promettre cinq secondes à distance. Déploiement éventuel par remplacement de A seul après drainage, aucun état durable ni nouveau paramètre. Vérifier la compatibilité des tests et les routes de charge qui changent le transport.
5. **Tester.** Horloge virtuelle et transport contrôlé pour le déclenchement, l’expiration, les connexions réutilisées, les refus tardifs, l’annulation, la portée par parrain, le nombre de consultations, le rejet des contenus périmés et les courses. Vrai client de statut via HTTPS local, y compris ouverture tardive utilisable par une nouvelle demande. Dix passages avec détecteur de courses sur FoundationDB jetable en mémoire, smoke sur deux réplicas et tests ciblés avec le tag federation. Copie figée du code F2 excluant l’onboarding parallèle.
6. **Critères sur le banc.** Comparer le témoin et le candidat sur les mêmes deux invités, y compris le lien court à 120 ms avec pertes. Examiner l’attente CPU, les erreurs, les débits de statut et lecture, Jain avec les zéros, les écarts individuels et la disponibilité globale. Cible de rétablissement du débit sous 45 s après fermeture, aucun contenu invalide, aucun client exclu après stabilisation. Sur fenêtres stables, examiner tout recul dépassant 3 % en débit ou 0,001 en équité. Conserver les essais infructueux. Pilote avec deux agents Codex, Synapse privé, sites indépendants, 216 + 128 et lien à 2,4 s avec pertes. Plus de 315 s en régime rétabli sans pause des lecteurs, correction silencieuse et détection à la reprise, retrait par B puis A avec sonde en vol et sonde fraîche sur connexions établies. Quatre 403 vides visés en moins de 5 s. Mesurer à part les refus répétés et à froid, avec puis sans pertes. Aucun déploiement, publication ou fusion.

## Décisions après la revue de Sol

Revue de plan en lecture seule avec `gpt-6-sol`, effort `xhigh`. Deux points élevés et cinq moyens. Les précisions suivantes priment sur le plan initial.

| Point | Décision |
|---|---|
| F1 · élevé | **Adopté.** Les 112 places d’admission limitent déjà les lectures, mais les ouvertures détachées occupent aussi le plafond HTTP. Sans connexion obtenue, exiger un événement `ConnectStart` de la demande, en plus du délai. Tester l’attente seule et les connexions réutilisées. |
| F2 · élevé | **Adopté.** Considérer aussi l’échec du transport après obtention tardive d’une connexion neuve, même sans en-têtes. Ne pas déclencher sur une réutilisation, une annulation du parent ou un 403 confirmé. |
| F3 · moyen | **Adopté.** Partager un pointeur protégé par parrain, jamais une échéance copiée avec la valeur du pair. Tester copie, isolation et expiration. |
| F4 · moyen | **Adopté.** Borner séparément TCP et la négociation à 6 s chacun. La période de reprise dure 15 s, au-delà de leur somme. Les places occupées par une ouverture détachée restent comptées. Tester la libération sous une vague complète. |
| F5 · moyen | **Ajusté.** Go 1.26 est la cible du pilote et de l’image, déjà nécessaire au profil par défaut. Préserver la compatibilité des sources avec Go 1.25 et contrôler séparément le mécanisme de réutilisation avec cette version. |
| F6 · moyen | **Ajusté.** Le laboratoire KVM utilise un frontal Go par invité. Fermer au frontal B uniquement les connexions provenant de l’interface de A, sans arrêter le frontal. Le trafic direct de B est local. Contrôler les effectifs et les erreurs des clients pendant la fermeture. |
| F7 · moyen | **Ajusté.** Corréler l’obtention de la connexion, la réponse et la décision sur les essais déterministes du client de A. Sur KVM, garder les binaires exempts d’instrumentation de diagnostic et comparer les séries de succès utiles, de 503 et de réutilisations sur plusieurs fermetures. Les séries agrégées seules ne permettent pas d’établir la cause de la panne historique. |
