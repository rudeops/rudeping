# rudeping

**Français** · [English](README.en.md)

[![CI](https://github.com/rudeops/rudeping/actions/workflows/ci.yml/badge.svg)](https://github.com/rudeops/rudeping/actions/workflows/ci.yml)
[![govulncheck](https://github.com/rudeops/rudeping/actions/workflows/govulncheck.yml/badge.svg)](https://github.com/rudeops/rudeping/actions/workflows/govulncheck.yml)
[![Plumber Score](https://score.getplumber.io/github.com/rudeops/rudeping.svg)](https://score.getplumber.io/github.com/rudeops/rudeping)
[![Version](https://img.shields.io/github/v/tag/rudeops/rudeping?label=version&sort=semver&color=blue)](https://github.com/rudeops/rudeping/releases/latest)
[![Licence](https://img.shields.io/github/license/rudeops/rudeping?label=licence&color=blue)](LICENSE)
[![Newsletter RudeOps](https://img.shields.io/badge/newsletter-RudeOps-FEC824)](https://www.rudeops.com)

**Un outil propulsé par [RudeOps](https://www.rudeops.com), la newsletter de
veille sur la tech en général et le DevOps en particulier.**

![rudeping (démo)](docs/demo.gif)

**ping dit si ça répond. curl dit comment. rudeping dit les deux, chaque
seconde.**

Quand un site rame, je veux savoir tout de suite si c'est le DNS, le réseau,
le TLS ou le serveur. ping ne voit que le réseau, curl ne prend qu'une photo.
rudeping envoie une requête HTTP par seconde et la découpe étape par étape,
en direct. De quoi arrêter d'accuser le réseau par réflexe.

## Ce qu'il affiche

- **Temps de réponse** : la dernière sonde en gros chiffres, puis la moyenne,
  le p95, le minimum, le maximum et la gigue. Les chiffres passent à l'orange
  quand une sonde est plus lente que 95 % des autres, et au rouge quand elle
  échoue. Pendant une panne, les statistiques laissent la place à l'erreur, à
  sa durée et au nombre d'échecs.
- **Disponibilité** : la part des sondes réussies et la répartition des
  réponses (`200 ×148 · 503 ×1 · délai ×1`). Une erreur réseau ou une
  réponse 5xx compte comme un échec. Une 404 est une réponse, pas une panne :
  le serveur est bien là, c'est l'adresse qui est fausse.
- **Étapes** de la dernière sonde, en cascade : redirections, DNS, TCP, TLS,
  attente du serveur et transfert. Chaque étape démarre où la précédente
  s'arrête. Si le bleu domine, c'est le réseau. Si le jaune domine, c'est le
  serveur. Fin du débat.
- **Historique** : une barre par sonde, bleue pour le réseau, jaune pour le
  serveur. Les échecs ressortent en rouge.
- **Événements** : ce qui a changé pendant que vous regardiez ailleurs. Un
  passage de 200 à 503, une panne et sa durée une fois rétablie, une nouvelle
  adresse IP, un nouveau point de présence du CDN, un nouveau certificat.
- **Réponse** : code HTTP, protocole, taille, CDN et point de présence, taux
  de cache HIT, HTTP/3 annoncé, adresse IP contactée.
- **TLS** : version, échange de clés, chiffrement, certificat et date
  d'expiration, à l'orange sous 14 jours et au rouge sous 3 jours.
- **En-têtes** de la réponse, en jaune quand ils ont changé depuis la sonde
  précédente.

## Ce qu'il ne fait pas

Exprès.

- **Pas de test de charge** : une seule requête à la fois, jamais en
  parallèle, et une seconde au minimum entre deux sondes. Rude, pas méchant.
- **Pas de client d'API** : GET ou HEAD, sans corps de requête. Pour un POST,
  il y a curl.
- **Pas de page complète** : une seule ressource. Ni images, ni JavaScript.
- **Pas d'ICMP ni de traceroute** : le temps de connexion TCP sert déjà de
  ping réseau. Pour le reste, il y a mtr.
- **Pas de surveillance** : aucun service en arrière-plan, aucun historique
  sur disque, aucune alerte. On lance, on regarde, on quitte.

## Prérequis

- **Go 1.27.5** ou plus récent, pour compiler.
- Un terminal en couleurs 24 bits.

rudeping est développé et testé sous Linux. Il compile aussi pour macOS et
Windows, mais je ne l'y ai pas encore essayé.

## Installation

```sh
go install github.com/rudeops/rudeping@latest
```

Ou depuis les sources :

```sh
git clone https://github.com/rudeops/rudeping.git
cd rudeping
go build -o rudeping .
```

## Utilisation

```sh
rudeping www.example.com
```

Sans `http://` ni `https://`, rudeping utilise `https://`. Les options se
placent avant ou après l'adresse, comme avec ping :

| Option | Effet |
|---|---|
| `-i 2s` | délai entre deux sondes (1 s par défaut et au minimum) |
| `-c 20` | s'arrête après 20 sondes |
| `--timeout 5s` | durée maximale d'une sonde (10 s par défaut) |
| `-4`, `-6` | force IPv4 ou IPv6 |
| `-L` | suit les redirections (10 au plus) |
| `-k` | accepte un certificat invalide |
| `-H "Nom: valeur"` | ajoute un en-tête à la requête (répétable) |
| `--head` | envoie HEAD au lieu de GET |
| `--keepalive` | garde la connexion ouverte d'une sonde à l'autre |
| `--json fichier` | écrit un rapport JSON en quittant |
| `--json -` | sans interface : une ligne JSON par sonde, puis un résumé |
| `--lang fr\|en` | langue de l'interface (celle du système par défaut) |
| `--demo` | données fictives, sans requête réseau |
| `--version` | affiche la version, puis quitte |

Touches : espace pour mettre en pause, `q` pour quitter. En partant, rudeping
laisse un résumé façon ping dans le terminal :

```
--- https://www.example.com/ · statistiques rudeping ---
120 sondes envoyées, 119 réussies, 0,8 % d'échecs, durée 2 min 00
temps min/moy/max/p95/gigue = 82/124/339/256/27 ms
```

### Dans un script

`--json -` remplace l'interface par une ligne JSON par sonde, suivie d'un
résumé. De quoi occuper jq :

```sh
rudeping --json - -c 10 www.example.com | jq 'select(.type == "probe") | .total_ms'
```

Comme ping, rudeping sort avec le code 0 si au moins une sonde a réussi, 1 si
toutes ont échoué, et 2 si les arguments ne vont pas.

### Langue

rudeping parle français et anglais. Il suit la langue du système (`LC_ALL`,
puis `LC_MESSAGES`, puis `LANG`) : le français si elle commence par `fr`,
l'anglais dans tous les autres cas. `--lang` impose l'une ou l'autre. Le
klingon n'est toujours pas prévu.

## Comment il mesure

- **Une connexion neuve à chaque sonde**, comme curl : DNS, TCP et TLS sont
  mesurés à chaque fois. Avec `--keepalive`, la connexion est réutilisée et
  il ne reste que le serveur et le transfert.
- **L'attente du serveur** va de la connexion prête au premier octet de la
  réponse. Elle comprend l'envoi de la requête, négligeable sauf sur une
  ligne très lente.
- **Le DNS passe par le résolveur du système**. S'il garde les réponses en
  cache (systemd-resolved, par exemple), comptez une milliseconde au lieu de
  vingt. Ce n'est pas le site qui est rapide, c'est votre cache.
- **La taille est celle qui passe sur le réseau**, compressée : rudeping
  accepte gzip, br et zstd comme un navigateur, et ne décompresse rien. Le
  corps est lu jusqu'à 10 Mo, puis jeté.
- **Les variables `HTTP_PROXY`, `HTTPS_PROXY` et `NO_PROXY` sont
  respectées**, comme par curl. Les temps mesurés passent alors par le proxy.
- **Le CDN est reconnu à ses en-têtes** : Cloudflare, CloudFront, Fastly,
  Vercel, Netlify, Akamai, Azure Front Door et Bunny. Les autres passent
  incognito.

## Confidentialité et sécurité

rudeping ne parle qu'à l'adresse que vous lui donnez, et à celles vers
lesquelles elle redirige si vous ajoutez `-L`. Aucune télémétrie, aucun appel
ailleurs. Il se présente avec l'en-tête `User-Agent: rudeping/<version>`.

Le corps des réponses est lu pour être mesuré, puis jeté. Rien n'est écrit
sur le disque, sauf si vous demandez un rapport avec `--json`. Dans ce
rapport, les valeurs des cookies sont masquées, et les en-têtes passés avec
`-H` n'apparaissent que par leur nom : votre `Authorization` reste chez vous.
Le rapport contient tout de même les adresses IP et les en-têtes de réponse.
Relisez-le avant de le partager.

Avec `-k`, rudeping accepte n'importe quel certificat, mais le vérifie quand
même pour vous dire ce qui cloche. Un bandeau rouge le rappelle tant que
l'option est active. Pratique pour un serveur interne, à proscrire ailleurs.

## Limites connues

- **HTTP/3 n'est pas mesuré** : rudeping parle HTTP/1.1 et HTTP/2, et signale
  seulement quand un site annonce HTTP/3.
- **Les temps sont ceux de votre machine** : votre wifi, votre box et votre
  VPN font partie de la mesure. Si tout est lent partout, regardez d'abord
  chez vous.
- **Une sonde lente retarde la suivante** : rudeping n'envoie jamais deux
  requêtes à la fois. Avec un délai de 10 s, un site qui ne répond plus est
  sondé toutes les 10 s, pas toutes les secondes.

## Structure du code

```
main.go               options, choix entre interface et JSON, résumé, code de sortie
internal/probe/       une sonde HTTP : étapes, TLS, CDN, classement des erreurs
internal/stats/       statistiques, répartition des réponses, événements
internal/report/      rapport JSON et flux d'une ligne par sonde
internal/demo/        données fictives du mode démo
internal/i18n/        textes de l'interface, en français et en anglais
internal/ui/          interface en mode texte (Bubble Tea)
internal/theme/       couleurs
```

Les tests se lancent avec `go test ./...`.

## La newsletter RudeOps

rudeping est né dans l'atelier de [RudeOps](https://www.rudeops.com), une
newsletter de veille tech et DevOps indépendante, pour celles et ceux qui font
tourner des systèmes en production.

Sur le site, en plus de la newsletter : des [guides](https://www.rudeops.com/guides)
(le DevOps, le modèle CAMS, les trois chemins…), un
[glossaire de la tech](https://www.rudeops.com/rudefinitions) et des quiz pour
préparer les certifications Kubernetes KCNA et KCSA.

**→ [S'abonner sur rudeops.com](https://www.rudeops.com)** ·
[Archives](https://www.rudeops.com/newsletters) ·
[RSS](https://www.rudeops.com/feed.xml)

## Licence

[GPL v3](LICENSE).
