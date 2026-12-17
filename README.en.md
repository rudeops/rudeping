# rudeping

[Français](README.md) · **English**

[![CI](https://github.com/rudeops/rudeping/actions/workflows/ci.yml/badge.svg)](https://github.com/rudeops/rudeping/actions/workflows/ci.yml)
[![govulncheck](https://github.com/rudeops/rudeping/actions/workflows/govulncheck.yml/badge.svg)](https://github.com/rudeops/rudeping/actions/workflows/govulncheck.yml)
[![Plumber Score](https://score.getplumber.io/github.com/rudeops/rudeping.svg)](https://score.getplumber.io/github.com/rudeops/rudeping)
[![Release](https://img.shields.io/github/v/tag/rudeops/rudeping?label=release&sort=semver&color=blue)](https://github.com/rudeops/rudeping/releases/latest)
[![License](https://img.shields.io/github/license/rudeops/rudeping?color=blue)](LICENSE)
[![Newsletter RudeOps](https://img.shields.io/badge/newsletter-RudeOps-FEC824)](https://www.rudeops.com)

**A tool powered by [RudeOps](https://www.rudeops.com), the newsletter
about tech in general and DevOps in particular.**

![rudeping (demo)](docs/demo.en.gif)

**ping tells you it answers. curl tells you how. rudeping tells you both,
every second.**

When a site crawls, I want to know right away whether it's DNS, the network,
TLS or the server. ping only sees the network, curl only takes a snapshot.
rudeping sends one HTTP request per second and breaks it down step by step,
live. Enough to stop blaming the network out of habit.

## What it shows

- **Response time**: the last probe in big digits, then the average, p95,
  minimum, maximum and jitter. The digits turn orange when a probe is slower
  than 95 % of the others, and red when it fails. During an outage, the
  statistics make way for the error, how long it has lasted and the number of
  failures.
- **Availability**: the share of successful probes and the breakdown of
  responses (`200 ×148 · 503 ×1 · timeout ×1`). A network error or a 5xx
  response counts as a failure. A 404 is a response, not an outage: the
  server is there, the address is wrong.
- **Steps** of the last probe, as a waterfall: redirects, DNS, TCP, TLS,
  server wait and transfer. Each step starts where the previous one ends. If
  blue dominates, it's the network. If yellow dominates, it's the server. End
  of discussion.
- **History**: one bar per probe, blue for the network, yellow for the
  server. Failures stand out in red.
- **Events**: what changed while you were looking elsewhere. A switch from
  200 to 503, an outage and its duration once it's over, a new IP address, a
  new CDN point of presence, a new certificate.
- **Response**: HTTP status, protocol, size, CDN and point of presence, cache
  HIT rate, advertised HTTP/3, IP address reached.
- **TLS**: version, key exchange, cipher, certificate and expiry date, orange
  under 14 days and red under 3 days.
- **Headers** of the response, in yellow when they changed since the previous
  probe.

## What it doesn't do

On purpose.

- **No load testing**: one request at a time, never in parallel, and at
  least one second between two probes. Rude, not mean.
- **No API client**: GET or HEAD, no request body. For a POST, there's curl.
- **No full page**: a single resource. No images, no JavaScript.
- **No ICMP or traceroute**: the TCP connection time already works as a
  network ping. For the rest, there's mtr.
- **No monitoring**: no background service, no history on disk, no alerts.
  You start it, you watch, you quit.

## Requirements

- **Go 1.27.5** or newer, to build.
- A 24-bit color terminal.

rudeping is developed and tested on Linux. It also builds for macOS and
Windows, but I haven't tried it there yet.

## Installation

```sh
go install github.com/rudeops/rudeping@latest
```

Or from the sources:

```sh
git clone https://github.com/rudeops/rudeping.git
cd rudeping
go build -o rudeping .
```

## Usage

```sh
rudeping www.example.com
```

Without `http://` or `https://`, rudeping uses `https://`. Options go before
or after the address, like with ping:

| Option | Effect |
|---|---|
| `-i 2s` | delay between two probes (1s by default and at least) |
| `-c 20` | stops after 20 probes |
| `--timeout 5s` | maximum duration of a probe (10s by default) |
| `-4`, `-6` | forces IPv4 or IPv6 |
| `-L` | follows redirects (10 at most) |
| `-k` | accepts an invalid certificate |
| `-H "Name: value"` | adds a header to the request (repeatable) |
| `--head` | sends HEAD instead of GET |
| `--keepalive` | keeps the connection open from one probe to the next |
| `--json file` | writes a JSON report on exit |
| `--json -` | no interface: one JSON line per probe, then a summary |
| `--lang fr\|en` | interface language (system language by default) |
| `--demo` | fake data, no network request |
| `--version` | prints the version, then exits |

Keys: space to pause, `q` to quit. On its way out, rudeping leaves a
ping-style summary in the terminal:

```
--- https://www.example.com/ rudeping statistics ---
120 probes sent, 119 succeeded, 0.8% failed, time 2m 00s
time min/avg/max/p95/jitter = 82/124/339/256/27 ms
```

### In a script

`--json -` replaces the interface with one JSON line per probe, followed by
a summary. Something to keep jq busy:

```sh
rudeping --json - -c 10 www.example.com | jq 'select(.type == "probe") | .total_ms'
```

Like ping, rudeping exits with code 0 if at least one probe succeeded, 1 if
they all failed, and 2 if the arguments don't add up.

### Language

rudeping speaks French and English. It follows the system language
(`LC_ALL`, then `LC_MESSAGES`, then `LANG`): French if it starts with `fr`,
English in every other case. `--lang` forces one or the other. Klingon is
still not on the roadmap.

## How it measures

- **A fresh connection for every probe**, like curl: DNS, TCP and TLS are
  measured every time. With `--keepalive`, the connection is reused and only
  the server and the transfer remain.
- **The server wait** runs from the connection being ready to the first
  byte of the response. It includes sending the request, negligible except
  on a very slow line.
- **DNS goes through the system resolver**. If it caches answers
  (systemd-resolved, for instance), expect one millisecond instead of
  twenty. The site isn't fast, your cache is.
- **The size is what goes over the wire**, compressed: rudeping accepts
  gzip, br and zstd like a browser, and decompresses nothing. The body is
  read up to 10 MB, then thrown away.
- **The `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` variables are honored**,
  like curl does. Timings then go through the proxy.
- **The CDN is recognized by its headers**: Cloudflare, CloudFront, Fastly,
  Vercel, Netlify, Akamai, Azure Front Door and Bunny. The others go
  incognito.

## Privacy and security

rudeping only talks to the address you give it, and to the ones it redirects
to if you add `-L`. No telemetry, no calls anywhere else. It introduces
itself with the `User-Agent: rudeping/<version>` header.

Response bodies are read to be measured, then thrown away. Nothing is
written to disk, unless you ask for a report with `--json`. In that report,
cookie values are masked, and headers passed with `-H` only appear by name:
your `Authorization` stays home. The report still contains IP addresses and
response headers. Read it again before sharing it.

With `-k`, rudeping accepts any certificate, but still checks it to tell you
what's wrong. A red banner reminds you as long as the option is on. Handy
for an internal server, to be avoided anywhere else.

## Known limitations

- **HTTP/3 is not measured**: rudeping speaks HTTP/1.1 and HTTP/2, and only
  reports when a site advertises HTTP/3.
- **Timings are your machine's**: your wifi, your router and your VPN are
  part of the measurement. If everything is slow everywhere, look at home
  first.
- **A slow probe delays the next one**: rudeping never sends two requests at
  once. With a 10s timeout, a site that stopped answering is probed every
  10 seconds, not every second.

## Code layout

```
main.go               options, interface or JSON, summary, exit code
internal/probe/       one HTTP probe: steps, TLS, CDN, error classification
internal/stats/       statistics, response breakdown, events
internal/report/      JSON report and one-line-per-probe stream
internal/demo/        fake data for demo mode
internal/i18n/        interface texts, in French and English
internal/ui/          text interface (Bubble Tea)
internal/theme/       colors
```

Tests run with `go test ./...`.

## The RudeOps newsletter

rudeping was born in the workshop of [RudeOps](https://www.rudeops.com), an
independent tech and DevOps newsletter, written in French, for those who keep
systems running in production.

On the site, besides the newsletter: [guides](https://www.rudeops.com/guides)
(DevOps, the CAMS model, the three ways…), a
[tech glossary](https://www.rudeops.com/rudefinitions) and quizzes to prepare
for the Kubernetes KCNA and KCSA certifications.

**→ [Subscribe on rudeops.com](https://www.rudeops.com)** ·
[Archives](https://www.rudeops.com/newsletters) ·
[RSS](https://www.rudeops.com/feed.xml)

## License

[GPL v3](LICENSE).
