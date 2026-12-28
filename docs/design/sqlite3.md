# sqlite3: SQLite-CLI als eigenes akmesh-Kommando

Status: beauftragt. Epic acmesh-s1hn, Aufgaben acmesh-s1hn.1 bis .7,
zweite Stufe acmesh-hggz. Messungen in docs/measurements.md, Abschnitt
"sqlite3-Kommando: Golden-Basis und Engine-Abweichungen (06.12.2026)".

## Anlass

akmesh hat kein SQL-Werkzeug. Ein Agent greift sonst zu python3 oder zum
sqlite3 des Hosts, also zu etwas, das die Policy nicht deckt. Die Engine ist in
fast allen unseren Projekten schon da: modernc.org/sqlite (kleinkai 1.49.1,
lait 1.53.0, ernest 1.63.0, japan-fotoalbum 1.53.0), dazu ncruces/go-sqlite3 in
einzelnen Experimenten.

## Entscheidung

- Engine: modernc.org/sqlite v1.64.0, SQLite 3.54.1, CGO_ENABLED=0, statisch.
  Am 06.12.2026 gemessen: ein Mini-Programm mit dieser Engine ist 6,53 MB
  (6.533.282 Bytes), statisch, gestrippt; ein nacktes Hello-World liegt bei
  etwa 1,2 MB, also rund 5 MB Zuwachs am Binary.
- Die CLI wird neu geschrieben, auf der Engine, in Go. Kein C, kein cgo, kein
  Fremdprozess.
- Nicht der Weg: shell.c mit ccgo übersetzen. Das ging 2018
  (modernc.org/sqlite3shell, 123.121 Zeilen für linux/amd64), baut mit
  heutigem Go und heutiger libc aber nicht mehr (crt.CString, crt.NewTLS) und
  wäre ein unlesbarer, an ccgo-Versionen gekoppelter Blob. Bleibt eine Notiz,
  kein Ticket (Entscheidung Martin, 06.12.2026).

## Aufruf und Kompatibilität

    sqlite3 [OPTIONS] FILENAME [SQL...]

- Ohne FILENAME :memory:. Jedes weitere Argument ist eine eigene
  SQL-Anweisung oder ein Dot-Befehl; der erste Fehler beendet den Aufruf, wie
  beim Original (3.50.2).
- Flags: -csv, -header, -noheader, -separator, -nullvalue, -cmd, -init, -bail,
  -echo, -batch, -interactive, -readonly, -nofollow, -version, -help/--help.
- Ausgabe byte-gleich zu sqlite3 3.50.2, soweit die Engine es zulässt.
- Fehler nach stderr. Der Exitcode ist der SQLite-Ergebniscode der Shell
  (gemessen: 8 readonly, 19 UNIQUE, 1 Öffnen/Parse/unbekannter Dot-Befehl);
  Exit 2 nur bei falscher Benutzung der akmesh-Aufruflinie. Die Meldung nennt
  die unterstützten Flags bzw. Dot-Befehle.
- -help, --help und .help antworten mit Exit 0 (scripts/help-audit.sh).
- Einheitlicher Fehlertext für abgelehnte Dot-Befehle:
  ".xyz: not supported by akmesh sqlite3", dazu die Liste der unterstützten.

## Stufe 1 (Epic-Ziel, acmesh-s1hn.3 bis .7)

Ausgabemodi: list, csv, tabs, line, column (mit .width), table, box, markdown,
insert, quote, html, ascii, json. Dazu .headers, .separator, .nullvalue,
.output, .once, .print, .echo, .crlf.

Dot-Befehle: .tables, .schema, .fullschema, .indexes, .databases, .dump,
.read, .import, .backup, .restore, .save, .open, .changes, .timer, .bail,
.exit/.quit, .show, .help, .mode, .prompt, .cd.

SQL-Ausführung über die modernc-Grund-API (conn, prepare, step), nicht über
database/sql: Spaltentypen, Blobs und Mehrfach-Statements werden gebraucht.
Statement-Grenzen über sqlite3_complete, wie die C-Shell.

Aus der Messung übernommene Details, die die Umsetzung treffen muss:

- .import legt eine fehlende Tabelle aus der Kopfzeile an (alle Spalten TEXT)
  und überspringt die Kopfzeile; .import mit bestehender Tabelle hängt an.
- .mode csv schreibt CRLF am Zeilenende.
- .dump schreibt Steuerzeichen als unistr('\u000a') und generierte Spalten mit
  einem Wert. Ein Dump aus 3.50.2 läuft in der 3.54.1-Engine.
- .databases nennt den absoluten Pfad; .show die filename-Zeile so, wie die
  Datenbank uebergeben wurde (relativ bleibt relativ). Die Moduszeile dort
  nennt bei column/table/box/markdown die Umbrucheinstellungen, tabs meldet
  "list", ascii seine beiden Trenner; .mode column schaltet
  headers ein, die Schalter -column und Co. nicht (acmesh-j9yz).
- .timer schreibt die Laufzeit nur für Statements aus stdin.
- .dbinfo fällt aus Stufe 1: der Referenz-Build (/usr/bin/sqlite3 3.50.2)
  kennt den Befehl nicht, obwohl .help ihn listet.

## Stufe 2 (acmesh-hggz, nicht Teil des Epic-Ziels)

Am 07.12.2026 begonnen und je Kandidat entschieden, was die Engine hergibt und
was das Kommando erwartbar macht. Reihenfolge: erst messen (Referenz 3.50.2),
dann bauen oder mit Grund ablehnen. Alle Messungen stehen in
docs/measurements.md.

Umgesetzt und mit Golden-Fällen belegt:

- .limit: ohne Argument die Liste, mit Namen ein Wert, mit Namen und Wert
  setzen und den Wert zeigen, den die Engine danach hält (die Referenz kappt,
  ".limit length 5" antwortet 30). Der Name wird auf 20 Spalten rechtsbündig
  gestellt, in jedem Modus.
- .timeout MS: still, ohne Argument wirkungslos, unlesbarer Wert zählt als 0 -
  das ist das atoi der Referenz.
- .eqp on|off: zeichnet vor jedem Ergebnis-statement den Plan als Baum
  ("QUERY PLAN", "|--"/"`--", Einrückung um drei Spalten je Ebene), wie die
  Referenz; Statements ohne Spalten (INSERT, DDL) bekommen keinen Plan. Ein Wert,
  der kein Boolean ist, wird mit der Referenzzeile quittiert und schaltet ab.

Bewusst anders als die Referenz, eine Grenze der Engine:

- .limit ohne Argument zeigt 15 Zeilen statt 12: die Engine ist 3.54.1 und hat
  parser_depth, schema und trigger_steps zusätzlich. Sie zu verschweigen hieße,
  ".limit parser_depth" als unbekannt abzuweisen, obwohl die Engine das Limit
  durchsetzt. Die Werte weichen entsprechend ab (variable_number 32766 statt
  250000, parser_depth 2500, schema 10000000, trigger_steps 65000). Deshalb ist
  ".limit" ohne Argument kein Golden-Fall; die Einzelformen sind es.

Offen, als Ticket geschnitten (API ist vorhanden, der Aufwand ist der Grund für
den Schnitt):

- .explain ?on|off|auto? und .eqp (acmesh-ke6e): gebaut, reine Shell-Logik über
  EXPLAIN, kein neuer C-Aufruf. explain ist ein eigener Ausgabemodus mit festen
  Breiten (4, 13, 4, 4, 4, 13, 2, 13), höchstens acht Spalten, gekürztem Kopf
  und ungekürzten Werten; "auto" ist die Vorgabe der Referenz und zeichnet
  EXPLAIN als Tabelle und EXPLAIN QUERY PLAN als Baum. .eqp kennt wie bisher
  nur on/off; "full" (Bytecode-Tabelle hinter dem Plan), "trace" und "trigger"
  lehnt akmesh mit einer Zeile ab, die die unterstützten Werte nennt - der
  Bytecode-Druck ist nicht implementiert.
- .trace mit --stmt/--expanded/--profile/--row/--close (acmesh-gef2): gebaut.
  Ziel ist stdout, stderr oder eine Datei; je Ereignis eine Zeile mit dem
  Statement-Text (Semikolon ergaenzt, wenn es fehlt), --profile haengt
  " -- N ns" an, --row druckt je Ergebniszeile, --close die Schliesszeile.
  Die Schalter werden je Aufruf neu gelesen, das Ziel bleibt. Callback ueber
  das Muster aus hooks.go. .parameter arbeitet ohne SQL, deshalb fehlen dessen
  temp-Tabellen-Zeilen gegenueber der Referenz (docs/measurements.md).
- .dbconfig und .filectrl (acmesh-bvvf): gebaut. .dbconfig listet 21 Schalter
  alphabetisch, liest, setzt und meldet den Stand danach; die Shell setzt beim
  Öffnen defensive an, load_extension an und trusted_schema aus, weil das die
  Vorgaben der Referenz sind und nicht die der Engine. .filectrl deckt die neun
  Ops der Referenzliste ab; psow ohne Argument, size_limit und lock_timeout
  weichen ab, weil die Go-Dateischicht sie nicht führt (docs/measurements.md).
- .clone (acmesh-zsqq): gebaut, über ATTACH und Kopie je Tabelle; die
  Bibliothek exportiert kein sqlite3_backup_init. .dbtotxt ebenfalls gebaut,
  Format aus shell.c 3.50.2 und gemessen gegen eine eigens mit
  -DSQLITE_ENABLE_DBPAGE_VTAB gebaute Referenz (docs/measurements.md). Eine
  verbundene :memory:-Datenbank dumpt akmesh, die Referenz bricht dort ab.
- .intck und .lint (acmesh-399f): gebaut, SQL-Diagnose ohne C-Aufruf. .lint
  kennt fkey-indexes und schlägt nur Indizes vor, die den Schlüssel wirklich
  decken; .intck zählt seine eigenen Zeilen, die Schrittzahl der Referenz ist
  eine andere Zählung derselben Arbeit (docs/measurements.md).
- .auth (acmesh-qvbf): gebaut. Je Entscheidung eine Zeile auf stdout
  (`authorizer: READ "t" "a" "main" NULL`), fehlende Argumente als NULL, Texte
  C-gequotet, 33 Aktionsnamen. Der Callback laeuft ueber das Muster aus
  modernc's eigenem Treiber (Funktionszeiger aus einem Go-Funktionswert, Zustand
  als Handle in einer Map) und lehnt nie ab, wie die Referenz; .open setzt ihn
  zurueck (docs/measurements.md). Dieser Weg gilt auch fuer .trace.
- .session (acmesh-cuzn): SESSION-API ist vorhanden, aber ein eigenes Thema
  (attach, changeset, patchset).

Abgelehnt, mit gemessenem Grund:

- .vfsinfo, .vfslist, .vfsname: die Referenz druckt die Felder der C-Struktur
  sqlite3_vfs (szOsFile, mxPathname, iVersion). In modernc ist die VFS eine
  Go-Emulation; dieselben Zahlen würden eine Dateischicht beschreiben, die es
  hier nicht gibt. Eine Diagnose, die Fiktion meldet, ist schlechter als keine.
- .connection: ein akmesh-sqlite3-Prozess hat genau eine Verbindung; ein
  Umschalter ohne zweite Verbindung wäre eine Attrappe.
- .progress: die Referenz 3.50.2 kennt den Befehl nicht (keine Ausgabe, nicht in
  .help); er gehört damit nicht in eine Kompatibilitätsliste.

.shell und .system laufen, wenn sie kommen, über die eigene Shell
(internal/sh) und die Policy, nie über /bin/sh des Hosts.

## Abgelehnt, mit gemessenem Grund

- .load: modernc kann keine C-Extension (.so) laden.
- .expert: sqlite3expert fehlt in der Engine (kein sqlite3expert_new in
  modernc.org/sqlite@v1.64.0/lib).
- .scanstats: kein Xsqlite3_stmt_scanstatus in der Engine.
- .sha3sum, .archive: keine sha3- und zipfile-Erweiterung in der Engine.
- .excel, .www: starten Host-Programme (xdg-open im Referenz-Build gemessen),
  das ist gegen die Regel "keine Spuren im Host".
- .recover, .dbdata, .archive: im Referenz-Build nicht vorhanden, gehören
  damit nicht in eine Kompatibilitätsliste.

Hinweis: der Debian-Build hat .expert, .sha3sum und .session, moderne
Engine aber nicht; das ist eine Grenze der Engine, keine Auslassung der CLI.

## Grenzen der Engine, die der Nutzer spürt

- FTS3/FTS4 fehlen: CREATE VIRTUAL TABLE ... USING fts4 endet mit
  "no such module: fts4". FTS5, rtree, geopoly, json, math laufen.
- LIKE auf BLOB: x'41' LIKE 'A' gibt 0 (SQLITE_LIKE_DOESNT_MATCH_BLOBS),
  die Referenz gibt 1.
- MAX_VARIABLE_NUMBER 32766 statt 250000: mehr gebundene Parameter als das
  scheitern.
- SECURE_DELETE ist nicht voreingestellt, USE_URI nicht gesetzt (relevant für
  file:-URIs im Aufruf).
Diese Punkte stehen in der README des Kommandos und im usage-Text, nicht nur
hier.

## Policy und Windows

- Jeder Dateizugriff geht durch den gemeinsamen Wrapper (AKMESH_POLICY,
  Landlock); kein eigener Pfadcheck im Kommando, auch nicht für Attachment-
  und .open-Dateien.
- Windows: Pfade wie die übrigen Kommandos, CRLF nur über .crlf und im
  csv-Modus, keine interaktive Zeilenbearbeitung.

## Tests

- Golden-Fälle in internal/sqlite3/testdata/cases (49, erzeugt von
  /usr/bin/sqlite3 3.50.2 mit make-golden.sh). Normalisiert werden nur der
  Arbeitspfad (<work>) und die Laufzeitzeile von .timer (<timer>).
- Go-Tests für Dispatch, Modi und Fehlerform; die Batterie läuft über
  scripts/test-akmesh.sh auf Linux und Windows.

## Registrierung

Gruppe "Files and text", Capability files (liest und schreibt Dateien, lädt
keinen Fremdcode). Eintrag in internal/cmdlist, internal/usage und
internal/cmds; because the engine is about 5 MB, sqlite3 is a block of its
own (internal/toolsqlite) and not a single main under cmd/, so the capability
cut keeps it out of the small profiles. In welchem Download das Kommando
landet, entscheidet acmesh-s1hn.7 mit Martin: über die Capability files, die
5 MB sind der Preis.

## Lizenz

SQLite ist public domain, modernc.org/sqlite BSD-3-Clause. shell.c wird nur
als Verhaltensreferenz gelesen, kein Code übernommen; das Kommando ist neu
geschrieben. Die Lizenzhinweise gehören in docs/design/akmesh.md, sobald das
Kommando ausgeliefert wird.

## Ergebnis (06.12.2026)

Stufe 1 ist umgesetzt und belegt:

- Golden-Batterie: 44 aufgezeichnete Fälle, byte-gleich auf Linux und Windows
  (scripts/test-sqlite3-golden.sh, in test-akmesh als sqlite3-golden).
- Modi: list, csv, tabs, line, column, table, box, markdown, json, quote,
  insert, html, ascii, dazu .width mit Umbruch.
- Dot-Befehle: .tables, .indexes, .schema, .fullschema, .databases, .show,
  .read, .import, .dump (inkl. virtueller Tabellen), .backup, .restore,
  .save, .open, .parameter, .changes, .timer, .stats, .echo, .print,
  .output, .once, .mode, .headers, .separator, .nullvalue, .width, .crlf.
- Größe: akmesh 27.922.659 Bytes (26,6 MiB), akmesh.exe 24.858.624 Bytes
  (23,7 MiB), beide gestrippt; Zahlen in docs/measurements.md.

Einzige bewusste Abweichung: ein unbekannter Dot-Befehl nennt die
unterstützten Befehle und endet mit 2 (Referenz: "unknown command", 1).

## Offen

- Download-Schnitt: entschieden (nur full, Capability db, 06.12.2026).
- Ob .dbinfo später doch kommt, obwohl die Referenz es nicht hat.
