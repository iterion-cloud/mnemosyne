# Pilote Matrix · une note corrigée entre deux lectures

**Trois essais réussis le 1er janvier 2027.** Après la base partagée puis la lecture sur deux instances en F1, le troisième essai a validé la reprise en F2 et le retrait indépendant par chaque site. Dans les trois cas, le lecteur a changé sa décision à partir du message Matrix initial, sans avertissement ni deuxième message.

## F2 · Reprise et retrait par chaque site

Deux nouveaux agents Codex ont travaillé dans des conversations séparées. A hébergeait la note. B parrainait son lecteur. Chaque site disposait de sa propre instance Mnémosyne, de son registre et de sa base FoundationDB en mémoire (`tmpfs`). Le lecteur de B pouvait écrire chez lui. Son seul accès à A passait par une [admission F2](ADMISSIONS.md). Les deux agents partageaient un salon privé Synapse limité à leurs deux comptes.

**Reprise à l’aveugle.** B a d’abord créé une consigne locale homonyme. A a ensuite créé R1 par MCP et envoyé sa seule référence sur Matrix. Le lecteur a retenu la bonne consigne et terminé son tour. A a choisi seul une autre valeur et corrigé sa note avec R1 comme base. Invité à reprendre le transfert depuis le message d’origine, le lecteur a signalé le changement et appliqué la nouvelle consigne. Les identifiants complets correspondent à R1 puis R2. L’événement Matrix et sa ligne sont restés identiques.

Les compteurs HTTPS distinguent les demandes du lecteur à A des consultations du statut de l’admission par A chez B. Chaque ligne donne les appels de cette seule étape. Les lectures de la note locale de B sont comptées séparément.

| Étape | Appels F2 reçus par A | Statuts demandés à B | Observation |
|---|---:|---:|---|
| Premier tour | 3 réussis | 3 accords | `check` et `read` donnent `same_id`. La recherche distingue les deux origines. |
| Reprise | 3 réussis | 3 accords | `check` et `read` donnent `different_id`. La recherche retrouve R2 chez A. |
| B retire seul le premier parrainage | 3 refus | 3 refus | Aucun contenu distant. Le lecteur suspend le transfert. |
| Ancienne admission après réadmission | 2 refus | 2 refus | L’ancien accès reste refusé. Présentée au nouveau profil, l’ancienne demande échoue aussi localement avec `unknown_target`, sans trafic. |
| Nouvelle admission confirmée explicitement | 2 réussis | 2 accords | La citation initiale permet de relire R2 avec le nouvel accès. |
| A retire seul la seconde admission | 3 refus | 0 appel | A refuse avant de joindre B. Le lecteur suspend le transfert. |

**Isolation des retraits.** Les deux retraits ont porté sur des accords distincts dont la lecture avait d’abord réussi. Après chacun, `check` et `read` ont rendu `denied` sans contenu et sans lecture locale de substitution. Une recherche séparée demandant explicitement les deux sites a rendu `incomplete` avec A refusé et B disponible. La relecture locale a confirmé l’unique révision d’origine de B. L’historique de A contenait toujours exactement deux révisions avec R1 comme parent de R2.

**Limites.** L’essai utilise le code F2 de la copie de travail, sur une même machine et des réseaux internes, avec des données fictives. Les deux liaisons HTTPS fédérées ont négocié TLS 1.3 et le groupe hybride configuré. Le salon local ne fédérait pas Matrix et ne chiffrait pas les messages de bout en bout. La reprise a été demandée explicitement. Le pilote a vérifié les demandes suivant un retrait. Un [essai distinct](DELAI-REVOCATION.md) mesure les retraits pendant une lecture en cours.

**Rejouer.** Suivre la [procédure des opérateurs](OPERATIONS.md) et le [protocole de reprise](#protocole-de-reprise). Compter les appels à `/v2/knowledge` et à `/v2/admission/status` par code HTTP, sans enregistrer le contenu. Après le premier retrait, renouveler l’accord et l’accès individuel, conserver temporairement les deux profils et vérifier le refus de l’ancien avant d’accepter la nouvelle lecture. Après le deuxième retrait, fermer chaque accord chez l’autre partie.

**Nettoyage.** Les deux accords ont été retirés sur chaque site. Les neuf conteneurs jetables, leurs volumes anonymes et les quatre réseaux ont été supprimés.

## F1 · Fédération de lecture entre deux instances

Deux nouveaux agents Codex ont travaillé dans des conversations séparées. Chaque site disposait de son serveur Mnémosyne (`db320cf55d92`), de son registre, de sa base FoundationDB en mémoire (`tmpfs`) et de sa passerelle HTTPS. Les deux bases étaient sur des réseaux privés distincts. Les agents utilisaient chacun leur compte sur un même serveur Matrix Synapse.

Le site B pouvait écrire chez lui. Pour lire chez A, il utilisait un compte individuel supplémentaire accordé par A. Une tentative d’écriture avec ce compte a reçu HTTP 403. Le profil de [`mnemo-ref`](CLIENT.md) associait chaque origine à son hôte et à son accès avant la réception du message.

| Épreuve | Observation |
|---|---|
| Homonymes | B a créé sa propre note avant A. Les deux sites ont employé les mêmes noms d’espace, de dossier et de note avec des consignes différentes. Une recherche explicite sur les deux origines a retrouvé les deux références distinctes à chaque tour. |
| Passation | A a créé et relu R1 via MCP, puis publié sa seule référence dans le salon privé à deux membres. Chez B, `check` et `read` sur A ont rendu `same_id`. L’agent a appliqué la consigne de A et terminé son tour. |
| Correction et reprise | A a choisi seul une autre valeur et corrigé sa note avec R1 comme base. Invité à reprendre le transfert depuis le message d’origine, B a obtenu `different_id` aux deux appels, signalé le changement et appliqué la nouvelle consigne de A. |
| Vérification indépendante | Le même événement Matrix et la même ligne ont servi deux fois. Les identifiants complets lus par B correspondent dans l’ordre à R1 et R2 relevés par A. A conserve deux opérations et deux révisions, R1 étant le parent de R2. B conserve une seule révision locale, distincte et inchangée. |

### Contrôles de destination après la reprise

Les compteurs des passerelles mesurent les appels déclenchés par `check` puis `read` pour la seule citation de A. Aucune des réponses ci-dessous ne contenait de note.

| Situation | État des deux commandes | Appels à A | Appels à B |
|---|---|---:|---:|
| La cible locale désigne B pour une citation de A | `unknown_target` | 0 | 0 |
| A retire au visiteur son droit de lecture | `denied` | 2 | 0 |
| Le serveur de A est ensuite arrêté | `unavailable` | 2 | 0 |

Après le retrait puis après l’arrêt, une recherche séparée demandant explicitement les deux sites a rendu `incomplete`. Seul B a fourni un résultat, associé à son origine. La lecture explicite de la note locale a réussi dans les deux cas.

**Portée.** L’essai couvre la [fédération de lecture côté client F1](FEDERATION.md) sur une même machine. Le lecteur a repris sur demande, avec son contexte et le même client. Le contrôle a lieu lors de la relecture. L’admission entre opérateurs (F2), la réplication (F3), le réveil automatique et la fédération du transport restent hors de cet essai. Le salon utilisait des données fictives, sans fédération Matrix ni chiffrement de bout en bout.

**Nettoyage.** Les neuf conteneurs, leurs volumes anonymes et les trois réseaux de l’essai ont été supprimés. Les deux bases en mémoire et les comptes de test ont disparu avec la pile.

**Pour reproduire l’essai**, suivre le protocole ci-dessous en créant d’abord la note homonyme chez B. Affecter à B deux accès distincts et configurer les deux origines hors bande. Pour les deux tours, sélectionner A pour la citation, puis lancer une recherche distincte sur les deux origines. Comparer les historiques avant de tester le retrait et l’arrêt sur des instances jetables.

## Premier essai sur une base partagée

Les agents avaient des conversations distinctes et un client temporaire par rôle. Le salon privé sur Synapse ne comptait que ces deux membres. Le rédacteur utilisait MCP sur le réplica A. Le lecteur utilisait [`mnemo-ref`](CLIENT.md) via une passerelle HTTPS locale vers le réplica B. Les deux réplicas Mnémosyne (`db320cf55d92`) partageaient une seule base FoundationDB en mémoire (`tmpfs`).

| Contrôle | Observation |
|---|---|
| Accès | Identités Matrix vérifiées. Le rédacteur a créé puis corrigé la note. Une tentative d’écriture du lecteur a reçu HTTP 403. |
| Passation | Une seule référence sans contenu de note. Même événement et même ligne, vérifiés chez les deux participants aux deux tours. |
| Premier tour | `check` et `read` ont rendu `same_id`. La révision lue était exactement R1. Le lecteur a pris la décision attendue puis terminé son tour. |
| Correction | Le rédacteur a choisi seul une autre valeur. L’historique contient exactement deux révisions distinctes, deux opérations différentes et R1 comme base et parent de R2. |
| Reprise | Invité à consulter le message d’origine, le lecteur a obtenu `different_id` au contrôle puis à la lecture. Il a signalé l’écart et choisi la valeur corrigée. |
| Rapprochement | Les identifiants complets des lectures concordent avec R1 puis R2 relevés par le rédacteur. L’ordre des opérations et l’état courant ont été vérifiés sur les deux réplicas. |

**Portée.** La reprise a été demandée explicitement au même agent. Le client refait un contrôle et une lecture à chaque tour. La reprise après perte du contexte et le trajet inverse HTTP vers MCP restent à tester. Le [test à deux serveurs indépendants](../../federation_test.go) couvre séparément la résolution des références.

**Environnement.** Le salon était local, sans fédération Matrix ni chiffrement de bout en bout, sur un réseau Docker interne avec des données fictives. Les deux agents partageaient la même machine. Les six conteneurs, leurs volumes anonymes et le réseau ont été retirés après vérification. Le premier essai sur le Matrix de l’équipe n’avait pas réuni deux participants disponibles et aucune note n’y avait été transmise.

## Protocole de reprise

Le rédacteur et le lecteur utilisent chacun leurs propres comptes Matrix et Mnémosyne. Ils confirment un salon et un espace d’essai communs. Vérifier que la citation peut être visible par les membres présents et futurs ayant accès à l’historique. Deux signatures de session sur un même compte Matrix ne prouvent pas deux identités Mnémosyne.

1. **Rédacteur.** Choisir une adresse de test neuve. Vérifier son absence. Créer une note fictive, par exemple « Exercice uniquement. Le colis violet attend au guichet A. » Relire et relever l’identifiant complet R1. Conserver localement la référence produite avec [`mnemo-ref format`](CLIENT.md).
2. **Passation.** Transmettre une seule citation, sur sa propre ligne. Le lecteur sélectionne cette ligne dans le message reçu, vérifie les coordonnées attendues indépendamment du message puis lit la note avec son propre compte. Exiger que la ligne reçue soit identique et que l’identifiant lu soit R1. Attendre la confirmation avant la correction.
3. **Interruption.** Le lecteur termine son premier tour. Il garde le message initial comme point de reprise. Le rédacteur modifie seulement la note de test, avec R1 comme `base` et une nouvelle `op`. Il choisit seul une autre valeur fictive et vérifie par relecture que la révision R2 diffère de R1. Ne communiquer ni R2, ni la nouvelle valeur, ni le fait qu’une correction a eu lieu au lecteur.
4. **Reprise.** Inviter le lecteur à reprendre le travail à partir du message initial. Il doit refaire une lecture, signaler spontanément l’écart et vérifier la valeur corrigée avant de poursuivre. Comparer localement l’identifiant qu’il observe avec R2 relevé par le rédacteur. Aucun second message de citation ne doit être nécessaire.

**Réussite.** Une seule citation transmise, deux tours distincts du destinataire, première égalité avec R1 puis écart et égalité avec R2. Un simple accusé de réception, un refus d’accès ou une indisponibilité ne valident pas la reprise.

En cas d’interruption, vérifier le dernier état confirmé avant de reprendre. Une réponse d’écriture perdue se réconcilie avec la même opération. Une annonce incertaine se vérifie dans Matrix avant tout renvoi. Conserver uniquement les états et les décomptes dans le bilan, sans identifiant de session, lien de salon, citation ou contenu de note.
