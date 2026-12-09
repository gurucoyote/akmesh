# Sidecar-Profil: akmesh als Beiwagen im Container

Stand 09.12.2026, Entwurf. Martin: Nützlichkeit geht vor Größe; die Grenze von
30.000.000 Bytes aus `kuhl.txt` gilt hier nicht.

## Zweck

Ein Container, in dem eine Anwendung läuft (meist ein Node- oder
Go-Dienst), bekommt einen Beiwagen: eine Shell, mit der ein Agent nachsieht,
was im Container liegt, was das Programm an Dateien und Modulen braucht, welche
Ports offen sind und warum ein Skript nicht startet. Der Beiwagen teilt den
Namespace des Containers (`podman run --pid=container:app --net=container:app`),
also sieht er Prozesse und Ports des Dienstes, ohne ihn zu ändern.

Was der Beiwagen dafür können muss, in der Reihenfolge, in der ein Agent es
braucht:

1. nachsehen - `ls`, `stat`, `file`, `du`, `df`, `free`, `uname`, `ps`
2. lesen - `cat`, `head`, `tail`, `grep`, `rg`, `awk`, `sed`, `sort`, `uniq`,
   `wc`, `cut`, `tr`, `nl`
3. prüfen - `diff`, `cmp`, `sha256sum`, `base64`, `od`, `hexdump`, `strings`,
   `tar`, `gzip`, `unzip`
4. verstehen - `tracedeps` (was ein Skript an Dateien und Modulen zieht),
   `jq` für JSON, `certinfo` für TLS
5. Netz - `netstat`, `ip`, `ping`, `netcat`, `curl` oder `wget`
6. ausführen - `sh`, `kuhl` (JavaScript), `kpm` (Pakete), `gosh` (goja-Shell),
   `timeout`, `pgrep`, `pkill`, `killall`, `sleep`
7. Daten - `sqlite3`, wenn die Anwendung eine Datenbank hält

## Was heute schon drin ist

`scripts/profiles/kuhl.txt` (29.098.108 Bytes, gemessen 08.12.2026) bringt den
Runtime und die Grundwerkzeuge: `kuhl`, `kpm`, `sh`, `cat`, `ls`, `rm`, `mkdir`,
`mv`, `cp`, `chmod`, `touch`, `stat`, `file`, `df`, `du`, `free`, `uname`,
`hostname`, `ps`, `kill`, `timeout`, `tracedeps`, `grep`, `head`, `tail`, `wc`,
`sort`, `tr`, `cut`, `sed`, `awk`, `diff`, `patch`, `sha256sum`, `base64`,
`find`, `xargs`, `nl`.

Es fehlen für den Beiwagen: `rg`, `jq`, `tar`, `gzip`, `unzip`, `od`,
`hexdump`, `strings`, `cmp`, `tee`, `date`, `sleep`, `printenv`, `which`,
`pgrep`, `pkill`, `killall`, `certinfo`, `curl`, `wget`, `netcat`, `ping`,
`ip`, `netstat`, `sqlite3`, `gosh`.

## Der Plan: eine Messleiter statt einer Meinung

Jede Stufe ist ein eigenes Profil, gebaut mit `./scripts/build-bb.sh linux <name>`,
Größe aus der `report:`-Zeile, Dauer je Bau rund drei Minuten. Die Stufen sind
so geschnitten, dass jede einzeln beantwortet, was sie kostet.

| Stufe | Inhalt | Frage, die sie beantwortet |
|---|---|---|
| `sidecar-1` | kuhl + rg + jq + Text- und Archivwerkzeuge | Was kostet das Nachsehen und Lesen? |
| `sidecar-2` | + Netz (curl, wget, netcat, ping, ip, netstat, certinfo) | Was kostet der Blick auf Ports und TLS? |
| `sidecar-3` | + sqlite3 + gosh | Was kostet Daten und zweite Skriptsprache? |
| `sidecar-4` | + Fremdformate (any2md, pdf2md, docx2md, md2pdf ...) | Ab hier wird es all-inclusive |
| `all` | alles inklusive Runtime | Der Vergleichspunkt |

## Ab wann es all-inclusive ist

Alles inklusive Runtime ist heute 34.472.163 Bytes (gemessen 06.12.2026, in
`full.txt` festgehalten; `full` allein sind 28.229.756, `kuhl` allein
29.098.108). Sobald eine Sidecar-Stufe diese 34.472.163 erreicht oder nur noch
um Rundungsbeträge darunter liegt, ist der Schnitt sinnlos: dann ist das Binary
"alles" das richtige Artefakt, und ein eigenes Profil wäre eine zweite Wahrheit
über denselben Inhalt.

Die Regel, die ich vorschlage: **eine Stufe, die weniger als 5 Prozent unter
"alles" liegt, wird nicht ausgeliefert** - sie wird zur Zeile "nimm `full` mit
`kuhl`" im README. Das sind hier alles unter rund 1,7 MB Abstand.

## Voraussicht nach den bisherigen Zahlen

- Fremdformate sind der schwere Block: `docs` allein kostet 10.420.348 Bytes
  über dem Kern, `net` 18.923.644 und `remote` 21.205.116.
- `kuhl` (29,1) plus Netz (rund 4) plus Daten (rund 3) landet bei etwa 36 MB,
  also **über** "alles" (34,5). Damit ist `sidecar-3` schon der Punkt, an dem
  all-inclusive billiger ist.
- Die spannende Frage ist deshalb nur noch `sidecar-1`: bleibt sie deutlich
  unter 30 MB, ist sie der eigentliche Beiwagen und die Netz- und Datenstufen
  gehören in ein eigenes Paket (`akmesh-sidecar-net`, `-db`), das man dazulegt.

## Offene Entscheidungen

1. Soll `sidecar` ein Profil oder ein apk-Paket neben `akmesh-db` sein? Der
   Index kann beides, das Profil ist die Voraussetzung.
2. Gehören `apk` und `sshd` hinein? Ein Beiwagen soll nichts installieren und
   nichts anbieten - meine Empfehlung: nein.
3. Fehlende Werkzeuge, die kein Profil nachliefert und die wir bauen müssten:
   YAML (`yq`-Entsprechung), `zstd`, `xz`, `ss`, `lsof`, `socat`, `envsubst`,
   `tree`. Jedes davon ist ein eigenes Ticket, keines blockiert den Beiwagen.
