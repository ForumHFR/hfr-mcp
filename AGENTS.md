# AGENTS.md

Instructions pour les agents et contributeurs travaillant sur ce dépôt.

## Présentation

`hfr-mcp` fournit deux binaires Go pour [forum.hardware.fr](https://forum.hardware.fr) :

- `hfr-mcp` — serveur [MCP](https://modelcontextprotocol.io/) (transport stdio)
- `hfr` — CLI standalone

Fonctions : lire des topics, poster/éditer des réponses, citer (mono/multi), envoyer, lister, lire des MP et y répondre, lister catégories et topics, créer un topic.

## Build

```bash
go build ./cmd/hfr-mcp/   # serveur MCP
go build ./cmd/hfr/        # CLI
go build ./...             # tout
```

Go 1.25+ (voir `go.mod`). Dépendances clés : `modelcontextprotocol/go-sdk`, `PuerkitoBio/goquery`, `bogdanfinn/tls-client` (épinglé en 1.16.0 : à partir de 1.17, `go 1.27` est exigé).

## Vérification avant push

```bash
go vet ./...
golangci-lint run        # golangci-lint v2 (la CI épingle v2.11.4)
go build ./...
go test ./...            # en ajouter avec toute nouvelle logique
```

La CI (`.github/workflows/ci.yml`) lance `go vet` + `go test -race` + `golangci-lint` v2 + le build des deux binaires sur chaque push et PR. Reproduire localement avant de pousser.

## Structure

```
cmd/hfr/main.go            CLI : sous-commandes, parsing des args, --auth
cmd/hfr-mcp/main.go        Serveur MCP : login lazy, transport stdio
internal/hfr/client.go     Client HTTP, login, hash_check (anti-CSRF), cookie jar
internal/hfr/transport.go  Profil navigateur optionnel (tls-client)
internal/hfr/reader.go     Lecture de topics, mode print, batch concurrent
internal/hfr/parser.go     Parsing HTML (goquery), nettoyage du contenu
internal/hfr/post.go       Reply + Edit (détection du first post)
internal/hfr/mp.go         Messages privés
internal/hfr/categories.go Catégories et sous-catégories
internal/hfr/models.go     Post, Topic, TopicListItem, EditInfo
internal/hfr/errors.go     Types d'erreurs HFR
internal/hfr/version.go    Constante de version
internal/config/config.go  Fichier de config + env vars + vérif des permissions
internal/mcp/tools.go      Déclaration des outils MCP + handlers
internal/mcp/helpers.go    Formatage des résultats
```

Les structs d'entrée MCP portent des tags `jsonschema` : le SDK en dérive le schéma JSON automatiquement. **Pour ajouter un outil** : définir la struct d'entrée et le handler dans `internal/mcp/tools.go`, puis l'enregistrer via `mcp.AddTool` dans `RegisterTools`.

## Versions et releases

- Branches : `dev` = développement, `master` = releases. Merger `dev` → `master` au moment du bump de version.
- À chaque version : bumper la constante `Version` dans `internal/hfr/version.go` **et** ajouter une entrée dans `CHANGELOG.md`. Le User-Agent (`hfr-mcp/<Version>`) suit cette constante ; avec `browser_profile=chrome`, il est ajouté à la fin du User-Agent de Chrome.
- Pousser un tag `vX.Y.Z` déclenche `release.yml` : cross-compilation (linux/darwin/windows × amd64/arm64) et publication de la release GitHub.

## Configuration et authentification (runtime)

- Identifiants HFR : variables d'env `HFR_LOGIN` / `HFR_PASSWD` (prioritaires), sinon `./hfr.conf` puis `~/.config/hfr/config` (format `login=` / `passwd=`).
- Profil navigateur (opt-in) : `HFR_BROWSER_PROFILE=chrome` / `browser_profile=chrome`. Empreinte TLS/HTTP2 et en-têtes Chrome (User-Agent suivi de `hfr-mcp/<Version>`), contre le défi Cloudflare. La version de `chromeUA` suit `chromeProfile`.
- MCP : login *lazy* (connexion au premier appel d'outil), session conservée en mémoire pour la durée du process et renouvelée si HFR la refuse. Sans identifiants, le serveur démarre en lecture seule anonyme.
- Les outils d'écriture (`hfr_reply`, `hfr_edit`, `hfr_mp`, `hfr_mp_reply`, `hfr_create_topic`, `hfr_quote`) et la lecture des MP (`hfr_mp_list`, `hfr_mp_read`) exigent l'authentification ; `hfr_read`, `hfr_topics` et `hfr_cats` fonctionnent en anonyme.
- **Garde-fou d'identité** (#32) : les écritures sont refusées par défaut tant qu'aucun compte attendu n'est déclaré (`HFR_EXPECT_LOGIN` / `expect_login=` côté serveur, `expect` MCP ou `--pseudo` CLI par appel). Comparaison par pseudo (casse ignorée) ou userId ; syntaxe typée `pseudo:` / `id:`. Opt-out historique : `HFR_ALLOW_UNGUARDED_WRITES=1`. `hfr_whoami` / `hfr whoami` expose le compte actif. L'autorité = le cookie `md_user` de session relu juste avant chaque POST.

## Conventions de contenu HFR

- Le contenu des messages est en **BBCode HFR** : `[b]`, `[url=]`, `[quotemsg=post,topic,userId]`, etc.
- Smileys : *builtin* (~25, syntaxe `:code:`) vs *perso* (syntaxe `[:pseudo]`) — deux syntaxes distinctes.
- **Pas d'emoji Unicode dans les posts** : un emoji placé après une balise peut tronquer le message côté HFR.
- `[fixed]` est un bloc, jamais inline — utiliser `[b]` pour de l'emphase inline.

## Pièges connus (vérifiés en conditions réelles)

- HFR renvoie un **HTML différent en authentifié vs anonyme** (le contenu lui-même, pas seulement les boutons) — tester les deux modes.
- Nombre de pages d'un sujet : le lire dans la ligne de pagination (`tr.fondForum2PagesHaut`), nulle part ailleurs. Le champ caché `page` du formulaire de réponse vaut la page **suivante**, et les liens des messages peuvent mener à d'autres sujets (#34).
- Texte d'un message : seuls `<br />` et les blocs (`p`, `div`, `table`, `li`…) changent de ligne. Un saut de ligne brut vaut une espace (HFR en met souvent un juste avant `<br />`), `&nbsp;<br />` est une ligne vide et `&nbsp;` porte l'indentation du code : ne jamais prendre `.Text()` tel quel (#51).
- `userId` derrière un post : `hfr_quote` expose `[quotemsg=post,topic,userId]` (source de vérité, contrairement au libellé d'auteur de `hfr_read`).
- Session refusée : HFR répond **200** avec « Identifiants invalides ! », y compris à un login envoyé avec les cookies d'une session morte. Le client se reconnecte une fois, sans ces cookies.
- Cookies de session : `md_user` (pseudo), `md_id` (userId), `md_passs` (trois s). La valeur de `md_passs` est opaque : sa longueur et son format varient, ne jamais les vérifier.
- POST de réponse/édition : HFR exige le token anti-CSRF `hash_check` (récupéré au login). Un POST qui ne renvoie pas **tous** les champs attendus du formulaire peut modifier silencieusement des réglages du sujet (ex. l'abonnement aux notifications e-mail).
- MP (`cat=prive`) : lire n'importe quelle page (`forum2.php`) marque toute la conversation comme lue ; la liste (`forum1.php`) et le formulaire de réponse (`message.php`) ne changent rien. Après une réponse, HFR présente la conversation comme non lue à son propre auteur.
- Liste des MP : « non lu » = icône `closedbp.gif`. Le libellé rouge `[non lu]` parle des *autres* membres.
- Issue d'une écriture : HFR répond **200** même à un refus, avec un avis dans `div.hop` (« … avec succès ! » ou le motif du refus). Ne lire que cet avis. Sans avis, le résultat est inconnu : ne pas renvoyer à l'aveugle.
- Réponse à un MP : renvoyer tel quel le formulaire de `message.php`. Son `sujet` est le titre de la conversation, et le créateur d'un MP de groupe y reçoit la liste des membres (`newdest`).

## Documentation utilisateur

Voir `README.md` (installation, configuration MCP, usage de la CLI, roadmap).
