package i18n

var fr = Texts{
	Usage: `Utilisation : rudeping [options] adresse

Envoie une requête HTTP à intervalle régulier et détaille chaque réponse.

Options :
  -i durée           délai entre deux sondes (1 s par défaut et au minimum)
  -c nombre          s'arrête après ce nombre de sondes
  --timeout durée    durée maximale d'une sonde (10 s par défaut)
  -4, -6             force IPv4 ou IPv6
  -L                 suit les redirections
  -k                 accepte un certificat invalide
  -H "Nom: valeur"   ajoute un en-tête à la requête (répétable)
  --head             envoie HEAD au lieu de GET
  --keepalive        garde la connexion ouverte d'une sonde à l'autre
  --json fichier     écrit un rapport JSON en quittant
                     (- : une ligne JSON par sonde, sans interface)
  --lang langue      langue de l'interface : fr ou en (celle du système par défaut)
  --demo             données fictives, sans requête réseau
  --version          affiche la version, puis quitte

Touches : espace pour mettre en pause, q pour quitter.
`,
	Fatal:       "rudeping : %v\n",
	UnknownLang: "langue inconnue : %q (fr ou en)",
	NoTarget:    "indique une adresse à sonder, ou essaie --demo",
	OneTarget:   "une seule adresse à la fois",
	BadURL:      "adresse invalide : %q",
	BadHeader:   "en-tête invalide : %q (attendu : \"Nom: valeur\")",
	BothIP:      "-4 et -6 ne vont pas ensemble",
	BadCount:    "-c attend un nombre positif",
	BadTimeout:  "--timeout attend une durée positive",
	WriteReport: "écriture du rapport : %w",
	Written:     "rapport JSON écrit dans %s\n",

	Demo:      "mode démo",
	Paused:    "en pause",
	Done:      "terminé",
	Probe:     "sonde %d",
	InFlight:  "sonde %d en cours · %s",
	Since:     "depuis %s",
	Insecure:  "-k : certificat accepté sans vérification",
	TooSmall:  "agrandis la fenêtre pour afficher rudeping · q pour quitter",
	Keys:      "espace pause · q quitter",
	PoweredBy: "propulsé par ",

	Latency:      "TEMPS DE RÉPONSE",
	Down:         "EN PANNE",
	DownSince:    "depuis %s · %s",
	Avg:          "moy",
	P95:          "p95",
	Min:          "min",
	Max:          "max",
	Jitter:       "gigue",
	Waiting:      "en attente de la première réponse…",
	NoAnswer:     "aucune réponse pour l'instant",
	Availability: "DISPONIBILITÉ",

	Steps:  "ÉTAPES · DERNIÈRE SONDE",
	Phases: [6]string{"redirections", "DNS", "TCP", "TLS", "serveur", "transfert"},
	Reused: "connexion réutilisée",

	History: Plural{"HISTORIQUE · %d SONDE", "HISTORIQUE · %d SONDES"},

	Events:    "ÉVÉNEMENTS",
	Quiet:     "rien à signaler",
	Recovered: "rétabli après %s (%s)",
	Failures:  Plural{"%d échec", "%d échecs"},
	NewAddr:   "nouvelle adresse %s",
	NewPoP:    "nouveau PoP %s · %s",
	NewCert:   "nouveau certificat · expire le %s",

	Response:   "RÉPONSE",
	KeyStatus:  "statut",
	KeyTarget:  "cible",
	KeySize:    "taille",
	KeyServer:  "serveur",
	KeyCDN:     "CDN",
	KeyAddress: "adresse",
	Errors: [13]string{
		"erreur",
		"délai dépassé",
		"nom introuvable",
		"résolution DNS impossible",
		"connexion refusée",
		"connexion coupée par le serveur",
		"hôte injoignable",
		"certificat expiré",
		"certificat d'une autorité inconnue",
		"certificat émis pour un autre nom",
		"certificat invalide",
		"échec de la négociation TLS",
		"trop de redirections",
	},
	ErrorsShort: [13]string{"erreur", "délai", "DNS", "DNS", "refusée", "coupée", "injoignable", "TLS", "TLS", "TLS", "TLS", "TLS", "redirections"},
	FollowHint:  "-L pour suivre",
	Addresses:   Plural{"%d adresse vue", "%d adresses vues"},
	Cache:       "cache %s HIT",
	HTTP3:       "HTTP/3 annoncé",

	TLS:        "TLS",
	NoTLS:      "aucun : connexion en clair",
	KeyVersion: "version",
	KeyCipher:  "chiffrement",
	KeyCert:    "certificat",
	KeyExpiry:  "expiration",
	In:         "dans %s",
	ExpiresIn:  "expire dans %s",
	ExpiredFor: "expiré depuis %s",
	Unverified: "non vérifié : %s",
	DateLayout: "02/01/2006",
	TimeLayout: "15:04:05",

	Headers:      "EN-TÊTES",
	Changed:      "changé depuis la sonde précédente",
	ChangedShort: "changé",
	More:         Plural{"+ %d autre", "+ %d autres"},

	StatsHead: "--- %s · statistiques rudeping ---",
	Sent:      Plural{"%d sonde envoyée", "%d sondes envoyées"},
	Succeeded: Plural{"%d réussie", "%d réussies"},
	FailedPct: "%s d'échecs",
	Took:      "durée %s",
	Times:     "temps min/moy/max/p95/gigue = %s/%s/%s/%s/%s ms",

	SpanDays:       "%d j",
	SpanHours:      "%d h",
	ElapsedDays:    "%d j %d h",
	ElapsedHours:   "%d h %02d",
	ElapsedMinutes: "%d min %02d",
	Bytes:          [4]string{"o", "ko", "Mo", "Go"},
	Ms:             "ms",
	Seconds:        "%s s",
	Decimal:        ",",
	Percent:        " %",
	zeroIsOne:      true,
}
