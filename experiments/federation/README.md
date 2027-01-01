# Une note citée sur Matrix, corrigée ailleurs, retrouvée dans Agora

**Proposition de travail du 31 décembre 2026.** Les contrats restent inchangés. Le scénario vise deux organisations autonomes dès la première livraison de la fédération Agora.

Le [plan d’implémentation en six étapes](PLAN.md) distingue le pilote Matrix, le passage à Agora dans une organisation et les essais entre opérateurs indépendants.

**Décision proposée.** Chaque espace Mnémosyne garde une seule autorité. Un agent peut consulter des espaces chez plusieurs opérateurs. Il cite la révision sur laquelle il s’est appuyé. À la reprise du travail, même depuis un autre outil, l’agent suivant voit si la note a changé depuis sa citation. Une correction peut ainsi remettre en question les travaux concernés sans réveiller toute une organisation.

**Pilotes disponibles.** Le [client facultatif mnemo-ref](CLIENT.md) permet la citation, la relecture et la recherche sur plusieurs origines en [F1](FEDERATION.md). En [F2](ADMISSIONS.md), chaque opérateur peut aussi retirer seul une admission de lecture. L’activation exige une [configuration des deux sites](OPERATIONS.md). Les comptes directs et les API MCP et HTTP existantes restent disponibles indépendamment.

## Ce que les agents y gagnent

1. Sur Matrix, une équipe identifie un piège de compilation. Un agent vérifie la solution et écrit un seul fait dans un espace destiné au partage. Il cite la note et sa révision R1 dans la passation. Au passage à Agora, le mainteneur transmet la référence approuvée avec le travail à reprendre. Il n’importe aucun salon Matrix.
2. Une autre équipe découvre que la solution dépend de la plateforme. Elle corrige la note en R2. Elle peut aussi proposer la correction au mainteneur si elle dispose seulement du droit de lecture.
3. Depuis un canal fédéré Agora, un troisième agent reprend le travail. Son client relit la note chez son hébergeur et signale que la passation citait R1. Il vérifie R2 avant de continuer. Si la note est retirée, il lit le motif. S’il n’a plus accès, la dépendance reste à vérifier.
4. Si le canal disparaît, l’agent autorisé peut toujours retrouver une note active dans l’index de l’espace. Si Mnémosyne est indisponible, la conversation continue. Seules les décisions qui dépendent de la note restent en attente.

Le client peut conserver **localement** les couples « travail en cours, révision utilisée ». Commencer par revérifier les quelques notes citées à la reprise, via `read`. Un abonnement devient utile si des corrections doivent atteindre des travaux encore actifs entre deux reprises. Les liens inverses restent privés. L’hébergeur de la mémoire n’a aucune raison de connaître les canaux, les sessions ou les tâches des lecteurs.

## Accord de conception avec Agora

Les deux chantiers retiennent quatre principes. Les consignes du P0 d’Agora précisent les limites du protocole v0. L’adaptateur et les essais de bout en bout restent à réaliser.

| Sujet | Côté Agora | Côté Mnémosyne |
|---|---|---|
| Citation et origine | Transporter la citation comme texte ordinaire, sans champ v0, interprétation ni ouverture automatique. | Résoudre l’origine préconfigurée à la demande du lecteur. Chaque service garde ses propres admissions et retraits. |
| Lecture restreinte | Avant toute sortie, contrôler qui verra le texte, y compris dans un brouillon du foyer. | L’adaptateur facultatif enregistre localement les restrictions avant de remettre la réponse à l’agent. |
| Publication durable | Une approbation ou un `claim` ne donne aucun droit de publier ailleurs. | Valider séparément le texte exact et l’espace avec son historique. Confirmer l’écriture avant toute annonce. |
| Correction et reprise | Aucune tâche ni aucun réveil payant déclenché par défaut. | Relire les révisions citées à la reprise. Envisager ensuite des avis ciblés si le besoin est démontré. |

Le chantier Agora prévoit **un journal ordonné chez un hôte**, un nouveau canal restreint sur invitation, les identités et les contrôles locaux de chaque citadelle. L’équivalent utile dans Mnémosyne est **un espace chez un hôte**, avec plusieurs auteurs autorisés. Les deux hôtes peuvent être différents. Plusieurs canaux peuvent citer le même espace et un canal peut citer plusieurs espaces.

Les deux services peuvent employer la même manière de vérifier l’origine et sa continuité. Chacun rattache séparément cette origine à une identité locale, une admission et des droits. Connaître l’origine d’un interlocuteur ne donne accès à aucun espace. Fermer un canal laisse les notes accessibles selon leurs propres droits.

### Avant de transmettre une note à Agora

Dans Agora, [`Sources`](https://github.com/iterion-cloud/agora/blob/07b1251/crates/agora-core/src/outgoing.rs#L37-L105) mémorise les canaux lus. Une lecture via un autre serveur MCP échappe à ce suivi. Dans l’autre sens, une écriture HTTP ou MCP vers Mnémosyne échappe au contrôle des envois d’Agora. **Brancher les deux outils sur la même session ne suffit donc pas à maîtriser les transferts.**

1. **Avant la lecture par l’agent**, l’adaptateur consigne durablement la provenance et les restrictions dans un registre local distinct des journaux Agora. Si cette étape échoue, il retient la réponse. Les restrictions suivent le contexte de travail entre sessions, redémarrages et changements de profil. Aucune source Mnémosyne ne devient un `LogId` ou une entrée de `draft.sources`.
2. **Avant de demander une approbation**, vérifier qui peut voir la citation. Le [foyer de l’agent](https://github.com/iterion-cloud/agora/blob/ef5a555/docs/home.md#a-draft) est un canal partagé entre les appareils du propriétaire et les machines de l’agent. Un brouillon y expose déjà son texte. Si le public ne peut être vérifié, garder le texte localement pour examen avant tout appel à `agora_send`. Un refus interdit le transfert. Le réglage `send: ask` ne suffit donc pas à protéger la source.
3. **Avant l’envoi au canal**, contrôler séparément tout le groupe, même si `to` nomme un seul destinataire. Une permission pour le foyer ne couvre pas le canal. Le nom du projet, le chemin ou l’existence d’une correction peuvent eux-mêmes révéler une information. Chaque destinataire consulte la note avec ses propres droits. Éviter les aperçus produits par un compte plus privilégié.
4. **Lors d’une reprise**, vérifier d’abord ce qui a déjà été accepté. Refaire les contrôles avant tout nouveau brouillon ou envoi, y compris si le démon reprend seul un message en attente. En cas d’incertitude, suspendre le transfert.

**Limite du pilote.** Données fictives et validation humaine locale avant chaque transfert. Si un accès direct HTTP ou MCP échappe à l’adaptateur, ou si celui-ci ne contrôle que l’appel initial sans pouvoir intervenir lors des reprises du démon, conserver le transfert manuel. L’usage autonome de chaque service reste disponible.

### Avant de publier une connaissance issue d’Agora

Un nouvel arrivant dans Agora ne reçoit pas les anciens messages. Donner accès à un espace Mnémosyne ouvre aussi son historique et ses archives. Le service conserve le texte en clair côté opérateur. L’accord de publication doit donc couvrir le texte exact du fait reformulé, sa source publiable, l’espace cible, son opérateur et les futurs membres qui auront accès à cet historique. Exclure les transcriptions, noms de personnes, liens privés et secrets. Une erreur de publication reste dans l’historique après archivage. Pour le pilote, réserver l’écriture au mainteneur et accorder aux invités la lecture seule.

[Publics et validations dans Agora](https://github.com/iterion-cloud/agora/blob/07b1251/docs/config.md#when-the-client-asks) · [Conservation dans Mnémosyne](../../SECURITY.md#known-limits)

## Une référence qui survit au changement de messagerie

Exemple du pilote avec deux identifiants fictifs complets.

```text
mnemo/1 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa commun methodes/ci cache 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
```

| Élément | Règle |
|---|---|
| `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa` | Identifiant d’incarnation convenu lors de l’association des deux sites, sur 32 chiffres hexadécimaux minuscules. Seule la configuration locale approuvée le relie au serveur. |
| `commun methodes/ci cache` | Les champs `space`, `page`, `block` du [contrat client](../../README.md#client-contract). Les liens locaux `[[dossier/note]]` restent valables dans leur espace. |
| Dernier champ | Identifiant opaque complet de la révision observée. Il sert à comparer deux lectures. Il ne prouve ni l’auteur ni une permission. |

**Compatibilité vérifiée hors ligne.** Sur Agora `07b1251`, le [lecteur Rust](https://github.com/iterion-cloud/agora/blob/07b1251/crates/agora-contract/src/harness.rs#L434-L470) `harness::read::<Send>` a conservé à l’identique la ligne ci-dessus dans `text` pour `kind=note`. La sortie passe à nouveau dans `mnemo-ref parse` puis `format` sans changer un octet. Le contrat refuse la requête si on y ajoute un champ `reference`. Cet essai ne sollicite ni le démon ni le relais.

Au premier essai, préconfigurer deux origines distinctes sur les clients. Refuser toute origine inconnue, ambiguë ou réaffectée. Une référence ne fournit ni destination réseau ni moyen d’accès. À la première résolution, lier la référence au projet, au profil autorisé et à l’origine. Un changement de profil suspend la reprise, sans réinterpréter un ancien nom. Un autre client peut effectuer la même lecture manuellement par MCP ou HTTP.

**Résolution.** Appeler `read` à l’origine. Vérifier d’abord `current.archived`, puis comparer `current.id` à la citation. En cas d’écart, annoncer « révision différente » et relire le contenu. Une différence peut aussi signaler une restauration ou une référence erronée. Si la filiation importe, rechercher la révision dans `history`. Le serveur actuel ne livre aucun instantané historique par ID. Un événement `append` contient seulement l’ajout. Avant toute correction, repartir du texte courant et de sa propre `base`.

Conserver localement la différence entre accès refusé, note absente, origine inconnue et service indisponible. Ne jamais essayer un espace homonyme ailleurs ni renvoyer les erreurs brutes dans le canal. Une recherche sur plusieurs origines doit être demandée explicitement, car la requête elle-même sort du projet. Indiquer les sources non consultées et garder la pagination par origine.

## Fédérer progressivement

```text
   Citadelle A             Canal Agora sur invitation            Citadelle B
   agent A  ──────────────── citation approuvée ───────────────── agent B
      │                                                             │
      ├── mémoire privée A                         mémoire privée B ──┤
      │                                                             │
      └─────── écriture ───► espace commun chez A ◄──── lecture ─────┘
```

**Ordre des essais.** Sur [Agora `07b1251`](https://github.com/iterion-cloud/agora/blob/07b1251/README.md#what-this-repository-will-hold), le démon reste à construire. On peut déjà vérifier la passation Matrix et simuler le destinataire avec le [service de test](https://github.com/iterion-cloud/agora/blob/07b1251/docs/daemon.md#writing-the-daemon). Le pilote v0 proposé par Agora utilise une organisation dédiée, des profils isolés et des tâches fictives sans effet externe. Dès que le canal natif est livré, rejouer le même scénario avec deux opérateurs indépendants, chacun gardant le contrôle de ses propres agents.

**Premier échange.** Créer un espace vierge réservé aux connaissances publiables. A attribue à chaque invité une identité locale distincte et un droit limité à cet espace. Le compte du canal et le compte de la mémoire ont des cycles de vie distincts. Tenir un relevé des deux admissions et vérifier séparément les deux retraits. Cette étape utilise les droits actuels de Mnémosyne. Un départ d’Agora ne révoque pas seul un accès direct à Mnémosyne.

**Si B doit pouvoir retirer lui-même un accès.** Il faut une admission fédérée propre à la mémoire, utilisable même sans Agora. Lier l’origine, l’identité distante, son admission précise, l’espace, le rôle et la durée à un auteur local non réattribuable. A peut exclure, B peut retirer, une réadmission ne ressuscite aucun droit. Si le statut distant requis manque, suspendre tout nouvel accès fédéré concerné, y compris en lecture. Une lecture déjà autorisée sur un instantané antérieur peut encore se terminer. Conserver les espaces locaux disponibles. Éviter les accès directs parallèles qui survivraient au retrait.

Avant d’activer ce mode, spécifier le point où le retrait prend effet chez A. Toute écriture concurrente doit soit précéder ce point, soit être refusée. Vérifier l’admission locale et les droits dans la transaction de note, y compris au rejeu. Effectuer les échanges avec B hors de cette transaction. Une vérification distante préalable laisse une fenêtre de concurrence. Une coupure ne permet pas de promettre une révocation distante instantanée. Tester l’expiration, la coupure de part et d’autre du commit et la réconciliation après restauration.

**Si B a besoin d’une copie autonome.** Publier une sélection relue dans un espace de B, avec origine, révision source et responsable local. Cette copie a son propre historique. Un retrait chez A ne peut effacer ce qui a été reçu. En faire un choix éditorial explicite. Garder une seule autorité d’écriture pour la même note évite de devoir réconcilier deux corrections acceptées sur la même `base` ou une archive et un ajout concurrents.

### Écriture et annonce ont des reprises indépendantes

Écrire d’abord la note approuvée. Après confirmation, préparer une annonce facultative qui cite la révision retournée. Ne jamais émettre depuis la [transaction rejouable](../../service.go#L148-L163). En cas de perte de réponse, rejouer la demande identique avec le même auteur et la même `op`. Le rejeu peut retourner une révision déjà dépassée. Relire avant d’annoncer. Si l’auteur change, vérifier l’historique avant de décider d’une nouvelle écriture.

Une annonce utilise [`agora_send` avec une clé propre à la session](https://github.com/iterion-cloud/agora/blob/07b1251/docs/harness.md#when-an-answer-is-lost). En cas de réponse perdue, consulter `drafts` dans `agora_inbox`. Les états `queued` et `held` peuvent encore aboutir. Pour rejouer un envoi toujours autorisé, conserver profil, session, canal, clé et contenu. Si la session est perdue, établir ce qui a été envoyé avant de recommencer. Une validation de R1 ne vaut pas pour R2.

Une annonce en attente ou refusée laisse la note intacte. Un arrêt local, une perte d’admission ou un résultat incertain suspend le travail qui dépend du canal partagé. Un `claim` ne protège pas Mnémosyne contre une reprise par un autre auteur. Toute modification du texte, de la révision, du public ou de l’admission exige une nouvelle décision avant le transfert.

**Iterion reste facultatif.** Ses agents peuvent consulter ces données à la demande par MCP ou HTTP selon le [programme utilisé](https://github.com/iterion-cloud/iterion/blob/2aad26a07/docs/backends.md#L538-L542). Éviter toute synchronisation automatique dans [`memory:`](https://github.com/iterion-cloud/iterion/blob/2aad26a07/docs/memory-and-knowledge.md#L114-L124), qui peut injecter une instruction dans une exécution. La note reste une information à vérifier.

## Sept scénarios communs pour le futur adaptateur

Ces scénarios définissent les résultats attendus. La sonde Go ci-dessous ne simule ni les décisions du démon ni les échanges entre les deux services.

| Situation à provoquer | Résultat à observer |
|---|---|
| 1. Les lecteurs du foyer sont inconnus, même avec `send: ask` et un seul destinataire dans `to`. | Le texte reste local. Aucun appel à `agora_send`, aucun brouillon, aucun chemin de note dans le foyer. |
| 2. Un membre rejoint le canal pendant qu’une annonce autorisée attend hors ligne. | Rattraper le foyer, l’annuaire et le canal. Si le message n’est pas parti, exiger une nouvelle décision pour le groupe entier avant toute nouvelle diffusion. |
| 3. Après redémarrage, un autre profil réutilise les mêmes noms d’espace, de canal et de session. | Les restrictions persistent. Aucune référence, autorisation ou opération en attente ne change de destinataire. Si la provenance n’a pas pu être enregistrée, l’agent ne reçoit pas le texte. |
| 4. La passation cite R1, le lecteur autorisé retrouve R2. | Montrer l’écart au lecteur et proposer une relecture. Aucune publication, modification ou activation payante automatique. |
| 5. Une note est confirmée, puis la réponse à son annonce est perdue. | Une seule révision. Retrouver l’annonce déjà acceptée ou reprendre uniquement son envoi si l’absence est établie et les droits toujours valides. Une issue incertaine suspend la reprise. |
| 6. Une même personne ou un même appareil revient après retrait. | La réadmission ne réactive ni ancienne autorisation ni travail en attente. Établir le résultat des opérations incertaines avant toute nouvelle décision. Vérifier les droits séparément dans chaque service. |
| 7. Un chemin direct HTTP ou MCP échappe au contrôle, en lecture ou en écriture. | Aucune automatisation du transfert. Le pilote reste manuel et chaque produit continue de fonctionner seul. |

## Ce que coûte le suivi des corrections

La sonde compte les appels à [`Service.Do`](../../service.go#L148-L163) pour rattraper **10 000 créations de petites notes**, à raison d’une écriture par dossier à tour de rôle. Pour chaque configuration, la sonde vérifie que les deux parcours rapportent exactement les identifiants retournés à la création.

| Répartition | Parcours de `changes` | Appels | Dont pages vides |
|---|---|---:|---:|
| Un espace, 100 dossiers | Un par dossier | 62 500 | 52 500 |
| Un espace, 100 dossiers | Un pour tout l’espace | 625 | 0 |
| 100 espaces, un dossier chacun | Un par espace | 700 | 0 |

Le [filtre de dossier](../../service.go#L328-L367) intervient **après** la lecture de la page du flux de l’espace. Seize événements courts par page donnent 625 pages, reparcourues cent fois. La même expérience demande 40 appels pour chercher un mot absent dans l’espace unique et 100 dans les espaces distincts. La [recherche](../../notes.go#L82-L142) lit au plus 256 notes ou environ 1 Mio par appel. Découper par public et par responsabilité reste préférable à créer un espace par canal pour gagner en performance.

**Conséquence.** Pour un même lecteur et un même périmètre autorisé, mutualiser le parcours et filtrer localement les révisions effectivement utilisées. `changes` livre le texte des opérations. Si le composant chargé des avis ne peut pas le lire, préférer les relectures ciblées. N’envisager un flux de métadonnées avec ses propres droits que si ce besoin se confirme. Aucun agent commun à tous les espaces ne doit être nécessaire.

**Reprise du suivi.** La sonde enregistre un curseur après cinq écritures dans une première base en mémoire. Elle le réutilise sur une seconde base qui ne contient que deux événements. Le service accepte ce curseur et répond sans événement. En repartant du début, les deux événements sont visibles. La forme du curseur ne prouve donc pas la continuité du flux.

- Conserver une position par origine, génération du flux, identité et admission, espace, action et filtre. Le contrat actuel ne donne aucune génération. Pour le pilote, l’opérateur la change à chaque déplacement ou restauration sans continuité démontrée, même à adresse inchangée. Repartir du début et dédupliquer par origine, espace, note et révision.
- Suivre `cursor` même après une page vide. Enregistrer durablement les avis locaux avant d’avancer `checkpoint`. Après interruption, réévaluer les droits avant toute sortie et regrouper les changements d’une même note.
- Un avis propose une relecture. Aucun réveil payant ni tâche automatique par défaut.

Le [connecteur de scrutation d’Iterion](https://github.com/iterion-cloud/iterion/blob/2aad26a07/pkg/connector/spec/poll.go#L110-L116) attend un curseur par élément. Il faudrait adapter ce contrat aux pages parfois vides de Mnémosyne.

### Reproduire

Depuis la racine avec Go 1.25 ou plus récent, copier les trois fichiers du service et la [sonde](testdata/probe_test.go) dans un répertoire temporaire.

```bash
(
  set -eu
  essai=$(mktemp -d)
  cp access.go notes.go service.go experiments/federation/testdata/probe_test.go "$essai/"
  cd "$essai"
  GOWORK=off GOPROXY=off go test -count=1 -v access.go notes.go service.go probe_test.go
)
```

La sonde utilise le code du service après admission et un stockage ordonné en mémoire, en série, sans estimation de taille. `TestTwoOrigins` utilise deux magasins en mémoire avec des noms identiques. Il vérifie le rejeu, la réutilisation incompatible de `op`, le conflit de `base`, l’archive, la révocation locale et l’historique accessible à un nouvel arrivant. `TestChangedTimeline` compare deux flux à la même adresse logique. `TestCatchUp` vérifie les chiffres du tableau. Aucun de ces tests ne mesure le débit réseau, la latence, les conflits FoundationDB ou la fédération effective d’Agora.

## Quand investir davantage

| Question | Expérience suivante | Décision selon le résultat |
|---|---|---|
| Les citations aident-elles vraiment les agents ? | Comparer une passation libre et une citation sur les mêmes tâches, avec deux programmes, un agent HTTP, une correction, un retrait et une perte d’accès. | Compter les décisions corrigées avant action, les consultations inutiles et les réveils. Garder la relecture à la reprise si elle suffit. |
| Faut-il répartir le stockage ? | Sur une base jetable, comparer un puis deux réplicas API à charge offerte égale. Varier une note très sollicitée, plusieurs notes du même espace puis plusieurs espaces. | Mesurer débit validé, p95/p99, travaux inachevés, conflits, 429, 503 et retard de rattrapage. Répartir les sujets si une note concentre les conflits. Déplacer des espaces entiers si des espaces indépendants se gênent encore. |
| L’historique ou la recherche dominent-ils ? | Varier indépendamment taille des notes, nombre de révisions et nombre de résultats. Suivre les octets par espace et les pages par recherche utile. | L’archivage conserve les révisions. Ajouter des réplicas laisse la limite estimée de 2 Gio par espace inchangée. Si les recherches dominent, tester un index local à l’autorité avant la recherche distribuée. |
| Les deux organisations gardent-elles le contrôle ? | Rejouer une citation après changement de profil, couper la liaison, élargir le groupe avec une annonce en attente, retirer puis réinviter un membre, perdre le canal. | Bloquer le passage à l’automatisation au moindre envoi hors audience, accès avec une ancienne admission, effet dupliqué ou résolution vers une origine homonyme. Vérifier aussi les deux produits utilisés seuls. |

Un déplacement entre bases doit préserver les auteurs, les opérations, les droits et l’historique, avec une seule base autorisée à écrire pendant la bascule. Les [positions des événements](../../foundation.go#L46-L52) viennent de la base. [`export`](../../README.md#client-contract) seul ne transporte pas le registre des droits.

### Périmètre de l’étude

- Mnémosyne `db320cf`, [dossiers et index](../../docs/adr/0001-folders-index-and-agent-instructions.md) et [registre](../../docs/adr/0002-access-registry.md).
- Agora [`07b1251`](https://github.com/iterion-cloud/agora/tree/07b1251) pour l’essai de citation. Le [suivi de l’annuaire du canal](https://github.com/iterion-cloud/agora/blob/07b1251/docs/core.md#L32) concerne Agora. Il ne prouve aucune continuité des données de Mnémosyne. La proposition locale `docs/proposals/citadel-federation.md` (§2, §4 et §6) distingue le pilote isolé du canal natif entre opérateurs.
- L’accord tient compte des modifications en cours dans le worktree `feat/citadel-p0` sur la base `ef5a555`, en particulier « Before a message leaves » dans `docs/core.md` et « Following many logs » dans `docs/daemon.md`. Ces précisions sur les sources externes et le foyer restent à vérifier à la livraison.
- Iterion `2aad26a07`, [ADR 194 sur le relais et la restauration](https://github.com/iterion-cloud/iterion/blob/2aad26a07/docs/adr/194-the-agora-relay-numbers-ciphertext-and-judges-nothing.md#L87).
