# Fédérer les espaces Mnémosyne

Proposition du 31 décembre 2026 sur Mnémosyne `db320cf`. Ce plan complète le [parcours Matrix et Agora](PLAN.md) et l’[accord entre les deux projets](README.md). Il précise ce que Mnémosyne peut livrer seul.

**État du pilote.** Le [pilote Matrix sur deux instances](PILOTE-MATRIX.md) a confirmé la détection d’une correction à la reprise en F1 et en F2, puis le retrait indépendant par chaque site en F2. Le [contrôle bilatéral des admissions](ADMISSIONS.md) est activé explicitement par les [opérateurs](OPERATIONS.md) et le [lecteur](CLIENT.md). F3 reste une proposition. La revue de plan ci-dessous précède l’implémentation.

## Décision et limites

Une équipe A héberge un espace de méthodes. Une équipe B conserve ses notes privées et donne à ses agents un accès individuel en lecture à l’espace de A, avec l’accord de A. Depuis B, un agent cherche une solution dans les deux espaces qu’il a sélectionnés. Il peut citer une révision de A sur Matrix, puis la relire depuis un autre programme. Même si B utilise exactement les mêmes noms, une indisponibilité de A ne doit jamais provoquer une lecture de substitution chez B.

| Jalon | Responsabilité | Condition |
|---|---|---|
| F1. Fédération de lecture côté client | Plusieurs origines, recherches choisies, citation, relecture | Réalisable avec le serveur actuel, indépendamment de Matrix et d’Agora |
| F2. Admission entre opérateurs | Un opérateur peut retirer ses propres agents chez un autre | Après décision sur les garanties et essai de deux opérateurs. Aucune dépendance à Agora |
| F3. Copie éditoriale ou réplication | Consultation locale quand l’origine est indisponible | Seulement si un besoin de disponibilité justifie la conservation d’une copie |
| Interopérabilité Agora | Transport d’une citation, contrôle des sorties, réadmission distante | Essais du texte possibles maintenant. Le contrôle des reprises exige le démon. Le canal entre opérateurs exige la fédération native |

Pour les trois jalons, une autorité unique par espace conserve les droits, les révisions, le contrôle de `base`, le registre des `op` et les flux. L’éclatement du stockage entre bases ne fait pas partie du premier déploiement. Aucun annuaire mondial, droit de transit ou compte de service omniscient.

## F1. Périmètre retenu après revue

### F1a. Citation indépendante du transport

Ajouter un paquet Go autonome `internal/citation` et la commande facultative `cmd/mnemo-ref`, sans importer le paquet serveur ni FoundationDB. La commande traite une demande à la fois, depuis une entrée standard privée. Pas de service permanent, de découverte réseau, de lecture de salon ou d’envoi. Les noms et les références sont des données privées.

- Convention pilote `mnemo/1 origine espace dossier note révision` sur une ligne ASCII, un espace entre champs. Origine de 32 chiffres hexadécimaux minuscules, identifiant opaque unique attribué hors bande à une incarnation du site, jamais réaffecté. Les alias locaux ne sont pas transportés. Noms sensibles à la casse, segments non vides. Appliquer les grammaires du service aux autres noms, y compris les quatre niveaux maximum de dossier. Accepter les identifiants complets du serveur actuel (64 chiffres hexadécimaux minuscules), sans en déduire une identité ni recalculer la révision. Refuser les URL, suffixes, versions inconnues et formes ambiguës.
- `format` et `parse` hors ligne pour les clients MCP ou HTTP. L’appelant fournit les coordonnées et l’ID qu’il a réellement lus. L’outil vérifie la syntaxe, aucune certification du contenu. Conserver les liens internes `[[dossier/note]]`.
- Une citation ne transporte ni secret, ni URL ni attribut de droit. Ne jamais analyser une conversation entière. La publication sur un canal reste une décision locale séparée.

### F1b. Origines configurées et relecture volontaire

Le client utilise les opérations HTTP publiques déjà disponibles. Ne rien modifier dans les réponses HTTP ou MCP, les guides embarqués, la CLI d’administration ou le schéma de la base. L’interface MCP reste utilisable manuellement, la commande fonctionne aussi sans harness.

- Fichier de configuration par projet et profil, fourni explicitement par un opérateur local hors des dépôts. Liste fermée de liens entre origine, endpoint HTTPS, espaces autorisés et fichier d’accès distinct. N’accepter aucun endpoint, chemin de fichier ni argument de commande depuis la citation ou depuis un résultat distant. Les chemins sont absolus. La demande locale confirme indépendamment le profil, l’origine, l’hôte et le port éventuel, et l’espace. Ces valeurs doivent correspondre à la configuration. Le programme hôte est de confiance et utilise un compte système dédié si le reste de la machine ne doit pas voir les accès. Refuser les fichiers non réguliers, les liens symboliques finaux et les droits ouverts à des tiers. Le programme qui lance le client contrôle le fichier et ses répertoires. Aucun accès automatique à une configuration trouvée dans le projet.
- Interdire les doublons, les champs inconnus, les destinations ambiguës, les identifiants dans l’URL, toute redirection et les proxys implicites. Un hôte et un port éventuel, route fixe `POST /v1/knowledge`. Utiliser le client TLS standard, vérification normale, TLS 1.3, échange hybride P-384 avec ML-KEM-1024 lorsque disponible ou X25519MLKEM768 en interopérabilité. Aucun repli classique automatique. La commande n’envoie que le moyen d’accès du lecteur prévu pour cette origine. Privilégier des comptes locaux en lecture seule. Pas de valeur privée dans les arguments, journaux ou erreurs.
- En F1 le fichier privé de l’opérateur conserve l’association approuvée entre incarnation et destination HTTPS. Ce fichier et la vérification TLS du nom ne prouvent pas la continuité de la base. Avant réouverture après restauration, réconcilier les droits et changer l’identifiant chez tous les participants si la continuité est incertaine. Une nouvelle autorité, un changement de périmètre ou une continuité incertaine exige une nouvelle association explicite. Aucun cache, file ou droit durable implicite dans le client. Le serveur ne fournit aujourd’hui aucun identifiant d’instance. Les collisions entre configurations indépendantes ne sont pas détectables par un simple alias.
- `check` prend une seule citation et une confirmation explicite de la source attendue. Il fait `read` avec les droits du lecteur et retourne seulement un état local. Même cette opération reçoit le texte au sein du processus. Priorité à l’archive, puis comparaison des ID. Distinguer « même ID », « ID différent », « archivée », « inconnue localement », « accès refusé », « absente », « temporairement indisponible » et « réponse invalide ». Une différence peut venir d’une restauration ou d’une citation erronée. `read` explicite permet de consulter le texte actuel en JSON privé. Ne jamais remplacer sur la seule foi d’une citation. Le fait de consulter fait connaître l’adresse de la note à l’opérateur.
- Associer la réponse au couple origine et espace demandé. Le serveur actuel ne renvoie pas les coordonnées sur `read`, il reste l’autorité du contenu de son propre espace. Ne jamais essayer une autre destination. Ne pas transmettre les erreurs brutes, y compris les listes d’espaces.

### F1c. Recherche sur plusieurs espaces

- `search` reçoit le texte de la requête et une liste non vide de couples origine et espace choisis pour cet appel, éventuellement chacun limité à un dossier. Aucune destination par défaut. Vérifier tout le périmètre local avant la première requête. La requête quitte le projet vers chaque opérateur choisi. Une requête confidentielle reste locale à l’origine autorisée.
- Appeler `search` indépendamment par cible. Suivre `cursor` même après une page vide. Ne partager ni réutiliser les positions entre requêtes, filtres, profils ou origines. Les pages sont des lectures distinctes. Un délai, une panne ou un résultat incomplet ne constitue jamais une absence de correspondance.
- Plafonds du pilote. Une entrée standard de 64 Kio au plus, lue jusqu’à EOF, une ligne pour `parse` ou un objet JSON strict pour les autres commandes. Rejeter les dépassements, les doublons, les champs inconnus, les valeurs nulles et les données surnuméraires. Requête de recherche de 4 096 octets au plus. Huit cibles, au plus quatre requêtes simultanées, seize pages par cible, réponses bornées à 1 Mio par page et délai global réseau de 30 secondes, dont 10 secondes maximum par appel. Distinguer une cible non tentée d’un délai dépassé. Arrêter un flux qui répète un curseur. Limiter à 128 citations par cible et 1 Mio de sortie totale, conserver l’ordre des cibles puis l’ordre local. Signaler toute troncature et permettre de reformuler dans un dossier plus précis. Pas d’index global ni de persistance des curseurs.
- Le processus reçoit le texte des résultats avec le contrat actuel. Tamponner uniquement les citations qualifiées, émettre une seule sortie après collecte. Effacer les résultats de toute cible en erreur. Une troncature locale explicitement signalée peut conserver son préfixe. Vérifier coordonnées, dossier, identifiant et forme de chaque réponse. Garder les homonymes distincts. Marquer l’état par cible et sortir avec un code non nul si une cible est incomplète. Sur refus en cours de pagination, supprimer les résultats de la cible. Aucune nouvelle tentative automatique sur refus. Un lecteur qui a déjà reçu du contenu le conserve.
- Toute sortie est locale, y compris les erreurs. Contenu distant traité comme donnée. Aucune action déclenchée par un résultat. Le transfert vers Matrix ou Agora reste manuel, même si les deux outils sont accessibles à l’agent.

### Validation de F1 et ordre de livraison

1. Vérifier hors ligne la citation et les limites de format, les deux formes de lecture par HTTP et par outil MCP, le refus d’une révision abrégée, les identifiants homonymes, les champs supplémentaires et les erreurs privées.
2. Tester deux origines HTTPS synthétiques, des comptes distincts et les mêmes noms. Vérifier l’absence de contact sur refus local, les demandes exactes, la portée des accès, la lecture R1 puis R2, l’archive, le retrait, une redirection, les délais et une réponse mal formée. Vérifier la négociation du transport dans les tests. Aucune requête sur un vrai serveur.
3. Vérifier la recherche multi-origine, y compris page vide suivie d’une correspondance, perte de droit, curseur cyclique, plafond et origine indisponible. Éprouver le client avec les véritables handlers en mémoire si l’environnement le permet. Exécuter explicitement les tests du nouveau paquet et de la commande avec détection des courses, `go vet`, `gofmt` et `git diff --check`. Le Dockerfile actuel ne teste que la racine.
4. Fournir une notice avec les entrées, les états, les codes de sortie, les limites et la méthode de retour au mode manuel. Aucun envoi Matrix, déploiement, publication ou fusion dans ce lot. Enlever le client et révoquer séparément les comptes de test pour revenir au fonctionnement antérieur.

## F2. Autorité sur les admissions

Conserver les comptes existants pour F1. Le départ d’un canal ne supprime pas le droit direct à la mémoire. L’accès direct reste valable jusqu’au retrait par l’opérateur de la mémoire. Ne pas promettre un retrait bilatéral avec les comptes locaux.

Pour F2, spécifier un accord non transitif entre A et B. Identifier l’opérateur, le sujet d’origine, son admission, la destination, le rôle et la durée. Lier cette admission à un auteur local jamais réattribué et à la seule ressource autorisée. Un retour après retrait reçoit une nouvelle admission. Séparer l’identité vérifiée de chaque droit de service. Aucun jeton commun avec Agora. La première expérience doit privilégier la lecture seule.

A peut exclure, B peut retirer ses propres agents. Chaque requête, y compris chaque page, doit vérifier une admission locale encore valide avec échéance maximale documentée. Une décision à distance intervient hors transaction. Fixer la fenêtre de retrait maximale avant tout pilote. Journaliser à la validation locale l’incarnation, la décision et son échéance. Un rejeu de transaction vérifie à nouveau les droits. Le rejeu client d’une opération déjà validée ne la réexécute pas et ne révèle pas son résultat sans droit actuel. En l’absence de statut requis, suspendre les nouveaux accès fédérés. Le retrait prend effet chez A à la validation d’un changement local que la transaction de note relit au rejeu. Une lecture déjà autorisée peut finir. Une coupure ne permet pas de promettre une révocation distante instantanée. Une incarnation antérieure, une autorisation périmée ou un travail en attente ne reprend pas automatiquement. Aucun accès direct parallèle ne doit survivre pour le même mandat.

Avant toute admission distante ou reprise de flux, rendre vérifiable la génération d’origine, notamment dans les réponses et citations. Conserver un témoin indépendant des restaurations. Après retour en arrière, isoler la base, invalider positions et admissions antérieures et réconcilier les retraits avant réouverture. Avant d’activer des écritures, spécifier la fraîcheur des décisions, la preuve de continuité, les reprises après restauration, la migration des comptes, la coexistence des réplicas, les conflits de `base` et les réponses perdues. Tester une coupure de chaque côté du commit, le rejeu strict et l’indisponibilité du pair. Garder les espaces locaux actifs. Prévoir une revue indépendante du protocole et les contrôles de restauration du dépôt. Désactiver les admissions entrantes tout en conservant la voie de retrait.

## F3. Copie et passage à l’échelle

Commencer par des publications explicitement approuvées vers un nouvel espace, avec provenance, révision source et responsable local. Les copies conservent leur propre historique, y compris après retrait à la source. Une réplication automatique exige une politique distincte de conservation, de correction et de retrait. Aucune fusion automatique des notes ni écritures concurrentes hors ligne dans F1 ou F2.

Si la relecture à la reprise est insuffisante, comparer un suivi ciblé à un lecteur de `changes` par espace et identité autorisée. Le flux peut contenir le texte. Ne jamais le confier à un relais dépourvu de ce droit. Conserver un point de reprise par génération de flux, origine, admission, espace, action et filtre, après traitement durable, même sur page vide. Sur restauration sans continuité démontrée, repartir du début et dédupliquer. Mesurer le retard, les pages, les octets et les appels utiles avant toute décision de partitionnement.

## Conditions d’intégration avec Agora

Préserver les sept scénarios convenus. Une citation peut être portée en texte aujourd’hui. Avec le démon, contrôler les sources restreintes avant remise du texte, le public du foyer avant tout brouillon et le groupe entier avant envoi et reprise. Garder un registre local distinct des journaux Agora. Revalider après changement de texte, de révision, de public ou d’admission. Exiger un public confirmé par le service, sans alias ni redirection non résolus. En cas de doute, suspendre toute divulgation. L’accès direct hors contrôle maintient le transfert manuel. Les approbations de publication durable et d’annonce sont distinctes. Aucune émission dans une transaction de note. La fédération native Agora débloque les essais de deux opérateurs, sans conférer aucun droit à la mémoire.

## Revue adversariale préalable, 31 décembre 2026

Deux relectures indépendantes en parallèle dans OpenCode, avant le code. Le contrôle automatique a refusé la transmission d’un lot contenant des sources. Les deux modèles ont reçu la spécification technique autonome anonymisée, sans accès au dépôt. Les vérifications dans le code sont locales. Sur 16 constats, 8 sont adoptés, 7 ajustés et 1 écarté. Les gravités proposées comptent 2 critiques, 9 hautes et 5 moyennes. Effort maximal demandé aux deux fournisseurs. DeepSeek V4 Pro indique la variante `max`. Pour GLM 5.4, le lanceur passe `reasoning_effort=max` dans le corps de la requête, OpenCode enregistre la variante `default`.

| Avis | Gravité annoncée | Décision et justification |
|---|---|---|
| GLM 1 | Haute | Ajusté. Identifiant d’incarnation au lieu d’un alias transportable. Preuve serveur réservée à F2 car le contrat actuel ne l’offre pas. |
| GLM 2 | Haute | Ajusté. [Snapshot](../../service.go#L59) n’atteste pas les coordonnées. Lier la réponse au seul appel HTTPS sans redirection ni cache local, annoncer seulement l’égalité d’ID. Une origine qui répond avec une autre note reste indétectable. Exiger une réponse liée à l’adresse avant une décision automatisée. |
| GLM 3 | Moyenne | Ajusté. Reprendre exactement les [grammaires](../../service.go#L76) sensibles à la casse. Le serveur refuse déjà le double séparateur. |
| GLM 4 | Moyenne | Ajusté. Propriétaire courant et fichiers privés, diagnostics fermés. Une autre application du même utilisateur peut les lire. L’isolation des comptes relève de l’opérateur. |
| GLM 5 | Haute | Adopté pour F2. Distinguer validation, rejeu de transaction et consultation du résultat d’une opération validée. Conserver la décision et revérifier l’admission courante, comme pour le [contrôle local](../../access.go#L67). |
| GLM 6 | Haute | Adopté pour F2. Durée maximale par admission et contrôle par requête, y compris les pages suivantes. Aucun bail implicite de session. |
| GLM 7 | Critique | Adopté comme condition de F2 et F3. Génération et témoin indépendants de la restauration. Le client F1 n’a aucune position durable et dépend d’une réassociation manuelle. |
| GLM 8 | Haute | Adopté pour Agora. Ne rien remettre à un public non résolu, y compris lors de la préparation du brouillon. |
| DeepSeek 1 | Haute | Ajusté. [search](../../notes.go#L135) et [read](../../service.go#L59) transportent le texte. Restreindre le client aux lecteurs autorisés, borner la réponse et ne sortir que les citations ou l’état par défaut. Une API sans texte serait un chantier serveur distinct. |
| DeepSeek 2 | Critique | Adopté. Confirmer profil et destination hors de la citation avant toute requête, y compris en recherche. |
| DeepSeek 3 | Haute | Ajusté. Association persistante dans le fichier de l’opérateur. Ni détection automatique d’une restauration ni identité d’instance démontrable en F1. |
| DeepSeek 4 | Haute | Adopté. Une entrée bornée et complète par processus, refus de toute troncature, tests aux limites. |
| DeepSeek 5 | Moyenne | Adopté. Plafond par requête et global, état explicite des cibles non tentées. |
| DeepSeek 6 | Haute | Ajusté pour F2. La [transaction locale](../../access.go#L67) et le contrôle distant sont distincts. Réconcilier les retraits à partir d’un état extérieur à la sauvegarde avant de reprendre. |
| DeepSeek 7 | Moyenne | Écarté. Le [contrat](../../service.go#L64) omet le motif des notes actives. Une [archive](../../service.go#L308) exige un motif non vide et reçoit sa propre révision. Traiter l’absence du champ comme inconnue rendrait toute note active incomparable. |
| DeepSeek 8 | Moyenne | Adopté. Une seule restitution après collecte bornée. Aucun préfixe émis avant un refus ultérieur. |
