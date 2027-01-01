# F2 · Retirer une admission depuis chacun des deux sites

Plan et arbitrages du 1er janvier 2027. Ce lot porte sur la lecture en ligne de Mnémosyne entre opérateurs de confiance. Il ne dépend ni de Matrix, ni d’Agora, ni du programme qui pilote l’agent. Voir [la procédure des opérateurs](OPERATIONS.md) et [le guide du lecteur](CLIENT.md).

## 1. Contrat et responsabilités

A conserve les notes. B répond de l’identité de son agent. Le droit effectif est l’intersection des deux décisions à chaque requête. Un accord est un enregistrement immuable associant les incarnations de A et B, un sujet local actif chez B, un espace de A, le rôle unique `read`, une expiration UTC absolue à 24 heures au plus et un identifiant d’admission unique. Incarnations et admissions sont des identifiants opaques distincts de 32 chiffres hexadécimaux minuscules. Ne jamais les réattribuer. Une admission donne uniquement `read` et `search`, sans transit vers C, sans historique, flux, export, écriture ou session persistante.

Les opérateurs échangent cet accord hors bande. La CLI privée de B le parraine pour un sujet existant. Celle de A l’accepte avec l’empreinte d’un accès individuel neuf. Chaque partie peut retirer son accord même si l’autre est arrêtée. Aucune réactivation, prolongation ni modification en place. Le retour du même agent exige un nouvel identifiant, une nouvelle acceptation des deux côtés et un nouvel accès. Chez B, la désactivation ou la rotation du compte parrainé invalide le parrainage lié à la version initiale de son identité.

## 2. Stockage et compatibilité

- Utiliser des clés dédiées sous `access/` dans FoundationDB, compatibles avec le schéma 1, indépendantes de `kb2/`. Conserver l’identité de lecture dans le domaine F2, séparé des auteurs locaux. Aucun membre ou droit local n’est créé. Réserver définitivement l’empreinte chez A via le marqueur de retrait déjà compris des anciens serveurs. Ce compte ne doit pas servir sur les routes locales, y compris MCP. Les comptes F1 existants restent autonomes. Avant de basculer un mandat, l’opérateur retire et vérifie séparément tous ses anciens accès directs. Aucun rapprochement automatique de personnes ou de comptes étrangers.
- CLI privée `federation epoch` avec valeur courante attendue, `sponsor`, `accept`, `withdraw`. Les changements et leur audit sont atomiques. Une répétition exacte ne réactive jamais un retrait. Toute réutilisation incompatible est refusée. La base conserve les retraits et les anciennes incarnations. Aucun secret ni contenu de note dans un diagnostic. Les empreintes et les accords entrent par fichier protégé ou entrée standard.
- Un témoin d’incarnation fourni par l’opérateur hors des sauvegardes doit correspondre à la génération active du registre, vérifiée dans chaque transaction. Avant une restauration, isoler la base, arrêter les anciens réplicas, avancer ce témoin vers une incarnation neuve, restaurer, changer l’incarnation en base, réconcilier les retraits locaux et renouveler les accords des deux côtés. Un retour arrière fait à l’insu de l’opérateur avec témoin inchangé reste indétectable. Ne pas rouvrir dans ce cas. Aucune position de reprise F2 persistante.

## 3. Protocole en ligne

1. Activation explicite par configuration privée de chaque serveur, absente par défaut. Pairs autorisés par incarnation et direction. Adresse HTTPS de B fixée localement chez A, accès de service propre à la direction A vers B et distinct des accès de lecture. TLS 1.3, validation normale du serveur, groupe hybride du client F1, pas de redirection ni de proxy implicite. Seuls les points d’entrée requis sont publiés derrière le frontal. Une panne de pair ne doit pas épuiser les places réservées aux clients locaux.
2. Le lecteur confirme le profil, l’incarnation de A, son hôte, l’espace et l’admission. L’identifiant d’admission doit être le même dans le profil et la cible locale. La citation `mnemo/1` continue de désigner l’incarnation de A et la révision, sans droit de lecture. F1 reste sur `/v1/knowledge`. Pour F2, route distincte `POST /v2/knowledge`, entêtes d’origine et d’admission uniques, contrôlés à l’aller et au retour, y compris pour différencier une note absente d’une route inconnue. Aucun repli. Nouvelle vérification par page de recherche. Jeter les résultats partiels d’une origine en échec.
3. A filtre les demandes, authentifie l’accès individuel et vérifie son accord local. Il interroge ensuite B hors de toute transaction par `POST /v2/admission/status`. Envoyer uniquement l’accord et un identifiant aléatoire neuf par requête. Aucune coordonnée de note, requête de recherche ou identité d’accès du lecteur n’est transmise. B authentifie le pair, confirme l’accord exact, sa génération et son sujet actif en transaction. Il répond sur le même canal avec la décision, l’accord et l’identifiant de requête. Pas de cache ni de réutilisation entre requêtes. En cas de refus, réponse générique. Statut incomplet, incohérent, périmé ou indisponible, aucune note.
4. Fenêtre de retrait distant maximale visée de cinq secondes à partir du début de l’appel de A, bornée aussi par l’expiration de l’accord. A mesure localement le délai avec une horloge monotone. Les horloges civiles synchronisées des deux sites conditionnent l’expiration absolue. Un appel dont le contrôle chez B précède un retrait peut encore finir dans cette fenêtre. Aucun délai garanti de livraison réseau au lecteur.
5. Dans la transaction finale chez A, remettre le résultat à zéro à chaque essai, relire l’incarnation, l’accord, le droit et l’échéance puis réutiliser la logique de lecture de `service.go`. Écrire un reçu de décision sans contenu de note, borné à la requête, pour forcer le conflit avec un retrait concurrent. Recontrôler le délai avant de remettre la réponse. Aucune communication distante dans les transactions. Le retrait chez A devient effectif au commit, une lecture validée avant peut finir. Un résultat de commit incertain ne doit pas rendre un ancien résultat. En cas de doute, refaire la demande et les deux contrôles.

## 4. Validation et mise en service

- Vérifier les deux sens de retrait, refus d’écriture et de lecture locale avec l’accès fédéré, rotation et désactivation du sujet, expiration, réadmission, mauvais espace, mauvaise incarnation, mauvais pair, réponse incohérente, arrêt du pair et seconde page refusée. Utiliser des accords et notes fictifs.
- Tester deux services indépendants et le client, avec deux notes homonymes, première lecture puis correction. Couvrir les rejouages et commits incertains, le retrait concurrent sur FoundationDB, la restauration avec témoin avancé et la compatibilité des deux réplicas avec les anciens comptes. Exécuter tests Go avec détection des courses, analyse statique, pile isolée du dépôt et restauration native. Examiner les fichiers admis par la construction Docker.
- Déployer les serveurs compatibles avant d’activer les routes, confirmer la configuration de tous les réplicas et retirer les accès directs du mandat avant de distribuer les nouveaux profils. Pour revenir en arrière, retirer les accords, couper les routes F2, garder la CLI de retrait et les tombes. Aucune publication ou mise en production lors de cet essai.

## Revue contradictoire du plan

Deux sessions indépendantes de GPT-6 Sol en parallèle, effort xhigh. Ces arbitrages complètent le contrat ci-dessus.

| Avis sur les droits | Gravité | Décision |
|---|---|---|
| D1 | Haute | Adopté. Renvoyer les coordonnées effectivement lues dans le corps F2 et les comparer à la demande avant de livrer la note. [Le contrat F1](../../service.go#L58) ne les donne pas. |
| D2 | Haute | Adopté. Autoriser strictement les deux actions avant l’appel distant et avant la lecture. Le rôle local [couvre davantage d’actions](../../service.go#L183). Tester tous les refus. |
| D3 | Haute | Adopté. La [restauration du registre](../../README.md#operations) exige un relevé indépendant de tous les retraits, rotations, désactivations et réservations d’empreintes, y compris les ajouts F2 postérieurs au cliché. |
| D4 | Haute | Adopté. Le témoin externe est obligatoire pour servir le trafic. La commande privée de changement d’incarnation compare la valeur attendue à celle en base sans exiger la concordance préalable du témoin. Exécuter cette récupération hors trafic. |
| D5 | Moyenne | Ajusté. Le client conserve une entrée par origine et par profil. Une entrée F2 est limitée à un espace et une admission. Employer deux profils distincts pour deux admissions chez le même opérateur. Un même profil peut mélanger F1 et F2 pour des origines distinctes. |
| D6 | Moyenne | Ajusté. Un dernier reçu par admission, remplacé à chaque décision validée. Une lecture pure peut finir sur son ancien instantané, comme le précise [la décision sur les droits](../../docs/adr/0002-access-registry.md). Une mutation est donc nécessaire pour obtenir un conflit avec le retrait. |

| Avis sur le protocole | Gravité | Décision |
|---|---|---|
| P1 | Haute | Adopté avec D2. Interdire aussi les écritures, l’index et tous les flux sur la route fédérée. |
| P2 | Haute | Adopté avec D3. Une rotation et une désactivation postérieures au cliché doivent être réappliquées avant tout renouvellement. |
| P3 | Moyenne | Adopté. Contrôler l’heure UTC à chaque essai et avant remise. B date sa décision. A refuse un écart observé dépassant une seconde hors de l’intervalle de l’appel et garde une marge d’une seconde sur l’expiration. Le synchronisme des horloges reste un prérequis opérationnel. |
| P4 | Moyenne | Ajusté avec D6. Conserver le dernier reçu par admission, sans relire le reçu précédent. Vérifier la concurrence et le nombre de clés. La mesure du débit en charge relève d’un essai séparé. |
| P5 | Moyenne | Adopté au départ avec une limite de trois secondes pour tout l’appel. Depuis les [essais de refus](REFUS-F2.md), seul un 403 explicite peut encore établir le refus pendant la quatrième seconde. L’annulation du client reste prioritaire. |
| P6 | Moyenne | Adopté. Inclure les sources des deux commandes et des paquets internes dans le contexte Docker. Construire le lecteur et vérifier tous les paquets avec le détecteur de courses et `go vet` en complément de la suite racine. |

## Vérification de l’implémentation

Une relecture du code par GPT-6 Sol a relevé une ambiguïté sur le rejeu interne. Après une tentative de commit du reçu, le serveur revalide d’abord le droit local. Même si ce droit reste actif, il ne restitue aucune donnée lors du rejeu et exige une nouvelle demande. Cette nouvelle demande passe par les deux sites. Le [test de rejeu](../../federated_test.go) couvre un commit incertain, un délai dépassé et une expiration.

| Essai du 1er janvier 2027 | Résultat |
|---|---|
| [Lecteur réel sur deux serveurs HTTPS](../../admission_network_test.go), registres indépendants en mémoire | R1 reconnue, R2 détectée, deux homonymes distingués, retrait chez B, indisponibilité de B puis retrait chez A. |
| Go et Docker | Les deux commandes compilent. `go vet ./...`, `go test -race -count=1 -tags federation ./...`, formatage et vérifications des différences réussis. |
| [Retrait concurrent](../../admission_fdb_test.go) sur FoundationDB en mémoire (`tmpfs`) | Dix passages avec détection des courses. Le retrait pendant la lecture empêche la remise de la note. Migration, retrait pendant l’écriture et guide MCP validés aux dix passages. |
| [Deux réplicas](../../smoke.sh) | Contrats locaux MCP et HTTP, rejeu, index, métriques, changements de droits et historique inchangé validés. |
| [Restauration native](../../recovery.sh) sur deux bases jetables sur disque | Cible vide, préparation et vérification après restauration réussies. Un témoin avancé bloque la génération restaurée. L’ancienne admission reste refusée après rotation. |

Le [pilote Matrix en F2](PILOTE-MATRIX.md) a ensuite confirmé la reprise et les deux retraits avec deux agents Codex. Le retrait chez B a entraîné un refus du parrain. Après réadmission, le retrait chez A a bloqué les lectures avant tout appel à B. La fenêtre de cinq secondes a été respectée sur [110 lectures de référence](DELAI-REVOCATION.md) puis sur [144 retraits sous charge](DELAI-REVOCATION.md#charge-soutenue-et-latence-intersite), avec douze lecteurs continus et jusqu’à 2,4 secondes de latence aller-retour ajoutée.

Le [chantier de débit intersite](DEBIT-F2.md) sépare ensuite les demandes en attente du réseau des transactions locales. Chaque demande conserve sa propre décision et la même échéance.
