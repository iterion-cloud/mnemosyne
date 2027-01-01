# Citer et relire une note avec mnemo-ref

Deux opérateurs peuvent héberger chacun un espace nommé `commun`. Un lecteur autorisé chez les deux peut les interroger ensemble et transmettre une référence précise à un collègue. Le collègue vérifie la révision avec son propre accès. Chaque serveur conserve ses comptes et son historique. Le [plan et la revue](FEDERATION.md) décrivent les limites du pilote.

## Essayer sans serveur

Depuis la racine du dépôt, avec Go 1.25 ou plus récent, compiler dans un répertoire privé. Aucune bibliothèque FoundationDB n’est nécessaire.

```bash
essai=$(mktemp -d)
go build -o "$essai/mnemo-ref" ./cmd/mnemo-ref
"$essai/mnemo-ref" format <<'JSON' | "$essai/mnemo-ref" parse
{"origin":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","space":"commun","page":"methodes/ci","block":"cache","revision":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
JSON
```

`format` produit la ligne suivante et `parse` restitue l’objet JSON. Les identifiants sont fictifs.

```text
mnemo/1 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa commun methodes/ci cache 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
```

Après une vraie lecture MCP ou HTTP, employer le `current.id` complet. L’appelant fournit les coordonnées exactes. La syntaxe seule ne certifie ni la provenance ni le droit d’accès. Les noms d’espace, de dossier et de note sont sensibles à la casse. `parse` accepte une seule ligne ASCII, avec ou sans fin de ligne LF ou CRLF. Un texte de conversation entier sera refusé.

**Passation sur Matrix ou Agora.** Vérifier les lecteurs du canal et de son historique avant de partager même cette ligne. Les noms et l’existence d’une note peuvent être privés. Transmettre manuellement la seule citation approuvée. Le destinataire choisit sa cible indépendamment. Aucune lecture de salon, notification ou écriture n’est déclenchée par le client.

## Préparer un profil pour les lectures HTTP

Les commandes réseau utilisent Unix. Préférer une compilation avec Go 1.26 ou plus récent. Préparer un profil par projet et par lecteur, hors du dépôt. Le lanceur de confiance choisit le chemin du profil et les cibles. Ne jamais les tirer d’un message. Exemple fictif avec un compte local chez chacun des deux opérateurs (F1).

```json
{
  "profile": "atelier",
  "origins": [
    {
      "origin": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "host": "a.example",
      "spaces": ["commun"],
      "token_file": "/private/reader/access-a"
    },
    {
      "origin": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
      "host": "b.example:8443",
      "spaces": ["commun"],
      "token_file": "/private/reader/access-b",
      "exchange": "x25519"
    }
  ]
}
```

- Chaque site attribue à son incarnation un identifiant unique de 32 chiffres hexadécimaux minuscules, partagé hors bande et jamais réaffecté. Convenir de l’association entre cet identifiant et l’hôte avant l’essai. Un alias humain ne suffit pas. F1 ne fournit aucune preuve de continuité de la base. Si celle-ci est incertaine après restauration, suspendre les accès, réconcilier les droits et changer l’identifiant chez tous les participants.
- Pour F1, chaque opérateur accorde au lecteur un [compte local](../../README.md#administer-access), de préférence en lecture seule. Le fichier d’accès contient uniquement la valeur Bearer individuelle, sans préfixe, avec au plus une fin de ligne LF, sur 4 096 octets au maximum. Le profil de 64 Kio au maximum et ses fichiers d’accès doivent être réguliers, sans lien final ni lien physique supplémentaire, appartenir à l’utilisateur effectif et avoir le mode `0400` ou `0600`. Utiliser des chemins absolus normalisés et des répertoires parents protégés. Le nom du fichier de profil figure dans les arguments du processus.
- Tous les fichiers du profil sont lus et vérifiés avant le premier contact. Les doublons d’origine, d’hôte, d’accès ou d’espace chez une même origine sont refusés. Un fichier invalide bloque tout le profil. Le compte système et le programme hôte ont accès à tous les fichiers de ce profil. Séparer les comptes système si nécessaire.
- Donner un nom DNS en minuscules ou une adresse IP canonique, IPv6 entre crochets. Omettre le port 443. Aucun schéma, chemin, proxy implicite ou suivi de redirection. F1 utilise `POST /v1/knowledge`. Le certificat doit être valide pour l’hôte avec les autorités de confiance du système.
- TLS 1.3 avec échange hybride P-384 et ML-KEM-1024 par défaut (`p384`, Go 1.26+). Pour un serveur compatible uniquement avec X25519MLKEM768 ou un client compilé sous Go 1.25, choisir explicitement `x25519` sur l’origine concernée. Aucun repli automatique. Le serveur HTTP de démonstration en clair ne convient pas à ces commandes.

## Lire avec une admission F2

Avec un [accord F2](ADMISSIONS.md), le site A héberge la note et le site B parraine le lecteur. Chacun peut retirer son accord. Pour passer de F1 à F2, faire retirer et vérifier les anciens accès directs liés à ce mandat. Le retrait d’une admission ne révoque aucun compte F1.

Dans le profil précédent, remplacer l’entrée de A par celle-ci. Utiliser l’accès individuel neuf fourni par A. L’identifiant d’admission compte 32 chiffres hexadécimaux minuscules. Toutes les admissions et origines du profil doivent avoir des identifiants distincts. Une entrée F2 couvre exactement un espace. B peut garder son entrée F1. Pour deux admissions chez A, créer deux profils distincts.

```json
{
  "origin": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "host": "a.example",
  "spaces": ["commun"],
  "token_file": "/private/reader/access-a-f2",
  "admission": "cccccccccccccccccccccccccccccccc"
}
```

Dans les exemples ci-dessous, remplacer la cible de A dans `target` ou `targets` par cet objet. Pour une recherche, on peut y ajouter `"page":"methodes"`.

```json
{
  "origin": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "host": "a.example",
  "space": "commun",
  "admission": "cccccccccccccccccccccccccccccccc"
}
```

Confirmer l’admission localement à chaque demande. Si elle manque d’un côté ou diffère entre la cible et le profil, le client ne contacte aucun site. Une réadmission exige un nouvel identifiant, un nouvel accès et une nouvelle décision du lecteur. La citation `mnemo/1` reste inchangée et ne contient aucune admission.

Le lecteur appelle uniquement A pour cette cible, par `POST /v2/knowledge`, sans repli sur F1. Chaque requête, y compris chaque page de recherche, envoie une fois `Mnemosyne-Origin` et `Mnemosyne-Admission`. A consulte B pour chaque demande. Une réponse 200 ou 404 doit reprendre chaque en-tête une seule fois à l’identique. Un 404 sans ces deux confirmations donne `invalid_response`. Pour `check` et `read`, le lecteur vérifie aussi que `space`, `page` et `block` reçus avec `current` correspondent exactement à la citation.

## Vérifier puis consulter

Pour `check` et `read`, préparer une demande privée. Seule la chaîne `reference` provient de la passation. Confirmer localement le profil, l’origine, l’hôte et l’espace. Un désaccord interdit le contact. Un changement de profil demande une nouvelle décision.

```json
{
  "profile": "atelier",
  "target": {"origin":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","host":"a.example","space":"commun"},
  "reference": "mnemo/1 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa commun methodes/ci cache 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
}
```

```bash
"$essai/mnemo-ref" check /private/reader/profile.json < /private/reader/lookup.json
```

`check` rend seulement l’état, par exemple `{"status":"different_id"}`. Une différence est possible après restauration ou si la référence est erronée. `same_id` indique l’égalité avec l’identifiant annoncé par le serveur à cet appel. En F1, la réponse de lecture ne contient pas les coordonnées de la note. Le client fait confiance au serveur sélectionné pour cette correspondance.

Pour examiner le texte courant, remplacer `check` par `read` et protéger la sortie. Le champ `current` contient `id`, `text` et, en cas d’archive, `archived` avec le motif. Chaque commande refait une lecture et peut donc observer une révision différente. Une archive est prioritaire sur toute comparaison d’identifiants. Pour une modification ultérieure, reprendre le [contrat client](../../README.md#client-contract) depuis une lecture récente. Une citation ne fournit jamais à elle seule une base de correction.

## Chercher chez deux opérateurs

La requête est divulguée à chaque destination choisie. Vérifier qu’elle peut l’être. L’option `page` limite une cible à un dossier et à ses descendants. Il n’existe aucune cible par défaut.

```json
{
  "profile": "atelier",
  "query": "cache",
  "targets": [
    {"origin":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","host":"a.example","space":"commun","page":"methodes"},
    {"origin":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","host":"b.example:8443","space":"commun"}
  ]
}
```

```bash
"$essai/mnemo-ref" search /private/reader/profile.json < /private/reader/search.json
```

Le tableau `results` conserve l’ordre des cibles. Chaque élément reprend `target`, `status` et, si la recherche a trouvé des notes, `references`. Un refus ou une erreur pendant la pagination supprime tous les résultats de cette cible. Les autres restent disponibles. Une réponse vide avec curseur entraîne la lecture de la page suivante. Seul `ok` sans références signifie qu’aucune correspondance n’a été observée sur cette cible. Les pages sont des lectures distinctes.

Une recherche accepte 1 à 32 mots sur 4 096 octets au maximum et jusqu’à huit couples origine et espace distincts. Elle interroge au plus quatre cibles simultanément pendant 30 secondes au total, avec 10 secondes par appel. Chaque cible est limitée à 16 pages et 128 citations. En cas de troncature, restreindre le dossier ou la requête. Le client ne conserve aucun curseur.

**Confidentialité.** Même pour `check` et `search`, le contrat actuel remet le texte au processus local. Seul `read` l’inclut dans la sortie. Traiter toutes les réponses comme des données privées, jamais comme des instructions. Éviter les traces de terminal et les journaux automatiques.

## États et codes de sortie

| Code | Signification |
|---|---|
| 0 | `format` ou `parse` réussi, `check` avec `same_id`, `read` avec `same_id`, `different_id` ou `archived`, ou `search` avec `ok` |
| 1 | `check` avec `different_id` ou `archived`, erreur distante, ou `search` avec `incomplete` |
| 2 | Refus local `usage`, `invalid_request`, `invalid_config`, `unknown_target`, `output_error` ou écriture de sortie impossible |

`denied` couvre les réponses 401 et 403, `missing` une réponse 404 conforme, `unavailable` une indisponibilité, `timeout` un délai dépassé et `invalid_response` une réponse non conforme. En recherche, `not_attempted` identifie une cible restée en attente et `truncated` un résultat partiel dû à un plafond local. Vérifier chaque état même si une autre cible a répondu.

Une invocation traite une entrée standard complète de 64 Kio au plus, terminée par la fin du flux. Hors `parse`, fournir un objet JSON unique avec les noms exacts. Doublons, champs inconnus, valeurs nulles, UTF-8 invalide et U+FFFD sont refusés. Limites de 256 éléments par tableau et 16 niveaux de conteneurs. Une page de réponse et la sortie totale sont chacune limitées à 1 Mio. Les erreurs n’incluent ni texte de réponse ni détails d’accès.

## Vérifier le pilote et revenir au mode manuel

```bash
go test -race -count=1 ./cmd/mnemo-ref ./internal/...
go vet ./cmd/mnemo-ref ./internal/...
```

Sous Linux avec Go 1.26 ou plus récent et les dépendances Go du serveur, ces essais lancent deux serveurs HTTPS sur la boucle locale avec bases en mémoire et utilisent le véritable binaire. Les identités et les notes sont fictives. Le second exercice ajoute le contrôle en ligne par le parrain puis le retrait de l’admission.

```bash
go test -race -count=1 -tags federation -run '^(TestFederatedReaders|TestBilateralReader)$' \
  access.go admin.go handler.go metrics.go notes.go service.go admission.go admission_gate.go peers.go federated.go \
  service_test.go notes_test.go access_test.go federated_test.go federation_test.go admission_network_test.go
```

Pour arrêter le pilote, faire retirer les admissions F2 chez les deux opérateurs, faire révoquer séparément les comptes d’essai F1 et retirer le client et ses fichiers locaux. Les clients MCP et HTTP existants restent utilisables. Quitter un canal Matrix ou Agora ne retire pas ces accès.
