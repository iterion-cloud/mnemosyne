# Exploiter les admissions de lecture F2

A héberge une note. B parraine un agent qui la consulte. Les opérateurs gèrent deux registres indépendants. À chaque lecture ou page de recherche, A demande confirmation à B puis valide sa propre décision dans la transaction de la note. Le [lecteur](CLIENT.md#lire-avec-une-admission-f2) accède directement à A. La citation Matrix ou Agora ne transporte aucun droit.

Ce pilote est désactivé par défaut. Il suppose deux opérateurs de confiance, des horloges synchronisées et des secrets distribués par des moyens privés. Les rôles de A et B peuvent être inversés avec un autre accord et un accès de service distinct. Aucun site ne peut déléguer à un troisième site une admission reçue. Le parrain n’a pas à détenir de copie de la note.

## Préparer les deux opérateurs

1. Vérifier les registres locaux déjà initialisés et les sauvegardes. Pour chaque instance, consigner hors de la base son incarnation unique, 32 chiffres hexadécimaux minuscules, dans un fichier privé sur chaque réplica. Ne jamais réutiliser cette valeur pour une autre base. Si l’association F1 existante est certaine et continue, reprendre l’incarnation déjà convenue. Sinon en attribuer une neuve et mettre à jour les profils explicitement.
2. Préparer sur A un accès de service réservé à la consultation du statut chez B. Utiliser une valeur aléatoire indépendante de 48 octets représentée par 96 caractères hexadécimaux. Donner à B uniquement son empreinte SHA-256 en hexadécimal. Employer un accès différent par direction, sans le réutiliser pour un agent, une admission, Matrix ou Agora.
3. Préparer un autre accès individuel pour le lecteur chez A. Donner seulement son empreinte SHA-256 à l’administration de A. La valeur originale reste dans le fichier privé du lecteur. Aucun secret en argument, dans les journaux, les citations ou le dépôt.
4. Utiliser des chemins absolus, fichiers ordinaires sans lien, appartenant au compte qui les lit, modes 0400 ou 0600, répertoires parents protégés. Les témoins et accès contiennent une seule ligne, avec au plus une fin de ligne LF. Monter ces fichiers en lecture seule. La CLI privée accepte aussi `-` sur une seule entrée. Le serveur lit sa configuration au démarrage et relit le témoin lors des appels F2.
5. Conserver un relevé privé indépendant des changements de droits, identifiants retirés et empreintes réservées. Les marqueurs de retrait sont permanents. La dernière décision de lecture chez A est remplacée à chaque validation de l’admission. Ce reçu de transaction ne constitue pas un historique de consultation.

Les exemples utilisent des domaines réservés et des identifiants fictifs. Lancer les commandes sur le site indiqué, depuis l’environnement d’administration privé avec son propre `FDB_CLUSTER_FILE`. Vérifier le retour `OK` de chaque changement. Les commandes de gestion ne sont accessibles ni par HTTP ni par MCP.

## Activer le contrôle en ligne

Sur A, le fichier désigné par `MNEMOSYNE_FEDERATION` indique comment joindre le parrain B.

```json
{
  "origin_file": "/private/a/incarnation",
  "sponsors": [{
    "origin": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
    "host": "b.example",
    "token_file": "/private/a/status-b"
  }]
}
```

Sur B, le fichier désigné par la même variable indique quel hébergeur peut demander un statut.

```json
{
  "origin_file": "/private/b/incarnation",
  "callers": [{
    "origin": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    "digest_file": "/private/b/status-a.sha256"
  }]
}
```

Enregistrer les incarnations respectives, identiques au contenu de chaque fichier témoin. Exécuter la première ligne chez A et la seconde chez B.

```bash
mnemosyne federation epoch - aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
mnemosyne federation epoch - bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
```

Mettre à jour tous les réplicas avant de publier les routes. Une configuration explicitement fournie et invalide bloque le démarrage du réplica. Si le témoin d’un réplica actif change ou disparaît, ses routes F2 répondent 503. Le contrôle `/readyz` vérifie le registre local. Tester séparément le parcours F2 sur chaque réplica avant de distribuer les profils.

| Route HTTPS | Appelant | Fonction |
|---|---|---|
| `POST /v2/knowledge` sur A | Lecteur individuel | `read` et `search` avec les en-têtes uniques `Mnemosyne-Origin` et `Mnemosyne-Admission` |
| `POST /v2/admission/status` sur B | Serveur A autorisé | Vérification de l’accord et du sujet avec un identifiant neuf par appel |

N’exposer que la route nécessaire à chaque rôle. Le serveur écoute en HTTP interne sur le port 8080. Terminer HTTPS sur un frontal de confiance, isoler la liaison interne et préserver les en-têtes. Désactiver le cache, les redirections et la journalisation des données privées. La liaison de A vers B et le lecteur utilisent TLS 1.3, validation du nom et des autorités de confiance, échange hybride P-384 avec ML-KEM-1024 par défaut sous Go 1.26. Pour un frontal compatible uniquement avec X25519MLKEM768, configurer explicitement `"exchange":"x25519"` sur le sponsor ou l’origine concernée. Vérifier le groupe négocié avant exploitation.

## Dimensionner et mettre à jour les réplicas

Chaque réplica de A traite jusqu’à 112 lectures ou recherches fédérées en parallèle. Chez B, chaque réplica traite jusqu’à 64 demandes de statut en parallèle. Il peut en garder 112 autres en file pendant 150 ms au plus, soit 176 au total. Les deux routes ont des budgets indépendants des API locales.

Par rapport aux 96 lectures actives du [pilote précédent](EQUITE-DOUBLE-F2.md), 16 demandes de plus peuvent consulter B ou écrire une réponse lente en même temps. Un seul A peut émettre plus de consultations simultanées qu’un seul B ne peut en traiter. Vérifier la concurrence réelle chez B, sa capacité locale et ses 429 avant de monter en charge. Plusieurs réplicas de A peuvent solliciter le même B.

Pour R réplicas de A et P parrains par réplica, prévoir jusqu’à 224 × R × P connexions de statut côté A. Une connexion inactive reste disponible pendant 30 s. Avec quatre réplicas et trois parrains, cela représente 2 688 connexions sur le site A, soit 672 par réplica. Prévoir une marge pour les tentatives de connexion à plusieurs adresses, les clients entrants, les accès locaux et les ressources du répartiteur et de B. Le transport des lecteurs reste indépendant. Un proxy TCP utilise deux sockets par connexion relayée. La persistance des sessions peut concentrer les demandes sur certains B. Mesurer aussi la répartition des octets entre les survivants et le nombre de nouvelles connexions après une panne.

Chez A, les lectures et les pages de recherche partagent une file locale de 112 demandes supplémentaires au maximum, soit 224 demandes au total avec les 112 en cours. Chaque place libérée revient à la plus ancienne demande encore admissible. La file pleine ou une attente de 3,5 s donne un HTTP 429 vide. Le serveur ne lit le corps et ne vérifie les droits qu’après attribution de la place. Une demande qui a attendu doit donc encore obtenir l’accord de chaque site. La file ne conserve ni autorisation ni travail à reprendre après une panne. L’ordre porte sur les entrées en file d’un seul réplica. Plusieurs demandes d’un même lecteur peuvent y occuper plusieurs places.

Avec 216 lecteurs limités à une seule demande en vol, il reste huit places sur A pour les autres appels. Aucune place n’est réservée aux sondes. Après une première vague de 112 requêtes occupant chacune un gestionnaire pendant 2,4 s, toute la file peut commencer son travail. Une consultation supplémentaire de 2,4 s porte le temps passé chez A à 4,8 s.

Un lecteur distant peut encore devoir traverser le réseau dans les deux sens. Avec 2,4 s par aller-retour sur chaque trajet, une nouvelle lecture sur connexions établies peut demander 4,8 s sans attente et 7,2 s avec une vague devant elle. Un démarrage à froid demande aussi l’établissement des connexions TCP et TLS. Un délai dépassé, un 429 ou un 503 laisse le retrait à confirmer. Distinguer le délai vu par le lecteur de la validité de l’autorisation. Voir les [mesures à 2,4 s](REFUS-2400-F2.md).

Chez B, la file de statut suit aussi l’ordre d’arrivée avant lecture du corps et authentification. Elle partage ses places entre les appelants, sans réservation par origine. Une file pleine ou une attente expirée donne un 429 vide à A, qui répond 503 au lecteur. Le temps en file chez B est inclus dans la consultation chronométrée par A. Une transaction en cours peut retenir sa place après la déconnexion du client. Vérifier séparément les refus envoyés aux différents appelants et la latence de la base. Voir les [essais à 128 clients directs](STATUT-128-F2.md) et les [mesures avec la file précédente](DOUBLE-SATURATION-F2.md).

Dimensionner le frontal pour les connexions en attente, les en-têtes et les réponses lentes. Par rapport à la version à 96 lectures actives, prévoir jusqu’à 48 connexions inactives supplémentaires par parrain et par réplica de A. Les 176 places de B couvrent la somme des demandes reçues. Une vague de 128 statuts locaux suivie immédiatement de 112 consultations de A peut donc provoquer 64 refus si aucune place ne se libère. Le gestionnaire garde une place pendant la consultation du pair et ses écritures. Go peut encore vider les tampons après son retour. En HTTP/1, une fermeture côté client peut passer inaperçue tant que le corps reste à lire. La limite d’attente continue de s’appliquer dans ce cas. Borner les connexions et les délais au frontal, en tenant compte des délais de lecture et d’écriture du serveur (10 et 20 s). Un envoi volumineux peut prendre plus de temps que la validité de la décision, contrôlée au début de la réponse.

Chaque route dispose de seize places de traitement local. Chez A, douze au maximum servent aux validations initiales. Une lecture qui revient de B peut utiliser n’importe laquelle des seize places. La validation initiale libère ses places avant l’appel à B. La transaction finale et la sérialisation les libèrent avant l’envoi au lecteur. Chez B, le contrôle du statut a ses propres places.

Sur B, une demande authentifiée avec un identifiant valide peut lancer en parallèle les lectures de la version du registre, de l’incarnation, de sa réservation et de l’accord. Les résultats restent vérifiés dans cet ordre. Chaque tentative FoundationDB repart de zéro. Un registre absent peut donc coûter quatre lectures lancées au lieu d’une, même si les lectures non consommées sont annulées. Le sujet et le propriétaire sont vérifiés après l’accord. Aucune décision ne passe d’une demande à l’autre. Le JSON produit par Mnémosyne se vérifie plus rapidement. Les autres représentations autorisées restent traitées par le décodeur strict.

Pour évaluer ce changement, garder A fixe et suivre séparément les statuts directs de B, les consultations de A, leurs 429 et les 503 reçus par les lecteurs. Mesurer aussi la base et la concurrence locale. Voir les [mesures de débit sur B](DEBIT-STATUT-B-F2.md). En cas de recul, drainer les appels du réplica de B avant de revenir au binaire précédent. Contrôler chaque réplica avec un accord actif et un accord retiré avant de rétablir son trafic. Ni le registre ni les accords ne nécessitent de migration.

Surveiller aussi le temps écoulé depuis la dernière lecture réussie sur un accord actif. À 2,4 s d’aller-retour, le pilote initial a connu 509 s sans succès alors que B continuait à répondre. Pendant cet intervalle, les consultations de A ont cessé de réutiliser les connexions. Si les lectures renvoient des 503 en continu, examiner les ouvertures de connexion et les délais de consultation avant de remonter la charge. Ne pas prolonger la validité des décisions pour masquer ces erreurs.

Chaque réplica de A limite à 224 le total des connexions de statut par parrain, ouvertures en cours comprises. Au plus 112 restent inactives. La [marge pour le renouvellement](RENOUVELLEMENT-F2.md) permet une autre vague d’ouvertures pendant que la première se termine. Si les deux vagues restent bloquées, les demandes suivantes attendent ou échouent. L’ouverture TCP et la négociation TLS ont chacune une limite de 6 s. Elles peuvent continuer après l’abandon d’une consultation. En cas d’échec lié à une ouverture lente, A limite pendant 15 s l’attente d’une connexion à 400 ms pour les nouvelles consultations de ce parrain. Une demande qui abandonne l’attente reçoit un 503 vide. Une autre demande peut bénéficier de la connexion ainsi ouverte et lance sa propre consultation. Une fois la connexion obtenue, les délais de décision habituels restent applicables.

Pour tester la [reprise autonome](REPRISE-CONNEXIONS-F2.md), observer les succès du lecteur après une perte de connexions et suivre séparément les refus confirmés et les 503. Pour cette seule évolution, drainer puis remplacer un réplica de A à la fois. Contrôler une lecture et un retrait sur chaque réplica. Le retour au binaire précédent sur A supprime la limite sur les ouvertures et réintroduit le risque d’interruption prolongée. B et le registre restent inchangés.

L’attente pour commencer chaque phase locale est limitée à 250 ms. Ce délai couvre les deux acquisitions de la validation initiale ensemble. La saturation locale donne HTTP 429. Si B répond 429, A renvoie HTTP 503 sans résultat. La décision recommence intégralement lors d’une nouvelle demande. Une attente au retour de B consomme une partie de la fenêtre de cinq secondes.

Si B reste silencieux, 112 consultations peuvent immobiliser les 112 places pendant quatre secondes. Les 112 demandes arrivées en même temps derrière elles peuvent toutes expirer à 3,5 s. Prévoir cette saturation et respecter les refus 429 et 503. Un B silencieux ne permet aucune lecture fédérée. Une nouvelle demande après rétablissement vérifie tous les droits. Les mesures de disponibilité et les [tests de refus](REFUS-F2.md) distinguent les interruptions, les refus confirmés et les erreurs.

1. Mettre à jour et vérifier **tous les réplicas de B** avant d’augmenter le trafic de A. Contrôler chaque route avec une admission d’essai, un refus et des demandes simultanées. Vérifier sur chaque B un statut autorisé et un 403 sur un accord retiré, y compris après remplacement. La disponibilité locale seule ne valide pas F2. Certains B limitent encore leur file à 48 demandes. Des versions plus anciennes refusent immédiatement au-delà de 64 ou de seize appels.
2. Mettre à jour les réplicas de A puis augmenter progressivement la concurrence. Pendant la transition, le même plafond de 224 places peut couvrir 96 ou 112 lectures actives. Surveiller les expirations de file et les nouvelles connexions après chaque bascule. Mesurer par réplica le débit utile, les délais de reprise et de refus, les réponses 429 et 503, les connexions et la mémoire. Garder une marge pour absorber la perte d’un réplica. En cas de fédération réciproque, garder la concurrence antérieure dans les deux sens jusqu’à la fin des vérifications sur les deux sites.
3. Le passage de 96 à 112 lectures actives ne change ni le protocole ni les délais. Certains A peuvent encore traiter 64 demandes avec 80 en file. Sur chaque réplica, tester un retrait local puis un retrait du parrain avec des lectures en cours. Chronométrer la première confirmation depuis le retrait et la [relecture en charge](RELECTURES-F2.md) depuis son propre départ. Suivre la profondeur de file, les délais de refus, les descripteurs ouverts, les 429 côté B et les 503 côté A, y compris si B ne répond plus.
4. Si les refus tardent ou si les ressources viennent à manquer, réduire la charge sur A et drainer les requêtes avant de revenir sur A puis sur B. Pour annuler la dernière modification, drainer les réplicas de A puis y rétablir 96 places actives, 128 attentes et 64 connexions inactives par parrain. Les limites de B restent inchangées. Une version plus ancienne de B ramène sa file à 48 attentes. Des versions antérieures de A rétablissent 64 places actives et 80 en file. Le processus qui s’arrête perd sa file. Revalider les retraits sur chaque réplica. Un retour à des versions plus anciennes peut aussi réduire le nombre de connexions conservées et raccourcir le délai pour recevoir un refus. Le format du registre et les décisions de retrait restent inchangés. Consulter les [mesures de débit](DEBIT-F2.md) et les [essais d’équité](EQUITE-F2.md).

## Accorder puis retirer une lecture

Les deux opérateurs approuvent le même document JSON. Remplacer les valeurs fictives, notamment l’échéance par une heure UTC future avec suffixe Z, à moins de 24 heures de la validation des deux côtés. Le sujet est un identifiant local actif chez B. Un identifiant d’admission est unique pour les deux opérateurs, distinct des incarnations et des autres admissions.

```json
{
  "id": "cccccccccccccccccccccccccccccccc",
  "origin": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "sponsor": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
  "subject": "lecteur-b",
  "space": "commun",
  "role": "read",
  "expires": "2027-01-01T22:00:00Z"
}
```

Chez B, l’accord est lié à l’identité active de l’agent. Une rotation de son accès local ou sa désactivation invalide ce parrainage.

```bash
mnemosyne federation sponsor /private/b/accord.json
```

Chez A, retirer les éventuels accès directs préexistants du même mandat. Vérifier le refus par HTTP et MCP sur tous les réplicas. Un autre compte local ou un autre mandat indépendant garde ses droits. L’opérateur doit connaître ces correspondances.

```bash
mnemosyne federation accept /private/a/accord.json --digest-file /private/a/lecteur.sha256
```

Configurer le [profil et la cible du lecteur](CLIENT.md#lire-avec-une-admission-f2). La consultation du statut communique à B l’accord entier et l’identifiant de la demande. Elle ne contient ni adresse de note, ni recherche, ni accès individuel du lecteur. Une recherche sur plusieurs origines communique cependant sa requête à chaque site explicitement choisi.

**Retrait.** L’une ou l’autre des parties peut exécuter seule la commande suivante, même si le pair est hors ligne. Pour arrêter définitivement le pilote, la lancer des deux côtés.

```bash
mnemosyne federation withdraw cccccccccccccccccccccccccccccccc
```

Le retrait est définitif, même s’il précède l’enregistrement de l’accord. Un nouvel accueil exige un nouvel accord, un nouvel accès individuel et une nouvelle confirmation locale du lecteur. Une révision précédemment citée peut être relue avec une décision explicite et des droits actuels. Ne jamais reprendre automatiquement une opération antérieure.

**Délai.** Un retrait chez A qui précède le commit de la lecture invalide celle-ci. Une lecture déjà validée peut finir. Un retrait chez B s’applique à la prochaine consultation du statut. Le temps en file précède le contrôle des droits. Les trois limites suivantes partent du même instant chez A, au début de la consultation de B.

- Avant trois secondes, A doit avoir reçu et validé tout accord positif, corps compris. Un 401 de B dans ce délai donne un 403 au lecteur.
- Avant quatre secondes, A peut encore recevoir un 403 explicite de B sur le même appel. Dès trois secondes, aucun autre résultat de B ne peut établir un droit ou un refus explicite. Une réponse incertaine ou trop tardive donne un 503 vide. Une annulation ou un délai plus court reste prioritaire.
- Avant cinq secondes, A doit commencer à envoyer la réponse contenant la note. Il contrôle encore la fraîcheur avant l’envoi. Une décision expirée ne livre aucun contenu. Le temps de livraison au lecteur, y compris pour un refus, dépend de la file et du réseau.

A refuse une date de décision située à plus d’une seconde hors de l’intervalle de l’appel et cesse d’utiliser l’accord une seconde avant son échéance. Maintenir les deux horloges synchronisées et suspendre F2 en cas de dérive.

**Diagnostic.** Un refus n’apporte aucune note. Vérifier séparément le compte de l’agent, les deux accords, leurs générations et le délai. Une lecture dont le reçu a pu être validé mais dont la transaction est rejouée est abandonnée. Refaire une demande complète. Si le pair manque, si sa réponse est incertaine ou si la base est indisponible, suspendre la décision dépendante. Ne pas substituer une note homonyme ni réactiver un ancien accès direct. Pour désactiver la fédération, retirer les accords, fermer les deux routes et retirer la configuration au redémarrage. Conserver les réservations et la possibilité de retrait par la CLI.

## Restaurer un site

1. Isoler la base et interrompre le trafic, y compris les routes locales. Arrêter les anciens réplicas et suspendre les accès au site chez les pairs. Préparer une nouvelle incarnation unique, conservée hors de la sauvegarde, et avancer le témoin sur chaque réplica avant de restaurer. Le témoin doit rester indépendant de toute restauration de la base.
2. Restaurer en isolation. Confirmer l’incarnation du cliché depuis le relevé protégé. Utiliser la CLI privée pour remplacer l’ancienne génération en base par la nouvelle. La commande exige la valeur précédente exacte et refuse le réemploi d’une ancienne incarnation. Si le cliché précède l’initialisation de F2, utiliser `-` comme valeur précédente.
3. Réappliquer depuis le relevé indépendant les changements locaux postérieurs au cliché, notamment rotations, désactivations, retraits et réservations. Rejouer `federation withdraw` pour les identifiants retirés ou abandonnés et réserver les empreintes des admissions acceptées après la sauvegarde. Ces commandes ne réactivent aucun accès. Conserver la liste externe des incarnations et identifiants déjà utilisés.
4. Mettre à jour les configurations des pairs et des lecteurs. Contrôler sur chaque réplica le refus de l’ancienne incarnation et de l’ancienne admission, les droits locaux et la cohérence du témoin avec le registre. Ne créer de nouveaux parrainages qu’après réconciliation des deux opérateurs. Aucune reprise de curseur.
5. Garder la base isolée en cas d’incertitude. La restauration d’une sauvegarde avec le même témoin et la même incarnation peut rétablir des droits anciens sans que le serveur le détecte. La rotation et la réconciliation sont obligatoires.

Exemples pour une restauration de A, avec des valeurs fictives à remplacer et une empreinte par fichier.

```bash
mnemosyne federation epoch aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa dddddddddddddddddddddddddddddddd
mnemosyne federation reserve --digest-file /private/a/empreinte-retiree.sha256
```
