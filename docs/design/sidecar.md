# Sidecar-Profil: akmesh als Beiwagen im Container

Stand 09.12.2026: Der Plan ist im Paketschnitt aufgegangen. Was hier als Leiter
sidecar-1 bis sidecar-4 gedacht war, ist jetzt `akmesh-base`
(`docs/design/pakete.md`, acmesh-c28s): ein System mit apk, in das man weitere
Werkzeuge nachlaedt. Dieses Dokument bleibt als Begruendung, warum ein Beiwagen
beobachtet und nicht installiert; die Profile sidecar-1 und sidecar-2 gibt es
nicht mehr, ihre Messungen stehen in docs/measurements.md.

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
Größe aus der `report:`-Zeile. Gemessen am 09.12.2026:

| Stufe | Inhalt | Bytes | gepackt |
|---|---|---|---|
| `kuhl` | der Ausgangspunkt (Runtime plus Grundwerkzeuge) | 29.098.108 | 27,8 MiB |
| `sidecar-1` | + rg, jq, Archive, Binärleser, Prozesskontrolle | 32.157.820 | 30,7 MiB |
| `sidecar-2` | + Netz (curl, wget, netcat, ping, certinfo, ip, netstat) | 35.663.996 | 34,0 MiB |
| `sidecar-all` | alles inklusive Runtime (der Vergleichspunkt) | 43.769.980 | 41,7 MiB |

`sidecar-3` (sqlite3, gosh) und `sidecar-4` (Fremdformate) sind nicht gebaut: die
Entscheidung war, bis `sidecar-2` zu gehen.

## Ab wann es all-inclusive ist

Alles inklusive Runtime ist heute **43.769.980 Bytes** (41,7 MiB) - gemessen am
09.12.2026 mit `scripts/profiles/sidecar-all.txt`. Der früher notierte Wert
34.472.163 stammt vom 06.12. und ist veraltet; die Fremdformat-Konverter sind
seither um rund 9 MB gewachsen.

Abstand zur All-inclusive-Zeile:

| Stufe | Abstand | in Prozent |
|---|---|---|
| `kuhl` | 14.671.872 | 33,5 % |
| `sidecar-1` | 11.612.160 | 26,5 % |
| `sidecar-2` | 8.105.984 | 18,5 % |

Die Regel, die ich vorschlage: **eine Stufe, die weniger als 5 Prozent unter
"alles" liegt, wird nicht ausgeliefert** - sie wird zur Zeile "nimm `sidecar-all`"
im README, weil ein zweites Artefakt über fast denselben Inhalt eine zweite
Wahrheit wäre. 5 Prozent sind hier 2.188.499 Bytes. Keine der drei Stufen liegt
darunter; jeder Schnitt trägt seinen eigenen Namen zu Recht.

Erwartung für die nächsten Stufen, noch nicht gemessen: `sidecar-3` (sqlite3,
gosh) landet bei rund 40 bis 41 MB und damit schon im 5-Prozent-Band;
`sidecar-4` (Fremdformate) ist praktisch `sidecar-all` und wird nicht gebaut.

## Offene Entscheidungen

1. Soll `sidecar` ein Profil oder ein apk-Paket neben `akmesh-db` sein? Der
   Index kann beides, das Profil ist die Voraussetzung.
2. Gehören `apk` und `sshd` hinein? Ein Beiwagen soll nichts installieren und
   nichts anbieten - meine Empfehlung: nein.
3. Fehlende Werkzeuge, die kein Profil nachliefert und die wir bauen müssten -
   als Tickets angelegt: `yq` (acmesh-a5yw), `zstd` (acmesh-bwx1), `xz`
   (acmesh-a2d7), `ss` (acmesh-3kr2), `lsof` (acmesh-e9r8), `socat`
   (acmesh-93m4), `envsubst` (acmesh-7dm9), `tree` (acmesh-dd6t). Keines davon
   blockiert den Beiwagen.
