# Pakete: vier Schnitte statt sechs

Entschieden am 09.12.2026 (acmesh-c28s). Die Zahlen sind am gebauten Binary
gemessen, statisch verlinkt und gestrippt; die Profile liegen in
`scripts/profiles/`, gebaut mit `./scripts/build-bb.sh linux <profil>`, die
Messungen in `docs/measurements.md`.

## Das Ziel

Wenige Pakete, jedes mit einem eigenen Versprechen. Kein Paket nur wegen zwei
Werkzeugen, kein zweites Paket, das fast dasselbe ist. Wer etwas anderes will,
schnuert sich sein eigenes: die Profile und `keep-cap` sind die Werkbank, ein
eigenes Binary ist ein Befehl.

## Die vier

| Paket | Capabilities | Bytes | Verspricht |
|---|---|---|---|
| akmesh-harness | files shell inspect fetch keys | 20467836 (20,5 MB) | ein Sandkasten: lesen, schreiben, suchen, holen, nachsehen. Kein Installieren, kein Login, kein Lauschen, kein Dienst |
| akmesh-base | files shell inspect fetch keys install accounts privileged remote daemons | 22323324 (22,3 MB) | ein System: busybox plus apk, mit ssh und sshd, mount und den Daemons. Auch der Beiwagen |
| akmesh-tools | docs db | 14450812 (14,5 MB) | fremde Formate: die 14 Konverter und sqlite3. Wird neben ein System gelegt, nicht statt eines |
| akmesh-full | alles | 28536956 (28,5 MB) | ein einziges Binary, das nichts vermissen laesst. Das Bild und der Bequemlichkeitsfall |

Warum genau diese vier und nicht weniger:

- harness und base unterscheiden sich in der **Vertrauensgrenze**, nicht in der
  Groesse. 1,8 MB Abstand, aber base kann installieren und lauschen, harness
  nicht. Der Satz aus AGENTS.md, dass das Binary die Grenze ist und nicht eine
  Datei daneben, gilt nur, solange es ein Binary gibt, das nicht kann.
- tools ist ein eigenes Versprechen (fremde Daten), kein Rest. Es traegt
  bewusst keine Shell und kein ls: es liegt neben base oder harness.
- full bleibt als ein einziges Binary fuer Rechner, die alles koennen sollen,
  Konverter eingeschlossen: mit base plus tools waeren das 36774136 Bytes
  (36,8 MB), mit full 28536956 Bytes (28,5 MB). Zwei Go-Binaries teilen keinen
  Code; jede Teilung kostet Platz. Fuer einen Sandkasten ist full aber die
  falsche Wahl, weil es apk, sshd, init, passwd und mount mitbringt.

## Was wegfaellt

| alt | Bytes | warum nicht mehr |
|---|---|---|
| core | 15966332 | harness ist derselbe Gedanke mit fetch und keys; die 4,5 MB Ersparnis tragen kein eigenes Paket |
| net | 18923644 | liegt zwischen core und harness und deckt keinen eigenen Fall |
| docs | 10420348 | geht in tools auf |
| db | 7807100 | geht in tools auf, zusammen 3,8 MB kleiner als zwei Binaries |
| remote | 21205116 | ssh und sshd sind in base; wer ssh ohne System will, baut es sich |

Summe der Release-Binaries heute: 102859496 Bytes (102,9 MB) in sechs Dateien.
Nach dem Schnitt: 85778928 Bytes (85,8 MB) in vier, also 17080568 Bytes (17,1 MB)
weniger Material - und dabei ein Paket weniger, das kaum etwas anderes kann.

## Befehlsnamen

Ein Schnitt ist ein eigenes Programm (`akmesh-base`, `akmesh-tools`), also heisst
der Aufruf `akmesh-tools sqlite3 ...`. Wer den blanken Namen will, legt einen
Symlink: `ln -s akmesh-tools /usr/bin/sqlite3`, dann antwortet `sqlite3`. Das ist
am gebauten Binary geprueft - der Verteiler nimmt den Namen aus argv[0], wenn er
einen bekannten Befehl nennt, und faellt sonst auf das erste Argument zurueck.
Ein Paket, das seine Symlinks mitbringt, macht daraus einen normalen Befehl
(acmesh-ea6a).

## Uebergang

Eine Version lang liegen die alten Namen (`akmesh-core`, `-net`, `-docs`, `-db`,
`-remote`) und die neuen nebeneinander im Index; danach fallen die alten weg.
`akmesh` ohne Zusatz ist heute der volle Bau und wird zu `akmesh-base`, `akmesh-full`
uebernimmt den vollen Bau. Wer `apk add akmesh` schreibt, bekommt damit ein
System statt des grossen Gemischtwarenladens - das ist die Absicht, aber es ist
eine Aenderung, die in die Release-Notes gehoert.

## harness plus tools: oeffnet das eine Tuer?

Nein. tools traegt nach der Namensliste des gebauten Binaries 16 Namen: die 14
Konverter, sqlite3 und strace (strace kommt in jedem Bau mit, auch im harness).
Es fehlt darin alles, was das harness bewusst zumacht: kein apk, kein ssh, kein
sshd, kein init, kein mount, kein passwd, kein narwal, kein kuhl.

Drei Punkte, die man trotzdem wissen sollte:

- Konverter holen nichts aus dem Netz. Im Code der Konverter gibt es kein
  `http.Get` und kein `net.Dial`; was geladen wird, kommt aus Dateien.
- sqlite3 kann keine Programme starten. Es gibt `.read FILE` und `.import FILE
  TABLE`, beides liest Dateien; ein `.shell` oder `os/exec` gibt es nicht.
- Was tools wirklich hinzufuegt, ist das Parsen fremder Formate - die groesste
  Angriffsflaeche im ganzen Satz (docx, pdf, epub, rtf). In einem Sandkasten mit
  AKMESH_POLICY sind die Pfade beschraenkt, die Rechenzeit nicht.

full ist fuer diesen Fall **keine** Antwort: es enthaelt apk, ssh, sshd, init,
crond, passwd und mount, also genau das, was ein Sandkasten nicht koennen soll
(am gebauten Binary geprueft). Wer Konverter im Sandkasten braucht, schreibt
stattdessen eine Zeile und baut sich den Schnitt selbst:

    keep-cap files shell inspect fetch keys docs db

Das ist `scripts/profiles/harness-tools.txt` und misst **26685564 Bytes (26,7 MB)
mit 120 Namen** - kleiner als full (28,5 MB), kleiner als die zwei Binaries
zusammen (34,9 MB) und ohne jede Systemtuer. Als eigenes Download-Paket ist es
trotzdem nicht gedacht: ein Profil mehr in der Release-Matrix ist ein Paket mehr,
das getestet, signiert und im Index gepflegt werden muss (acmesh-c28s).

Und: es sind zwei Programme, also zwei Einstiegspunkte. Beide rufen
`policy.Enter()` auf, damit gilt AKMESH_POLICY fuer beide gleich; wer aber nur
eines davon mit gesetzter Variable startet, hat das andere ungebunden.

## Veröffentlicht als v0.3.0

Entschieden mit Martin am 09.12.2026. Die Release-Matrix baut vier Profile je
Plattform; der Download ohne Zusatz ist base, weil "akmesh installieren" ein
System heissen soll.

| Release-Asset | Paket im apk-Repo | Binary darin |
|---|---|---|
| akmesh-<tag>-<os>-<arch> | akmesh | akmesh (base) |
| akmesh-<tag>-<os>-<arch>-harness | akmesh-harness | akmesh |
| akmesh-<tag>-<os>-<arch>-tools | akmesh-tools | akmesh |
| akmesh-<tag>-<os>-<arch>-full | akmesh-full | akmesh |

Die alten Pakete akmesh-core, akmesh-net, akmesh-remote, akmesh-docs und
akmesh-db fallen aus dem Index. Wer sie noch braucht, kann die alte Version
pinnen; die Schnitte selbst bleiben als Werkbank (`keep-cap`) erhalten.

## Nachgezogen am 09.12.2026

- `ip` sitzt unter inspect, nicht mehr unter privileged: Adresse und Route lesen
  ist Diagnose wie `ss`; `dhclient` bleibt privileged, weil es sie aendert
  (acmesh-1jix). Preis im harness: 20467836 auf 21061756 Bytes, also 593920
  Bytes (0,59 MB) fuer 106 statt 105 Namen.
- keys ist getrennt: `certinfo` und `verify` oeffnen eine Datei und drucken, sie
  stehen unter inspect; `mkcert` ist der einzige Schreiber und bleibt unter keys
  (acmesh-28we).
- Das tools-Paket bringt seine Befehle unter eigenem Namen mit: `sqlite3`,
  `pdf2md` und die anderen liegen als Symlinks neben `akmesh-tools`, erzeugt aus
  `commands.txt`, das der Bau aus dem Binary selbst schreibt. Ein Bau, der das
  Binary nicht starten kann (fremde Architektur ohne qemu, Windows), laesst die
  Datei weg und damit die Symlinks (acmesh-ea6a). Nur tools bekommt sie: ein
  Symlink `ls` auf ein Harness-Binary wuerde das System ueberschreiben.

## Offen

- Ein Paket, das einen einzelnen Befehl in einen *fremden* akmesh-Baum legt, gibt
  es weiterhin nicht; die Symlinks reisen mit dem Paket, in dem der Befehl lebt.
