# F2 · Maintien du débit pendant le renouvellement des connexions

Le précédent pilote sur deux invités KVM à 2,4 s d’aller-retour et 2 % de perte par sens a retrouvé son débit après trois coupures. Sur 715 s il a aussi connu quinze interruptions collectives de plus de cinq secondes. Pendant les interruptions, la réutilisation au frontal de B tombait à 1,9 %. Hypothèse à vérifier sur le transport de A : avec un plafond commun de 112 connexions, les ouvertures qui survivent à leur appelant occupent les places des consultations suivantes. Les connexions obtenues tard sont refermées dès que la réponse arrive hors budget. Le phénomène pourrait s’amplifier à mesure des pertes.

1. Rejouer le témoin précédent avec 216 lecteurs et 128 clients de statut directs sur B. Conserver B pour la comparaison. Mesurer un départ à froid, un lien court à pertes, puis deux fermetures forcées du côté B avec latence et pertes.
2. Essayer de permettre une vague supplémentaire de connexions par parrain sur A. Garder 112 lectures, 112 connexions inactives au maximum et borner à 224 le total en cours de connexion, occupé et en réserve. Conserver les échéances TCP et TLS, la fenêtre de reprise de 15 s et le délai d’acquisition de 400 ms pendant la reprise. Aucune relance applicative du POST, aucun droit en cache. Ne jamais décaler le départ du budget de décision, lire une réponse positive tardive ou allonger les échéances de 3, 4 et 5 secondes. Évaluer les coûts par parrain et par réplica, y compris au retour d'une panne et sur lien rapide.
3. Étendre le test réseau du transport réel. Bloquer les ouvertures de la première vague puis annuler ses demandeurs. Vérifier la disponibilité de la seconde vague et le plafonnement de la troisième. Vérifier l'absence de POST pour les demandes annulées et l’utilisation d’une ouverture libérée pour un seul nouvel appel. Couvrir les chemins de refus.
4. Si les fermetures persistent, tester séparément une limitation de l’attente d’acquisition conditionnée à des observations de connexion lente récentes et réversibles par parrain. Vérifier qu’un parrain rapide et le démarrage à froid ne sont pas pénalisés. Comparer les changements un par un.
5. Conserver les critères de REPRISE-CONNEXIONS-F2.md. Mesurer les interruptions collectives, les débits, les erreurs, le retour à 32 lectures/s pendant 15 s, les clients exclus, l’équité et les deux délais de retrait sur connexions établies. Distinguer une sonde partie avant le retrait d’une sonde fraîche, le dernier contenu accepté, un refus temporaire et un 403 confirmé. Mesurer séparément la limite physique des 403 de bout en bout avec pertes. Valider à nouveau avec les deux agents sur Matrix.

## Revue du plan par Sol

Les sept observations ont conduit aux décisions suivantes.

| Observation | Suite donnée |
|---|---|
| F1 · élevée | Deux vagues bloquées peuvent saturer le transport. Le test retient les deux vagues au-delà de l’annulation de leurs demandeurs, fait échouer la demande suivante pendant la reprise et libère une seule ouverture pour un nouvel appel. |
| F2 · élevée | Le test de route avec B silencieux vérifie les 429 après 3,5 s et les 503 après 4 s. Un lecteur arrivé après les expirations peut encore accéder au service rétabli. |
| F3 · élevée | A ne relance jamais une consultation au niveau applicatif. Go peut remplacer une connexion réutilisée avant l’envoi du premier octet. Une erreur d’écriture simulée vérifie deux ouvertures et deux POST reçus pour deux décisions. |
| F4 · moyenne | Le seul changement de production par rapport au [pilote précédent](REPRISE-CONNEXIONS-F2.md) est le nombre total de connexions. Le détecteur mesure le temps depuis le début de la décision, attente comprise. |
| F5 · moyenne | Les essais du transport contrôlent ouvertures, attente, écritures et appels reçus. Le pilote observe aussi les connexions au frontal de B et l’attente CPU des invités. Ces agrégats ne prouvent pas la cause de chaque interruption. |
| F6 · moyenne | Conserver les fenêtres complètes et les deux coupures. Les essais sur un hôte partagé restent descriptifs. Une comparaison en ordre inverse est nécessaire pour interpréter les écarts de débit. |
| F7 · moyenne | Le pilote utilise le profil par défaut de l’image Go 1.26. Le profil de compatibilité des tests de transport sert au contrôle fonctionnel. Le [guide d’exploitation](OPERATIONS.md) chiffre les connexions par parrain et par réplica. |
