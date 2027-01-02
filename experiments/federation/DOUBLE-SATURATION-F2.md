# F2 sous double saturation

## Pilote Matrix avec deux agents Codex

**Le lecteur a détecté la correction à la reprise. Les 23 sondes de révocation ont reçu un 403 vide.** Sur 315 s à 216 lecteurs et 72 clients de statut, le débit utile du candidat progresse de 88 % par rapport au pilote historique. La fréquence des HTTP 429 sur A augmente. En incluant ces 429, les échecs passent de 54,53 % à 9,53 % des tentatives. Ces deux campagnes ont eu lieu à des moments différents.

| Mesure | Pilote précédent | Avec la file de statut |
|---|---:|---:|
| Durée du pilote | 315,327 s | 315,110 s |
| Lectures valides | 93 876 | 176 505 |
| Lectures valides/s | 297,7 | 560,0 |
| HTTP 503 des lectures | 111 382 (53,95 %) | 2 914 (1,49 %) |
| HTTP 429 des lectures | 1 200 (0,58 %) | 15 676 (8,04 %) |
| Échecs par lecture valide | 1,199 | 0,105 |
| Erreurs de transport ou réponses invalides | 0 | 0 |
| Décisions directes valides/s chez B | 3 050,2 | 3 380,1 |
| HTTP 429 des clients directs chez B | 1 670 417 | 6 040 |

Un seul message dans un salon privé Synapse non fédéré, sans chiffrement de bout en bout, réservé aux deux comptes fictifs. L’agent A écrit par MCP, relit la note et ne publie que sa référence. L’agent B a un homonyme dans sa propre instance. Son contrôle donne `same_id`. Après un 429, une nouvelle lecture réussit. A remplace la note en utilisant la première révision comme base, sans autre annonce. À la reprise, B obtient `different_id` au contrôle puis à la lecture. Il confirme la nouvelle consigne en relisant la source. L’audit compare les deux reçus aux textes et aux identifiants complets, vérifie la filiation des deux révisions de A, la révision unique de B et l’identité de l’événement Matrix.

| Retrait | Confirmation de la commande | 403 de la lecture en vol | Premier 403 sur une nouvelle lecture | Sondes sans contenu |
|---|---:|---:|---:|---:|
| B, parrain | 64,535 ms | 207,006 ms | 630,277 ms | 11 sur 11 |
| A, origine | 30,268 ms | 177,362 ms | 457,444 ms | 12 sur 12 |

Chaque délai part du lancement de la commande sur une horloge monotone commune. Une lecture valide précède chaque retrait. Pour la suivante, le frontal de B suspend la consultation juste avant le service de statut et la libère après confirmation du retrait. Lors du retrait par B, le parrain répond 403. Lors du retrait par A, B répond 200 et le contrôle final de A refuse la lecture. Le premier accord reste révoqué lorsque le second est ouvert. Les sondes continuent au-delà de 5,1 s après confirmation. Les vérifications de contrôle, lecture et recherche échouent comme prévu sur les deux accords, y compris après drainage et rétablissement du réseau.

Le RTT moyen mesuré sur dix allers-retours avant charge est de 120,468 ms avec NetEm. Les pertes observées sous charge sont de 1,95 % au départ de A et 2,02 % au départ de B. Sur 15 136 intervalles de 20 ms observés par les deux frontaux, 14 875 (98,28 %) dépassent simultanément 96 lectures sur A et 64 statuts sur B, y compris tous les échantillons entre chaque commande de retrait et les deux premiers refus. Ces compteurs incluent les attentes et les réponses en cours. Les intervalles manquants sont exclus.

La borne de cinq secondes porte sur l’âge de la décision au début de la réponse. Une lecture déjà validée peut se terminer. Les deux délais de confirmation côté lecteur sont des observations de ce pilote. Une perte de réponse ou une attente en file peut encore retarder un 403 au-delà de cinq secondes.

## Mise en œuvre et contrôles

Le [contrôle d’admission](../../admission_gate.go) garde deux files indépendantes. Le statut reprend la même logique de transfert direct au plus ancien demandeur admissible que la lecture. Chaque constructeur fixe sa propre attente. Les 64 gestionnaires restent disponibles pour traiter le statut. Seules les demandes supplémentaires, jusqu’à 48, peuvent attendre 150 ms. Elles n’ont encore consommé aucune transaction ni obtenu de permission. Une demande qui déborde ou expire reçoit le même refus vide qu’auparavant. En cas d’annulation après attribution, la place revient au demandeur suivant.

- [Tests de file](../../admission_gate_test.go) et [tests de route](../../admission_limits_test.go) sous horloge virtuelle. La 65e demande expire à 150 ms, la 113e est immédiatement refusée, une annulation libère sa place et les 48 demandes encore en attente voient un retrait à 149 ms. Avec les 16 transactions bloquées malgré l’annulation du client, les attentes de file puis de traitement local expirent à 150 et 250 ms. Après déblocage simulé à 10 s, les requêtes annulées ne livrent aucune permission, toutes les places sont rendues et la requête suivante réussit.
- Dix passages de la suite Go avec `-race` et FoundationDB sur `tmpfs` de 4 Gio, dont `TestRevokeDuringWrite`, `TestMigrateInPlace`, les limites de consultation à 3 et 4 s et la limite de réponse à 5 s. Seul `TestRecovery` est ignoré dans cette suite. Aucune modification du stockage ou de la restauration. Smoke à deux réplicas réussi. Quatre tests supplémentaires avec le tag `federation` réussis, dont le lecteur bilatéral HTTPS. Les campagnes optionnelles HAProxy et de perte de réplica n’ont pas été rejouées.

## Comparaison des binaires

Le témoin est le binaire livré de `1d17f90`. Le candidat est construit depuis une copie figée avec le changement de file. Deux VM KVM sur une même machine physique, trois vCPU et 3 Gio chacune, une base FoundationDB indépendante sur `tmpfs` par site, un réplica par site. Le lien privé introduit 60 ms et 2 % de perte aléatoire **dans chaque sens**. Les lectures partent de B vers A et nécessitent une consultation de B. Les clients directs sollicitent le statut sur B en local avec un autre accord. Ils partagent les ressources de B. Le même générateur vérifie les révisions, contenus, adresses et décisions sur les deux versions.

Les paliers ont été joués d’abord avec le témoin puis avec le candidat. Chaque palier suit 5 s de stabilisation. La concurrence reste fixe en boucle fermée. Une réponse rapide permet au client de repartir plus tôt. Un débit total de tentatives plus élevé peut donc correspondre à davantage de rejets. Les valeurs à 72 clients sont les médianes de trois passages de 30 s. Les autres paliers sont des mesures isolées de 12 s à 4 clients et 20 s à 96 et 128 clients.

| Clients directs de B | Lectures utiles/s avant → après | HTTP 503 des lectures avant → après | Statuts directs utiles/s avant → après |
|---:|---:|---:|---:|
| 4 | 665,2 → 672,0 | 0 % → 0 % | 2 344,0 → 2 210,9 |
| 72 | 289,2 → 331,4 | 56,05 % → 10,89 % | 3 257,0 → 839,1 |
| 96 | 230,3 → 380,5 | 64,86 % → 29,15 % | 3 159,4 → 2 021,0 |
| 128 | 181,9 → 177,6 | 71,60 % → 58,51 % | 2 638,7 → 1 326,7 |

Sur les trois passages à 72 clients, le témoin sert 280,7 à 295,8 lectures/s et le candidat 322,0 à 610,9. La médiane des échecs par lecture valide passe de 1,283 à 0,666. La dispersion est forte. Le débit direct du candidat varie de 694 à 4 238 décisions/s, et la fréquence du processeur physique a varié en cours d’essai. À 128 clients directs, la seule demande locale peut dépasser les 112 places de B. La baisse des 503 ne suffit pas à démontrer un gain de débit à ce palier.

## Comparaison alternée sur les mêmes VM

Pour réduire l’influence des changements de fréquence du processeur, une seconde campagne conserve les mêmes VM, les mêmes bases, les mêmes frontaux, les mêmes accords et le candidat sur A. Seul le binaire de B change. Les deux populations de clients reviennent à zéro avant chaque redémarrage de B. Le test exige une disponibilité HTTP 204, puis laisse 5 s à la charge pour se stabiliser. Trois paires de passages à 72 clients durent 20 s par version. Deux paires à 128 clients durent 15 s par version. L’ordre est inversé dans une paire de chaque type. La fréquence rapportée est la médiane des fréquences des processeurs logiques de la machine, échantillonnée chaque seconde. Elle ne mesure pas directement les cycles disponibles pour les invités.

| Paire | Clients de B | Premier binaire | Fréquence en MHz avant → après | Lectures utiles/s avant → après | HTTP 503 en % avant → après | Statuts directs utiles/s avant → après |
|---:|---:|---|---:|---:|---:|---:|
| 1 | 72 | témoin | 2700 → 2868 | 267,4 → 589,4 | 58,47 → 0,22 | 2681,9 → 3825,4 |
| 2 | 128 | témoin | 2700 → 2700 | 166,5 → 239,0 | 72,42 → 61,94 | 2356,1 → 2871,0 |
| 3 | 72 | candidat | 2699 → 2728 | 281,7 → 605,3 | 56,63 → 0,18 | 2878,8 → 3575,7 |
| 4 | 128 | candidat | 2505 → 2700 | 169,6 → 248,8 | 71,31 → 59,18 | 1975,4 → 2814,0 |
| 5 | 72 | témoin | 2554 → 2600 | 269,8 → 571,2 | 56,56 → 0,61 | 2137,3 → 2920,6 |

Dans le tableau, « avant → après » désigne toujours le témoin puis le candidat, quel que soit l’ordre de passage.

À 72 clients directs, les trois paires donnent un meilleur débit utile sur les deux routes avec la file. Les médianes de lecture passent de 269,8 à 589,4/s, les 503 de 56,63 % à 0,22 % et les 429 de 0,52 % à 7,72 %. La médiane des échecs par lecture réussie baisse de 1,393 à 0,086. Les statuts directs utiles passent de 2 681,9 à 3 575,7/s.

**Limite de capacité.** À 128 clients directs, les deux répétitions alternées montrent un gain mais encore 59 à 62 % de lectures en 503. Le partage FIFO ne réserve aucune capacité intersite. Il reste nécessaire de limiter la concurrence et de dimensionner B pour l’ensemble des appelants. Les VM partagent une machine physique et les clients directs tournent sur B. Les mesures ne prédisent donc pas une capacité de production.

## Plan initial et objectifs

À partir de `1d17f90`, le pilote Matrix entre deux VM KVM (3 vCPU, 3 Gio, une base FoundationDB en mémoire par site) impose 60 ms et 2 % de perte par sens. En 315 s, 216 lecteurs fermés de B vers A et 72 clients de statut locaux sur B ont obtenu 297,7 lectures valides/s, 111 382 HTTP 503 sur 206 458 lectures, 1 200 HTTP 429 et 3 050 décisions directes/s. Le frontal voit aussi les appels en attente de réponse. Il ne donne pas l’occupation exacte des gestionnaires.

B refuse immédiatement au-delà de 64 requêtes de statut. A ne dispose alors d’aucune confirmation exploitable et répond 503. Des clients locaux très rapides peuvent réoccuper les places avant l’arrivée du trafic intersite. C’est une hypothèse à vérifier. La charge CPU, les attentes FoundationDB ou les délais réseau peuvent également produire des refus.

### Étapes prévues

1. Reprendre le même profil en environnement isolé. Comparer à la référence historique et mesurer aussi le binaire témoin sur des paliers appariés. Fixer avant mesure le critère à charge égale à plus de 297,7 lectures valides/s, moins de 53,95 % de 503 et moins d’échecs totaux par lecture utile. Rapporter les débits de statut directs et les codes 429, 503, erreurs et réponses invalides séparément. Vérifier la saturation conjointe par les échantillons des deux frontaux. Explorer un palier supplémentaire au-delà de la capacité totale pour distinguer l’absorption des pointes de la surcharge durable.
2. Conserver 64 gestionnaires de statut par réplica et réutiliser la FIFO locale de `admission_gate.go` pour 48 demandes supplémentaires au maximum, pendant 150 ms au plus avant traitement. Avec 72 clients de fond, le solde théorique serait de 40 places si ces clients occupaient chacun une place, sans réservation pour A. Cette durée est un paramètre d’essai, distinct des 3,5 s de la file de lecture. Définir explicitement l’attente dans les constructeurs et dans les fixtures avec attente. Aucune priorité par identité déclarée. Un dépassement de capacité ou délai conserve le 429 vide sans cache. La file ne réserve aucune transaction locale. Conserver deux voies indépendantes et 16 places de transaction par voie, attente locale de 250 ms inchangée. Aucun changement de la capacité de lecture, du transport, de la CLI, du format, de la base ni des droits.
3. Ne rien décider avant la sortie de file. Garder contrôles de contexte et de validité, authentification, consultation fraîche du registre dans la transaction et vérification finale chez A. Ni cache de décision ni retry interne ni renouvellement de délai. Le départ de la consultation chez A précède toute attente chez B, la permission doit revenir avant 3 s, le refus avant 4 s et la production de contenu reste bornée par les 5 s initiales. Une erreur de statut demeure indisponible. Mesurer séparément la réception du 403 vide, qui dépend aussi des files et du réseau.
4. Tester avec horloge virtuelle la limite 64 + 48, le passage FIFO, le refus du suivant, l’expiration, l’annulation sans fuite de place, la révocation pendant l’attente et l’indépendance des voies. Vérifier les délais existants de A, la conservation de la file de lecture et les scénarios de reprise. Passer les tests Go avec détection de courses, l’intégration réelle et le smoke à deux réplicas sur base jetable. Aligner la documentation, conserver les rapports historiques. Un parc mixte conserve le protocole et les anciennes instances de B continuent de refuser immédiatement. Retour à l’ancien binaire après drainage, sans migration.
5. Rejouer le pilote complet sur les deux VM, un agent Codex par site, Matrix privé, une seule annonce. Vérifier la révision initiale, la modification silencieuse et la détection à la reprise depuis le même message, y compris le leurre local. Retirer successivement chez B puis A sur deux accords indépendants pendant une consultation en vol. Exiger zéro contenu après ces retraits contrôlés, un premier 403 vide en moins de 5 s depuis le lancement de chaque commande, des sondes au-delà de la fenêtre puis des contrôles après drainage. Consigner séparément les 429 et 503. En cas d’échec, mesurer la cause et revoir le dimensionnement. Ne pas extrapoler à tout réseau ou toute surcharge.

## Revue adversariale du plan par Sol

Revue en lecture seule par `gpt-6-sol` en effort `xhigh`, avant modification du code. Les points suivants précisent le protocole et les critères ci-dessus.

| Point | Décision et vérification |
|---|---|
| F1 · élevé | **Adopté.** Zéro contenu pour les nouvelles demandes et celle suspendue **avant** le contrôle de B. Une lecture déjà validée peut se terminer. [Le test de frontière](../../admission_window_test.go) vérifie séparément l’âge au début de la réponse à 5 s moins 1 ns, 5 s et 5 s plus 1 ns, sur les deux sites. |
| F2 · élevé | **Adopté.** Horloge monotone commune depuis le lancement de la commande, sans remise à zéro. Première sonde fraîche après confirmation, puis sondes séquentielles, dont une à partir de 5,1 s après confirmation. Seul un 403 vide confirme le refus. [Des contre-exemples](../../admission_gate_routes_test.go) montrent déjà 5,4 s et 6,477 s pour le client. Le seuil client est un objectif mesuré ici. |
| F3 · élevé | **Adopté.** Compléter la suite Docker avec `go test -race -count=1 -tags federation -run '^(TestBilateralReader|TestFederatedReaders|TestAdmissionHTTP1.*)$' .` sous Linux/Go 1.26. Les campagnes optionnelles, dont `TEST_F2_PROXY=yes`, restent distinctes du pilote Matrix. |
| F4 · élevé | **Adopté.** Inventorier et vérifier tous les B, y compris les versions à 16 places, avant de monter A en charge. Mesurer par réplica et réduire la charge de A avant de revenir sur B. Voir le [guide d’exploitation](OPERATIONS.md). |
| F5 · élevé | **Adopté.** Simuler des transactions bloquées sur les 16 places de B, annuler les requêtes et chronométrer expiration, restitution et réutilisation. La limite de file ne raccourcit pas une transaction FoundationDB en cours, dont [le délai configuré](../../foundation.go) est de 10 s. |
| F6 · moyen | **Ajusté.** Vérifier les plafonds internes, attentes et expirations de façon déterministe en test. Sur les VM, garder les binaires sans instrumentation et distinguer au frontal de B les codes envoyés à A et aux clients directs. Les mesures de requêtes en vol incluent les files et les réponses. Elles ne mesurent ni l’occupation exacte du serveur ni la durée interne des transactions réelles. |
| F7 · moyen | **Adopté.** Les 40 places sont un solde arithmétique si 72 places sont occupées. Aucune réservation par origine. A peut lancer 96 consultations et plusieurs A peuvent solliciter le même B. Comparer les débits de chaque population et prolonger au-delà de 112 clients de statut. |
| F8 · moyen | **Ajusté.** Témoin contemporain obligatoire, même générateur et mêmes paliers, trois fenêtres de 30 s à 216 + 72 avec 5 s de stabilisation chacune. Publier dispersion, réponses, erreurs et occupation. En boucle fermée, les départs égalent les fins plus la variation des requêtes en vol. Donner la durée moyenne estimée par population divisée par débit de réponses et les délais individuels des sondes. Les pertes aléatoires et les exécutions successives empêchent une comparaison paquet par paquet. |
