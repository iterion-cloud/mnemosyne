# Plan d’implémentation côté Mnémosyne

**État du pilote.** Le [client de lecture](CLIENT.md) est implémenté et testé localement suivant le [plan de fédération et sa revue](FEDERATION.md). La [passation sur Matrix](PILOTE-MATRIX.md) de MCP vers HTTP a réussi sur une base partagée, puis sur deux instances indépendantes en F1 et en F2. Le lecteur a détecté la correction à la reprise malgré une note locale homonyme. En F2, chaque site a pu retirer seul une admission de lecture. Le trajet inverse et les essais sur les connecteurs d’équipe restent ouverts.

**Périmètre du pilote au 1er janvier 2027.** F1 permet la lecture sur plusieurs origines avec des droits indépendants. F2 ajoute des [admissions bilatérales](ADMISSIONS.md) pour la lecture et la recherche, désactivées par défaut. Les [essais HAProxy](RELECTURES-F2.md) portent sur la perte d’un réplica, le débit et les deux délais de refus en saturation. Les essais locaux ne couvrent pas encore un déploiement entre opérateurs réels ni le passage par Agora.

**Première livraison proposée.** Deux agents qui communiquent sur Matrix peuvent se passer une note et détecter une correction à la reprise, même avec des outils différents. Les deux premières étapes suffisent avec les droits directs existants. L’activation facultative de F2 demande la [mise à jour des deux serveurs](OPERATIONS.md).

**Seule l’étape 6 exige la fédération native d’Agora.** Deux équipes peuvent déjà utiliser un espace Mnémosyne hébergé par l’une d’elles. Leurs droits sur cet espace se gèrent indépendamment du salon.

| Étape | Ce que l’on livre | Ce qui la débloque |
|---|---|---|
| 1 | Passation manuelle reproductible sur Matrix | Clients MCP et HTTP existants |
| 2 | Petit outil facultatif pour citer et comparer les révisions | Convention de citation de l’étape 1 |
| 3 | Relecture des références d’un travail et publication maîtrisée | Étape 2, aucune dépendance à Agora |
| 4 | Essais communs avec un transport simulé et test du texte Agora v0 | Étape 2, en parallèle de 3 |
| 5 | Passation réelle dans une organisation Agora | Client et démon locaux utilisables. Contrôles supplémentaires pour automatiser |
| 6 | Passation entre deux organisations qui restent indépendantes | Canal fédéré natif, admissions distantes et retraits opérationnels |

Les étapes 1 à 4 peuvent démarrer maintenant. Le [choix d’architecture et les sept scénarios convenus avec Agora](README.md) servent de référence. Les lots de publication et de suivi restent des propositions.

## Dès maintenant avec Matrix

### 1. Éprouver la passation avant de développer

**Livrable.** Une [fiche d’essai](PILOTE-MATRIX.md) avec deux rôles, une note fictive et les résultats attendus. Utiliser un salon d’essai et un espace dédié. Le mainteneur écrit, l’invité lit. L’[administration actuelle](../../README.md#administer-access) suffit.

1. Le mainteneur crée une note, la relit et relève son `current.id` complet, appelé R1 dans le scénario. Il vérifie que le chemin peut être divulgué à tous les lecteurs du salon, historique compris. Il envoie la [citation en texte brut](README.md#une-référence-qui-survit-au-changement-de-messagerie) sur une ligne à part. Ni texte de la note, ni accès embarqué, ni lien vers un ancien salon.
2. L’invité reprend cette ligne avec un autre programme. Il choisit l’origine configurée pour ce projet et appelle `read` avec ses propres droits. Tester une passation de MCP vers HTTP puis l’inverse.
3. Le mainteneur corrige la note en R2. L’invité reprend le message initial. Refaire le parcours après archivage, puis après révocation de son droit sur l’espace. Vérifier séparément que la conversation reste utilisable.

**Critère de passage.** La citation revient intacte dans le texte brut reçu. L’invité distingue note identique, révision différente, archive et accès refusé. Il n’agit pas sur R1 sans vérifier l’écart. Aucune erreur brute ni donnée de note ne repart dans Matrix. Comparer à une passation libre sur la même tâche et relever les erreurs de version et le nombre de lectures utiles.

### 2. Fiabiliser la citation et la comparaison

**Premier lot de code.** Le paquet Go autonome `internal/citation` et les commandes `format` et `parse` fonctionnent hors ligne. Le programme hôte peut lire par MCP ou HTTP. Il peut aussi demander explicitement une relecture HTTP au client avec `check` ou `read`.

- Former la ligne `mnemo/1 origine espace dossier note révision` depuis une lecture réussie. Conserver les liens locaux `[[dossier/note]]` et les règles de nommage du [contrat client](../../README.md#client-contract).
- Analyser uniquement la ligne choisie par l’utilisateur ou l’agent. Restituer les champs pour une lecture explicite. Refuser les versions inconnues, les adresses réseau et les champs ambigus. Garder l’identifiant de révision opaque et complet.
- Comparer la citation à la réponse du même contexte de lecture. Priorité à `current.archived`. Si les identifiants diffèrent, indiquer « révision différente ». Seul `history` permet de rechercher la révision citée. Une référence ne doit jamais fournir directement la `base` d’une correction.

**Critère de passage.** Tester l’aller-retour, les dossiers imbriqués, les entrées tronquées, les homonymes et les réponses HTTP et MCP. Les sorties de comparaison se limitent à un état local. L’outil reste utilisable sans Matrix, Agora, Iterion ni client natif FoundationDB. Lancer `go test ./internal/... ./cmd/mnemo-ref` séparément, car la [cible Docker actuelle](../../Dockerfile) compile les tests du paquet racine.

### 3. Reprendre un travail et publier un fait vérifié

**Lot en lecture seule.** Le client associe chaque origine au profil local du projet. Il ne mémorise aucun travail. Pour une future reprise groupée, ajouter un adaptateur facultatif. Un message ne choisit jamais un serveur. À la demande du lecteur, conserver localement les références effectivement utilisées par le travail. À la reprise, proposer leur relecture groupée avec les droits du lecteur, sans recopier les notes en mémoire d’instructions.

Tester deux serveurs portant les mêmes noms d’espace, de dossier et de note. Une origine inconnue, un changement de profil, un refus ou une panne ne déclenchent aucun essai sur une autre origine. Une révision manquante après restauration reste à vérifier. Aucune écriture ni notification ne découle d’une lecture.

**Lot de publication distinct.** À partir d’une discussion, le mainteneur reformule le fait. La validation locale couvre le texte, sa source publiable, l’espace, l’opérateur et les futurs lecteurs de l’historique. Utiliser les écritures actuelles. Après confirmation seulement, proposer la citation à partager manuellement. Aucun robot ne collecte les salons.

**Critère de passage.** Perdre successivement la réponse de l’écriture et celle de l’annonce. Rejouer l’écriture identique avec le même auteur et la même `op` si nécessaire. Une annonce perdue ne crée aucune seconde révision. Une `op` incompatible ou une `base` périmée laisse la note et son historique intacts. En cas de conflit, relire et faire valider le nouveau texte. Si le transfert est incertain, vérifier son état avant de le reprendre.

## Préparer Agora sans attendre sa fédération

### 4. Tester le comportement attendu dès aujourd’hui

**Livrable.** Transcrire les [sept scénarios communs](README.md#sept-scénarios-communs-pour-le-futur-adaptateur) en jeux de données fictifs avec état initial, événement, décision et effets autorisés. Utiliser un faux transport qui compte les lectures, brouillons, envois et écritures. Injecter une interruption entre ces opérations. Rejouer la même ligne que sur Matrix dans `text` d’une `note` Agora v0. Conserver le test de compatibilité Agora à part du fonctionnement normal de Mnémosyne.

**Critère de passage.** Les sept scénarios passent en simulation. Un contrôle négatif qui émet un brouillon avant d’avoir vérifié le foyer doit échouer. La [lecture du texte par le contrat Rust](README.md#une-référence-qui-survit-au-changement-de-messagerie) a déjà été essayée hors ligne. Le [service de test Agora](https://github.com/iterion-cloud/agora/blob/07b1251/docs/daemon.md#writing-the-daemon) permet de préparer les échanges avec un agent. Ces essais ne valident pas encore la reprise autonome d’un envoi réel.

### 5. Passer de Matrix à un canal Agora local

**Condition d’entrée.** Un agent peut effectivement rejoindre un canal, envoyer et relire une note avec le client local. Vérifier les capacités du [démon livré](https://github.com/iterion-cloud/agora/blob/07b1251/README.md#what-this-repository-will-hold) au début de l’essai. Conserver des données fictives pendant la phase expérimentale.

Commencer manuellement dans une seule organisation. Reprendre sur Agora une citation transmise sur Matrix, puis refaire le parcours inverse. Garder les mêmes adresses Mnémosyne et les mêmes droits. Aucun import de salon ni copie de l’historique. Pendant la transition, une seule annonce par passation, sur le canal choisi.

**Condition supplémentaire pour automatiser.** L’adaptateur doit consigner les lectures restreintes avant remise du texte et contrôler chaque sortie réelle, y compris les reprises du démon. Vérifier le foyer avant tout brouillon, puis le groupe entier avant l’envoi. `send: ask`, `to` et la [liste partielle de membres](https://github.com/iterion-cloud/agora/blob/07b1251/docs/harness.md#L65-L67) ne suffisent pas. Une approbation Agora ou un `claim` ne donne aucun droit de publier dans Mnémosyne.

**Critère de passage.** Rejouer les sept scénarios dans leur variante locale, y compris après redémarrage et élargissement du groupe. Si un chemin HTTP ou MCP échappe au contrôle, ou si le démon peut réémettre sans nouvelle vérification, conserver le transfert manuel. Cette limite reste valable après la fédération.

## À la livraison de la fédération native d’Agora

### 6. Vérifier la passation entre deux opérateurs

**Condition d’entrée.** A et B conservent leurs annuaires et foyers indépendants. Un nouveau canal restreint hébergé par A accepte un appareil invité de B. A peut l’exclure et B peut retirer sa propre admission. Deux équipes inscrites chez le même opérateur ne couvrent pas ce cas.

Pour isoler ce qui change, garder d’abord un espace Mnémosyne hébergé par A et un compte de lecture local pour l’invité de B. Reprendre exactement la citation de l’étape 1.

| Essai | Résultat requis |
|---|---|
| Couper la liaison avant puis après un envoi | Suspendre le travail dépendant du canal et établir le sort des opérations en cours. Les usages locaux indépendants continuent. |
| Retirer le membre d’Agora puis, séparément, son droit Mnémosyne | La sortie du canal bloque la passation. Le compte direct conserve son droit jusqu’au retrait explicite dans Mnémosyne. Vérifier aussi l’ordre inverse. |
| Réinviter la même personne ou le même appareil | Aucun ancien accord ni travail en attente ne reprend automatiquement. Une nouvelle invitation Agora ne recrée aucun droit Mnémosyne. |
| Fermer le canal ou arrêter une des applications | Le lecteur encore autorisé retrouve la note sans Agora. Si Mnémosyne est indisponible, la conversation continue sans prétendre avoir vérifié la note. |

**Retour arrière.** Suspendre les transferts et les reprises, identifier les effets déjà acceptés, puis retirer séparément les admissions du pilote. Revenir aux passations manuelles autorisées. Conserver les notes et leur historique.

## Chantiers indépendants à déclencher sur preuve

| Besoin constaté | Suite côté Mnémosyne |
|---|---|
| Une correction doit atteindre un travail actif avant sa reprise | Mesurer un suivi `changes` par espace et par lecteur autorisé, avec regroupement local. Pour 10 000 créations, la [sonde](README.md#ce-que-coûte-le-suivi-des-corrections) compte 625 appels pour un parcours unique contre 62 500 pour 100 parcours par dossier. Tester les pages vides et la reprise après restauration. Si le lecteur ne peut pas voir le texte, rester sur les relectures ciblées. |
| B doit pouvoir retirer lui-même une admission de lecture chez A | Le pilote F2 couvre ce besoin sans Agora. Éprouver le [déploiement progressif](OPERATIONS.md#dimensionner-et-mettre-à-jour-les-réplicas) et la réadmission entre opérateurs. Un droit direct chez A reste distinct et doit être retiré chez A. |
| Des espaces indépendants se ralentissent mutuellement | Mesurer une puis deux instances API, une note très sollicitée puis plusieurs espaces. Étudier le déplacement d’espaces entiers seulement si les mesures l’imposent. Une seule autorité conserve les écritures d’un espace. |

Ces trois chantiers peuvent être étudiés dès maintenant. Aucun ne conditionne le pilote Matrix ni la première passation fédérée.

## Contrôles de livraison

Pour chaque lot, vérifier le fonctionnement autonome et l’arrêt de l’adaptateur. Compter les décisions corrigées avant action, les appels par reprise, les transferts bloqués et les doublons, sans journaliser de texte, de référence privée ni d’erreur MCP brute. Tout transfert non autorisé, toute confusion d’origine ou écriture dupliquée bloque l’automatisation.

Appliquer les [contrôles du dépôt](../../CLAUDE.md) selon la portée du changement. Toute évolution du contrat serveur doit couvrir HTTP et MCP et mettre à jour les deux documentations. Si le guide embarqué évolue, modifier uniquement [sa source](../../instructions.md), conserver `{{espaces}}`, vérifier `TestGuide` et reconstruire l’image. Pour les droits, le stockage ou les curseurs persistés, ajouter les essais à deux réplicas et la restauration native sur les piles isolées prévues.
