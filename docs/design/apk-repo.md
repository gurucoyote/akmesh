# Ein eigenes apk-Repository

> **Stand 07.12.2026: Repo und Pages stehen (200 auf der Wurzel), Pakete noch nicht.**
> Ort: GitHub Pages in einem eigenen Repo `gurucoyote/akmesh-apk`. Zuschnitt: Module,
> nicht ein einziges Paket. Aufgenommen werden akmesh samt Schnitten und die
> Schwesterprojekte kuhl, narwal, suntoad und remu.
> Der Erzeuger ist fertig (apkbuild, in der Batterie geprüft); es fehlen
> Verpackung und Ablage.

Gemessen am 07.12.2026 mit dem veröffentlichten v0.2.0 (docs/measurements.md,
"akmesh als .apk, von Hand gebaut"): Paket bauen, Index signieren, in eine leere
Wurzel mit nur dem öffentlichen Schlüssel installieren, das Binary meldet
`akmesh v0.2.0`. Der Weg funktioniert also; offen ist, wer ihn regelmäßig geht.

## 1. Warum Module

Der apk-Weg ist für zwei Dinge da: das laufende Werkzeug aktualisieren (auch das
volle) und Zusatzmodule nachladen. Ein einziges Paket `akmesh` könnte nur das
erste. Deshalb:

- `akmesh` - das volle Binary, die Aktualisierung.
- `akmesh-docs`, `akmesh-net`, `akmesh-remote`, `akmesh-shell` - die Schnitte als
  eigene Pakete. Wer nur Dokumente oder nur Skripte will, lädt nur das.
- `kuhl`, `narwal`, `suntoad`, `remu` - die Schwesterprojekte, jedes mit eigener
  Version und ohne Abhängigkeit untereinander. `akmesh` bringt sie eingebettet
  mit; wer sie einzeln will, installiert sie einzeln.

Ein Repo-Eintrag ist damit die ganze Welt: ein Werkzeug, seine Schnitte, seine
Geschwister.

## 2. Ablage und Adresse

GitHub Pages aus dem Repo `gurucoyote/akmesh-apk`, Branch `gh-pages`:

    <pages>/linux/x86_64/APKINDEX.tar.gz
    <pages>/linux/x86_64/akmesh-0.2.0-r0.apk
    <pages>/linux/arm64/...
    <pages>/windows/x86_64/...

Die Zeilen in `etc/apk/repositories` sind plattformweise und ohne Arch; der
Client hängt die Arch an:

    https://gurucoyote.github.io/akmesh-apk/linux
    https://gurucoyote.github.io/akmesh-apk/windows

Getrennt nach Betriebssystem statt über `arch = windows-amd64`, weil der
Windows-Client `x86_64` meldet wie der Linux-Client. Zwei Ordner trennen sauber,
ohne dass jeder Aufruf `apk --arch windows-amd64` mitbringen muss.

Es genügt ein statischer Ordner: kein Server-Programm, keine API. Pages liefert
https und kein Ratenlimit wie `raw.githubusercontent.com`.

## 3. Der Index

Ein gzip-Tar mit den Mitgliedern `.SIGN.RSA.<name>.rsa.pub`, `APKINDEX` und
`DESCRIPTION`. Pro Paket die Zeilen C, P, V, A, S, I, T, D; `apkbuild index`
schreibt sie aus den `.PKGINFO`-Dateien. Abhängigkeiten zeigen nur auf Namen aus
demselben Repo; `akmesh` hat keine.

## 4. Signaturen und Schlüssel

Eine Ebene, nicht zwei: Paket und Index werden von demselben Schlüssel signiert.
Der private Teil liegt ausschließlich als Repository-Secret in `gurucoyote/akmesh-apk`;
der öffentliche Teil liegt im Repo (`keys/akmesh.rsa.pub`), im Bündel unter
`etc/apk/keys/` und im Aggregator-Checkout. Ein 2048-Bit-RSA genügt
(PKCS1v15, SHA-1 oder SHA-256).

Der Client prüft zusätzlich den datahash des Pakets gegen den Index; beide
Hashes sind sha256 in Hex.

Falle beim ersten Veröffentlichen: ein unsignierter Index, den ein Client einmal
per `apk update` gesehen hat, bleibt als UNTRUSTED im Cache, und danach scheitert
auch `add` am inzwischen signierten Index. Deshalb wird nie ein unsignierter
Index veröffentlicht, auch nicht kurz.

## 5. Wie gebaut wird

Ein Aggregator statt fünf Schreibrechten: `gurucoyote/akmesh-apk` holt die
veröffentlichten Release-Artefakte der Projekte und baut daraus Pakete. Die
Quell-Repos brauchen dafür kein Secret und kein Push-Recht.

1. Für jedes Projekt den neuesten Release lesen (oder einen gepinnten Tag aus
   `projects.txt`).
2. Die Assets herunterladen (linux-amd64, linux-arm64, windows-amd64) und gegen
   die mitgelieferte SHA256SUMS prüfen.
3. `apkbuild` aus einem gepinnten akmesh-Tag bauen und je Plattform `build` und
   `index --key` laufen lassen.
4. Erst den ganzen neuen Baum bauen, dann nach `gh-pages` tauschen; der alte
   Stand bleibt bis dahin stehen. Alte Fassungen bleiben im Repo, denn nur so
   kann ein Client eine Nummer festnageln oder zurückgehen (`apk add name=ver`).
   `scripts/merge-site.sh` im Repo akmesh-apk legt den neuen Baum über den
   alten, lässt je Version genau einen `pkgrel` stehen (0.2.0-r1 ersetzt r0) und
   baut den Index zuletzt, über alles, was übrig ist. Obergrenze sind 20
   Fassungen je Paket und Plattform; ältere räumt der Lauf weg und sagt es.
   Grund für die Grenze: Pages empfiehlt, unter 1 GB zu bleiben, und akmesh
   belegt je Plattform rund 12 MB.
5. Ein Paket trägt, was das Release mitbringt: mehrere Programme, Doku und
   Bibliotheken. `scripts/tree-from-release.sh` nimmt einen entpackten Ordner und
   erkennt zwei Formen - liegt schon `usr/` darin, wird er unverändert übernommen;
   liegt alles flach, wird einsortiert: Programme nach `usr/bin`, `*.so*` nach
   `usr/lib/<paket>`, DLLs neben die .exe, Lizenz und Liesmich nach
   `usr/share/doc/<paket>`. `make-apk.sh` baut daraus mit `--tree`.

Versionierung: `pkgver` ist der Tag ohne `v` (0.2.0), `pkgrel` ist 0 beim ersten
Bau dieser Nummer und zählt Neubauten derselben Nummer.

Auslöser: `workflow_dispatch` von Hand, `schedule` (täglich als Netz) und
`repository_dispatch` (falls ein Projekt je selbst meldet).

Entschieden am 08.12.2026 (acmesh-p8u9): Die Schwesterprojekte bekommen keine
Zertifikate und keine Tokens, die in dieses Repo schreiben dürfen. Nach einem
Release eines Schwesterprojekts wird der Lauf von Hand gestartet, aus der
Umgebung, in der die Arbeit ohnehin passiert:

    gh workflow run build.yaml -R gurucoyote/akmesh-apk --ref main

Das ist kein Notbehelf, sondern die Regel: ein Schlüssel je Projekt wäre ein
Secret mehr, das gepflegt und widerrufen werden muss, und der Anlass (ein neues
Release) entsteht ohnehin in derselben Sitzung. Der tägliche Timer bleibt das
Netz für alles, was von Hand vergessen wird; er läuft um 03:17 UTC, also ist der
Index spätestens am nächsten Morgen nachgezogen.

Was die Schwesterprojekte dafür brauchen: veröffentlichte Releases mit denselben
Assetnamen wie akmesh und narwal (`<name>-<tag>-<os>-<arch>.tar.gz|zip` plus
SHA256SUMS). kuhl, narwal, suntoad, remu und tes erfüllen das heute und stehen im
Index.

## 6. Vertrauen von Anfang an

1. **Schlüssel mitliefern** (der richtige Weg): der öffentliche Schlüssel liegt
   im Bündel unter `root\etc\apk\keys\`, dann ist vom ersten Aufruf an alles
   verifiziert, ohne Ausnahme und ohne Sonderfall.
2. Einmal unsigniert bootstrappen ist Alpines Weg für ein neues Repo, hinterlässt
   aber genau die Lücke, die das Bündel vermeiden soll.
3. `apk add ./unser-key.rsa.pub` als Erweiterung wäre ehrlich, ist nicht gebaut
   und nicht nötig, solange Weg 1 greift.

In `apk` hängt Vertrauen am Schlüssel, nicht am Paket; es gibt kein "dieses eine
Paket ist vertraut".

## 7. Was uns das kostet

Nichts. Pages und Releases sind für öffentliche Repos kostenlos, ein eigener
Schlüssel kostet nichts, und ein statischer Ordner genügt.

## 8. Offene Punkte

- Wie `akmesh-docs` und die anderen Schnitte installieren: entschieden am
  08.12.2026 (acmesh-9io0). Jedes Paket heisst wie sein Programm und legt es nach
  usr/bin/<paketname>; sie liegen also neben `akmesh` und ersetzen es nicht. Der
  Umbau passiert in tree-from-release.sh (vierter Parameter AS) und im
  Sammel-Workflow, der die Cut-Assets an ihrem Suffix erkennt.
- arm64-Pakete nur für Linux; eine Windows-arm64-Matrix gibt es nicht.
- `apk upgrade` aus dem Bündel gegen Pages ist noch nicht gemessen.
- Private Schlüssel erzeugen und als Secret hinterlegen: macht Martin, nicht der
  Agent (keine Schlüssel im Chat, kein Secret durch die Werkzeuge).
