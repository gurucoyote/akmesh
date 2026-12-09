# Messungen

Jede Zahl mit dem Aufruf, der sie erzeugt hat. Ohne Aufruf keine Zahl.

Groessen: seit 23.11.2026 immer in MiB und Bytes, mit Bindeart und Stripping,
wie es die `report:`-Zeile des Baus druckt (Regel: AGENTS.md, Bau). Aeltere
Abschnitte nennen nur Bytes; sie bleiben, wie sie gemessen wurden.
Rechner-, Arbeitsgruppen- und Kontonamen sind durch Platzhalter ersetzt
(HOST, WORKGROUP\user, user, example.local): die Messungen bleiben belegt,
ohne den privaten Rechner zu benennen.

## Bestand (17.11.2026, u-root 869f00f, Go 1.27.4, WSL2 Alpine)

Querkompilieren jedes Kandidaten, einer nach dem anderen:

    GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmds/core/<name>

- Bauen fuer Windows: 48 von 57.
- Bauen nicht: df, du, free, hostname, kill, ps, sync, timeout, uname
  (Meldung "build constraints exclude all Go files").
- cd und pwd sind Builtins des Interpreters und brauchen keinen Befehl.

## Ein Binary (gobusybox)

    GOTOOLCHAIN=auto GOOS=windows GOARCH=amd64 makebb -o akmesh.exe ./cmds/core/...

- Bauzeit 18 s, Groesse 8,9 MB (9.314.304 Bytes) fuer 48 Befehle plus gosh.
- Vergleich: 16 Einzeldateien waren zusammen rund 45 MB.
- Sechs Befehle als Zwischenprobe: 2,5 MB in 7 s.

## Laeuft unter Windows (A, ausgefuehrt aus WSL per Interop)

- `akmesh.exe ls C:/Windows` -> Liste mit Windows-Pfaden (C:\Windows\AppReadiness ...).
- `akmesh.exe grep -c Microsoft C:/Windows/System32/drivers/etc/hosts` -> 2.
- `akmesh.exe gosh -c 'echo hallo; echo $((6*7))'` -> hallo, 42.
- `akmesh.exe` ohne Argument -> Liste der enthaltenen Befehle.
- `akmesh.exe tar` -> Optionshilfe mit -c und -create.

## Kompatibilitaet des Interpreters (mvdan/sh 3.11.0)

34 eigene Skripte, je eines unter dem Interpreter, unter bash und unter
busybox ash; verglichen wurde stdout plus Exit-Code.

- 31 von 34 wie bash, 20 von 34 wie ash (die Abweichungen zu ash sind ashs
  eigene Grenzen).
- Luecken: printf ohne Praezision (%.2f, %.3s) und ohne %q; printf -v fehlt;
  Dateideskriptoren ab 3 paniken; coproc panikt; $RANDOM leer; trap auf
  Signale scheitert, nur EXIT geht; set -x laesst die Zeile des set +x weg.

## Windows-Eigenheiten (A)

- Prozess-Substitution `<( )`: "TODO: support process substitution on Windows".
- Umgebungsvariablen ohne Gross-/Kleinschreibung: nach FOO=bar liefert $foo bar.
- `cd /` wechselt nicht auf eine Wurzel.
- Externe Programme mit UNC-Arbeitsverzeichnis: cmd.exe warnt, laeuft aber.
- Unix-Werkzeuge fehlen ohne das Binary: `ls` -> 127.

## Syntaxunterschiede der u-root-Befehle (A)

- `find` kennt kein `-maxdepth` ("flag provided but not defined").
- `head` kennt kein `-3`, nur `-n 3`.

## acmesh-ext (18.11.2026, gebaut und geprueft)

    ./scripts/build-ext.sh linux     -> ext      3.592.455 Bytes (3,43 MiB)
    ./scripts/build-ext.sh windows   -> ext.exe  3.685.376 Bytes (3,51 MiB)

Beides gestrippt mit -trimpath -ldflags "-s -w". Zusammen mit bb (8,9 MB) also
12,3 bis 12,4 MB fuer den ganzen Werkzeugsatz.

Enthalten: awk sed diff patch cut nl tac basename dirname stat split truncate
sync timeout uname hostname md5sum sha1sum sha256sum sha512sum.

Geprueft mit scripts/test-ext.sh, je Ziel 19 Pruefungen, beide 0 Fehler:
- basename mit Suffix, dirname, cut -f und -c, tac, nl
- sha256sum gegen das Systemprogramm, gleiche Summe
- sed s///, sed -n, awk Summe, awk -F
- diff erzeugt, patch wendet an, Ergebnis gleich der Zieldatei
- truncate -s, split -l mit Anzahl und Zeilen je Teil
- uname -m, timeout endet mit 124

Go-Tests in cmd/ext: Eigenschaft diff->replay ergibt beide Seiten, Hunk-Kopf
passt zur Zeilenzahl (go-gitdiff ist strikt), Hunk-Startzeilen, cut-Listen,
Teilnamen, Groessenangaben. go test ./cmd/ext gruen.

Fehlt noch aus Stufe 1: file, iconv, env. Dazu ps, kill, killall, free, df,
du aus dem zweiten Plan.

## Ein Binary statt zwei (17.11.2026, gebaut und geprueft)

    ./scripts/build-bb.sh windows -> akmesh.exe 10.503.680 Bytes (10,0 MiB)
    ./scripts/build-bb.sh linux   -> bb     10.596.476 Bytes (10,1 MiB)

Enthalten: 48 u-root-Befehle, gosh, ssh auf beiden Zielen, strace und
df/du/free/kill/ps unter Linux, dazu unsere eigenen Werkzeuge aus
internal/tools als eigene Befehlsnamen.

Zum Vergleich zwei Binaries: 8,9 MiB (bb) plus 3,5 MiB (ext) = 12,4 MiB. Die
Ersparnis kommt daher, dass die Go-Laufzeit nur einmal drin ist.

Der Weg dahin: makebb nimmt nur Pakete aus dem Hauptmodul. Ein go.work mit
beiden Modulen hebt die Grenze auf. Danach kollidierte md5sum mit u-root; der
Build filtert jetzt automatisch: wo u-root den Namen fuer das Ziel baut, gilt
u-root, sonst unser Paket.

Pruefung: scripts/test-ext.sh gegen akmesh.exe und gegen bb, je 19 Faelle, beide
0 Fehler. ssh antwortet mit seiner Usage, strace mit der seinen, ps und free
liefern Daten.

Bekannt kaputt: u-root df unter WSL meldet
"mountinfo()=_,no such device, want: _,nil". Ein eigenes df steht auf der Liste.
Das go.work liegt in .build/ und wird vom Build erzeugt; es ist nicht im Repo.

## Umbenannt (17.11.2026)

Das Binary heisst jetzt akmesh beziehungsweise akmesh.exe, gebaut von
scripts/build-bb.sh (Skriptname bleibt). Frueher hiess es bb; in den aelteren
Abschnitten dieses Dokuments und in docs/groesse.md steht noch bb, weil das die
Groessen von damals sind. Inhaltlich ist es dasselbe Binary.

## Ein Binary, ein Name (18.11.2026)

Das eigene ext-Binary ist entfernt, cmd/ext gibt es nicht mehr. Jeder eigene
Befehl ist nur noch ein cmd/<name>-Paket, das build-bb.sh in dasselbe Binary
baut. Die Testbatterie heisst deshalb scripts/test-akmesh.sh. In den aelteren
Abschnitten steht noch scripts/test-ext.sh und die Groesse von ext: das waren
Messungen am damaligen zweiten Binary, sie bleiben als Verlauf stehen.

## ext entfernt, Meldungen auf akmesh (18.11.2026)

cmd/ext und der zweite Verteiler (tools.Main, usage, Names, List) sind weg.
Jeder eigene Befehl ist nur noch ein cmd/<name>-Paket. Skripte: build-ext.sh
geloescht, test-ext.sh heisst test-akmesh.sh.

    ./scripts/build-bb.sh linux   -> akmesh     11.358.332 Bytes (10,83 MiB)
    ./scripts/test-akmesh.sh ./akmesh -> 76 checks, 0 failures
    go test ./internal/...        -> ok policy, ok tools

Meldungstext: "akmesh: unknown command" nennt jetzt den aufgerufenen Namen
(programName aus os.Args[0]).

Gepatcht am 18.11.2026: `./akmesh gibtsnicht` antwortet mit
"command is not present in akmesh". Der Text steckt per //go:embed in makebb,
deshalb ersetzt build-bb.sh ihn in den gobusybox-Quellen und baut makebb neu,
wenn es noch den alten Text enthaelt. Der Bau prueft danach sein eigenes
Binary und bricht ab, wenn der alte Text noch drin ist.

    ./scripts/build-bb.sh linux   -> akmesh     11.341.948 Bytes (10,82 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 11.367.936 Bytes (10,84 MiB)
    ./scripts/test-akmesh.sh ./akmesh     -> 79 checks, 0 failures
    ./scripts/test-akmesh.sh ./akmesh.exe -> 65 checks, 0 failures

(Beide Groessen mit go1.27.0 gebaut, siehe den Toolchain-Befund im naechsten
Abschnitt.)

## makebb gepinnt (18.11.2026)

MAKEBB_VERSION=v0.6.0 steht in scripts/build-bb.sh; der Bau liest die Version
mit go version -m aus dem installierten Werkzeug und laedt nur, wenn es fehlt
oder nicht auf v0.6.0 steht. Danach ersetzt er den Dispatcher-Text und baut
makebb genau dann neu, wenn der alte Text noch eingebettet ist.

Frischer Pfad geprueft: makebb geloescht, Modul-Cache auf den alten Text
zurueckgesetzt, ./scripts/build-bb.sh linux laeuft durch und das Binary meldet
"not present in akmesh".

    ./scripts/build-bb.sh linux   -> akmesh     11.358.332 Bytes (10,83 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 11.383.296 Bytes (10,84 MiB)
    ./scripts/test-akmesh.sh ./akmesh     -> 79 checks, 0 failures
    ./scripts/test-akmesh.sh ./akmesh.exe -> 65 checks, 0 failures

Wichtiger als makebb: auch der Go-Toolchain ist nicht gepinnt. GOTOOLCHAIN=auto
hat waehrend dieser Arbeit von go1.27.0 auf go1.27.4 gewechselt, und derselbe
Quellstand ergibt damit 11.341.948 gegen 11.358.332 Bytes. Reproduzierbar ist
der Bau erst, wenn auch die Toolchain feststeht.

## file, iconv, env (17.11.2026, gebaut und geprueft)

    ./scripts/build-bb.sh windows -> akmesh.exe 10.546.688 Bytes (10,06 MiB)
    ./scripts/build-bb.sh linux   -> akmesh     10.641.532 Bytes (10,15 MiB)

Die drei Befehle kosten zusammen rund 43 KB gegenueber dem Stand ohne sie
(10.503.680 beziehungsweise 10.596.476 Bytes).

Belegt am gebauten Binary:
- akmesh.exe file akmesh.exe -> "PE32+ executable (console) x86-64, for MS Windows"
- akmesh file akmesh -> "ELF 64-bit LSB executable, x86-64"
- akmesh.exe iconv -f CP1252 -t UTF-8 auf "Gr\xfc\xdfe \x80" -> "Gruesse Euro"
  mit richtigen Umlauten und Euro-Zeichen
- akmesh.exe env A=1 akmesh.exe env zeigt A=1 im Kindprozess
- iconv -l nennt acht Zeichensaetze: UTF-8, ASCII, ISO-8859-1, ISO-8859-15,
  WINDOWS-1252, UTF-16LE, UTF-16BE, UTF-16

Pruefungen: scripts/test-ext.sh jetzt 27 Faelle je Ziel, Windows und Linux
beide 0 Fehler. Go-Tests: Rundlauf ueber alle 256 Byte je Einbyte-Satz,
Latin-1- und CP1252-Sonderfaelle, UTF-16 in beiden Byte-Reihenfolgen mit und
ohne BOM, nicht abbildbare Zeichen, Signaturen fuer ELF, PE, PDF, PNG, GIF,
gzip, Zip, SQLite, Text und Binaerdaten, env mit letzter Zuweisung gewinnt.

Bewusste Grenze: kein Zeichensatz-Erkennung, kein //TRANSLIT, und file kennt
eine kurze Signaturliste statt einer Magic-Datenbank.

## ps, kill, killall (18.11.2026, gebaut und geprueft)

    ./scripts/build-bb.sh linux   -> akmesh     10.616.956 Bytes (10,13 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 10.592.256 Bytes (10,10 MiB)

Zuwachs gegenueber dem Stand ohne die drei: rund 55 beziehungsweise 46 KB.

ps liest unter Linux /proc (stat, status, cmdline, /proc/stat fuer btime,
/etc/passwd fuer Namen), unter Windows Toolhelp32 plus OpenProcess,
GetProcessTimes und OpenProcessToken fuer CPU-Zeit und Benutzer.

Geprueft am gebauten Binary:

| Aufruf | Linux | Windows |
|---|---|---|
| ps | PID TTY TIME CMD | PID TTY TIME CMD |
| ps -e | alle | alle |
| ps -ef | USER PID PPID STAT ELAPSED TTY TIME CMD | dito |
| ps aux | USER PID STAT TTY TIME CMD | dito |
| ps -eo pid,ppid,cmd | freie Feldwahl | freie Feldwahl |
| ps -p 1 | ein Prozess | ein Prozess |
| kill PID | getestet an sleep 300 | getestet an PING.EXE |
| killall NAME | sleep beendet, ohne Treffer Exit 1 | zwei PING.EXE beendet |
| kill -NOSUCHSIGNAL | Exit 2 | Exit 2 |
| kill an geschuetzten Prozess | EPERM | "Zugriff verweigert" |

Unter Windows belegt: ps -eo pid,ppid,user,cmd zeigt "WORKGROUP\user" als
Benutzer, explorer.exe mit CPU-Zeit 16:57 und Laufzeit 7-14:12:38.

Pruefungen: scripts/test-ext.sh 34 Faelle je Ziel, akmesh, akmesh.exe und ext
alle 0 Fehler. Go-Tests: Aufrufe -e/-f/-ef/aux/-x/-p, Feldlisten, Ablehnung
unbekannter Schalter, Spaltenkoepfe, Zeitformate, Namensvergleich fuer killall
(Gross-/Kleinschreibung, .exe), Spaltenausrichtung.

Bewusste Grenzen:
- Unter Windows kein Kommandozeilen-Text in ps (PEB, siehe
  docs/ps-kill-einschaetzung.md), nur der Programmname.
- ps aux zeigt nicht %CPU, %MEM, VSZ, RSS, START. Statt Zahlen zu erfinden
  fehlen die Spalten; das steht auch in der Hilfe.
- Unter Windows gibt es nur KILL/TERM, alles andere ist ein Fehler mit Meldung.
- SIGNAL an einen anderen Benutzer braucht Rechte; ohne Rechte Exit 1 mit
  Meldung, kein Absturz.

## free, df, du (18.11.2026, gebaut und geprueft)

    ./scripts/build-bb.sh linux   -> akmesh     10.604.668 Bytes (10,11 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 10.616.320 Bytes (10,12 MiB)

Zuwachs gegenueber dem Stand ohne die drei: praktisch nichts, weil die
Windows-Aufrufe in der Standardbibliothek liegen und x/sys schon drin war.

-h ist von Anfang an dabei, mit 1024er Stufen und einer Nachkommastelle unter
zehn: 512, 1.0K, 1.5K, 10K, 1.0M, 3.0G, 1.8T.

Belegt am gebauten Binary:

| Aufruf | Linux | Windows |
|---|---|---|
| free | Mem und Swap in KiB | Mem und Swap, Swap als - |
| free -h | 31G total, 3.6G used, 1.4G free | 64G total, 34G used, 29G free |
| df -h | /dev/sdd 1007G 519G 437G 51% / | C: 1.8T 1.1T 757G 59% |
| df -h / | eine Zeile, / | - |
| df -h /mnt/c | C: mit 1.8T, aus Sicht von Linux | - |
| du -h -s docs | 72K | 51K |
| du -c -h docs/design | 4.0K Pfad plus 4.0K total | dito |

Der Unterschied bei du zwischen den Zielen ist gewollt: Linux zaehlt belegte
Bloecke (st_blocks), Windows die Dateigroesse, weil dort die belegte Groesse
einen Handle pro Datei braeuchte.

Bewusste Grenzen:
- free zeigt unter Windows shared und buff/cache als -, weil
  GlobalMemoryStatusEx das nicht hergibt; Swap ebenso, weil TotalPageFile minus
  TotalPhys etwas anderes ist als Swap-Nutzung. Lieber ein Strich als eine
  falsche Zahl.
- df listet Laufwerke, die nicht bereit sind, nicht auf, statt abzubrechen.
- df mit einem Pfad, der zu keinem Einhängepunkt gehoert, gibt eine Meldung und
  Exit 1, damit niemand eine leere Tabelle fuer eine leere Platte haelt.
- du folgt symbolischen Verweisen nicht und zaehlt harte Verweise einmal.

Pruefungen: scripts/test-ext.sh jetzt 44 Faelle je Ziel, akmesh, akmesh.exe und
ext alle 0 Fehler. Go-Tests: Groessenformat, Einheitenschalter, du auf einem
gebauten Baum (Summe, -a, -c, nicht kleiner als eine Datei), Ablehnung
unbekannter Schalter, Kopfzeilen von free und df samt gleicher Feldzahl je
Zeile.

## curl und wget (18.11.2026, gebaut und geprueft)

    ./scripts/build-bb.sh linux   -> akmesh     10.657.916 Bytes (10,16 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 10.669.568 Bytes (10,18 MiB)
    ./scripts/build-ext.sh linux  -> ext         7.442.695 Bytes (7,10 MiB)

Im akmesh kosten curl und wget rund 53 KB, weil net/http und TLS durch ssh
schon drin waren. Das eigene ext-Binary waechst dagegen um 3,9 MB, weil es
vorher kein net/http enthielt. Das ist der Beleg fuer die Regel aus
docs/groesse.md: die Zutat zaehlt, nicht der Befehl.

Belegt am gebauten Binary (Linux und Windows):
- curl -s https://example.com gibt den Body aus. Genau das kann gocurl nicht.
- curl -fsSL https://example.com folgt dem Redirect, zusammengefasste Schalter.
- curl -sS -f auf eine 404-Seite: Meldung "HTTP error 404", Exit 22.
- wget -q -O - https://example.com schreibt nach stdout.
- wget -q -S -O /dev/null zeigt "< 200 OK" und die Kopfzeilen.
- wget --spider meldet "Remote file exists."

Go-Tests gegen einen httptest-Server, damit sie ohne Netz reproduzierbar sind:
-s mit Body, -fsSL, ohne -L kein Folgen, -H wirkt, -d ergibt POST mit Formular,
-u erzeugt den Basic-Auth-Kopf, -F mit Datei, Cookies ueber -b und -c samt
geschriebener Jardatei, -f mit 404 Exit 22, --max-time 0.1 auf eine langsame
Route ergibt Zeitueberschreitung, -o schreibt die Datei, -r 2-4 liefert "234",
file:// wird mit Exit 3 abgelehnt, wget-Front mit -O -, --post-data und -S,
unbekannte Schalter Exit 2, -r bei wget Exit 2.

Exit-Codes wie curl: 6 Namensaufloesung, 7 Verbindung, 22 HTTP-Fehler mit -f,
28 Zeit, 35 TLS, 47 zu viele Redirects. Nur http und https; file:// und ftp://
sind ein Fehler, kein stiller Fallback.

Pruefungen: scripts/test-ext.sh 50 Faelle je Ziel, akmesh, akmesh.exe und ext
alle 0 Fehler.

Grenzen: kein -w (Formatsprache), keine Fortschrittsanzeige, kein HTTP/2
sondern das, was net/http aushandelt, Cookies im einfachen Netscape-Format,
wget ohne rekursives Spiegeln und ohne -N.

## jq im Binary (18.11.2026)

    ./scripts/build-bb.sh linux   -> akmesh     11.481.212 Bytes (10,95 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 11.510.272 Bytes (10,98 MiB)
    ./scripts/build-ext.sh linux  -> ext         9.097.479 Bytes (8,68 MiB)

Zuwachs gegenueber dem Stand ohne jq: 823.296 Bytes (804 KB) Linux,
840.704 Bytes (821 KB) Windows. Die Vorabmessung mit einer Probe im Binary
hatte 802.816 / 817.152 Bytes ergeben; der kleine Unterschied ist die
Schalterverarbeitung um die gojq-Aufrufe herum.

Belegt am gebauten Binary:
- jq -r '.items[] | "\(.n)=\(.v)"' auf einer Datei gibt "a=1" und "b=2".
- ./akmesh curl -fsSL -A akmesh https://api.github.com/repos/golang/go | \
  ./akmesh jq -r '"\(.full_name) stars=\(.stargazers_count)"' ->
  "golang/go stars=140183".
- Windows: dieselbe URL durch akmesh.exe jq -c '.license.key' -> "bsd-3-clause".
- HTML statt JSON ergibt "jq: invalid JSON: invalid character '<' ..." und
  Exit 2, also eine Meldung, mit der man etwas anfangen kann.

Pruefungen: scripts/test-ext.sh 58 Faelle je Ziel, akmesh, akmesh.exe und ext
alle 0 Fehler. Go-Tests: Felder, verschachtelte Pfade, .a[], -c, -r, -rc, -s,
mehrere Dokumente im Strom, -n, select, map, length, --arg, --argjson,
--slurpfile, -e mit 0/1/4, -R und -R -s, kaputter Filter (Exit 3), kaputtes
JSON (Exit 2), unbekannter Schalter (Exit 2), Datei als Eingabe.

Nebenbefund: gojq marshalisiert anders als encoding/json (NaN wird null,
<>& werden nicht maskiert). Fuer die huebsche Ausgabe wird json.Indent auf die
gojq-Ausgabe gelegt, damit die Maskierung von gojq erhalten bleibt.

## Policy und eigene Shell (18.11.2026)

    ./scripts/build-bb.sh linux   -> akmesh     11.370.620 Bytes (10,84 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 11.399.168 Bytes (10,87 MiB)
    ./scripts/build-ext.sh linux  -> ext         9.810.183 Bytes (9,36 MiB)

Die Policy-Schicht und die eigene Shell kosten zusammen nichts, sie sparen
sogar: gegenueber dem Stand mit jq und mit u-root-gosh sind es 110.592 Bytes
weniger (Linux) und 111.104 Bytes weniger (Windows). Der Grund ist der Tausch
von u-root gosh gegen unsere duenne mvdan/sh-Front: die Zeilenbearbeitung und
die Ergänzungen der u-root-Shell fallen weg, die Landlock-Aufrufe sind ein paar
hundert Zeilen mit x/sys.

Belegt (Linux, WSL-Kernel 6.18, Landlock ABI 7):
- akmesh policy meldet Exit 0, die Policy-Datei und die Pfade.
- Lesen in /work erlaubt, Lesen von /etc/hostname verweigert.
- Schreiben ausserhalb verweigert, die Datei entsteht nicht; innen erlaubt.
- curl mit leerer Netzliste: "policy ... does not allow network access to
  example.com", Exit 1.
- Kaputte Policy (version 9): Exit 1, kein ungeschuetzter Lauf.
- Windows mit gesetzter Policy: Exit 1, "a filesystem policy cannot be enforced
  on windows yet".

Pruefungen: scripts/test-ext.sh Linux 74, Windows 62, alle 0 Fehler. Go-Tests
neu: internal/policy (Parsing, Tippfehler, relative Pfade, Version, Hosts mit
Port und Wildcard, fehlende Policy, kaputte Datei).

## Eigene ssh und scp (18.11.2026)

    ./scripts/build-bb.sh linux   -> akmesh     11.350.140 Bytes (10,82 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 11.378.688 Bytes (10,85 MiB)

Gegenueber dem Stand mit u-root-ssh sind das je 20.480 Bytes weniger, obwohl
scp neu dazugekommen ist. Der Grund: x/crypto war durch die alte ssh schon im
Binary, unsere Front ist duenner als die u-root-Shell um dieselbe Bibliothek.

Belegt durch scripts/test-ssh.sh gegen einen echten sshd (15 Pruefungen, 0
Fehler, auf akmesh und akmesh.exe): Ausgabe, Mehrzeiligkeit, Remote-Exitcode 7,
test -f wahr und falsch, stdin-Pipe, unbekannter Host ohne Freigabe Exit 255,
Upload, rekursiver Upload, Download, rekursiver Download, jeweils mit Inhalt.

## scp -p (18.11.2026)

    ./scripts/build-bb.sh linux   -> akmesh     11.354.236 Bytes (10,83 MiB)
    ./scripts/build-bb.sh windows -> akmesh.exe 11.382.272 Bytes (10,86 MiB)

Zuwachs gegenueber scp ohne -p: 4.096 Bytes je Ziel. Umsetzung: T-Records des
scp-Protokolls in beide Richtungen, rund 60 Zeilen samt einer kleinen
Plattformdatei fuer die Zugriffszeit (Linux) beziehungsweise fuer ihr Fehlen
(Windows).

Belegt: Datei mit Zeitstempel 2020-01-02 03:04:05 behaelt ihn beim Hochladen und
beim Herunterladen, Modus 600 bleibt 600, rekursiv behalten die Kinder ihre
Zeiten; ohne -p bekommt die Kopie die aktuelle Zeit.

-C wird abgelehnt: x/crypto/ssh unterstuetzt nur compressionNone, das
scp-Protokoll selbst hat keine Kompression. Fortsetzen gibt es in scp nicht,
auch nicht in OpenSSH; dafuer waere ein sftp-reget noetig.

Pruefungen: scripts/test-ssh.sh jetzt 18 Faelle je Ziel, beide 0 Fehler.

## Profile und TinyGo (18.11.2026)

    ./scripts/build-bb.sh linux full  -> akmesh     11.354.236 Bytes (10,83 MiB)
    ./scripts/build-bb.sh linux fs    -> akmesh-fs   9.777.276 Bytes (9,32 MiB)

fs ist 1.576.960 Bytes kleiner. In seinem Abhaengigkeitsgraphen kommen net/http,
crypto/tls und golang.org/x/crypto/ssh nicht mehr vor (go list -deps: je 0), und
die Meldungen des Netzteils fehlen im Binary. Pruefungen: 66 statt 74, die acht
Netzpruefungen werden uebersprungen.

TinyGo 0.39.0 (Go 1.25.7, LLVM 19.1.2) baut mit dem Tag nonet sechs Einzelbefehle
aus demselben Paket: basename 7.381.640, jq 7.381.840, sh 7.381.792, sed
7.381.680, awk 7.381.632, cut 7.381.680 Bytes. Go baut denselben Einzelbefehl in
8.478.113 Bytes. Hello-World unter TinyGo: 1.083.552 Bytes.

Die Netzbefehle bauen unter TinyGo nicht: http.Transport hat dort kein
Proxy-Feld, und net/http/cookiejar fehlt. golang.org/x/crypto/ssh allein baut
(2.496.232 Bytes), es ist also der Http-Teil.

## Korrektur 18.11.2026: TinyGo spart nichts

Der erste TinyGo-Vergleich stellte 7.381.640 Bytes (TinyGo) gegen 8.478.113
Bytes (Go, ungestrippt) und las daraus 1,1 MB Vorteil. Unser Bau laeuft aber mit
-s -w. Richtig gemessen, gleicher Befehl, Tag nonet:

    TinyGo                    7.381.640 Bytes (7,04 MiB)
    Go gestrippt              5.861.668 Bytes (5,59 MiB)
    Go ungestrippt            8.478.113 Bytes (8,09 MiB)

TinyGo ist also 1.519.972 Bytes groesser als der gestrippte Go-Bau. Ein
TinyGo-Bau des fs-Multicalls waere entsprechend rund 11,3 MB statt 9,32 MiB.

## Korrektur 18.11.2026: das fs-Profil enthielt Netzcode

Die Profil-Ausschluesse haben nie gegriffen. scripts/cmds.txt gruppiert die
Namen auf Zeilen ("ping netcat"), der Filter verglich aber ganze Zeilen, also
traf "exclude ping" nichts, und die Ausschlussliste nannte netcat zudem "nc".
Damit blieb netcat im fs-Binary, und netcat zieht crypto/tls mit.

Behoben in scripts/build-bb.sh (Liste wird zu einer Zeile pro Name, Mitgliedstest
ueber eine wieder zusammengesetzte Zeile) und scripts/profiles/fs.txt (netcat
statt nc). Gemessen mit Go:

    akmesh-fs vor der Korrektur     9.777.276 Bytes (9,32 MiB)
    akmesh-fs nach der Korrektur    6.959.228 Bytes (6,64 MiB)

2.817.048 Bytes, die vorher als Netzcode mitgelaufen sind. Die Aussage, das
fs-Binary enthalte kein net/http und kein TLS, galt nur fuer unseren eigenen
Code; die u-root-Applets waren nie ausgeschlossen.

## Voller fs-Bau unter TinyGo (18.11.2026)

makebb laesst sich mit -compiler umlenken, das ist der Weg. Der Quelltext wird
mit -g erzeugt, dann baut TinyGo ihn. Vier Huerden, alle im erzeugten Baum
geloest, ohne Aenderung am Repository ausser den Skripten:

- Modul und Abhaengigkeiten verlangen Go 1.27, TinyGo traegt 1.25.7: go.mod und
  vendor/modules.txt werden heruntergesetzt;
- u-root markiert viele Dateien mit "!tinygo", die Befehle lassen sich aber mit
  dem Tag tinygo.enable zurueckholen; 5 Dateien brauchten die Ersetzung
  "!tinygo" -> "(!tinygo || tinygo.enable)";
- klauspost/compress hat unter TinyGo keine little-endian-Implementierung,
  weil die einzige Datei an "!purego" haengt: Konstante im erzeugten Baum
  entfernt;
- cpio braucht os.Root, time braucht ProcessState.UserTime, beides fehlt in
  TinyGos os: diese zwei Befehle fallen raus.

Gemessen, gleicher Befehlssatz (fs ohne cpio und time):

    Go, -s -w          6.828.156 Bytes (6,51 MiB)
    TinyGo, -no-debug  4.430.544 Bytes (4,22 MiB)

Also 2.397.612 Bytes weniger, 35 Prozent kleiner. Der volle fs-Bau mit allen
Befehlen ist unter Go 6.959.228 Bytes, unter TinyGo nicht baubar.

Was laeuft, geprueft am Binary: jq (6 aus [1,2,3]), sed, awk (Summe 6), sh mit
Arithmetik, ls, cat. Was nicht laeuft, die Pruefbatterie test-ext.sh:
61 von 66 gruen, 5 rot. Alle fuenf scheitern an TinyGos os/exec, das kein Dir und
keine zusaetzlichen Dateien setzt:

    env-assign           "env: files setting not implemented"
    timeout-expires      "sh: directory setting not implemented"
    sh-pipe              leere Ausgabe
    policy-read-inside   leere Ausgabe
    policy-write-inside  leere Ausgabe

## Tests nach der Durchsicht (18.11.)

    go test ./internal/...      -> ok policy, ok tools
    ./scripts/test-ext.sh ./ext -> 76 checks, 0 failures

76 Prüfungen, davon zwei neu: "write implies read", drinnen erlaubt und
draußen verweigert. Neu in Go: Summenvektoren,
Verteilungstabelle gegen cmd/<name>, Zeitlimit liefert 28 statt 7, 302 ohne -L
liefert den Weiterleitungstext statt einer leeren Ausgabe.

## sort und shuf (18.11.2026)

Beide sind jetzt eigener Code: `internal/sort` (Treiber von uns, Vergleicher
und -k-Grammatik aus qiangli/coreutils, MIT) und `internal/shuf` (Eigenbau nach
GNU-Oberflaeche). Die Namen belegen sie selbst; `sort` steht nicht mehr in
`scripts/cmds.txt`, beide stehen in `OURS_ALL`.

Differenztest gegen echtes GNU sort, 42 Aufrufe, 0 Abweichungen:

    podman run --rm -i -v $PWD:/work:ro,Z docker.io/library/debian:stable-slim \
        sort -V /work/f.txt

Geprueft: Vorgabe, -r, -u, -n, -f, -d, -b, -i, -M, -V, -h, -g, -s, -z,
-k2, -k2,2, -k1.1,1.2, -t' ' -k2,2n, -k2,2 -u, -k1,1 -k2,2n, -c, -C, -cu,
Eingabe von stdin, leere Eingabe. Dabei fielen vier Fehler der Vorlage auf,
die behoben sind: monthCompare verglich bei gleichem Monat den Text im Key
statt den Key gleich zu lassen, unitOrder nahm ohne Zahl den ersten Buchstaben
als SI-Einheit ("Zebra" galt als Zetta), filevercmp war ein Bytevergleich
statt gnulib-Ordnung ('~' vor allem, Nicht-Alphanumerisches hinter Buchstaben),
und -g las "0x10" nicht als 16.

Was gegen GNU NICHT abgedeckt ist: nur C/POSIX-Locale. Ein anderes LC_ALL oder
LC_COLLATE wird mit Exit 2 abgewiesen statt still byteweise zu sortieren.

    go test ./internal/sort ./internal/shuf   -> ok, 16 GNU-Faelle plus
                                                 Eigenschaftstests fuer -R und shuf
    ./scripts/test-akmesh.sh ./akmesh         -> 88 checks, 0 failures
    ./scripts/test-akmesh.sh ./akmesh.exe     -> 74 checks, 0 failures

Groesse (vorher 11.358.332 / 11.383.296):

    akmesh      11.395.196   +36.864
    akmesh.exe  11.425.792   +42.496

-R verhaelt sich wie GNU: Hash je Schluessel, gleiche Schluessel bleiben
zusammen. Gemessen: printf 'b\na\nb\n' | ./akmesh sort -R -> b, b, a.
Wer wirklich durchmischen will, nimmt shuf (eigener Befehl).

## Testabdeckung je Befehl (18.11.2026)

Zaehlung gegen die Befehlstabelle (34 Namen), nicht gegen Dateien:

    Go-Tests beruehren direkt      9   curl wget df du free split sha*sum jq ps
    nur die Live-Batterie         25   awk basename cut diff dirname env file
                                       iconv kill killall nl patch sed tac
                                       timeout truncate uname sort shuf ...
    keine Pruefung irgendwo        4   stat sync hostname policy

Die Batterie (scripts/test-akmesh.sh, 88 Pruefungen auf Linux) ist eine echte
Ebene: sie laeuft gegen das gebaute Binary. Sie ist aber Smoke - sie belegt
"Antwort kommt", nicht "Antwort ist richtig". Bei stat z.B. prueft sie nichts,
obwohl Agenten `stat -c '%a %n'` parsen.

Hollow-Test-Pruefung: die vorhandenen Negativtests tragen ihren Gegenbeleg
(TestCurlNoFollowWithoutL prueft den Rumpf der 302, nicht nur "enthält das Ziel
nicht"). Der eine t.Skip in internal/policy ist begruendet (eine aktive Policy
im Prozess) und nicht als Dauerausnahme gedacht.

Neu geschlossen: die Tabelle konnte einen Namen auf den falschen Befehl zeigen,
ohne dass irgendein Test das merkte - cmd/<name>/main.go ruft Run("name")
richtig, waehrend der Tabelleneintrag auf den Nachbarn zeigt. Dagegen jetzt
TestNoCommandSharesAnotherImplementation und, fuer die Closures der Summen,
TestSumsAreWiredToTheirOwnAlgorithm (vergleicht gegen die veroeffentlichten
Vektoren von "abc").

Rotsproben gefahren, jede mit dem erwarteten Grund, danach zurueckgenommen:

    "stat": runSync            -> FAIL "stat and sync share one implementation"
    "sha256sum": runSum("md5") -> FAIL "printed 90015098..., want the sha256sum digest"
    Monatsordnung gedreht      -> FAIL TestSortMatchesGNU/-M
    -R mit festem Seed         -> FAIL "-R produced the same order five times"

## echo, pwd, true, false (18.11.2026)

Vier Befehle, die in u-root liegen, aber nie in `scripts/cmds.txt` standen -
ein Agent, der `pwd` oder `echo` tippt, landete im Ausweichpfad, den die Policy
nicht sieht. Jetzt eigener Code in `internal/tools/corecmds.go`, alle vier in
`OURS_ALL`.

echo bewusst NICHT von u-root uebernommen: dessen echo interpretiert Escapes
standardmaessig (`-e` ist dort true). Gemessen gegen GNU echo 9.7:

    /bin/echo 'a\nb'        -> a\nb      (GNU: literal)
    /bin/echo -e 'a\nb'     -> zwei Zeilen
    /bin/echo -e 'x\0101y'  -> xAy
    /bin/echo -e 'x\x41y'   -> xAy
    /bin/echo -e 'a\cb'     -> "a", ohne Zeilenumbruch

Unsere Fassung liefert dieselben fuenf Faelle (TestEchoMatchesGNU), u-roots
haette beim ersten und beim letzten abweichend geantwortet. Rotsprobe:
Escapes standardmaessig an -> FAIL "default-keeps-backslash".

pwd -P loest Symlinks auf, -L bleibt logisch (Vorgabe). Unter Windows druckt
das Binary einen UNC-Pfad; die Batterie vergleicht deshalb nur die letzte
Pfadkomponente.

    ./scripts/test-akmesh.sh ./akmesh     -> 95 checks, 0 failures
    ./scripts/test-akmesh.sh ./akmesh.exe -> 81 checks, 0 failures

Groesse: akmesh 11.403.388 (+8.192), akmesh.exe 11.431.936 (+6.144).

## Stille Fehlschlaege von u-root-Befehlen (18.11.2026)

Drei gemessene Faelle, alle behoben:

    ls -Z, ls -t, ls -1    vorher Exit 0 nach gedruckter Usage (und die
                           Verzeichnisliste kam trotzdem); jetzt Exit 2
    chmod +x DATEI         vorher Exit 1, KEINE Meldung, nichts geaendert;
                           jetzt 0755
    chmod 999 DATEI        vorher still; jetzt "chmod: ... unable to decode
                           mode", Exit 1 (GNU chmod exit 1, im Container gemessen)

Ursache bei ls: `f.Parse(...)` mit ContinueOnError, Rueckgabe ignoriert, danach
wird trotzdem gelistet. Ursache bei chmod: die Klassenbuchstaben waren Pflicht,
GNU erlaubt "+x", und main hat den Fehler verworfen statt ihn zu drucken.

Bauform: scripts/patch-uroot.sh, aufgerufen aus build-bb.sh nach dem
Dispatcher-Rename. Jeder Patch ist ein woertlicher Austausch mit zwei Wachen -
steht der neue Text schon da, wird der Schritt uebersprungen; fehlt der alte,
bricht der Build ab. Der Riegel wurde geprueft: ein gefaelschter Checkout
(/tmp/fakeuroot mit umformulierter ls.go) endet mit
"patch-uroot: expected text not found in .../ls.go", Exit 1.

Noch offen und nur festgehalten: cp, rm, mv, mkdir, find und gzip beenden einen
unbekannten Schalter mit Exit 1 statt GNU's 2. Die Meldung ist eindeutig
("flag provided but not defined: ..." plus Usage), der Agent erkennt den Fehler,
deshalb bleibt es bei der Notiz.

    ./scripts/test-akmesh.sh ./akmesh     -> 101 checks, 0 failures
    ./scripts/test-akmesh.sh ./akmesh.exe -> 86 checks, 0 failures

Eine Pruefung ist plattformabhaengig: unter Windows gibt es kein x-Bit, dort
zaehlt nur der Exit-Code von chmod +x.

## Tests fuer stat, sync, hostname, policy (18.11.2026)

Die vier Befehle, die als einzige gar keine Pruefung hatten. Je eine Behauptung
statt "lief ohne Absturz", alle vier mit Rotsprobe:

    stat     %a ohne fuehrende Null ("644"), %s = 6, %F = "regular file",
             Standardform beginnt mit "PFAD 6 0644", fehlender Operand Exit 2,
             unbekannter Schalter Exit 2, fehlende Datei Exit 1
    sync     vorhandene Datei Exit 0, fehlende Datei Exit 1, ohne Operand
             Linux 0 / Windows 1 (dort gibt es kein ganze-System-Sync)
    hostname = os.Hostname(), mit Operand Exit 2 ("setting the name is not
             supported" statt still ignorieren)
    policy   ohne AKMESH_POLICY Exit 1 und "no policy ...", --check auf eine
             lesbare Datei "allowed: " Exit 0, auf eine fehlende "denied: "
             Exit 1, --help Exit 0, unbekanntes Argument Exit 2

Rotsproben, jeweils FAIL mit dem erwarteten Grund und danach zurueckgenommen:

    stat: "%04o" -> "%o"          -> FAIL TestStatFormatDirectives
    sync: Fehlerzweig -> return 0 -> "sync on a missing file: exit 0, want 1"
    hostname: Operand akzeptiert  -> "hostname with an operand: exit 0, want 2"
    policy: Exit 1 -> 0           -> "no policy = 0 ... want exit 1"

Batterie: 113 Checks Linux, 97 Windows, 0 Fehler. Zwei Pruefungen sind
plattformabhaengig: das x-Bit und der Modus von chmod/stat gibt es unter
Windows nicht.

## coreutils-Schalter in internal/tools (18.11.2026, acmesh-nl9)

Gegen GNU coreutils im Container (docker.io/library/debian:stable-slim) mit
denselben Dateien und Aufrufen verglichen. Linux-Binary ./akmesh, Windows
./akmesh.exe aus scripts/build-bb.sh, jeweils 11 MiB.

    stat -c %a %A %s %F %i %U:%G %h %b   identisch
    stat -t                              identisch in allen 16 Feldern, %f und
                                         %D in hex (vorher dezimal: falsch)
    stat --printf '%n\t%s\n'             Tab echt, kein eigener Zeilenumbruch
    stat -L / ohne -L                    Link als Link, mit -L als Zieldatei
    stat -f -c %T /                      ext4 (Host), overlayfs im Container
    stat (Standardblock)                 Labels File, Size, Device, Inode, Links,
                                         Access, Modify, Change wie GNU
    diff -i a A                          Exit 0 (vorher 1 mit leerem Kopf)
    diff -w / -b                         Exit 0
    diff -q                              "Files A and B differ", kein Hunk
    diff -r a b                          "Only in a: x", Exit 1
    diff -r -N a b                       Kopf "diff -r -N a/x b/x" plus Hunk
    patch w.txt < p.diff                 Exit 0, Datei geaendert
    patch -N doppelt                     "Reversed (or previously applied)
                                         patch detected!  Skipping patch.", Exit 1
    patch -R                             Exit 0, Ausgangsstand wiederhergestellt
    patch -f -p1                         Exit 0
    timeout -s KILL 1 sleep 5            137 (GNU: 137)
    timeout 1 sleep 5                    124 (GNU: 124)
    timeout --preserve-status 1 sleep 5  143 (GNU: 143)
    kill -s 0 PID                        Exit 0, freie PID Exit 1
    kill -l                              enthaelt EXIT und KILL

Testbilanz: go test ./internal/tools gruen, 21 neue Pruefungen in
internal/tools/compat_test.go. Batterie 113 Checks Linux, 97 Windows, 0 Fehler.

## Erster Fork: head (18.11.2026, acmesh-e0o)

Vorlage fuer die Fork-Mechanik, gleichzeitig Ticket acmesh-86m (-5 und -q).
Kopie: internal/forked/head/head.go, 256 Zeilen upstream plus Run() und
Argumentparser, Upstream-Commit 869f00f6b224ce02b1db51806159d6cd9c246f76.

Gemessen am gebauten Binary (go build ./cmd/head, dann ./scripts/build-bb.sh):

    head -5 (stdin 1..12)       1 2 3 4 5      Exit 0   (vorher: invalid option)
    head -q a.txt b.txt         a b ohne Kopf  Exit 0   (vorher: -q unbekannt)
    head -v a.txt               mit Kopf       Exit 0
    head a.txt b.txt            zwei Koepfe     Exit 0, wie GNU
    head -n 2 / -c 3            upstream-Verhalten unveraendert
    head /nicht/vorhanden       Exit 1          (vorher Exit 0 trotz Fehlermeldung)
    head -Z                     Exit 2 mit usage
    head -n 2 -c 2              Exit 2 (errCombine)

Driftprobe: UROOT_COMMIT in scripts/build-bb.sh auf Null-Commit gesetzt ->
TestManifestMatchesPin FAIL mit "fork head was taken from 869f00f... but the
build pins 0000...", danach zurueckgenommen und wieder gruen.

Kosten, gemessen mit scripts/build-bb.sh vor und nach dem Fork:

    Linux    11481212 -> 11485308 Bytes  (+4096, 4 KiB)
    Windows  11505664 -> 11511808 Bytes  (+6144, 6 KiB)

Der erste Zwischenstand (+8 KiB) war noch mit u-root's head im Binary: solange
der Name in scripts/cmds.txt steht, gewinnt u-root und der Fork ist unerreichbar
(gemessen: head -5 lief weiter in den u-root-Befehl, Exit 0 bei fehlender
Datei). Erst nach dem Streichen des Namens aus cmds.txt liefert der Fork.

Der Fork ersetzt den u-root-Befehl, er kommt nicht dazu: ein Name, ein Befehl.
Die 8 KiB sind der Preis fuer den eigenen Argumentparser und die
Fehlerbehandlung.

## Forks: find und grep (18.11.2026, acmesh-29n, acmesh-2nz)

Beide nach der Mechanik aus acmesh-e0o geforkt. Verglichen mit GNU (debian
stable-slim) auf denselben Dateien, Ausgabe und Exit-Code.

    find                                      GNU
    find . -name '*.txt'                      identisch, mit "./"-Praefix
    find -name a.txt (ohne Startpfad)         identisch (vorher: usage, Exit 1)
    find . -maxdepth 1 -type d                identisch (".", "./sub")
    find . -mindepth 2 -type f                identisch
    find . -type f -not -name '*.log'         identisch
    find . -name '*.txt' -exec CMD {} ;       laeuft, kein impliziter Print
    find /nicht/vorhanden                     Exit 1

    grep                                      GNU
    grep alpha a.txt                          identisch
    grep -E 'al.a'                            identisch
    grep -i bravo                             identisch
    grep -w alp / -w alpha                    identisch
    grep -o alp / -o -n alpha                 identisch
    grep -A 1 / -B 1 / -C 1 / -C 2 alpha      identisch, inklusive "--" nur bei Luecke
    grep -rn alpha .                          identisch, "./"-Praefix
    grep -l / -c (eine und zwei Dateien)      identisch
    grep zenix                                Exit 1 (vorher Exit 0)
    grep '('                                  Exit 2 mit Meldung (vorher: Panic)

Zwei Fehler, die die Vergleiche gefunden haben: ein Verzeichnis auf maxdepth
wurde uebersprungen statt gemeldet (find . -maxdepth 1 -type d fehlte ./sub),
und bei grep wurden after-context-Zeilen doppelt gedruckt und "--" auch ohne
Luecke gesetzt.

Groesse (vor find/grep: 11485308 Linux, 11511808 Windows):

    Linux    11501692 Bytes  (+16384 fuer beide Forks)
    Windows  11527168 Bytes  (+15360 fuer beide Forks)

Tests: internal/forked/find (6) und internal/forked/grep (6), go test ./...
gruen. Batterie: 128 Checks Linux, 112 Windows, 0 Fehler; neue Pruefungen
find-optional-path, find-dot-prefix, find-maxdepth, find-exec, find-missing,
grep-extended, grep-ignore-case, grep-word, grep-context, grep-only-match,
grep-no-match, grep-recursive.

## Forks: chmod, xargs, cp, tar (18.11.2026, acmesh-agt, acmesh-icw, acmesh-1fs, acmesh-r9r)

Verglichen mit GNU (debian stable-slim), Ausgabe und Exit-Code.

    chmod                                     GNU
    chmod -v 755 f.txt                        identisch ("mode of 'f.txt' changed from 0644 (rw-r--r--) to 0755 (rwxr-xr-x)")
    chmod -c 755 f.txt (unveraendert)         identisch (keine Ausgabe)
    chmod -R 700 sub                          identisch
    chmod +x / u+x                            identisch (Patch +x bleibt im Fork)
    chmod --reference=a.txt b.txt             identisch
    chmod 999 f.txt                           Exit 1, "invalid mode: '999'" + Try-Zeile
    chmod 755                                 Exit 1, "missing operand after '755'" + Try-Zeile

    xargs                                     GNU
    xargs -I{} echo '[{}]'                    identisch (eine Zeile, Leerzeichen bleiben)
    xargs -n 2 echo                           identisch
    xargs -0 echo                             identisch
    xargs -d, echo                            identisch
    xargs -r echo  (leer)                     identisch (kein Lauf)
    Kind schlaegt fehl                        Exit 123 (GNU), Befehl fehlt: 127

    cp                                        GNU
    cp -a src dst                             identisch, Modus 640 und mtime 2020-01-02 03:04:05 erhalten
    cp -R src dst                             identisch
    cp -t DIR a b                             identisch
    cp -n a b                                 identisch (b bleibt)
    cp -v a b                                 identisch ("'a' -> 'b'")
    cp nix x                                  Exit 1, "cannot stat 'nix': No such file or directory"

    tar                                       GNU
    tar -czf x.tgz d                          gzip-Archiv, GNU liest es (tar -tzf und -xzf)
    tar -tzf x.tgz                            identisch zur GNU-Liste
    tar -tf x.tgz (ohne -z)                   identisch (gzip am Magic erkannt)
    tar -xzf gt.tgz (GNU-Archiv)              entpackt vollstaendig
    tar -czf y.tgz --exclude='*.log' d        skip.log fehlt, Rest vollstaendig
    tar -xzf x.tgz -C out --strip-components=1  a.txt und sub/b.txt oben
    tar -cf z.tar -C d a.txt                  Archiv enthaelt nur a.txt
    tar -cjf x.tbz                            Exit 2 mit Meldung (kein bzip2 im Binary)

Befund beim Bauen: tar war noch in scripts/cmds.txt, also gewann u-root und der
Fork war im Binary unerreichbar - dieselbe Falle wie bei head. Erst nach dem
Streichen des Namens war -czf da.

Groesse (vor dieser Runde: 11501692 Linux, 11527168 Windows):

    Linux    11620476 Bytes  (+118784 fuer chmod, xargs, cp, tar)
    Windows  11650560 Bytes  (+123392 fuer chmod, xargs, cp, tar)

Tests: internal/forked/chmod (4), xargs (6), cp (4), tar (5); go test ./...
gruen. Batterie: 152 Checks Linux, 133 Windows, 0 Fehler; neue Pruefungen
chmod-recursive(-mode), chmod-verbose, chmod-try-hint, xargs-replace/-chunk/
-no-run-empty/-child-fails, cp-archive(-mode/-nested), cp-target-dir/-files,
cp-no-clobber, tar-create-gzip, tar-list-gzip, tar-list-without-z, tar-exclude
(-worked), tar-extract-strip, tar-strip-file, tar-C-create/-listing,
tar-j-refused.

## Einzelschalter: hexdump -C, base64 -w, wc -m, tr -s/-c, touch -t/-d (18.11.2026)

Geforkt und gegen GNU (debian stable-slim) verglichen, Ausgabe und Exit-Code.
Hexdump und touch brauchten Werkzeuge, die im slim-Image fehlen bzw. eine
Zeitzone: hexdump kam per bsdextrautils, touch verglich ich mit TZ=Europe/Berlin.

    hexdump -C                               byte-identisch zur GNU-Ausgabe
                                             (Offset, 16 Slots in zwei Achtergruppen, |ASCII|)
    hexdump -C -n 4                          identisch

    base64 (Default 76 Spalten)              identisch
    base64 -w 10 / -w0                       identisch
    base64 -d / -d -i                        identisch; ohne -i Exit 1 auf Muell

    wc / wc -l / -m / -c / -lw               identisch
    wc --files0-from=LISTE                   identisch (je Datei eine Zeile, total)

    tr a-z A-Z                               identisch (Bereiche werden aufgeloest)
    tr -s a / -s ' '                         identisch (ein SET genuegt)
    tr -cd 0-9                               identisch
    tr -c a AB                               identisch (SET2 wird mit dem letzten Zeichen verlaengert)
    tr -ds a / tr a                          Exit 1, GNUs zwei Zeilen plus Try-Hinweis

    touch -t 202001020304                    identisch (lokale Zeit)
    touch -t 2001020304                      identisch (zweistelliges Jahr)
    touch -t 202001020304.05                 identisch
    touch -d '2020-01-02 03:04:05'           identisch
    touch -d 2020-01-02 / -d now             identisch
    touch -r DATEI                           identisch

Zwei Fehler, die die Vergleiche gefunden haben: base64 liess den letzten
Teilblock weg (der Encoder wurde nicht geschlossen, bei 100 Zeichen Eingabe
fehlten die letzten Zeichen), und tr behandelte "a-z" als drei Zeichen statt als
Bereich - damit war jedes tr a-z A-Z falsch. Ausserdem standen tr und wc noch in
scripts/cmds.txt, also gewann u-root und die Forks waren unerreichbar.

Groesse (vor dieser Runde: 11620476 Linux, 11650560 Windows):

    Linux    11645052 Bytes  (+24576 fuer die fuenf Forks)
    Windows  11674624 Bytes  (+24064 fuer die fuenf Forks)

Tests: hexdump (3), base64 (3), wc (3), tr (5), touch (4); go test ./...
gruen. Batterie: 165 Checks Linux, 145 Windows, 0 Fehler; neue Pruefungen
hexdump-canonical/-ascii/-final-offset, base64-wrap0/-default-wrap, wc-chars,
wc-bytes, tr-range, tr-complement, tr-squeeze, touch-stamp(-year), touch-date.

## Stufe 1 vollstaendig: file, iconv, env (18.11.2026, acmesh-94e.13)

Die drei zuletzt offenen Befehle aus Stufe 1 stehen schon im Binary; geprueft
wurde auf beiden Zielen, mit der Batterie und von Hand:

    file script.sh        Linux und Windows: "script.sh: ASCII text"
    file u8.txt           Linux und Windows: "u8.txt: UTF-8 Unicode text"
    file -b bin.dat       "ELF data"
    iconv -f UTF-8 -t ISO-8859-1 u8.txt   Linux und Windows: h<0xE4>llo
    iconv -f ISO-8859-1 -t UTF-8          "Gruesse" mit echten Umlauten
    iconv -f CP1252 -t UTF-8              Euro-Zeichen
    env FOO=bar                           Kind sieht FOO, Ausgabe wie GNU
    env -u HOME                           HOME fehlt im Kind

Rundlauf diff gegen patch, wie die Abnahme es verlangt:

    diff -u a.txt b.txt > p.diff      Exit 1, sobald es einen Unterschied gibt (wie GNU)
    patch a2.txt p.diff               Exit 0
    cmp a2.txt b.txt                  gleich
    gleiches auf Windows mit akmesh.exe: ebenfalls gleich

Batterie: 165 Pruefungen Linux, 145 Windows, 0 Fehler; diff-header, patch-apply
und patch-result decken den Rundlauf dauerhaft ab, file-*, iconv-* und env-*
die drei Befehle.

Groesse: 11796604 Bytes Linux, 11825664 Bytes Windows (mit mvdan/sh 3.14.1).

## Aufteilung internal/tools, Etappe 1: die forked Befehle (18.11.2026, acmesh-mq1)

Gemessen mit scripts/measure-size.sh, das die Zahl mit dem Befehl zusammen
ausgibt (neues Skript, damit keine Zahl mehr aus dem Gedaechtnis kommt).

Vorher: cmd/<name>/main.go rief internal/tools.Run("name"), und die Tabelle in
internal/tools zieht jeden eigenen Befehl mit. Ein Binary mit genau einem
eigenen Befehl wog 10.338.428 Bytes, mit zwei eigenen exakt dasselbe.

Nachher: die zwoelf forked Befehle importieren ihr eigenes Paket
(internal/forked/<name>), nicht mehr die Tabelle.

    probe (base64)            1.753.212 Bytes   vorher 10.338.428
    probe (base64 wc tr)      1.871.996 Bytes   vorher 10.338.428
    Bodenwert echo true pwd   1.814.652 Bytes   (u-root allein, Verteiler + Go-Laufzeit)

Das heisst: der Verteiler kostet nichts, jeder weitere eigene Befehl rund 60 KB
im Probe-Bau. Die 8,6 MB Unterschied waren die nicht gebrauchten Befehle.

Volles Binary unveraendert: 11796604 Linux, 11827200 Windows. Erwartet, denn
dort sind ohnehin alle Befehle drin; die Tabelle in internal/tools bleibt als
Rueckweg fuer die Tests stehen.

Batterie nach dem Umbau: 165/0 Linux und 145/0 Windows.

Was noch fehlt: die uebrigen rund 28 Befehle liegen weiter in einem Paket
internal/tools (fileops, text, netz, prozess). Fuer die muss der Code erst
herausgezogen werden, die zwoelf hier hatten ihr Paket schon.

## Aufteilung Etappe 2: Pruefsummen, und sha*sum -c (18.11.2026, acmesh-mq1, acmesh-t5k)

Die vier Pruefsummen-Befehle liegen jetzt in internal/sum, ihre cmd/main.go
importieren nur dieses Paket. Gleichzeitig ist -c gebaut, der Teil, den das
Ticket acmesh-t5k verlangt hat (vorher: "sha256sum: -c is not supported yet",
Exit 2).

Gegen GNU (debian stable-slim), Ausgabe und Exit-Code:

    sha256sum -c gute Liste        "a.txt: OK", Exit 0
    sha256sum -c Liste mit Fehler  "a.txt: FAILED" + "WARNING: 1 computed checksum did NOT match", Exit 1
    sha256sum -c Liste mit fehlender Datei
                                   "nix.txt: FAILED open or read" +
                                   "sha256sum: nix.txt: No such file or directory" +
                                   "WARNING: 1 listed file could not be read", Exit 1
    sha256sum --status -c          nichts auf stdout, Exit 1
    Trennzeichen "hex *name"       wird verstanden (Binaerform von GNU)

Die Ausgabe ist byte-gleich zu GNU in allen drei Faellen.

Groesse: 11800700 Linux, 11833856 Windows. Probe mit nur sha256sum:
2.019.452 Bytes (vorher 10.338.428, weil die Tabelle des Pakets alles mitzog).
Der Aufschlag gegen den Bodenwert von 1.814.652 kommt von crypto/sha256.

Batterie: 169 Checks Linux, 149 Windows, 0 Fehler; neue Pruefungen
sums-check-ok, sums-check-exit, sums-check-failed, sums-check-failed-exit.

## Aufteilung Etappe 3: die kleinen Textbefehle (18.11.2026, acmesh-mq1)

basename, dirname, nl, tac und cut liegen jetzt in eigenen Paketen
(internal/basename, internal/dirname, internal/nl, internal/tac,
internal/cut). Die gemeinsamen Dateihelfer (OpenInputs, CloseInputs,
ReadAllLines) stehen in internal/shared, damit sie einmal existieren und nicht
in jedes Paket kopiert werden. truncate bleibt vorerst bei fileops, das kommt
mit der Datei-Gruppe.

Probe mit den vier Textbefehlen: 2.031.740 Bytes; vorher trug ein Bau mit einem
einzigen eigenen Befehl 10.338.428 Bytes.

Groesse des vollen Binarys: 11804796 Linux, 11835904 Windows (der Umbau selbst
aendert sie kaum, weil dort alle Befehle drin sind).

go test ./... gruen. Der Test fuer die cut-Liste (1, 1,3, 2-4, 5-) ist mit dem
Code nach internal/cut gewandert, statt in internal/tools zurueckzubleiben.

Batterie: 169 Checks Linux, 149 Windows, 0 Fehler.

## Aufteilung Etappe 4: die Datei-Gruppe (18.11.2026, acmesh-mq1)

stat, truncate, split, sync, uname und hostname liegen in eigenen Paketen unter
internal/. stat hat seine Formathelfer (statfmt.go) und die beiden
Plattformdateien (statfs_linux.go, statfs_other.go) mitgenommen; die
Passwortabfrage fuer %U und %G steht als shared.ReadPasswd mit Build-Tags in
internal/shared, weil ps sie spaeter auch braucht. truncate und split teilen
sich shared.ParseSize (2K, +5, -5).

Nachgemessen gegen GNU (debian stable-slim) nach dem Umbau, damit die Aufteilung
nicht still etwas veraendert:

    stat -c %U:%G /etc/passwd     root:root            gleich
    stat -c %a %n /etc/passwd     644                 (GNU meldet %n ebenfalls als fehlende Datei)
    stat -f -c %T /               ext4                (im Container overlayfs, der Name kommt von dort)
    stat -t /etc/passwd           gleich bis auf das Geburtsdatum, das wir als 0 zeigen
    stat -c %s /etc/passwd        1431                gleich
    sync, sync DATEI              Exit 0, Datei wird geflusht (Windows: Hinweis statt Vortaeuschung)

Probe mit den sechs Befehlen: 1.843.324 Bytes, also kaum mehr als der Bodenwert
von 1.814.652 - der Aufschlag ist syscall und time.

Groesse: 11808892 Linux, 11838976 Windows.

Tests: die split- und ParseSize-Tests sind mit dem Code gewandert
(internal/split, internal/shared); go test ./... gruen. Batterie: 169 Checks
Linux, 149 Windows, 0 Fehler. Ein Fehler unterwegs: mein erster sync kannte nur
den Aufruf ohne Argumente und brach den alten Test, der sync DATEI prueft -
behoben, bevor irgendetwas committet wurde.

## Aufteilung Etappe 5: Prozess und Datentraeger (18.11.2026, acmesh-mq1)

ps, kill und killall liegen in internal/proc, weil sie ein Prozessmodell teilen
(procInfo, die Signal-Tabelle, das Auflisten). timeout liegt in
internal/timeout und holt sich Signaltabelle und Signalnamen aus proc ueber
NormaliseSignal, SignalNumber und SignalProcess - zwei Tabellen waeren
auseinandergelaufen. free, df und du liegen in internal/disk mit ihren
storage_*.go-Dateien.

Die Altdateien platform_unix.go/platform_windows.go/platform_other.go in
internal/tools wurden dabei nicht mehr gebraucht: ihre Helfer (inodeOf, absPath,
wholeSystemSync) sind mit den Befehlen umgezogen.

Fehler unterwegs, beide vor dem Commit gefunden: mein erster sync kannte nur den
Aufruf ohne Dateiargumente, und der Windows-Bau brach mit "absPath redeclared",
weil internal/disk die Funktion doppelt hatte. Beide behoben.

Probe mit free, df, du, ps, kill und timeout: 2.125.948 Bytes.

Groesse: 11812988 Linux, 11843584 Windows.
go test ./... gruen, Batterie 169/0 Linux und 149/0 Windows.

## Aufteilung Etappe 6: die Netzgruppe, und die Policy (18.11.2026, acmesh-mq1)

curl, wget, ssh und scp liegen jetzt in internal/net, samt Cookie-Jar, scptimes
und der Engines. Die nonet-Bauart bleibt erhalten: mit dem Tag sind die
Wrapper in internal/tools/netcmds.go ausgeblendet, und mit ihnen net/http, TLS
und die ssh-Bibliothek.

Dabei kam ein echter Defekt heraus. Die Policy wurde bisher nur in
tools.Run angewandt. Sobald ein Befehl sein eigenes Paket importiert, ist dieser
Weg umgangen, und die Batterie zeigte es sofort:

    FAIL policy-blocks-network
    FAIL policy-network-message

Das ist die Regel des Projekts, nicht ein Schoenheitsfehler: ein Befehl, der
ohne Policy laeuft, ist der Fehler, den es nicht geben darf.

Behoben mit policy.Enter(), das jeder der 55 cmd/main.go als erste Zeile ruft;
es wendet AKMESH_POLICY einmal pro Prozess an und beendet den Prozess bei
kaputter Policy, wie vorher tools.Run. tools.Run ruft jetzt denselben Eintritt,
statt eine zweite Sperre zu halten. Batterie danach wieder 169/0 Linux und
149/0 Windows.

Groesse: 11817084 Linux, 11847168 Windows.

## Aufteilung Etappe 7: der Rest, und das Ende der Sammelstelle (18.11.2026, acmesh-mq1)

Die letzten Befehle liegen jetzt in eigenen Paketen:

    internal/corecmd    echo, pwd, true, false
    internal/env        env
    internal/file       file
    internal/iconv      iconv
    internal/jq         jq
    internal/sedawk     sed, awk
    internal/diffpatch  diff, patch
    internal/policycmd  policy
    internal/sh         sh, gosh

internal/tools enthaelt danach nur noch die Tabelle (registry.go) und die
Wrapper zu den Paketen; jede Implementierung ist draussen. Einzig cmd/sh zieht
die Tabelle bewusst mit, weil die Shell ihre eingebauten Befehle daraus nimmt.

Nachgemessen, welche cmd-Pakete die Tabelle noch ziehen (go list -deps ./cmd/X,
Zaehlung der Zeilen mit akmesh/internal/tools): echo, true, jq, file, iconv,
env, sed, awk, diff, patch und policy stehen bei 0. Vorher stand jeder bei 1.

Proben mit dem neuen Stand:

    probe (echo true)                       2.547.836 Bytes
    probe (jq file iconv env)               4.116.604 Bytes
    probe (diff patch awk sed)              3.866.748 Bytes
    probe (curl ssh)                        7.155.836 Bytes   (Netz, aus Etappe 6)

Zum Vergleich der Anfang: ein Bau mit genau einem eigenen Befehl wog 10.338.428
Bytes, weil die Tabelle jeden Befehl mitzog.

Volles Binary: 11821180 Linux, 11854848 Windows.
go test ./... gruen, Batterie 169/0 Linux und 149/0 Windows.

## Das kleine Binary als Profil, und das Groessenbudget (18.11.2026, acmesh-94e.11, acmesh-94e.15)

scripts/build-bb.sh kennt jetzt die Profilzeile "keep": alles, was nicht genannt
ist, faellt aus dem Bau, unsere Befehle und die von u-root gleichermassen.
Vorher konnte ein Profil nur ausschliessen, und unsere eigenen Befehle kamen
immer alle mit.

Neues Profil scripts/profiles/ext.txt: kein Netz (nonet), keine Compiler,
ps/kill/killall/uname/hostname/free/df/du/sync/timeout, sh, die Textwerkzeuge,
sha256sum, file, jq, find.

    ./scripts/build-bb.sh linux ext     acmesh-ext     6963324 Bytes (6,6 MiB)
    ./scripts/build-bb.sh windows ext   acmesh-ext.exe 6982144 Bytes (6,7 MiB)
    ./scripts/build-bb.sh linux         akmesh        11821180 Bytes
    ./scripts/build-bb.sh windows       akmesh.exe    11854848 Bytes

Der kleine Bau ist damit 4,9 MB kleiner als der volle, bei 11,8 MB vorher gab es
also gar keinen kleinen Bau.

Geprueft auf dem Ziel: acmesh-ext auf Linux (ps -ef, uname -s, free -m, awk,
sed -n, sha256sum, ls) und acmesh-ext.exe auf Windows (uname -s, ps, awk,
sha256sum, diff). Ein nicht enthaltener Befehl sagt "command is not present in
akmesh: curl" und endet mit Exit 1 - nicht mit 0 und nicht mit 127, das ist die
Antwort des Verteilers von gobusybox.

Groessenbudget im Bau: Warnung ueber 12.000.000 Bytes, harter Fehlschlag ueber
16.000.000, und ein Zuwachs ueber 1 MB gegenueber dem letzten Bau desselben
Ziels steht im Baubericht. Die letzte Groesse liegt in .build/last-size-<GOOS>-
<Profil>, also nicht im Repo. Beide vollen Ziele bauen mit der Pruefung durch,
Batterie 169/0 Linux und 149/0 Windows.

## Linux-Binary bauen und messen (18.11.2026, acmesh-94e.2)

Der Bau laeuft auf beiden Zielen aus demselben Skript, die Zahlen sind von heute:

    ./scripts/build-bb.sh linux     akmesh      11825276 Bytes
    ./scripts/build-bb.sh windows   akmesh.exe  11854848 Bytes
    ./scripts/build-bb.sh linux ext acmesh-ext   6963324 Bytes
    ./scripts/build-bb.sh windows ext acmesh-ext.exe 6982144 Bytes

Befehle im Binary, gezaehlt ueber die Ausgabe des Verteilers:

    Linux    88 Befehle
    Windows  87 Befehle

Der Unterschied ist genau strace, das ptrace braucht und deshalb nur fuer Linux
baut (cmds/core/strace, siehe docs/ecosystem.md). Alle anderen Namen sind auf
beiden Zielen dieselben - geprueft mit comm ueber die sortierten Listen; es gibt
keinen Namen, der nur unter Windows existiert.

Batterie: Linux 169 Pruefungen, Windows 149, beide 0 Fehler.

## tracedeps (18.11.2026, acmesh-n0p)

Ein Befehl, der ein Programm unter ptrace startet und die Dateien ausgibt, die
es geoeffnet oder gestartet hat. Zweck: die Kopierliste fuer eine
distroless-Huelle, ohne eine Spur als Text zu lesen.

    ./akmesh tracedeps /tmp/k.sh        (k.sh: #!/bin/sh; cat /etc/hostname)
    /bin/cat
    /etc/hostname
    /tmp/k.sh

Mit -probes kommen die Pfade dazu, die nur geprueft wurden (PATH-Suche):

    ./akmesh tracedeps -probes /tmp/k.sh
    /bin/cat
    /etc/hostname
    /sbin/cat
    /tmp
    /tmp/k.sh
    /usr/bin/cat
    /usr/local/bin/cat
    /usr/local/sbin/cat
    /usr/sbin/cat

Groesze: 11.837.564 Bytes Linux (vorher 11.825.276, also +12.288),
11.857.408 Bytes Windows (dort ist nur der Stummel drin, der sagt, dass es den
Befehl nur unter Linux gibt). Batterie: Linux 172 Pruefungen, Windows 150,
beide 0 Fehler.

Was beim Bau zu lernen war, jeder Punkt hat einen Lauf gekostet:

- Ohne runtime.LockOSThread gibt es keine ptrace-Ereignisse: der Thread, der
  das Kind gestartet hat, muss es auch weiterfuehren.
- Nach dem ersten Stopp muss einmal PtraceSyscall kommen, sonst laeuft das Kind
  gar nicht erst los und Wait4 wartet ewig.
- fork, vfork und clone melden ein Ereignis statt eines Syscall-Exit-Stopps.
  Wer eine Enter/Exit-Parität fuehrt, muss sie dort zuruecksetzen, sonst ist
  jeder spaetere Syscall um eins verschoben und die Pfade fehlen.
- Robuster als Paritaet: die Argumente bei jedem Syscall-Stopp lesen. Der
  Exit-Stopp wiederholt sie in denselben Registern, Doppelte landen im selben
  Map-Eintrag.
- /proc/<pid>/mem liefert EIO auf Seiten eines frisch geforkten Kindes, also
  genau dort, wo die interessanten Pfade liegen. PTRACE_PEEKDATA geht.
- Der eigene execve des Programms ist nie dabei (das Kind stoppt am
  Exec-Ereignis, nicht an einem Syscall-Paar). Deshalb wird das Programm aus
  der Kommandozeile mit aufgenommen.

## httpd (18.11.2026, acmesh-m5j)

Ein Befehl, der ein Verzeichnis ueber HTTP oder HTTPS ausliefert, mit den
Optionen von busybox httpd.

    ./akmesh httpd -f -p 127.0.0.1:8099 -h /tmp/www
    curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8099/           -> 200
    curl -si http://127.0.0.1:8099/a.css | grep -i content-type              -> text/css; charset=utf-8
    curl -s -r 0-3 http://127.0.0.1:8099/index.html                          -> <h1>
    curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8099/nix          -> 404
    ./akmesh httpd -p 8098                                                    -> "started in the background, pid N", 200 danach
    ./akmesh httpd -f -p 127.0.0.1:8443 -S c.pem -K k.pem                     -> https 200, Klartext auf demselben Port 400
    ./akmesh httpd -M x.mjs                                                   -> text/javascript; charset=utf-8
    ./akmesh httpd -d 'a%20b'                                                 -> a b
    ./akmesh httpd -e '<a>'                                                   -> &lt;a&gt;

Groesze, gemessen mit measure-size.sh probe:

    probe (base64)          2609276 Bytes
    probe (base64 html2md)  2957436 Bytes   also 348160 fuer html2md
    probe (base64 httpd)    6799484 Bytes   also 4190208 fuer httpd mit TLS

Beides zusammen hebt das Binary von 11.927.676 auf 12.365.948 Bytes Linux und
12.395.520 Bytes Windows. Die Warnlinie im Build steht darum jetzt bei 13 MB,
der harte Stopp bleibt bei 16 MB.

Batterie: Linux 178 Pruefungen, Windows 156, beide 0 Fehler.

Zwei Fallen, die beim Bau Zeit gekostet haben:

- Ein Hintergrundserver, der die Ausgabe des Aufrufers offen haelt, laesst den
  Aufrufer haengen (busybox-Verhalten ohne -f). Der Kindprozess bekommt deshalb
  /dev/null auf allen drei Streams und eine eigene Session.
- Die .exe laeuft unter /init, der PID aus der Shell ist also nicht der Server.
  Beim Aufraeumen muss das Muster den Port nennen, sonst bleibt ein Server auf
  einem geloeschten Verzeichnis stehen und die naechste Pruefung fragt den
  falschen. Ebenso darf der Port nicht fest sein: er kommt aus der PID dieses
  Laufs.

## html2md (18.11.2026)

    ./akmesh html2md /root/rekr/content/music/demo.html
    ### Atmende Seelen
    play: [AtmendeSeelen.mp3](AtmendeSeelen.mp3) (03:57 min, 128kbit/sec)

Ein HTML-Fragment nach Markdown, Regeln von Turndown und
JohannesKaufmann/html-to-markdown. Gegenprobe an derselben Seite: 148 Woerter
vorher und nachher, wie beim Python-Umsetzer in rekr; der Unterschied ist die
Struktur: die Ueberschrift kommt als "### Atmende Seelen" heraus, nicht als
"###", Leerzeile, Text.

Groesze: 348160 Bytes (siehe oben). Batterie: Linux 178, Windows 156, 0 Fehler.

## docx2md (18.11.2026, acmesh-gow Etappe 2)

Ein .docx nach Markdown. Der Leser ist selbst geschrieben: archive/zip und
encoding/xml aus der Standardbibliothek, kein fremdes Paket.

    ./akmesh docx2md "/root/earthartsky.de/AntwortMaxi.docx" > maxi.md
    ./akmesh docx2md document.docx            # mehrere Dateien nacheinander
    ./akmesh docx2md < document.docx          # von der Standardeingabe

Was die Teile tragen, an denen es scheitert, wenn man nur den Text liest:

    Ueberschrift    pStyle "Heading1"/"berschrift1"/"Title"  -> # bis ######
    Liste           numPr + word/numbering.xml (numFmt)      -> "- " oder "1. "
    Tabelle         w:tbl, erste Zeile als Kopf              -> GFM-Tabelle
    Link            w:hyperlink r:id + document.xml.rels     -> [Text](Ziel)
    fett/kursiv     rPr b/i auf dem Lauf                     -> ** / *
    Zeilenumbruch   w:br als Kind von w:p                    -> zwei Leerzeichen + Umbruch

Gemessen an echten Dateien (AntwortMaxi.docx 308 Woerter, 3 ms; Shownotes
dokument): vor dem Fix kamen Zeilenumbrueche als eine Zeile heraus, benachbarte
fette Laeufe ergaben "**fett ****auch fett**", und "11. Juni" wurde zu
"11\. Juni" maskiert. Alle drei sind jetzt Tests:
TestLineBreakBetweenRuns, TestAdjacentBoldRunsMerge,
TestNumbersInTheMiddleAreNotEscaped, dazu TestMarkersAlreadyProtectALine.

Rotprobe: in listItem die Bedingung "format != bullet" mit "&& false"
abgeschaltet -> genau TestNumberedList faellt, TestBulletList bleibt gruen;
zurueckgenommen -> gruen.

Groesze, mit measure-size.sh probe:

    probe (base64)           2609276 Bytes
    probe (base64 docx2md)   3043452 Bytes   also 434176 fuer docx2md
    akmesh                   12472444 Bytes, akmesh.exe 12504064 Bytes

Batterie: Linux 181 Pruefungen, Windows 159, beide 0 Fehler.

Eine Falle, die eine Stunde gekostet hat und nicht im Bau lag: die .exe wird
unter WSL ueber /init gestartet, und ein laufender akmesh.exe-Prozess haelt das
Abbild seines Pfades fest. Nach dem Bau lieferte ./akmesh.exe deshalb weiter den
alten Stand (der Befehl fehlte, obwohl die Datei byte-identisch mit dem guten
Bau war: md5 gleich, eine Kopie unter anderem Namen lief richtig). Erst nach
kill der beiden alten httpd-Prozesse war der neue Befehl da. Wer nach einem Bau
"der Befehl fehlt" sieht, prueft zuerst laufende akmesh.exe: pgrep -af akmesh.exe.

## httpd Hintergrundbetrieb (21.11.2026, acmesh-rds)

Der Fehler: ohne -f startete kein Server, sondern die Meldung

    httpd: exec: "httpd": executable file not found in $PATH     (exit 1)

Ursache: der Verteiler setzt os.Args[0] auf den Befehlsnamen, also "httpd";
exec.Command(os.Args[0]) sucht diesen Namen dann im PATH statt das laufende
Binary zu starten.

Reparatur: das Kind wird mit os.Executable() als Programm und dem Befehlsnamen
als erstem Argument gestartet, also akmesh httpd -f ...; ein eigenstaendig
gebautes cmd/httpd braucht den Namen nicht und bekommt ihn nicht
(detachArgv in internal/httpd/httpd.go).

Beweis am gebauten Binary:

    $ ./akmesh httpd -p 127.0.0.1:18081 -h /tmp/www2
    httpd: started in the background, pid 3999217          exit 0
    $ curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18081/     -> 200
    $ kill 3999217                                            -> Port zu, 000

Derselbe Weg in der eigenen Shell und als eigenstaendiges Binary:

    $ ./akmesh sh -c '/root/akmesh/akmesh httpd -p 127.0.0.1:18082 -h /tmp/www2'
    httpd: started in the background, pid ... / curl -> 200
    $ /tmp/hd2 -p 127.0.0.1:18083                            -> pid ..., curl 200

Rotprobe: mit wiederhergestelltem exec.Command(os.Args[0]) kommt genau die
Meldung aus dem Ticket (exit 1, kein Server); zurueckgenommen -> pid und 200.

Drei Go-Tests fuer den reinen Teil (detachArgv): Name im Mehrfachbinary, kein
Name beim eigenstaendigen Binary, kein zweites -f. Batterie: zwei neue
Pruefungen httpd-detach-pid und httpd-detach-serves, damit der Weg ohne -f
nicht wieder still kaputtgehen kann.

## rtf2md und pdf2md (18.11.2026, acmesh-gow Etappe 3 und 4)

Beide lesen selbst, kein fremdes Paket: rtf2md ein Tokenizer ueber die Gruppen
und Steuerwoerter, pdf2md archive/zip-los mit compress/zlib und den Operatoren
des Inhaltsstroms.

    ./akmesh rtf2md story.rtf
    ./akmesh pdf2md bericht.pdf

rtf2md nimmt: \par und Backslash am Zeilenende als Absatz, \line als harten
Umbruch, \tab, \b/\i als Auszeichnung, \'hh als Byte der Codepage, \uN als
Zeichen (Rueckfallzeichen werden geschluckt), Ueberschriften aus \sN und dem
Namen im Stylesheet, Aufzaehlungen als "- ". Font-, Farbtabelle, Info und Bilder
werden uebersprungen. An "Blitz and Donner.rtf": 1575 Woerter, Absaetze, fette
Titelzeile und die krummen Anfuehrungszeichen stimmen.

pdf2md nimmt: Objekte per Scan (auch bei kaputter xref), Flate-Entpackung,
Seiten in der Reihenfolge des Seitenbaums, ToUnicode-Map, WinAnsi sonst, zwei
Byte je Zeichen bei Type0, Zeichenbreiten aus /W und /Widths fuer den Abstand
zwischen Woertern, und Ueberschriften aus der Schriftgroesze relativ zum
Fliesstext (Stufen 1.8, 1.4, 1.15 - derselbe Ansatz wie pdf-inspector, auf dem
anydoc aufbaut).

Gegenprobe gegen pdftotext an echten Dateien (Woerter):

    FlyerRunenVoehringen.pdf           pdftotext 452   pdf2md 461
    TarotCamp/Tarot Teaser.pdf         pdftotext  84   pdf2md  84
    WorldWide+Witchcamp+Grid.pdf       pdftotext 322   pdf2md 372

Die dritte Datei setzt jeden Buchstaben einzeln ueber Td; ohne vollstaendige
Breitentabelle bleibt dort gelegentlich ein Leerzeichen im Wort ("G rid"), der
Text ist aber vollstaendig. Was pdf2md nicht kann und nicht vortaeuscht: eine
gescannte Seite hat keinen Text, ein verschluesseltes PDF wird mit Meldung
abgelehnt, und Tabellen werden nicht erkannt - dafuer braucht es die
Rechteck-Zeichenoperationen und die Ausrichtung der Textstuecke, wie
pdf-inspector es macht. Das ist ein eigenes Ticket.

Groesze, mit measure-size.sh probe:

    probe (base64)           2609276 Bytes
    probe (base64 rtf2md)    2707580 Bytes   also 98304 fuer rtf2md
    probe (base64 pdf2md)    2744444 Bytes   also 135168 fuer pdf2md
    akmesh 12537980, akmesh.exe 12569600 Bytes

Tests: rtf2md elf, pdf2md zwoelf, inklusive Rotproben (NumFmt-Bedingung,
Schriftgroeszen-Ueberschrift).
Batterie: Linux 188 Pruefungen 0 Fehler, Windows 166 0 Fehler.

Eine zweite WSL-Falle, gemessen 18.11.2026: der Pfadcache. Nach einem Bau
lieferte /root/akmesh/akmesh.exe weiter den alten Stand (die neuen Befehle
fehlten), obwohl md5 von akmesh.exe und einer Kopie gleich waren und die Kopie
unter /tmp/a2.exe richtig lief. Umbenennen und touch halfen nicht, eine Kopie
unter neuem Namen im selben Verzeichnis schon. Die Batterie laeuft deshalb auf
einer Kopie mit frischem Pfad, und wer von Hand prueft, kopiert die .exe vorher
unter einen neuen Namen.

## Tabellen aus PDF (18./19.11.2026, acmesh-juj)

Zwei Wege, beide ohne gezeichnete Gitterlinien:

1. Textspalten. Stuecke einer Zeile, die durch eine Luecke groeszer als 0,9 der
   Schriftgroesze getrennt sind, sind Zellen; mindestens zwei Zeilen mit
   gleicher Zellenzahl und Startpunkten innerhalb von 3 pt sind eine Tabelle.
   Der erste Zeilenkopf wird Tabellenkopf, wie in jedem Werkzeug, das ein Agent
   kennt.
2. Zellrechtecke. Viele Kalender und Formulare zeichnen jede Zelle als
   gefuelltes Rechteck. Rechtecke werden mit der aktuellen Transformationsmatrix
   (q/Q/cm) in Seitenkoordinaten gebracht, als Zeilen und Spalten geclustert und
   mit dem Text gefuellt, dessen Mitte in der Zelle liegt. Ohne q/Q/cm passen
   Text und Rechteck nicht zusammen; die Matrix ist der Kern davon.

Ein Lauf mit drei oder mehr Leerzeichen im Text wird getrennt: manche Erzeuger
legen die Spalte in den String statt in die Position.

Gegenprobe an echten Dateien (Zeilen mit "|"):

    EAS_AnmeldeformularTarot25_Jeannette(pe).pdf  11 Tabellenzeilen
      | zum: | Tarot Camp 25 |
      | am: | 14. - 21. Juni 2025 |
    EAS_AnmeldeformularTarot25_Claudia.pdf         4
    FlyerRunenVoehringen.pdf, Tarot Teaser.pdf, Witchcamp-Grid   0

Im Witchcamp-Grid gibt es 22 Rechtecke, aber alle in einer Spalte (x=105,
w=194) - Tagesbalken, kein Zellgitter. Dort bleibt es beim Text, und das ist
richtig.

Noch nicht gelesen: Formular-XObjects (/Subtype /Form) mit eigenem
Inhaltsstrom. In den Anmeldeformularen steht ein Teil der Felder dort, deshalb
fehlen Zeilen wie "Kursgebuehr:" in der Tabelle. Das ist ein eigenes Ticket.
Batterie: Linux 189 Pruefungen 0 Fehler, Windows 167 0 Fehler.
Groesze: pdf2md 2769020 Bytes gegen base64 2609276, akmesh 12562556,
akmesh.exe 12595712.

## Formular-XObjects (19.11.2026, acmesh-39w)

Ein Formular, ein Stempel, eine Kopfzeile ist oft ein Form-XObject: eigener
Inhaltsstrom, eigene Ressourcen, platziert per "Do" unter einer eigenen Matrix.
pdf2md liest es jetzt mit: das /Matrix des XObject wird an die aktuelle Matrix
angehaengt, die Ressourcen des Formulars gewinnen ueber die der Seite, und die
Tiefe ist auf vier Ebenen begrenzt (ein Formular im Formular im Formular).
Der Text des Formulars wird an die Stelle gehaengt, an der es steht, also in
dieselbe Zeile beziehungsweise Tabellenzeile.

Beleg: im EAS_AnmeldeformularTarot25_Jeannette(pe).pdf erscheint jetzt
"Anmeldung" am Kopf, vorher fehlte die Zeile ganz. Rotprobe: der Test
TestTextFromFormXObject war rot, bevor run/doXObject eingebaut war
("Text aus dem Form-XObject fehlt").

Was weiterhin Text statt Tabellenzeile bleibt: "Kursgebuehr: EUR 630,-". Der
Wert steht dort in einem anderen Lauf als das Label und die Spaltenkanten
liegen weiter auseinander als die Gruppentoleranz von 3 pt.

Batterie: Linux 190 Pruefungen 0 Fehler, Windows 168 0 Fehler, neuer Fall
pdf2md-form-xobject (Feldtext aus einem Form-XObject). Groesze: akmesh
12562556, akmesh.exe 12597248, pdf2md 2769020 Bytes.

Der Pfadcache traf wieder zu: nach dem Bau listete ./akmesh.exe pdf2md nicht
auf, eine Kopie (/tmp/acmesh-check.exe) gab "Feldtext" aus, und "strings
akmesh.exe | grep -c pdf2md" fand den Namen zehnmal - die Datei war also neu,
nur das Abbild unter dem Pfad nicht. Auch rm und Neubau halfen nicht. Wer unter
WSL von Hand prueft, kopiert die .exe vorher unter einen neuen Namen; die
Batterie macht das von sich aus.

## md2txt-l (19.11.2026, acmesh-66u, umbenannt am selben Tag)

Der Befehl heiszt seit dem 19.11.2026 md2txt-l: das l steht fuer light, er
bleibt der eigene Parser ohne Abhaengigkeit, waehrend die neuen Schreibziele auf
goldmark gehen (Entscheidung Martin, Ticket acmesh-54s.5). Das Paket heiszt
weiter internal/md2txt, weil der Name innen niemanden stoert.

Markdown nach reinem Text, mit pandoc 3.6.4 als Maszstab. Gemessen, nicht
geraten (pandoc -f markdown-smart -t plain):

    # Titel              -> Titel
    **fett**, *kursiv*   -> fett, kursiv
    `code`               -> code
    [Link](url)          -> Link          (URL entfaellt)
    <https://auto.link>  -> https://auto.link
    ![alt](bild.png)     -> [alt]
    - a / 1. eins        -> "- a" / "1.  eins" (zwei Leerzeichen nach dem Punkt)
      nested             -> zwei Leerzeichen je Ebene
    > Zitat              -> zwei Leerzeichen eingerueckt, Zeilen zusammengefuehrt
    ```code```           -> vier Leerzeichen eingerueckt
    Tabelle              -> Spalten gepolstert auf Breite+2, eine Zeile aus
                            Minuszeichen nach der ersten Zeile
    ---                  -> 72 Minuszeichen
    Absatz               -> Umbruch bei 72 Zeichen

Zwei Eigenheiten, die im Vergleich auffielen und die wir bewusst anders machen
beziehungsweise uebernommen haben:

1. pandoc ersetzt ohne -f markdown-smart " --- " im Absatz durch einen
   Gedankenstrich. Wir ersetzen nichts stillschweigend; die Gegenprobe laeuft
   deshalb gegen markdown-smart.
2. Eine Liste, die direkt auf eine Absatzzeile folgt, ist in pandoc keine Liste,
   sondern Teil des Absatzes. Ohne diese Regel wurde aus "Rules:" plus Liste bei
   uns eine Liste, und die Zeilenzahlen wichen ab; der Absatzsammler bricht
   deshalb nicht mehr bei einem Listenzeichen ab.

Gegenprobe, Byte fuer Byte gegen pandoc:

    md-beispiel.md (Ueberschriften, Listen, Zitat, Code, Tabelle, hr)  identisch
    md-b2.md (lange Absaetze, verschachtelte Listen, harter Umbruch,
              Definitionsliste, Sonderzeichen)                       identisch
    /root/AGENTS.md, akmesh/README.md, roderik/AGENTS.md             identisch
    zwei Tabellenproben (2 und 3 Spalten)                            identisch

Batterie: Linux 194 Pruefungen 0 Fehler, Windows 172 0 Fehler, neue Faelle
md2txt-l-heading, md2txt-l-inline, md2txt-l-table, md2txt-l-wrap.

Groesze: probe (base64 md2txt-l) 2650236 gegen base64 2609276, also 40960 Bytes -
der kleinste der Dokumentbefehle, weil er nur Standardbibliothek und einen
eigenen kleinen Parser braucht. akmesh 12591228, akmesh.exe 12624896.

## Was goldmark kostet (19.11.2026, acmesh-54s.1)

Gemessen, nicht geschaetzt: je ein Probe-Programm unter
/root/.hermes/cache/scratch/goldprobe, CGO_ENABLED=0, linux/amd64, Go 1.25.7,
goldmark v1.7.13 mit GFM-Erweiterung. Basis ist ein Programm, das nur base64
und fmt benutzt, 2260820 Bytes.

    Basis (base64)                                2.260.820
    + goldmark, HTML-Renderer, Textspaziergang    3.824.582   also +1.563.762
    + goldmark-pdf                               15.847.359   also +13.586.539
    + go-epub                                     7.020.683   also +4.759.863
    + eigener docx-Schreiber (zip + xml)          2.677.471   also +416.651
    alles zusammen (html + pdf + epub)           16.279.762   also +14.018.942

Einordnung:

- goldmark selbst kostet rund 1,5 MB und bringt den HTML-Renderer mit; ein
  Klartext-Ausgang ueber den AST ist ein Spaziergang von rund 60 Zeilen, kein
  Paket. Damit waere auch md2html ohne Zusatz gedeckt.
- goldmark-pdf ist der Brocken: 13,6 MB, mehr als das ganze akmesh heute
  (12,6 MB). Ursache ist nicht der Code, sondern die mitgelieferten Schriften:
  im Probe-Binary finden sich 1581 Font-/TTF-Muster und 242 Treffer auf
  DejaVu/Liberation/Noto, go-text/typesetting und go-fpdf bringen sie mit.
- go-epub kostet allein 4,8 MB, zusammen mit PDF aber nur 0,4 MB zusaetzlich,
  weil sich golang.org/x/net und anderes die beiden teilen.
- Der docx-Schreiber kostet gemessen 416 KB fuer zip und xml - im akmesh-Binary
  sind beide schon drin (docx2md liest so), also real rund null.
- Ein Binary mit allen vieren waere rund 26 MB gegen 12,6 MB heute und damit
  ueber der harten Stopplinie von 16 MB in scripts/build-bb.sh. Entweder steigt
  die Linie mit Begruendung, oder md2pdf wird ein eigenes Binary
  (profile- oder build-tag-getrennt), oder es wird auf goldmark-pdf verzichtet.
- Ohne PDF: goldmark + HTML + EPUB + eigener docx-Schreiber waere rund 12,6 + 1,5
  + 4,8 (epub, dann ohne pdf) = rund 18,9 MB - auch schon ueber der Linie.
  Nur goldmark und HTML: rund 14,2 MB, das geht noch.

## Lizenz-Gate (19.11.2026)

`./scripts/check-licences.sh` prueft die Module, die wirklich kompiliert werden
(`go list -deps`), ueber ihre Lizenzdatei im Modulcache:

    ./scripts/check-licences.sh
    check-licences: 8 modules checked, all licences usable     (exit 0)

Rotprobe in /tmp/agplprobe (eigenes Modul mit fumiama/go-docx):

    check-licences: github.com/fumiama/go-docx is on the forbidden list
    check-licences: github.com/fumiama/go-docx is AGPL, which we cannot ship
    check-licences: FAILED                                     (exit 1)

Damit ist akmesh heute frei von AGPL: weder go.mod noch go.sum nennen
fumiama/go-docx, zikani03/goldmark-docx oder unioffice, und der docx-Probebau
unter /root/.hermes/cache/scratch/goldprobe benutzt archive/zip und
encoding/xml aus der Standardbibliothek, kein fremdes docx-Paket.

## goldmark-pdf Fork (19.11.2026, acmesh-54s.2)

Der schlankste brauchbare Fork von goldmark-pdf v0.4.2, gemessen mit
CGO_ENABLED=0, -ldflags="-s -w", Go 1.26.1, gleiche Probe (leeres Programm
1.597.602 Bytes):

    goldmark, Parser ohne Wurzelpaket            2.093.218   +0,50 MB
    goldmark + GFM (+ HTML-Renderer)             2.584.738   +0,99 MB
    goldmark + GFM, wirklich rendern             2.719.906   +1,12 MB
    go-epub allein                               4.141.218   +2,54 MB
    Fork ohne chroma, Google-Schriften gestubbt  8.016.034   +6,42 MB
    Fork ohne chroma                             9.097.378   +7,50 MB
    goldmark-pdf unveraendert                   12.218.530  +10,62 MB

Gegen akmesh heute (12.591.228 Bytes roh) ergibt der magere Fork rund 19,0 MB,
also ueber dem harten Stopp von 16.000.000 (scripts/build-bb.sh:276).

Der Fork baut keine Syntaxfarben mehr, holt keine Schriften ueber HTTP und liest
stattdessen eine TrueType-Datei von der Platte (BuiltinFontPath). Geprueft an
einem Dokument mit Ueberschriften, Tabelle, Zitat, Codeblock und Fussnote:
53.008 Bytes PDF, Umlaute korrekt, Schrift eingebettet mit uni=ja.

Aufbau, Aenderungen und Empfehlung: docs/design/md2pdf-goldmark-fork.md.
Forks im Zwischenlager /root/.hermes/cache/scratch/pdfprobe (forkpdf, fork2,
fork3).

## Groeszenlinie neu gesetzt (19.11.2026, acmesh-54s.1)

Entscheidung Martin: md2pdf kommt auf Basis des schlanken goldmark-pdf-Forks,
und weil sich einzelne Features beim Bau ausschlieszen lassen, darf der Warner
hoeher liegen. In scripts/build-bb.sh steht deshalb:

    Warnlinie  25000000   (vorher 13000000)
    harter Stopp 30000000 (vorher 16000000)

Begruendung aus den Messungen: goldmark mit GFM +1,12 MB, goldmark-pdf ohne
chroma +7,50 MB (mit Google-Fonts-Anbindung; ohne beides +6,42 MB, dann muessen
eigene TTF mitgeliefert werden), go-epub +2,54 MB, eigener docx-Schreiber
+0,42 MB. Mit allen Zielen landet akmesh bei rund 23 MB, also 13 MB als Warner
waere bei jedem Bau ein Fehlalarm. Der Stopp bei 30 MB laeszt Platz, eine
Regression zu bemerken, statt sie mit der Warnlinie zu verwechseln.

Warum der Fork noetig ist: goldmark-pdf v0.4.2 zieht chroma in vier Dateien fest
herein (option.go, renderer_funcs.go samt lexers, style.go, writer.go), und der
Import von chroma/v2/lexers registriert alle Lexer; build-Tags oder ein
Linker-Schalter existieren nicht. Nur die Lexer wiegen allein 5230754 Bytes.

## md2pdf mit dem mageren goldmark-pdf-Fork (19.11.2026)

Aufruf: `md2pdf [-o FILE] [FILE...]`, ohne FILE von stdin, ohne -o nach stdout.
Renderer: goldmark-pdf v0.4.2, gepatcht (docs/design/patches/), angewandt auf den
Modulcache durch scripts/apply-goldmark-pdf-fork.sh, das build-bb.sh und
check-all.sh vor dem Kompilieren aufrufen.

Groesze:

    akmesh vorher (ohne goldmark)                 12.591.228
    akmesh mit md2pdf, Fork ohne chroma           15.077.500   also +2.486.272
    akmesh.exe                                    15.152.640

Der Zuwachs ist kleiner als die Rohmessung der Probe (7,50 MB fuer den Fork),
weil HTTP, TLS und die uebrigen Netzpakete im akmesh ohnehin schon stecken.

Ein Befund, der wichtiger ist als die Zahl: ein Bau ohne den Patch scheitert
jetzt. go mod tidy hat chroma aus dem Modulgraph genommen, weil der gepatchte
Quelltext es nicht mehr importiert; ohne Patch meldet der Compiler

    github.com/stephenafamo/goldmark-pdf@v0.4.2/option.go:10:2:
    could not import github.com/alecthomas/chroma/v2 (no metadata)

Der Fork ist damit nicht optional, sondern Bedingung des Baus - und wer den
Modulcache neu holt, merkt es sofort und nicht erst an der Groesze.

Rundlauf, der eigentliche Beleg:

    printf '# Titel\n\nEin Absatz mit Umlauten: äöüß.\n' | md2pdf -o m-out.pdf m.pdf.md
    pdf2md m-out.pdf   ->  "## Titel", "Ein Absatz mit Umlauten: äöüß."

Batterie: Linux 199 Pruefungen, neue Faelle md2pdf-is-pdf, md2pdf-has-eof,
md2pdf-roundtrip, md2pdf-umlaut, md2pdf-unknown-option.
Go-Tests: sechs in internal/pdfgen, Rotprobe gemacht (ein Leck auf stdout bei -o
wird von TestRunWritesFileAndKeepsStdoutClean gefangen).

## Label-Wert-Paare als Tabellenzeilen (19.11.2026, acmesh-gow)

Die Restschuld war: ein Formular schreibt "Ort: Pumpkin Mart" in einen Lauf, ohne
Zelluecke, und pdf2md liest es als Fliesstext. Zwei Regeln schliessen das:

1. Zeilengruppe mit zwei Zellen, deren erste auf ":" endet: dann muss nur die
   Label-Spalte ausgerichtet sein (3 pt), die Wertspalte darf wandern, weil ein
   Wert so breit ist, wie er eben ist.
2. Label und Wert in einer Zelle ("Komplexitaet: 6"): zwei oder mehr solche
   Zeilen untereinander ergeben eine Tabelle mit zwei Spalten, eine einzelne
   Zeile bleibt Prosa.

Dazu ein Fix, ohne den beides nicht greift: viele Erzeuger setzen jede Zelle als
eigenes Textobjekt auf derselben Grundlinie. Frueher begann bei jedem Textobjekt
eine neue Zeile, Label und Wert landeten untereinander. Jetzt entscheidet die
Grundlinie (Toleranz 0,3 x Schriftgroesse), nicht die Operation.

Belege:

    prüf-PDF mit sechs Paaren (scripts/make-test-pdf-labels.py)
      vorher: sechs Zeilen Fliesstext, nachher:
      | Ort: | Pumpkin Mart |
      | Datum: | 31. Oktober |   ...   (6 Zeilen + Trennzeile = 7)

    echte Dateien, vorher -> nachher (altes und neues Binary verglichen)
      EAS_AnmeldeformularTarot25_Alina.pdf      11 -> 11 Tabellenzeilen, 518 -> 518 Woerter
      EAS_AnmeldeformularTarot25_Celia.pdf       4 ->  4, 326 -> 326
      H_Anmeldung_Paar.pdf                       3 ->  3, 272 -> 272
      DecorativeGoreSeasonHandout_DE_v4.pdf      0 ->  3 (Formularzeilen im Text)
      keine Regression: Wortzahlen unveraendert

Go-Tests: TestLabelValuePairs, TestLabelValueInOneCell, TestSingleColonLineStaysProse,
TestColonProseStaysProse. Rotproben: Label-Regel aus -> rot; Zeilenumbruch wie
frueher -> rot; Paar-Erkennung aus -> rot.
Batterie: neue Faelle pdf2md-labels und pdf2md-labels-rows; Linux 201/0.

## md2docx (19.11.2026, acmesh-54s.3)

Aufruf: `md2docx [-o FILE] [FILE...]`, ohne FILE von stdin, ohne -o nach stdout.
Ein .docx ist ein ZIP aus wenigen XML-Teilen; der Schreiber liegt in
internal/docxgen, benutzt archive/zip und goldmark (schon fuer md2pdf im Binary)
und keine fremde Bibliothek.

Was geschrieben wird: [Content_Types].xml, _rels/.rels, word/document.xml,
word/styles.xml, word/numbering.xml, word/_rels/document.xml.rels.
Abgebildet: Ueberschriften als Word-Stile Heading1 bis Heading6, Absaetze, fett,
kursiv, Inline-Code, Aufzaehlung und nummerierte Liste (verschachtelt bis Ebene
9), Zitat als eingerueckter Absatz, Codeblock zeilenweise in Monospace, Tabellen
als echte Word-Tabellen mit Kopfzeile, Trennlinie als Absatz mit unterer Bordüre.
Nicht abgebildet, bewusst: Bilder (der Alternativtext wird geschrieben),
Fussnoten, Kommentare, Aenderungsverfolgung.

Die Fallen stammen aus dem notker-Projekt, das dasselbe Format byteweise
bearbeitet: ein Teil, der nicht in [Content_Types].xml und in keiner Beziehung
steht, ist fuer Word unsichtbar; ein fehlender Stil macht den Absatz still
unsichtbar-formatiert; eine Liste braucht Absatz, num und abstractNum zusammen;
eine Zelle enthaelt Absaetze, keine Laeufe.

Groesze:

    akmesh vorher (ohne md2docx)      15.077.500
    akmesh mit md2docx                15.130.748   also +53.248

Belege, drei unabhaengige Leser:

    akmesh docx2md (eigener Leser)
      "# Titel", "**fetter**", "- eins", "| Anna | Bremen |" kommen zurueck

    notker (fremdes Programm, gleiches Format)
      notker check /tmp/t.docx     -> "check clean: 6 parts identical"
      notker read                  -> p0 (heading 1) Titel, p2/p3 (List Paragraph)
      notker lists                 -> numId 2 bullet 2 use(s), numId 3 decimal 2 use(s)
      notker check /tmp/t2.docx    -> "check clean: 6 parts identical"
      notker read                  -> heading 1, List Paragraph, Quote, Code

    Word (COM, /mnt/c/temp/word-check-md2docx.ps1)
      paragraphs=11 tables=1 rows=2 firstStyle=Ueberschrift 1 sha256=aa7f0122...
      "contains=True" fuer aeoesz - Word findet die Umlaute selbst
      Ein zweiter Lauf (word-check-umlaut.ps1) prueft den Text in Word, weil die
      Konsole auf dem Rueckweg nach WSL die Umlaute zu "????" macht; das ist die
      Konsole, nicht das Dokument.

Go-Tests: neun in internal/docxgen, alle ueber den Rundlauf durch docxmd.
Rotproben: Heading-Stil auf Normal -> TestHeadings rot; numPr entfernt ->
TestBulletAndNumberedList rot.
Batterie: sechs neue Faelle (md2docx-is-zip, -heading, -bold, -list, -table,
-unknown-option); Linux 207 Pruefungen 0 Fehler.

Zwei Erkenntnisse aus dem Testbau, die im Code stehen:
- Die Kopfzeile einer GFM-Tabelle hat den Knoten-Typ "TableHeader", nicht
  "TableRow"; wer nur TableRow sammelt, verliert die erste Zeile jeder Tabelle.
- In Markdown ist ein nacktes <spitz> ein HTML-Tag, kein Text. Wer spitze
  Klammern als Text will, muss sie maskieren - sonst ist die Ausgabe richtig und
  der Test falsch.

## md2epub und epub2md (19.11.2026, acmesh-54s.4 und acmesh-70y)

Beide Befehle ohne Fremdmodul: md2epub rendert mit goldmark nach HTML, schneidet
an den Ueberschriften der Ebene 1 in Kapitel und schreibt die Teile mit
archive/zip; epub2md liest die Teile und gibt die Kapitel durch htmlmd.

Aufbau eines Buches, das der Schreiber erzeugt:

    mimetype                     "application/epub+zip", ERSTER Eintrag, unkomprimiert
    META-INF/container.xml       verweist auf das Paketdokument
    OEBPS/package.opf            dc:title, dc:language, dc:identifier, manifest, spine
    OEBPS/nav.xhtml              Inhaltsverzeichnis, properties="nav"
    OEBPS/chapter1.xhtml ...     ein Kapitel je Ebene-1-Ueberschrift, sonst eins

Was den Unterschied zwischen einem Zip und einem EPUB macht, steht im Code:
mimetype zuerst und mit Methode Store; jedes Kapitel in der spine (die spine ist
die Lesereihenfolge, Dateinamen sind es nicht); nav ist deklariert und kein
Kapitel. Der Zeitstempel im Paketdokument ist fest (2026-01-01), damit zwei Bauten
desselben Buches byte-gleich bleiben.

Groesze:

    akmesh vorher (ohne epub)    15.130.748
    akmesh mit md2epub+epub2md   15.220.860      also +90.112

Belege:

    eigener Rundlauf  Markdown -> EPUB -> Markdown
      "# Erstes", "| A | B |", Liste und Ueberschriften kommen zurueck

    Zip- und XML-Pruefung (python zipfile + ElementTree)
      erster Eintrag mimetype, Methode 0 (Store), Inhalt "application/epub+zip"
      alle XML-Teile wohlgeformt, spine mit 2 Eintraegen, dc:title vorhanden

    pandoc 3.6.4 als FREMDER Leser (wie notker bei docx)
      pandoc -f epub -t markdown b.epub
      -> "# Eins", "Ein Absatz mit **fett**.", "- punkt", Tabelle als echte
         Tabelle mit Kopfzeile, "# Zwei" - das Buch ist fuer ein fremdes
         Programm lesbar und die Struktur ist erhalten

Nicht geprueft: epubcheck. Java fehlt auf diesem Rechner; Aussagen ueber die
volle EPUB-3-Konformitaet sind damit nicht belegt, nur Struktur, Wohlgeformtheit
und zwei unabhaengige Leser.

Go-Tests: sieben in internal/epubgen, neun in internal/epubmd. Rotproben:
mimetype komprimiert -> rot; Kapitel nicht getrennt -> rot; Kapitel nach
Dateinamen sortiert -> rot; nav nicht uebersprungen -> rot (erst nachdem die
Fixture nav wirklich in die spine stellte, denn vorher konnte der Test nicht
scheitern).

Zwei Fehler, die der Rundlauf aufdeckte:
- Der Leser gab anfangs den Kopf des Kapitels mit aus: XML-Deklaration, Titel und
  saemtliche CSS-Regeln landeten im Buch. Jetzt wird nur der Inhalt zwischen
  <body> und </body> gelesen; der Test prueft seither auf "<?xml", "DOCTYPE" und
  "font-family" im Text.
- goldmark schreibt jede Tabellenzelle in eine eigene Quellzeile; der HTML-Leser
  machte daraus eine Zelle je Zeile mit haengendem " | ". Im Tabellenbereich wird
  der Whitespace zwischen den Tags jetzt entfernt - vor der Uebergabe an htmlmd,
  damit sich das Verhalten von html2md fuer Seiten nicht aendert.

Batterie: sieben neue Faelle (md2epub-is-zip, -mimetype, -mimetype-first,
-roundtrip, epub2md-table, -chapter-count, -refuses-zip); Linux 214 Pruefungen
0 Fehler.

## Umbenennung acmesh -> akmesh (19.11.2026, akmesh-qfp)

Gesprochen wird der Name Ak Mesh. Die Anspielung, die jemand hoeren kann, bleibt
stehen; das Projekt erklaert sie nicht.

Umfang der Umbenennung, gemessen am Baum:

    850 Treffer in 175 Textdateien, 168 davon im ersten Durchgang geaendert
    Modulpfad      module akmesh, damit alle Importe akmesh/internal/...
    Binaernamen    akmesh, akmesh.exe, akmesh-fs, akmesh-ext, akmesh-fs-tinygo
    Umgebungsvar.  AKMESH_POLICY (vorher ACMESH_POLICY)
    Skript         scripts/test-acmesh.sh -> scripts/test-akmesh.sh
    Dokument       docs/design/acmesh.md -> docs/design/akmesh.md
    Verzeichnis    /root/acmesh -> /root/akmesh
    Ticket-Prefix  akmesh (bd config set prefix)

Nicht umbenannt: die bestehenden Ticket-IDs. Sie sind Historie; wer eine
Fundstelle in einem Dokument liest, muss denselben Ticket wiederfinden. Neue
Tickets heissen akmesh-xxx, alte bleiben acmesh-xxx - .beads/issues.jsonl ist von
der Textersetzung ausgenommen.

Zwei Stellen brauchten mehr als Suchen und Ersetzen:

- scripts/build-bb.sh benennt in u-root den Verteilertext "busybox" um. Ein
  bereits gepatchter Checkout traegt den alten Programmnamen, und die Pruefung
  brach deshalb beim zweiten Bau ab ("u-root no longer says ..."). Die Funktion
  akzeptiert jetzt Zielname und mehrere moegliche alte Wortlaute.
- internal/forked/manifest.json haelt sha256-Summen der u-root-Quelldateien, die
  scripts/patch-uroot.sh mit Kommentaren versieht. Der Kommentar enthaelt den
  Programmnamen, also aendert sich die Summe von cmds/core/chmod/chmod.go
  zwangslaeufig. Eine einzige Zeile wurde neu berechnet; alle anderen Summen
  blieben gleich.

Belege nach der Umbenennung:

    build-bb.sh linux    akmesh 15.220.860 Bytes (unveraendert gegen vorher)
    build-bb.sh windows  akmesh.exe 15.301.120 Bytes (unveraendert)
    Batterie Linux       214 Pruefungen, 0 Fehler
    Batterie Windows     192 Pruefungen, 0 Fehler
    Groesse unveraendert, weil nur Namen wandern, kein Code dazukommt

Fund beim Umbau, nicht von ihm verursacht: tests von internal/tools waren rot
(siehe Ticket zum Registry-Test). Nachgewiesen mit einem git worktree auf
5951d37: derselbe Fehlschlag vor der Umbenennung. Mein frueherer Nachweis
zaehlte nur "ok"-Zeilen und verschluckte die FAIL-Zeile - Zaehlen ist kein
Nachweis, wenn nur eine Sorte Treffer gezaehlt wird.

## 2026-11-19 Mutationsprobe mit gremlins

Werkzeug: github.com/go-gremlins/gremlins, mit Go 1.27 gebaut.
Falle: ohne `--timeout-coefficient 50` meldet gremlins jeden Mutanten als
TIMED OUT, obwohl `go test ./internal/sum` in 6 ms durchläuft. Der Koeffizient
wird aus dem Erstlauf abgeleitet und ist bei sehr schnellen Suiten zu klein.
Jeder Lauf hier also:

    gremlins unleash --workers 2 --timeout-coefficient 50 ./internal/<paket>

Ergebnisse vor der Arbeit (getötet / überlebt, Wirkungsgrad):

    shuf        61 / 0    100,00 %
    sort       440 / 0    100,00 %   (114 nicht abgedeckt)
    basename    11 / 1     91,67 %
    shared      10 / 1     90,91 %
    wc          22 / 4     84,62 %
    diffpatch   93 / 19    83,04 %
    tac          9 / 2     81,82 %
    grep        65 / 20    76,47 %
    head        37 / 14    72,55 %
    nl          15 / 6     71,43 %
    dirname      5 / 2     71,43 %
    cut         12 / 5     70,59 %
    sum         27 / 13    67,50 %
    tr          34 / 21    61,82 %
    stat         0 / 0      0,00 %   (113 nicht abgedeckt, Tests lagen in internal/tools)
    truncate     0 / 0      0,00 %   (31 nicht abgedeckt)
    uname        0 / 0      0,00 %   (7 nicht abgedeckt)
    forked/xargs  Abbruch: TestParallelRunsEverything rot (Data Race im Testhelfer)

Nach der Arbeit:

    sum         34 / 8     80,95 %
    stat        29 / 31    48,33 %
    truncate    17 / 8     68,00 %
    uname        4 / 1     80,00 %   (vorher 0 / 5)

Beobachtung zum Werkzeug: gremlins erzeugt nicht jede Falschung. Das von Hand
gedrehte Vorzeichen in humanCompare (sort -h) erzeugt es nicht, deshalb meldet
sort 100 Prozent, obwohl dieser Zweig ungeprueft war.

Batterie unmittelbar nach einem parallelen gremlins-Lauf (check-all zusammen mit
zwei gremlins-Workern): Windows-Batterie 193 Pruefungen, 7 Fehler, alle mit
"WSL ... UtilAcceptVsock:281: accept4 failed 110"; dieselbe Batterie allein
gestartet: 193 Pruefungen, 0 Fehler. Heisst: check-all nicht parallel zu
weiteren Go-Laeufen starten, und ein Fehlschlag dort erst allein nachpruefen,
bevor er als Regression gilt.

    Batterie Linux      215 Pruefungen, 0 Fehler (vorher 214, +1 sort-human)
    Batterie Windows    193 Pruefungen, 0 Fehler (vorher 192, +1 sort-human)

## 2026-11-19 TLS- und HTTP/2-Fingerabdruck unseres Clients

Gemessen, nicht behauptet:

    ./akmesh curl -s --max-time 20 https://tls.peet.ws/api/all

Antwort des Reflektors (Go 1.27, net/http):

    ja3_hash    03117a8ed39ef02427ebbc39f121275c
    ja4         t13d1312h2_f57a46bbacb6_f50d94e863eb
    akamai h2   2:0;4:4194304;5:1048576;6:10485760|1073741824|0|a,m,p,s
    SETTINGS    ENABLE_PUSH=0, INITIAL_WINDOW_SIZE=4194304,
                MAX_FRAME_SIZE=1048576, MAX_HEADER_LIST_SIZE=10485760
    ALPN        h2
    User-Agent  Go-http-client/2.0

Chrome auf dem Desktop sendet (Werte aus den Profiltabellen der
Impersonations-Bibliotheken):

    ja4 core    8daaf6152771 (Chrome/Edge)
    akamai h2   1:65536;2:0;4:6291456;6:262144|15663105|0|m,a,s,p

Unterschied in drei Punkten: die Cipher-Liste, die SETTINGS-Werte samt
Reihenfolge und die Reihenfolge der Pseudo-Header (bei uns a,m,p,s, bei Chrome
m,a,s,p). Dazu der User-Agent, der Go selbst nennt.

Vergleichswerkzeug: curl-impersonate (MIT) patcht curl gegen BoringSSL
(Chrome) oder NSS (Firefox) und aendert die TLS-Erweiterungen und die
HTTP/2-SETTINGS; es ist C mit eigener Bibliothek, also fuer ein Go-Binary nur
als Vorbild brauchbar, nicht als Abhaengigkeit.

## 2026-11-19 uTLS gemessen: Groesse, Fingerabdruck, Integration

Probe: zwei kleine Programme in /root/.hermes/cache/scratch, gebaut mit
CGO_ENABLED=0, -trimpath und -ldflags "-s -w".

    plain (net/http, crypto/tls)            5.623.992 Bytes
    + uTLS v1.8.2, ohne x/net/http2         7.028.920 Bytes   (+1.404.928)
    + uTLS und x/net/http2                  7.749.794 Bytes   (+2.125.802)

Was der Reflektor sieht (tls.peet.ws):

    crypto/tls heute   ja4 t13d1312h2_f57a46bbacb6_ab7e3b40a677
                       akamai 2:0;4:4194304;5:16384;6:10485760|1073741824|0|a,m,p,s
    uTLS Chrome        ja4 t13d1516h2_8daaf6152771_d8a2da3f94cd   (veroeffentlichter Chrome-Kern)
    uTLS Firefox       ja4 t13d1715h2_5b57614c22b0_5c2c66f702b0   (veroeffentlichter Firefox-Kern)
    uTLS Go            ja4 t13d1311h2_f57a46bbacb6_e7c285222651   (nicht identisch mit nativem Go)

Integrationsfalle, gemessen: mit http.Transport und nur DialTLSContext plus
ForceAttemptHTTP2 stimmt der ClientHello (JA4 passt), die Anfrage geht aber als
HTTP/1.1 raus - ALPN sagt h2, gesprochen wird es nicht. Erst mit einem
ausdruecklichen http2.Transport aus x/net/http2 kommt h2 zustande. Der
HTTP/2-Fingerabdruck bleibt dabei Go'scher Standard:

    uTLS Chrome + x/net/http2   http_version h2
                                akamai 2:0;4:4194304;5:16384;6:10485760|1073741824|0|a,m,p,s

Chrome sendet 1:65536;2:0;4:6291456;6:262144|15663105|0|m,a,s,p. Die
Pseudo-Header-Reihenfolge unseres Clients ist a,m,p,s (aus den gesendeten
HEADERS-Frames von peet.ws), Chrome sendet m,a,s,p.

Paketname: uTLS heisst als Paket "tls", also braucht der Import einen Alias,
sonst kollidiert er mit crypto/tls.

Reife (GitHub-API, mit akmesh curl gelesen, 19.11.2026):
- 2.649 Sterne, 410 Forks, 70 offene Issues, nicht archiviert, Lizenz BSD-3-Clause.
- Angelegt 2017, letzter Push 18.11.2026.
- Letztes Release v1.8.2 vom 13.01.2026 (Sicherheitsupdate); auf master liegt
  seither ein Fix ("keep a private key for every classical key share"), der
  noch nicht als Release erschienen ist.

## 2026-11-19 amazon.de: welcher Client wird abgewiesen

Gleiche Anfrage, vier Clients, vier Runden, URL
https://www.amazon.de/s?k=kaffeemaschine, Status aus der Antwort gelesen.

    Runde            1     2     3     4
    curl 8 Vorgabe   503   503   503   503
    curl 8 Chrome-UA 503   503   503   503
    akmesh Vorgabe   503   503   503   503
    akmesh Chrome-UA 200   200   200   200
    uTLS Chrome+GoUA 503   503   503   503
    uTLS Chrome+ChUA 200   200   -     -

Die Erwartung war umgekehrt: nicht unser Client wird abgewiesen, sondern das
echte curl. Die 503 kommt von CloudFront mit 2292 Bytes, unsere eigene 503 hat
2904 Bytes, also antworten zwei verschiedene Regeln.

Isolation in zwei weiteren Runden, jede Zeile zweimal gleich:

    akmesh  Go-UA                    503   2904 B
    akmesh  Chrome-UA                200   1,87 MB
    akmesh  Chrome-UA + Accept */*   200   1,85 MB
    akmesh  curl-UA                  200   586 KB
    akmesh  kein UA + Accept */*     200   913 KB
    curl8   Chrome-UA, Accept weg    200   1,86 MB
    curl8   Go-UA, Accept weg        200   923 KB

Damit ist der entscheidende Hebel der User-Agent: die Zeichenkette
"Go-http-client" wird abgewiesen, jede andere nicht. Der Accept-Kopf
entscheidet beim echten curl mit: mit dem Vorgabe-Accept ist es 503, ohne
ist es 200.

Und der Befund, der die Reihenfolge der Stufen bestimmt: uTLS mit exaktem
Chrome-JA4 und Go-UA bekommt 503, mit Chrome-UA 200 - also genau wie der
gewoehnliche Go-Client. Die TLS-Ebene allein aendert bei Amazon nichts. Der
Inhalt haengt dagegen am UA: mit curl-UA 586 KB, mit Chrome-UA 1,87 MB.

Nachtrag 14:07 Uhr: die 503er dieses Abschnitts sind nicht reproduzierbar und
waren eine CloudFront-Fehlerantwort, siehe Korrektur im Abschnitt "Stufe 1".

## 2026-11-19 Stufe 1: eigener User-Agent statt Go

Vorher (tls.peet.ws): user_agent "Go-http-client/2.0", dazu nur
accept-encoding gzip, kein Accept.

Echtes curl 8.23 im Container sendet: ':method, :scheme, :authority, :path',
dann "user-agent: curl/8.23.0" und "accept: */*" - also genau zwei Kopfzeilen.

Nachher:

    ./akmesh curl -s https://tls.peet.ws/api/all
    user_agent  akmesh/0.1 (curl compatible)
    accept      */*
    ja4         t13d1312h2_f57a46bbacb6_f50d94e863eb   (unveraendert, wie erwartet)

Wirkung, am selben Tag gemessen an amazon.de (Produktsuche Kaffeemaschine):

    akmesh Vorgabe vorher   503 in vier von vier Runden
    akmesh Vorgabe nachher  200 mit echter Seite, 908 und 916 KB in zwei Runden

KORREKTUR, 14:07 Uhr: dieser Zusammenhang haelt nicht. Um 14:07 bekommt
derselbe Client mit -A 'Go-http-client/2.0' ebenfalls 200, mit und ohne
Accept-Kopf, zweimal hintereinander. Die 503er von 13:29 waren auch keine
Bot-Sperre: beide Antworten, die von curl und die von akmesh, tragen dieselbe
ETag "6ae98b03-8f4", dieselbe content-length 2292 und "X-Cache: Error from
cloudfront" - es war eine CloudFront-Fehlerantwort, kein Regelwerk gegen
unseren Client. Der Unterschied 2904 gegen 2292 Bytes ist nur unser -i-Praefix
"< " je Kopfzeile.

Was bleibt, ist etwas anderes: der User-Agent waehlt die Seitenvariante.
Gemessen, je zwei Runden, alles 200:

    curl/8.23.0                      595 KB   "Suchergebnis Auf Amazon.de Fuer: ..."
    akmesh/0.1 (curl compatible)     918 KB   "Amazon.de : kaffeemaschine"
    Go-http-client/2.0               903-1020 KB
    golang                           1,5-1,7 MB

Der eigene Agent bleibt trotzdem richtig, weil Go sonst den Werkzeugnamen
mitschickt und curl seine Kennung auch setzt - aber als Zugangsmittel ist er
nicht belegt.

Bekannte Grenze, im Ticket acmesh-ijz festgehalten: net/http schreibt Kopfzeilen
alphabetisch sortiert, curl in der Reihenfolge, in der sie gesetzt wurden. Die
Statuszeile von -i ist jetzt zeichengleich ("HTTP/2 200 " mit Leerzeichen), die
Kopfzeilenreihenfolge nicht.

Groesse: 15.233.148 Bytes nach -w, -i und User-Agent (vorher 15.220.860).
Batterie: 221 Pruefungen Linux, 0 Fehler.

Windows nach -w, -i und User-Agent (19.11.2026): 199 Pruefungen, 0 Fehler,
akmesh.exe 15.308.288 Bytes. Linux 221/0 im selben Stand, akmesh 15.233.148 Bytes.

## 2026-11-19 Stufe 2: --impersonate mit uTLS

Schalter: --impersonate chrome, edge (auch chromium), firefox, safari, go.
Kein "curl": uTLS baut keine OpenSSL- oder NSS-Handshakes nach, und ein
Schalter, der luegt, waere schlimmer als einer, der fehlt.

Gemessen an tls.peet.ws, mit akmesh nach dem Einbau:

    ohne Flag            ja4 t13d1312h2_f57a46bbacb6_f50d94e863eb   HTTP/2
    --impersonate chrome   ja4 t13d1515h1_8daaf6152771_0a20fe35d3a5   HTTP/1.1
    --impersonate firefox  ja4 t13d1715h1_5b57614c22b0_5c2c66f702b0   HTTP/1.1
    --impersonate safari   ja4 t13d2014h1_a09f3c656075_14788d8d241b   HTTP/1.1

Der Cipher- und Erweiterungsteil ist der veroeffentlichte des jeweiligen
Browsers (Chrome 8daaf6152771, Firefox 5b57614c22b0, Safari a09f3c656075).
Der ALPN-Teil steht auf h1, weil diese Verbindung HTTP/1.1 spricht.

Ohne die Anpassung war es inkonsistent: die erste Fassung meldete
t13d1516h2_8daaf6152771_... also h2 im ALPN, waehrend die Anfrage als
HTTP/1.1 lief - genau die Ungereimtheit, nach der ein Fingerabdruckdienst
sucht. Deshalb wird der Preset jetzt nachgebaut: ALPN auf http/1.1 gekuerzt
und die verschluesselte ALPS-Erweiterung entfernt.

Bewusste Grenzen, im Code und im Ticket:
- Nur HTTP/1.1 unter dem Schalter. Go's HTTP/2-Stack laesst sich nicht an eine
  fremde TLS-Verbindung haengen; der HTTP/2-Abdruck bleibt ausserhalb.
- Mit --proxy zusammen verweigert der Schalter mit Exit 2, weil der
  ClientHello sonst durch einen CONNECT-Tunnel muesste.

Groesse: 16.507.004 Bytes gegen 15.233.148 vorher, also +1.273.856 (1,27 MB).
Windows: akmesh.exe 16.611.840 Bytes (vorher 15.308.288).

Batterie: 222 Pruefungen Linux, 0 Fehler; 200 Pruefungen Windows, 0 Fehler.
Der erste Windows-Lauf meldete einen Fehler (httpd-detach-serves) und der
zweite vier 404er auf /index.html: ein Restprozess aus dem abgebrochenen Lauf
hielt den Port. Nach dem Aufraeumen 200/0. Als acmesh-bvy aufgenommen.

Tests: Profiltabelle mit exakter Zuordnung (eine falsche Zuordnung wurde in
der Rotprobe erkannt), unbekanntes Profil Exit ungleich 0, echter
TLS-Handshake gegen httptest mit -k, und die Proxy-Verweigerung. Die erste
Fassung der Profilpruefung war zu schwach: sie pruefte nur, dass ein Name
akzeptiert wird, nicht welches Profil dahinter steht.

## 2026-11-19 echte Produktsuche bei amazon.de: wer bekommt Treffer

Gezählt wurde der Marker, den Amazon an jeden Treffer haengt
(data-component-type="s-search-result"), nicht die Seitenlaenge.
URL: https://www.amazon.de/s?k=kaffeemaschine, 14:13 bis 14:16 Uhr.

    Client                                     Status  Treffer  Preise  Bytes
    echtes curl 8, Vorgabe                     503     0        0       2292
    echtes curl 8, Chrome-Kopfzeilen           200     22       35      1,86 MB
    akmesh, Vorgabe                            200     16       16      913 KB
    akmesh, Chrome-UA                          200     22       35      1,80 MB
    uTLS Chrome + Chrome-UA                    200     22       35      1,86 MB

Die 503 ist keine Stoerung im Betrieb: der Rumpf ist Amazons eigene Seite
"Tut uns Leid!" (ETag "6ae98b03-8f4", x-cache "Error from cloudfront"). Sie
wird aber nicht zufaellig verteilt - curl bekommt sie fast immer, unser Client
fast nie.

Einzelkopfzeilen reichen nicht, um den Unterschied zu erklaeren. Sieben
curl-Laeufe, je eine Kopfzeile variiert:

    Vorgabe                              503   0 Treffer
    nur Accept: text/html                503   0 Treffer
    nur Accept-Language                  200   0 Treffer (leere Seite)
    Chrome-UA allein                     503   0 Treffer
    Chrome-UA + Accept text/html         503   0 Treffer
    Chrome-UA + Accept */*               503   0 Treffer
    Vorgabe-UA + Accept text/html        503   0 Treffer

Erst das Buendel aus Browser-UA, text/html, Accept-Language, Sec-Fetch-* und
Upgrade-Insecure-Requests brachte curl die volle Liste. Ein einzelner
Ausloeser laesst sich damit nicht benennen; das ist die Grenze dieser Messung.

Fuer die Praxis zaehlt: akmesh bekommt mit seiner Vorgabe eine echte
Trefferliste (16 Treffer) und mit einer Browser-Kennung die volle Liste
(22 Treffer, identisch zu curl mit Browser-Kopfzeilen und zu uTLS).

## 2026-11-19 Zertifikate mit der Standardbibliothek: Machbarkeit belegt

Probe in /root/.hermes/cache/scratch/certprobe, nur stdlib (crypto/x509,
crypto/ecdsa, crypto/ed25519, crypto/tls, encoding/pem), CGO aus, -s -w:

    Groesze der Probe allein   4.583.608 Bytes  (crypto/tls ist komplett drin)

Vier Schritte, alle ausgefuehrt:

1. mkcert-Ersatz: selbstsignierte CA plus Blatt, ECDSA P-256, dazu ein
   ed25519-Zertifikat. Ausgabe ca-cert.pem, ca-key.pem, leaf-cert.pem,
   leaf-key.pem, ed-cert.pem.
2. Auslesen: Subject CN=localhost, Issuer CN=akmesh test CA,O=akmesh,
   Seriennummer 2, ECDSA-SHA256, SANs [localhost akmesh.test], IP 127.0.0.1.
3. Pruefen: x509.Verify gegen die eigene CA mit DNSName localhost - "verifiziert".
4. Echtes Serverzertifikat: tls.Dial zu www.amazon.de:443, Kette drei Glieder,
   Blatt CN=www.amazon.de, Issuer CN=GeoTrust TLS RSA CA G1, OU=www.digicert.com,
   O=DigiCert Inc, C=US, gueltig bis 2027-04-07, acht DNS-Namen; Zwischen-
   zertifikat ausgestellt von DigiCert Global Root G2.

Kosten im akmesh: crypto/tls ist durch curl und wget schon verlinkt, und
crypto/x509 haengt zwingend daran (Zertifikatspruefung). Der Zuwachs durch
einen dieser Befehle ist damit nur der eigene Code, nicht die Krypto.

Grenzen: PEM ja, PKCS#12 und JKS nein; kein OCSP, keine CRL, keine
Certificate Transparency; kein HSM.

Tickets: acmesh-vcl (certinfo), acmesh-pav (mkcert), acmesh-0kh (verify).

## html2md: Einrueckung und gemeinsame Datei (19.11.2026)

Beim Umsetzen von 867 HTML-Seiten (traumwind.de, Kopie unter
/root/.hermes/cache/scratch/corpus) hatte die Ausgabe von html2md auf 137
Seiten mindestens eine Zeile, die mit Tabulator oder vier Leerzeichen beginnt -
in Markdown ein Codeblock (CommonMark 4.4), der Inhalt landet woertlich in
<pre><code>.

Nach dem Entfernen der Einrueckung: noch 6 Seiten mit eingerueckten Zeilen, und
zwar gewollt - drei davon in einem Codeblock (pre-Inhalt behaelt seine
Einrueckung), drei sind verschachtelte Listen, deren Einrueckung die
Listenstruktur ist. Fehlerfaelle: 0.

    python3 - <<'EOF'
    import glob, subprocess, re
    for p in glob.glob("corpus/**/*.html", recursive=True):
        out = subprocess.run(["./akmesh","html2md",p], capture_output=True).stdout
        if re.search(rb"(?m)^(\t|    )\S", out): print(p)
    EOF

Die Datei ist seither identisch mit internal/htmlmd/htmlmd.go in rekr; beide
Projekte halten sie gleich (diff leer).

Tickets: acmesh-4uw.

## 2026-11-19 usage und --help: Bestandsaufnahme

Werkzeug: scripts/help-audit.sh BIN. Es prueft jeden Befehl aus OURS_ALL
(build-bb.sh) und scripts/cmds.txt mit --help und -h, ohne stdin, mit 5 s
Zeitlimit, und notiert Exit-Code, Groesze und erste Zeile.

    Befehle geprueft        98
    mit usage-Text          57
    ohne usage-Text         41
    Exit 0 bei --help       55

Gut: curl, wget, jq, ps, policy, sh, ssh, scp, xargs, chmod, file, shuf,
sort, kill, killall, httpd, tracedeps, gosh und die md2*-Konverter.

Schlechte Faelle, weil sie die Anfrage falsch deuten statt sie abzulehnen:

    hostname --help   "hostname: setting the name is not supported"
    sync --help       "sync: open --help: no such file or directory"
    touch -h          "touch: missing file operand"
    base64 --help     "base64: unknown option \"--\""
    wc --help         "wc: unknown option \"--\""

Nebenbefund: du -h ist human-readable (richtig so), lief aber ueber den ganzen
Baum und wurde vom Zeitlimit abgebrochen; sort -h und df -h, free -h ebenso
richtig belegt. -h ist bei diesen Befehlen also kein Hilfeschalter und darf es
auch nicht werden.

Als acmesh-py8 aufgenommen.

## 2026-11-19 Gegenprobe: haben die Originale -h und --help?

In einem Debian-Container (13.7, 91 Pakete: coreutils, findutils, diffutils,
procps, gawk, patch, tar, bsdextrautils, hostname) fuer jeden der 34
auffaelligen Befehle beide Schalter aufgerufen, ohne stdin.

Ergebnis --help: ALLE 34 antworten mit einem usage-Text und Exit 0
(hostname mit Exit 255, free und hexdump mit einer Leerzeile davor).

Ergebnis -h: Hilfetext nur bei
    awk       -h -> Usage (gawk)
    hostname  -h -> Usage (Exit 255)
Anders belegt, also kein Hilfeschalter:
    df, du, free, sort   -h = human readable
    grep                 -h = no-filename
    tar                  -h = dereference (Exit 2 ohne Aktion)
    sed, tar             -h teils mit usage im Fehlertext, aber Exit ungleich 0
    alle coreutils sonst -h = "invalid option -- 'h'" (cp, head, cut, base64,
                         dirname, nl, pwd, sha*sum, split, stat, sync, tac,
                         timeout, truncate, touch, basename, env)

Folge fuer acmesh: die Regel aus der ersten Fassung war falsch. Richtig ist
- --help ueberall mit usage-Text und Exit 0 - die Originale koennen das alle,
- -h nirgends neu belegen, ausser bei awk und hostname, wo es das Original
  selbst so macht.

Damit ist die Liste der Ausnahmen kleiner als gedacht, und -h bei df, du, free
und sort bleibt human readable, wie es das Original will.

## 2026-11-19 Hilfe-Texte: vorher und nachher (akmesh-vr1, akmesh-py8, akmesh-4qw)

Gemessen mit `./scripts/help-audit.sh`, 98 Befehle, je `--help` und `-h`, stdin zu,
Zeitlimit 5 s. Gezählt wird: usage-Text in der ersten Zeile und Exit-Code.

Vorher (Binary vom 19.11.2026, 14:23):

    50 Befehle: usage-Text, Exit 0
     7 Befehle: usage-Text, Exit ungleich 0
    41 Befehle: gar kein usage-Text

Nachher (Binary vom 19.11.2026, 16:06):

    89 Befehle: usage-Text, Exit 0
     6 Befehle: usage-Text, Exit ungleich 0
     3 Befehle: gar kein usage-Text

Die sechs mit anderem Exit sind ls (2), mv (1), rm (1), mkdir (1), gzip (1) - alle
aus u-root - und false, das wie GNU seinen Hilfetext mit 1 beendet. Ohne usage
bleiben uptime, printenv und man, ebenfalls u-root.

Umsetzung: eine Tabelle in `internal/usage` mit 41 kurzen Texten aus den echten
Parsern und ein gemeinsamer Einstieg (`usage.Run`, `usage.RunIO`, je eine Variante
für Pakete mit mehreren Befehlen), den jeder `cmd/<name>/main.go` benutzt. Vorher
hing die Hilfe an der Befehlstabelle in `internal/tools`; die erreicht das Binary
aber nicht, weil jeder Einstieg sein eigenes Paket aufruft (akmesh-mq1).

`scripts/help-audit.sh --check` ist das Gate: es schlägt fehl, sobald ein Befehl
ohne Hilfe dazukommt. Die acht u-root-Befehle stehen als benannte Liste darin, damit
die Lücke sichtbar bleibt statt in einer großen Zahl zu verschwinden. `check-all.sh`
ruft das Gate nach der Linux-Batterie. Rotprobe: ein Ersatz-Binary, das für wc nur
"wc: unknown option" ausgibt, lässt das Gate mit Exit 1 und der Zeile
"wc(keine usage) wc(exit=1)" abbrechen.

## 2026-11-19 Gegenprobe der Originale, enger gefasst

Im Debian-Container (rust:1-slim-bookworm, coreutils 9.1, mawk, net-tools hostname),
ohne stdin:

    base64 --help    -> Usage, Exit 0
    wc --help        -> Usage, Exit 0
    sync --help      -> Usage, Exit 0
    touch -h         -> "touch: missing file operand", Exit 1
    hostname --help  -> Usage, Exit 255
    hostname -h      -> Usage, Exit 255
    awk -h (mawk)    -> "awk: not an option: -h", Exit 2
    true --help      -> Usage, Exit 0
    false --help     -> Usage, Exit 1
    /usr/bin/echo --help       -> Usage, Exit 0
    /usr/bin/echo --help foo   -> "--help foo", Exit 0
    sha256sum --bogus -> "sha256sum: unrecognized option '--bogus'",
                         "Try 'sha256sum --help' for more information.", Exit 1
    wc --bogus        -> dieselben zwei Zeilen, Exit 1

Damit ist die Notiz "alle Originale enden mit 0" im Abschnitt darüber falsch:
hostname endet mit 255, false mit 1. akmesh bleibt bei 0, außer bei false, das wie
GNU 1 liefert (acmesh-py8 sagt für alles andere Exit 0 zu; die Abweichung zu
hostname ist damit bewusst und steht hier).

`-h` bleibt bei allem außer hostname, was der eigene Parser damit tut: mawk kennt
`-h` nicht als Hilfe, die frühere Messung galt für gawk. touch -h ist bei GNU und
bei uns dieselbe Meldung.

`echo` folgt GNU: `--help` als einziges Argument druckt die Hilfe, mit einem
weiteren Wort wird "--help" ausgegeben (acmesh-0bq, entschieden nach der Regel in
AGENTS.md, dem Original zu folgen).

## 2026-11-19 Größe und Prüfungen der Hilfe-Arbeit

    akmesh    vorher 16.507.004 Bytes, nachher 16.535.676 Bytes  (+28.672)
    akmesh.exe vorher 16.611.840 Bytes, nachher 16.636.928 Bytes (+25.088)
    makebb    linux 2026-11-19 16:06, windows 2026-11-19 16:09
    Batterie  ./scripts/test-akmesh.sh ./akmesh     -> 244 Prüfungen, 0 Fehler
    Batterie  ./scripts/test-akmesh.sh ./akmesh.exe -> 222 Prüfungen, 0 Fehler
              (vorher 222 auf Linux gemessen; die 22 neuen Prüfungen ergeben auf
              Windows 222, also 200 vorher - gerechnet, nicht gemessen, weil das
              alte Binary überschrieben ist)
    Gate      ./scripts/help-audit.sh --check ./akmesh      -> Exit 0
    Gate      ./scripts/help-audit.sh --check ./akmesh.exe  -> Exit 0
              (Windows erlaubt zusätzlich tracedeps: der Befehl verweigert dort
              die Arbeit selbst mit "tracing is built for linux/amd64 only")

Rotproben: `internal/tools/help_test.go` meldet 42 Fehlschläge, sobald der
gemeinsame Einstieg `--help` nicht mehr beantwortet; die Meldung bei unbekannter
Langoption fällt ohne die Reparatur auf `unknown option "--"` zurück (beide
Proben gefahren, Ausgabe gesehen).

## 2026-11-19 find: Batterie-Prüfungen in Go-Tests (acmesh-qz2)

Vorher: sechs Testfunktionen in internal/forked/find, Abdeckung 70,5 Prozent, fünf
Batterie-Prüfungen (find-optional-path, find-dot-prefix, find-maxdepth, find-exec,
find-missing). Nachher: 15 Testfunktionen, Abdeckung 84,8 Prozent, vier der fünf
Prüfungen entfernt.

    GOTOOLCHAIN=auto go test ./internal/forked/find/ -cover
    ok  akmesh/internal/forked/find  0.105s  coverage: 84.8% of statements

Neu geprüft, jede mit Blick auf GNU: -name mit Glob, -path, -regex, -mode, -print0,
-type d, Symlink gemeldet aber nicht verfolgt, Fehler beim Durchlaufen (Startpfad
unter einer Datei) mit Exit 1, und zehn Parser-Fehler mit Exit 2 und Usage-Zeile.

Fund beim Schreiben von TestPathMatchesTheWholePath: `find . -path './sub/*'` fand
nichts, GNU fand ./sub/x.txt. Ursache: die Matcher bekamen den Pfad ohne den "./"-
Präfix, den erst die Ausgabe hinzufügt. Repariert in find_find.go (die Matcher sehen
den Pfad wie er gedruckt wird); Rotprobe: ohne die Zeile fällt der Test.

Mutationsprobe von Hand, weil gremlins unter der aktuellen Last (load 25 bis 28)
nach 25 Minuten noch keinen Mutanten gemeldet hatte und abgebrochen wurde:

    depth >= f.maxDepth -> depth >           TestMaxDepthReportsTheBoundaryDirectory rot
    depth < f.minDepth  -> depth <=          TestMindepth rot
    "d": os.ModeDir     -> "d": 0            erst ÜBERLEBT, nach dem Anziehen rot
    "./"+name -> name                        TestStartPathIsOptional rot

Der überlebende Mutant war ein Fehler im Test, nicht im Code: TestTypeDirectory
prüfte nur die Anzahl der Treffer, und -type d mit Datei-Bits findet ebenfalls drei
Einträge. Jetzt sind die drei Namen festgeschrieben.

Batterie danach:

    ./scripts/test-akmesh.sh ./akmesh      -> 240 Prüfungen, 0 Fehler
    ./scripts/test-akmesh.sh ./akmesh.exe  -> 218 Prüfungen, 0 Fehler
    (vorher 244 und 222; je vier find-Prüfungen entfernt)

Auf Windows lief die Batterie zweimal: der erste Lauf meldete httpd-detach-serves
rot, der zweite grün. Das ist der bekannte Fall aus acmesh-ert (httpd-Port), nicht
die find-Migration.

## 2026-11-19 grep: Batterie-Prüfungen in Go-Tests (acmesh-4aj)

Vorher: sechs Testfunktionen, Abdeckung 60,6 Prozent, sieben Batterie-Prüfungen.
Nachher: 24 Testfunktionen, Abdeckung 83,2 Prozent, alle sieben entfernt.

Drei Abweichungen von GNU grep 3.11, alle beim Schreiben der Tests gefunden und
hier repariert:

    grep -l PAT FILE          druckte gar nichts (GNU: den Dateinamen; bei stdin
                              "(standard input)") - der Name wurde nie ausgegeben
    grep -r PAT .             brach an einem Symlink auf ein Verzeichnis mit
                              "is a directory" ab, Exit 2; GNU folgt bei -r nicht
                              und schweigt, bei -R folgt es
    grep alpha /fehlt         "grep: stat /fehlt: no such file or directory"
                              statt "grep: /fehlt: No such file or directory"

Unbekannte Option meldet jetzt `grep: unrecognized option '--bogus'` plus den
Hinweis auf --help (Exit 2); GNU druckt zusätzlich die Usage-Zeile, das ist die
bewusste, projektweite Form von usage.BadOption.

Jede Erwartung im Test wurde vorher mit GNU grep 3.11 im Container erzeugt
(docker.io/library/rust:1-slim-bookworm):
`grep -A1 -e alpha -e beta` -> alpha, 1, --, beta; `grep -B1 beta` -> 3, beta;
`grep -n -C1` -> "1:alpha", "2-1", "--", "4-3", "5:beta"; nahtlose Fenster ohne
"--"; `grep -l` bei stdin -> "(standard input)".

Mutationsprobe von Hand (gremlins unter Last erneut nicht zum Ende gekommen):

    p.quiet   true -> false            TestQuietPrintsNothingAndKeepsTheStatus rot
    p.wordMatch true -> false          TestExtendedRegexpAndWordMatch rot
    pr.groups > 0 -> > 1               TestContextGroups... rot
    first > pr.last+1 -> first > pr.last  erst ÜBERLEBT, nach TestAdjacentWindows rot
    errText(err) -> err.Error()        TestMissingFileIsTwoWithGNUsWording rot
    if !p.followAll -> if true/false   TestDashRAndDashRDifferOnSymlinks rot (beide)
    -l-Ausgabe entfernt                TestFilesWithMatches rot

Der überlebende Mutant deckte eine fehlende Prüfung auf: zwei Kontextfenster, die
sich berühren, sind eine Gruppe und bekommen kein "--". Test ergänzt, Mutant tot.

Batterie:

    ./scripts/test-akmesh.sh ./akmesh  -> 233 Prüfungen, 0 Fehler

Der erste Lauf meldete vier httpd/curl-Prüfungen rot: ein alter `acmesh httpd`
aus /root/acmesh hielt 127.0.0.1:18080 und beantwortete die Prüfungen mit
/tmp/www2 als Wurzel (404 auf die Testdatei). Nach dem Beenden des Restprozesses
grün. Das ist der Fall aus acmesh-ert, in Zahlen: PID 3999173, Port 18080.

## 2026-11-19 head und wc: Batterie-Prüfungen in Go-Tests (acmesh-795)

Vorher: head 66,7 Prozent Abdeckung (3 Prüfungen in der Batterie), wc 75,7 Prozent
(2 Prüfungen). Nachher: head 93,3 Prozent, wc 93,9 Prozent, alle fünf Prüfungen
entfernt.

    go test ./internal/forked/head/ -cover  ->  93.3%
    go test ./internal/forked/wc/ -cover    ->  93.9%

Vier Abweichungen von GNU head 9.1/9.4, alle beim Testschreiben gefunden und
repariert:

    head -n -2    druckte die ersten ZWEI Zeilen; GNU liest das als "alles ausser
                  den letzten zwei" (auf fünf Zeilen also drei)
    head -c -3    ignorierte das Vorzeichen und gab die ganze Datei aus
    head -n 0     fiel auf die Vorgabe von zehn Zeilen durch und druckte alles,
    head -c 0     dasselbe; GNU druckt nichts
    head -n 1 -c 1 brach mit "can't combine line and byte counts" ab (Exit 2);
                  GNU laesst die letzte der beiden Optionen gewinnen
    -v mit -q     -v gewann immer; GNU laesst die letzte Option gewinnen

wc war beim Zaehlen richtig (-m zaehlt Zeichen, -c Bytes, Summenzeile "total",
--files0-from). Nur die Spaltenbreite weicht ab: GNU richtet Zahlen rechtsbuendig
aus (teils mit fuehrendem Leerzeichen), akmesh trennt mit einem Leerzeichen ohne
Auffuellen.

    GNU    " 5  5 10 five.txt" / " 2  2  4 two.txt" / " 7  7 14 total"
    akmesh "5 5 10 five.txt"    / "2 2 4 two.txt"    / "7 7 14 total"

Die Zahlen sind gleich, `awk '{print $1}'` liest beide Formen richtig. Die
Ausrichtung folgt bei GNU keiner einfachen Regel (je Spalte eigene Breite, dazu
eine Mindestbreite bei mehreren Dateien oder Spalten); nicht nachgebaut, hier
festgehalten. Ein Versuch mit rechtsbuendigen Spalten wurde verworfen, weil er
GNU nur halb traf und den Umbau nicht wert war.

Mutationsprobe von Hand, sieben Mutanten, alle getötet:

    head: Vorzeichen in parseCount verworfen     TestNegativeCount... rot
    head: "count == 0" durchfallen lassen        TestZeroPrintsNothing rot
    head: -q ohne Wirkung                        TestHeadersFollowTheLastOption rot
    head: -c -N-Zweig entfernt                   TestNegativeBytesKeepTheHead rot
    wc:   -m zaehlt Bytes statt Zeichen          TestUmlautsAreCharactersNotBytes rot
    wc:   Summenzeile ab drei Dateien            TestTotalLineForSeveralFiles rot
    wc:   -l setzt words                         TestLinesWordsBytes rot

Batterie: 228 Prüfungen, 0 Fehler Linux; 206 Prüfungen, 0 Fehler Windows.
Ein Lauf dazwischen meldete eine Prüfung rot und war im naechsten Lauf gruen -
derselbe Lastfall wie bei acmesh-ert.

## 2026-11-19 cut und base64: Batterie-Prüfungen in Go-Tests (acmesh-pfm)

Vorher: cut 15,9 Prozent Abdeckung, base64 57,1 Prozent, je zwei Prüfungen in der
Batterie. Nachher: cut 89,2 Prozent, base64 86,3 Prozent, alle vier Prüfungen
entfernt.

    go test ./internal/cut/ -cover             ->  89.2%
    go test ./internal/forked/base64/ -cover   ->  86.3%

cut, fünf Abweichungen von GNU cut 9.4, alle repariert:

    cut -d: -f3,1      gab "c:a" aus; GNU sortiert die Auswahl aufsteigend ("a:c")
    cut -f2,2          gab das Feld zweimal aus; GNU einmal
    cut -f1-2,2-3      gab "a:b:b:c" aus; GNU "a:b:c"
    cut -f-2           wurde abgelehnt; GNU liest "Feld 1 bis 2"
    Zeile ohne Trenner blieb leer statt der ganzen Zeile (GNU druckt sie ganz,
                       ausser mit -s)
    cut -b1-2 auf "äbc" gab vier Bytes statt zwei: der Byte-Modus baute
                       Ein-Zeichen-Strings und kodierte sie neu als UTF-8

Fehlbedienung jetzt in GNU-Form mit Exit 1 statt 2:
"cut: the delimiter must be a single character", "cut: only one list may be
specified", "cut: you must specify a list of bytes, characters, or fields",
"cut: unrecognized option '--bogus'" - jeweils mit "Try 'cut --help' ...".

base64, drei Abweichungen:

    -d auf "aGVsbG8"   verlor den letzten Block ("hel" statt "hello" und
                       "decoding: unexpected EOF"). Der Fehler vom 18.11.: ein
                       letzter Block ohne Auffuellung wurde verworfen. Jetzt wird
                       er dekodiert und GNU-gleich "base64: invalid input" mit
                       Exit 1 gemeldet.
    -d auf "!!!!"      meldete "decoding: illegal base64 data at input byte 0"
                       statt "base64: invalid input"
    --bogus, zwei Dateien, fehlende Datei: GNU-Wortlaut mit --help-Hinweis,
                       Exit 1; vorher eigene Sprueche
    encodeUpstream()   war toter Code aus u-root (nirgends aufgerufen) und wurde
                       entfernt

Mutationsprobe von Hand, alle getötet: cut -s umgedreht, Bereiche nicht
zusammengefasst, Zeile ohne Trenner leer, base64 kurzer Block ohne Meldung, zweites
Argument erlaubt, Umbruchbreite (dieser Mutant laeuft in eine Endlosschleife und
wird vom Test-Timeout gefangen). Zwei Mutanten ueberlebten und sind gleichwertig:
"from := 1" auf 0 (Feld 0 wird ohnehin nie ausgegeben) und ein Umbau
[]byte -> string -> []byte (byte-identisch).

Batterie: 224 Prüfungen, 0 Fehler Linux; 202 Prüfungen, 0 Fehler Windows. Der
erste Windows-Lauf meldete vier Fehler und war im naechsten Lauf gruen - der
bekannte Lastfall aus acmesh-ert.

## 2026-11-19 tr: Batterie-Prüfungen in Go-Tests (acmesh-49y)

Vorher: fünf Testfunktionen, 67,9 Prozent Abdeckung, drei Batterie-Prüfungen.
Nachher: 13 Testfunktionen, 80,5 Prozent, alle drei entfernt.

    go test ./internal/forked/tr/ -cover  ->  80.5%

Zwei Abweichungen von GNU tr 9.4 (LC_ALL=C.UTF-8), beide repariert:

    tr -cd '[:digit:]'   löschte ALLES. Im Komplement-Pfad wurde SET1 als
                         Zeichenkette "[:digit:]" gelesen statt als Klasse, also
                         fiel jedes Zeichen heraus. Jetzt entscheidet die
                         Klassenprädikate, ob ein Zeichen bleibt.
    tr '[:lower:]' '[:upper:]'  machte aus "äöü" ein "ÄÖÜ". GNU lässt Nicht-ASCII
                         unberührt, weil die Klasse in der C-Locale a-z ist.
                         Klassen und die Gross-/Kleinschreibung sind jetzt
                         ASCII-basiert (0-9, A-Z, a-z, ASCII-Satzzeichen).

Dazu: "tr" ohne Argumente und "tr -d a b" drucken jetzt den Hinweis auf --help,
und die Klassenprädikate sind reine ASCII-Bereiche statt unicode.Is*.

Offen und dokumentiert, nicht gebaut: tr arbeitet hier auf Zeichen, GNU auf Bytes.
Bei "tr 'äöü' aou" gibt akmesh "aou", GNU in C.UTF-8 "uouuuu" (es verschiebt
einzelne Bytes). Fuer -c/-C zaehlt akmesh ein Zeichen als eine Einheit, GNU jedes
Byte, deshalb sind die Ausgaben bei mehrbytigen Zeichen verschieden lang. Ein
byte-genauer Umbau waere ein Neuschreiben des u-root-Forks; als Ticket
acmesh-508 festgehalten. Ebenso fehlt die Wiederholungsform [c*3].

Mutationsprobe von Hand, drei Mutanten, alle getötet: Klassenprädikat im
Komplement ignoriert, Klasse wieder auf unicode.IsLower, -s ohne Wirkung.

Batterie: 221 Prüfungen, 0 Fehler Linux; 199 Prüfungen, 0 Fehler Windows.

## 2026-11-19 check-all mit -race (acmesh-vyc)

scripts/check-all.sh faehrt jetzt vor dem einfachen Lauf auch
`go test -race -count=1 ./internal/...`. Gemessen:

    go test -race -count=1 ./internal/...   13,96 s   48 Pakete ok
    go test        -count=1 ./internal/...    5,19 s

Ein voller check-all-Lauf mit dem neuen Schritt, beiden Zielen, beiden Batterien,
Hilfe-Gate und beiden Builds:

    ./scripts/check-all.sh   183,34 s   exit 0
    battery linux            221 Pruefungen, 0 Fehler
    battery windows          199 Pruefungen, 0 Fehler
    help-audit               every command answers --help except the documented u-root gap

Ohne den neuen Schritt waere der Lauf 169,4 s lang (Differenz, nicht separat
gemessen). Der Schritt kostet also rund 14 Sekunden von gut drei Minuten.

Der erste -race-Lauf fand sofort etwas: TestUnknownLongOptionNamesTheWholeToken in
internal/tools war seit dem base64-Umbau rot, weil er die Anfuerungszeichen der
alten Meldung festschrieb (`"` statt GNU-`'`). Der Test prueft jetzt den Token
selbst und beide Verbote der alten Kurzform. Lehre: nach einem Umbau, der eine
Meldung aendert, `go test ./...` laufen lassen, nicht nur das Paket.

check-all bleibt einzeln: ein paralleler Go-Lauf laesst WSL die .exe mit
"accept4 failed 110" nicht starten, und die Windows-Batterie meldet dann Fehler,
die es nicht gibt (Kommentar im Skript).

## 2026-11-19 Batterie nach der Migration (acmesh-j4f)

Stand am Ende der Migration, gemessen mit dem gebauten Binary auf beiden Zielen:

    ./scripts/test-akmesh.sh ./akmesh      214 Pruefungen, 0 Fehler
    ./scripts/test-akmesh.sh ./akmesh.exe  192 Pruefungen, 0 Fehler

Vor der Migration: 244 und 222. Entfernt sind 30 Pruefungen, jede mit dem Go-Test,
der sie ersetzt (docs/batterie-migration.md, Spalte "ersetzt durch"):

    7  find     5 -> Go
    7  grep     7 -> Go
    5  head/wc  3 und 2 -> Go
    4  cut/base64 2 und 2 -> Go
    3  tr       3 -> Go
    1  truncate TestShrinkAndGrow
    2  split    TestLinesSplitIntoParts, TestTooManyPartsIsRefused
    4  stat     TestCountedFieldsAndOperandErrors (stat-mode bleibt: Rechte auf dem Ziel)

Was bleibt und warum (Zahlen je Prefix in docs/batterie-migration.md):
Windows-Verhalten und Rechte (stat-mode, chmod, cp -a, CRLF), Prozessverhalten
(kill, killall, httpd --detach), Policy im Unterprozess (18), Netz (curl 10,
ssh/scp), Groeszenbudget und Profile (fs, ext), dazu die Stichprobe von zehn
Befehlen der Hilfe-Schleife, weil sie das gebaute Binary prueft und nicht den
Go-Code.

Was noch als Go-Test ginge, aber keinen hat (zweite Runde, Ticket acmesh-qiz):
cp 5, diff 1, patch 2, tar 10. Diese Befehle haben heute keinen einzigen Go-Test;
die Batterie ist dort die einzige Deckung.

Abschlusslauf der ganzen Reihe mit dem fertigen Stand:

    ./scripts/check-all.sh   182,78 s   exit 0
    battery linux            214 Pruefungen, 0 Fehler
    battery windows          192 Pruefungen, 0 Fehler
    go test -race            ohne Befund

## 2026-11-19 tr: Entscheidung Zeichen statt Bytes und [c*n] (acmesh-508)

Entschieden mit Martin: tr bleibt zeichenweise. Gemessen im Container, GNU tr 9.4
mit LC_ALL=C.UTF-8:

    printf 'äöü\n' | tr 'äöü' aou     GNU: uouuuu   akmesh: aou
    printf 'abc'   | tr -C a x        GNU: axx      akmesh: axx

Der erste Fall ist die bewusste Abweichung: GNU verschiebt einzelne Bytes und
zerlegt damit den Umlaut, akmesh behandelt ihn als ein Zeichen. Die Begruendung
steht in docs/design/akmesh.md unter "Entscheidungen".

Gebaut wurde die fehlende Form [c*n] in SET2, gegen GNU gemessen:

    tr a '[b*3]'      aaa -> bbb
    tr abc '[x*2]y'   abc -> xxy
    tr a '[b*0]c'     aaa -> ccc     (Zaehler 0 heisst null Kopien)
    tr a '[b*]c'      aaa -> ccc     (leerer Zaehler ist 0)
    tr a '[b*2]c'     aaa -> bbb
    tr ab '[x*2]'     abab -> xxxx
    tr a '[*3]'       aaa -> [[[     (kein Zeichen vor dem Stern: woertlich)
    tr abc '[a-c*2]'  abc -> [ab     (Bereich im Konstrukt: woertlich)
    tr a '[b*x]'      Fehler "invalid repeat count 'x' in [c*n] construct", Exit 1

Abdeckung tr: 82,4 Prozent, zwei neue Testfunktionen.

## 2026-11-19 cp, tar, diff und patch in Go (acmesh-qiz)

Diese vier hatten keinen einzigen Go-Test; die Batterie war ihre einzige Deckung.
Die Tests laufen jetzt durch den Dispatcher (RunArgs) mit echtem Arbeitsverzeichnis
und stdin, also genau so, wie das Binary sie aufruft:
internal/tools/files_test.go, Helfer runFileCommand.

    go test ./internal/tools/ -run 'TestCp|TestTar|TestDiff'   -> alle gruen

Abgedeckt, je mit der alten Pruefung:
    cp -a, verschachtelt      TestCpArchiveCopiesTheTree     cp-archive, cp-archive-nested
    cp -t                     TestCpTargetDirectory          cp-target-dir, cp-target-files
    cp -n                     TestCpNoClobber                cp-no-clobber
    tar -czf/-tzf/-tf         TestTarCreateAndList           tar-create-gzip, tar-list-gzip, tar-list-without-z
    tar --exclude             TestTarExclude                 tar-exclude, tar-exclude-worked
    tar -xzf -C --strip       TestTarExtractStripComponents  tar-extract-strip, tar-strip-file
    tar -cf -C                TestTarCreateFromDirectory     tar-C-create, tar-C-listing
    tar -cjf                  TestTarRefusesBzip2            tar-j-refused
    diff und patch            TestDiffAndPatchRoundTrip      diff-header, patch-apply, patch-result

In der Batterie bleibt cp-archive-mode: die Rechte nach "cp -a" gelten nur auf dem
echten Ziel.

Mutationsprobe von Hand, zwei Mutanten, beide getötet: tar --exclude ignoriert,
cp -n wirkungslos.

Batterie: 196 Pruefungen Linux, 174 Windows, beide 0 Fehler (vorher 214 und 192).
Ein Linux-Lauf meldete httpd-file und drei curl-Pruefungen rot, der naechste war
gruen - derselbe Aussetzer wie in acmesh-ert, jetzt auch auf Linux gesehen.

## 2026-11-19 acmesh-ert: fremder Server auf dem Port war die Ursache

Der Aussetzer in der Batterie (httpd-file, httpd-404, die curl-Pruefungen und
zuletzt httpd-detach-serves) hatte eine nachweisbare Ursache: der Pruefport war
belegt, und die Warteschleife brach bei JEDER Antwort ab, auch bei der eines
fremden Servers. Der fremde Server antwortet dann mit seinem Inhalt, und alle
folgenden Pruefungen fallen.

Nachweis, mit einem fremden Server (python3 -m http.server) auf 18777 und dem
Pruefport fest auf 18777 gesetzt:

    ohne Waechter   httpd-file, curl-writeout-size, curl-include-status rot  (196 Pruefungen, 3 Fehler)
    mit Waechter    196 Pruefungen, 0 Fehler

Die Batterie sucht den Port jetzt: solange etwas auf 127.0.0.1:PORT antwortet,
geht sie in Siebenerschritten weiter (maximal 20 Versuche), fuer den Vordergrund-
und den abgesetzten Fall. Die Warteschleifen warten ausserdem auf UNSERE Seite
(grep auf "hd") statt auf irgendeine Antwort, und nennen Port und PID, wenn nach
20 Sekunden nichts kommt.

Danach drei Windows-Laeufe hintereinander 174/0 und ein Linux-Lauf 196/0.

## 2026-11-19 winmode: POSIX-Rechte unter Windows (acmesh-m6x)

Bisher war chmod unter Windows ein stiller Erfolg ohne Wirkung: jeder Modus gab
Exit 0, und stat/ls zeigten weiter 666 bzw. rw-rw-rw-.

Uebernommen wurde das Paket winmode der Gabel qiangli/sh (Copyright Daniel
Marti, BSD-3 wie mvdan/sh). Es ist eigenstaendig, 627 Zeilen Produktionscode
(273 gemeinsam, 319 Windows, 35 andere Ziele) plus 407 Zeilen Tests, und braucht
nur golang.org/x/sys/windows, das ohnehin im Projekt liegt. Kein 25,2-MB-Fork.

Das Paket legt einen Modus als ACE-Folge in der DACL ab (deny NULL-SID als
Marker, dann owner, group, Everyone) und liest ihn zurueck. Verkabelt:
chmod schreibt ihn nach os.Chmod, stat wickelt jede FileInfo durch
winmode.Apply, damit %a und %A den aufgezeichneten Modus zeigen.

Gemessen mit akmesh.exe auf einem echten NTFS-Pfad (Windows-Temp), 19.11.2026:

    frische Datei ohne chmod    stat -c %a -> 666        (kein Marker, wie Cygwin)
    chmod 755                   stat -c %a -> 755, %A -> -rwxr-xr-x
    chmod 600 / 640 / 700 / 444 600 / 640 / 700 / 444, %A entsprechend
    chmod +x auf 666            -> -rwxrwxrwx (666 | 111), GNU-Regel
    chmod 644                   -> 644

Auf dem WSL-Dateisystem (\\wsl.localhost) scheitert das Setzen: chmod gibt
"chmod: Unzulaessige Funktion." mit Exit 1 statt vorher still 0. Das ist bewusst:
lieber ein ehrlicher Fehler als ein Erfolg ohne Wirkung (Entscheidung im Design).
Wer auf einem Share chmod braucht, bekommt jetzt eine Meldung statt Lug und Trug.

Offen: ls -l zeigt weiter rw-rw-rw-, weil ls ein u-root-Befehl ohne Fork ist
(scripts/patch-uroot.sh). stat ist der Leser, den Skripte benutzen.

## 2026-11-19 ps: Kommandozeile unter Windows (acmesh-94e.22)

Die Kommandozeile steht nicht in der Toolhelp32-Tabelle, aus der ps seine Zeilen
holt. Gelesen wird sie jetzt ueber ntdll: ProcessCommandLineInformation (Klasse 60)
kopiert die Zeile in unseren eigenen Puffer. Das braucht nur
PROCESS_QUERY_LIMITED_INFORMATION, also dasselbe Recht, das ps schon fuer die
Zeiten oeffnet - kein Fremdspeicher, kein PEB, kein Absturzrisiko bei falschen
Zeigern. 120 Zeilen statt der im Ticket geschaetzten 150 bis 250.

Gemessen mit akmesh.exe, 19.11.2026:

    ./akmesh.exe ps -ef
      WORKGROUP\user 37400 21128 ?  00:06 ?  00:00 cmd.exe /c "ping -n 40 127.0.0.1 >nul"
      WORKGROUP\user 36216 37400 ?  00:06 ?  00:00 ping  -n 40 127.0.0.1
    tasklist /FI "IMAGENAME eq PING.EXE"  -> PING.EXE 36216, also dieselbe PID

    ./akmesh.exe ps -eo pid,cmd    -> Kopf und Zeilen mit Argumenten, z.B.
      TPOSD.EXE /UEFI\\.\pipe\{C6A9690C-...}OnScreenDisplay

Laufzeit fuer 375 Prozesse: 0,62 s und 0,74 s in zwei Laeufen. Jeder Prozess
kostet ein OpenProcess und zwei Aufrufe von NtQueryInformationProcess.

Wo der Aufruf scheitert (geschuetzte Prozesse, aeltere Systeme ohne Klasse 60,
leere Zeile), bleibt die Spalte beim Executable-Namen: ps zeigt dann wie bisher.

Dazu: killall verglich die Kommandozeile mit firstWord, das die Anfuehrungszeichen
von Windows ("C:\...\cmd.exe" /c ...) mitnahm. Jetzt werden sie abgeschnitten,
Test in TestMatchesName.

Abschlusslauf nach acmesh-m6x und acmesh-94e.22:

    ./scripts/check-all.sh   188,66 s   exit 0
    battery linux            196 Pruefungen, 0 Fehler
    battery windows          174 Pruefungen, 0 Fehler
    help-audit               every command answers --help except the documented u-root gap
    go test -race            ohne Befund

## 2026-11-19 drei Zertifikatsbefehle: certinfo, mkcert, verify (acmesh-vcl, acmesh-pav, acmesh-0kh)

Alle drei nur mit der Standardbibliothek (crypto/x509, crypto/tls, encoding/pem),
also nach docs/groesse.md Regel 4 fast gratis. Zusammen mit ihrer Verdrahtung
kostet das Linux-Binary 16.662.652 B statt 16.543.868 B (+119 KB), Windows
16.790.528 B statt 16.671.360 B (+119 KB).

### certinfo DATEI | HOST[:PORT] (acmesh-vcl)

Datei: alle PEM-Bloecke in Reihenfolge, DER (.cer aus Windows) als Rueckfall.
Host: die Kette, die der Server schickt, Blatt zuerst, TLS ohne Pruefung, damit
auch abgelaufene und selbstsignierte Hosts lesbar sind. --json/-j fuer
Maschinenlesbarkeit.

Gegenprobe mit openssl am selben Server, 19.11.2026:

    openssl s_client -connect www.amazon.de:443  |  akmesh certinfo www.amazon.de
    subject=CN=www.amazon.de                      Subject: CN=www.amazon.de
    issuer=C=US, O=Amazon, CN=Amazon RSA 2048 M04 Issuer: CN=Amazon RSA 2048 M04,O=Amazon,C=US
    notBefore=Oct 30 00:00:00 2026 GMT            Validity: 2026-10-30T00:00:00Z ...
    serial=01D42E38...                            Serial: 1D42E38... (ohne Vorzeichen-Null)

Coverage 87,7 %, sechs Testfunktionen, darunter ein httptest-TLS-Server.

### mkcert -host ... [-ca BASE] (acmesh-pav)

Sieben Testfunktionen, Coverage 79,1 %. Geprueft: Dateinamen, Rechte, SANs (DNS
und IP getrennt), Gueltigkeit, alle drei Schluesselarten ueber x509.Verify gegen
die im selben Lauf erzeugte CA, Wiederverwendung der CA, alle Fehlerfaelle mit
Text und Exit 1.

Live gemessen (Linux, 19.11.2026):

    ./akmesh mkcert -host localhost,127.0.0.1 -ca testca -out leaf
      wrote leaf-cert.pem / wrote leaf-key.pem / signed by testca-cert.pem
    ls -l: leaf-key.pem -rw------- , testca-key.pem -rw-------, Zertifikate 644

Unter Windows schrieb os.Chmod nur das Read-only-Bit, die Schluessel waren 666.
Jetzt setzt writePEM den Modus ueber winmode.SetQuiet (dieselbe Regel wie chmod,
acmesh-m6x). Gemessen auf echtem NTFS, Windows-Temp, Probe danach geloescht:

    akmesh.exe stat -c %a  ->  600 ca-key.pem, 644 ca-cert.pem,
                               600 leaf-key.pem, 644 leaf-cert.pem
    icacls leaf-key.pem    ->  Eigentuemer (R,W,D,WDAC,WO), Gruppe und Jeder
                               nur (Rc,S,RA), also Lesen der Rechte, nicht der Daten

Rotproben, beide getoetet: SANs weggelassen (TestNamesFilesAndKeyMode sah "[]"),
Schluessel 0644 (Mode-Test erwartet 600).

### verify [-ca CA] [-host NAME] CERT [KETTE...] (acmesh-0kh)

Exit 0 nur bei guter Kette, 1 bei fachlichem Fehlschlag, 2 bei Fehlbedienung.
Sechs Testfunktionen. Gemessen Linux und Windows:

    verify -ca testca-cert.pem -host localhost leaf-cert.pem  -> OK, 0
    verify -ca testca-cert.pem -host falsch.test ...          -> "x509: certificate is valid for localhost, not falsch.test", 1
    verify -host localhost leaf-cert.pem (Systemwurzeln)      -> "x509: certificate signed by unknown authority", 1

Rotprobe: die Pruefung selbst entfernt, dann fallen Expired, WrongHost,
UnknownAuthority und ChainFile.

### Batterie: die drei zusammen

Neuer Block am Ende der Batterie: mkcert erzeugt CA und Blatt, verify prueft
gegen die CA, akmesh httpd liefert dasselbe Blatt ueber TLS, certinfo liest die
Kette vom laufenden Server. Vier Pruefungen: mkcert-exit, verify-ca-ok,
verify-wrong-host, certinfo-httpd-tls. Gegenprobe von aussen: curl mit
--cacert testca-cert.pem gegen denselben TLS-Server gibt HTTP 200.

Batterie danach: 200 Pruefungen Linux, 178 Windows, beide 0 Fehler.

## 2026-11-19 ls neu geschrieben statt geforkt (acmesh-wx6)

Gemessen vorher, GNU ls gegen das u-root-ls in einem Testverzeichnis. Acht Flags
wurden abgelehnt (Exit 2, "flag provided but not defined"): -1, -t, -r, -i, -n,
-A, -u, -c. Und die Ausgabe war an vier Stellen falsch: kein total-Kopf, das Jahr
fehlte bei alten Dateien (2020 wurde zu "Jan 1 19:55", also die Uhrzeit des Laufs),
Symlinks begannen mit grossem L statt l, -h schrieb "2.1 MB" statt "2.0M". Dazu
-R ohne Kopf je Verzeichnis und -Q mit -F ohne Indikator.

Entscheidung Martin: forken oder re-implementieren, Ziel ist, dem Agenten zu geben,
was er erwartet. Gewaehlt: internal/ls mit der Standardbibliothek (docs/groesse.md
Regel 4). Ein Fork haette pkg/ls (291 Zeilen) und unixflag (83) mitgebracht und
die vier Fehler geerbt.

Gegenprobe danach, dieselben Aufrufe, GNU gegen akmesh, 19.11.2026:
    ohne Flag, -1, -a, -A, -r, -S, -d, -F, -Q, -i, -R, -t   Zeichen fuer Zeichen gleich
    -l    die Felder sind gleich (awk-Vergleich ohne Unterschied), nur die
          Spaltenbreiten sind enger: GNU polstert auf eigene Mindestbreiten.
          Wie bei wc als Kosmetik vermerkt, die Werte sind identisch.
    -lh   total 16K und 2.0M wie GNU.

Windows gemessen (akmesh.exe, NTFS im Windows-Temp, Probe geloescht):
    chmod 750 neu.txt ; ls -l  ->  -rwx-x--- mit den Rechten aus der DACL,
                                   also der Modus, den acmesh-m6x aufzeichnet
    ls -t                      ->  bei gleicher Sekunde entscheidet der Name,
                                   wie GNU es auf groben Zeitstempeln tut

Tests: 14 Testfunktionen in internal/ls, darunter die Datumsregel (alt mit Jahr,
neu mit Uhrzeit), total-Kopf, -a gegen -A, -tr, -QF, -R mit "./sub:"-Kopf,
unbekannte Option Exit 2. Die Sortierung vergleicht ganze Sekunden, weil zwei
Dateien in derselben Sekunde sonst in Nanosekunden-Reihenfolge stehen und GNU das
nicht tut.

ls ist aus scripts/cmds.txt gestrichen und aus scripts/patch-uroot.sh entfernt;
die Hilfe-Luecke in scripts/help-audit.sh schrumpft auf mv rm mkdir gzip uptime
printenv man. Batterie: ls-sort-time prueft jetzt die echte Sortierung (vorher
pinnte sie das Ablehnen), ls-long-has-year ist neu.

Batterie danach: 201 Pruefungen Linux, 179 Windows, beide 0 Fehler.

Abschlusslauf nach dem ls-Umbau (acmesh-wx6), 19.11.2026:

    ./scripts/check-all.sh   189,63 s   exit 0
    battery linux            201 Pruefungen, 0 Fehler
    battery windows          179 Pruefungen, 0 Fehler
    help-audit               every command answers --help except the documented u-root gap
    go test -race            ohne Befund

## 2026-11-19 Absetzen in den Hintergrund: welche Befehle, und stimmt es (acmesh-wx6 nachfolgend)

Bestandsaufnahme, nicht geraten, sondern im Quelltext und am Binary geprueft:

  httpd     setzt sich per Vorgabe ab; -f bleibt im Vordergrund.
            internal/httpd/detach_unix.go legt eine eigene Session an (Setsid),
            detach_windows.go ein DETACHED_PROCESS ohne eigenes Konsolenfenster.
  sshd      gibt es bei uns NICHT. u-root hat cmds/core/sshd (nur Linux, nutzt
            vsock, sftp, PTY), es steht in keinem Build-Listen-Eintrag, und
            weder scripts/cmds.txt noch internal/tools kennen den Namen. Was wir
            haben, ist der Client: ssh und scp.
  alles     kein weiterer Befehl setzt sich ab: kein Setsid in unseren Paketen
  andere    und keines in den u-root-Befehlen, die wir bauen. sh, timeout, xargs
            und find -exec starten Kinder, aber im Vordergrund.

Gemessen mit akmesh httpd ohne -f, Linux und Windows, 19.11.2026:

  Ausgabe      "httpd: started in the background, pid N", Exit 0
  Dauer        Linux 0 ms bis zur Rueckkehr an die Shell
  Linux        PPID 7 (an init abgegeben), SID = eigene PID, also eigene Session
  Linux        Seite danach abrufbar, SIGTERM beendet den Prozess
  Windows      tasklist zeigt akmesh.exe mit der genannten PID, Seite abrufbar
  Windows      Stop nur ueber unseren eigenen kill: "akmesh.exe kill 39448" gibt
               0, danach 000 und tasklist leer. Die Shell von WSL kann eine
               Windows-PID nicht erreichen - das ist der Unterschied, der in der
               Batterie gefehlt hat.

Gefunden und behoben: sieben verwaiste httpd aus frueheren Batterie-Laeufen
(PPID 7, Ports 19255 bis 19451 belegt). Ursache war der TLS-Block der Batterie,
der den Server ueber die Shell-Funktion run startete: $! war die Subshell, nicht
der Server, und kill traf die falsche PID. Jetzt startet der Block das Binary
direkt, beendet zusaetzlich per pkill auf den Port und prueft danach.

Neue Pruefungen in der Batterie: httpd-detach-stopped und tls-httpd-stopped
(warten bis zu 10 s auf 000, weil der .exe durch die Interop-Schicht einen Moment
braucht), und der Stop des abgesetzten Servers laeuft ueber "$BIN" kill, weil
die Shell-PID dort eine Windows-PID ist.

Batterie danach: 203 Pruefungen Linux, 181 Windows, beide 0 Fehler, keine
Restprozesse.

## 2026-11-19 Lokale CA mit Namensbeschraenkung (acmesh-816, Schritt 1)

mkcert kann jetzt eine CA mit Namensbeschraenkung erzeugen:

    akmesh mkcert -host test1.local,test2.local -ca ./local -ca-domains .local -out ./leaf

Gemessen am gebauten Binary:

    openssl x509 -in leaf-cert.pem -ext subjectAltName
        DNS:test1.local, DNS:test2.local
    openssl x509 -in local-cert.pem -ext nameConstraints
        Excluded: IP:0.0.0.0/0, IP:::0/0   (mit Beschraenkung sind alle IPs ausgeschlossen)
    akmesh verify -ca local-cert.pem -host test1.local leaf-cert.pem
        OK: test1.local chains to a trusted root, Exit 0
    akmesh verify -ca local-cert.pem -host test1.example.com leaf-cert.pem
        x509: certificate is valid for test1.local, test2.local, not test1.example.com, Exit 1

Der eigentliche Beweis steht im Go-Test TestCADomainsConstrainTheCA: ein Blatt,
das die CA selbst fuer example.com bzw. fuer 127.0.0.1 ausgestellt hat, verkettet
nicht bis zur Wurzel - die Beschraenkung greift auch dann, wenn jemand falsch
signiert. Dazu TestCADomainsRefusals: ein Suffix ohne Punkt, -ca-domains ohne -ca
und eine vorhandene CA ohne Beschraenkung werden abgelehnt statt still passend
gemacht.

Rotprobe: mit entfernter PermittedDNSDomains-Zuweisung faellt der Test mit
"CA permits [], want [.local]"; nach dem Zurueckspielen gruen.

## 2026-11-19 Wurzel installieren und test1.local per HTTPS (acmesh-816, Schritt 2)

    akmesh mkcert -host test1.local -ca ./local -ca-domains .local -out ./leaf
    akmesh mkcert -install -ca ./local
    akmesh httpd -f -p 127.0.0.1:18961 -h . -S leaf-cert.pem -K leaf-key.pem

Gemessen am gebauten Binary, 19.11.2026, WSL Alpine:

    akmesh mkcert -install -ca ./local
        installed ./local-cert.pem as /usr/local/share/ca-certificates/akmesh-local.crt
        and refreshed the trust store
    curl --resolve test1.local:18955:127.0.0.1 https://test1.local:18955/index.html
        local-tls-ok, Exit 0 - ohne --cacert, nur ueber das Systemvertrauen
    akmesh curl --resolve test1.local:18961:127.0.0.1 https://test1.local:18961/index.html
        eigenes-curl-ok, Exit 0
    akmesh curl https://test1.local:18961/index.html          (ohne --resolve)
        Exit 6, Name nicht aufloesbar - der Name bleibt im Request, nur das
        Ziel wird umgebogen
    akmesh mkcert -uninstall -ca ./local  ;  curl ...
        Exit 60 (Zertifikat nicht vertrauenswuerdig) - die Wurzel war der Grund

curl kann jetzt --resolve HOST:PORT:ADRESSE, in der Form von GNU. Die Adresse
wird nur beim Verbinden eingesetzt, Host-Header und SNI behalten den Namen.
Nicht unterstuetzt und mit Exit 2 abgelehnt: die Formen mit +, * und eine
eigene Portangabe nach Komma.

Ein Fehler beim Bauen, den der Test gefunden hat: -install mit einer noch nicht
vorhandenen CA hat eine neue CA angelegt und ins echte Systemverzeichnis
geschrieben; im Test stand ein /usr/local/share/ca-certificates/akmesh-nope.crt.
Jetzt stubben beide Install-Tests das Verzeichnis, und das angelegte Zertifikat
traegt die Namensbeschraenkung (-ca-domains wurde im Install-Zweig nicht
weitergereicht).

## 2026-11-19 httpd signiert pro SNI-Namen (acmesh-816, Schritt 3)

    akmesh mkcert -host test1.local -ca ./local -ca-domains .local -out ./leaf
    akmesh mkcert -install -ca ./local
    akmesh httpd -f -p 127.0.0.1:18971 -h . --tls-ca local-cert.pem -K local-key.pem

Gemessen am gebauten Binary, 19.11.2026:

    curl --resolve test1.local:18971:127.0.0.1 https://test1.local:18971/index.html
        sni-ok, Exit 0
    curl --resolve test2.local:18971:127.0.0.1 https://test2.local:18971/index.html
        sni-ok, Exit 0 - ein anderer Name am selben Prozess, eigenes Blatt
    curl --resolve example.com:18971:127.0.0.1 https://example.com:18971/
        Exit 35 (Handshake abgelehnt)
    Serverlog:
        TLS handshake error from 127.0.0.1:47924:
        example.com is not covered by the CA's name constraints (.local)

Das Blatt: ECDSA P-256, der Name im SAN, 390 Tage (Test prueft 389 bis 391),
Signatur von der lokalen Wurzel. Ein Name wird gehasht und beim zweiten Handshake
wiederverwendet, ein fremder Name wird nie signiert. Ein Blattzertifikat als
--tls-ca wird abgelehnt ("is not a CA certificate").

Dazu in dieser Runde: curl kann --cacert (ersetzt den Systemstore, wie bei GNU)
und --resolve. Ein Handshake mit einem Namen ausserhalb der Beschraenkung endet
mit Exit 35, nicht mit einer leeren Antwort.

Batteriepruefungen dazu: ca-sni-test1, ca-sni-test2, ca-sni-foreign (Exit 35) und
ca-sni-notice (die Logzeile ist da). Der Block installiert nichts ins
Systemverzeichnis: curl bekommt die Wurzel mit --cacert, damit die Batterie
nichts ausserhalb ihres Verzeichnisses anfasst.

Abschlusslauf nach der lokalen CA (acmesh-816), 19.11.2026:

    ./scripts/check-all.sh   278,15 s   exit 0
    battery linux            207 Pruefungen, 0 Fehler
    battery windows          185 Pruefungen, 0 Fehler
    help-audit               every command answers --help except the documented u-root gap
    go test -race            ohne Befund

Windows brauchte bei ca-sni-notice eine Warteschleife: die Logzeile schreibt der
Server in eigener Goroutine, und einmal nachgesehen war sie noch nicht da. Der
Lauf dauerte laenger als die 190 s vorher, weil der CA-Block auf beiden Zielen
auf Handshakes wartet.

## 2026-11-19 Parallele Anfragen: curl -Z, --parallel-max, --repeat (acmesh-730)

curl kann jetzt mehrere Anfragen gleichzeitig fahren: -Z und --parallel wie GNU,
--parallel-max N (Vorgabe 50 wie curl), --repeat N als unsere Ergaenzung fuer N
Anfragen auf dieselbe URL, --no-keepalive fuer Connection: close. Am Ende steht
eine Zeile auf stderr: Anzahl, Fehler, Dauer, Anfragen pro Sekunde, Statusverteilung.
Ohne -Z aendert sich nichts.

Gemessen, httpd mit einer Seite auf 127.0.0.1, ulimit -n 10240, je 2000 Anfragen:

    --parallel-max 50      2000 requests, 0 failed, 0.33 s, 6007 req/s, 200: 2000
    --parallel-max 200     2000 requests, 0 failed, 0.35 s, 5671 req/s, 200: 2000
    --parallel-max 300     2000 requests, 0 failed, 0.48 s, 4194 req/s, 200: 2000
    --parallel-max 500     2000 requests, 0 failed, 0.54 s / 0.99 s / 1.07 s in drei Laeufen
    --parallel-max 1000    1000 requests, 0 failed, 0.74 s, 1359 req/s
    --no-keepalive, 200    2000 requests, 221 failed, 0.50 s, 4032 req/s

Die Grenze ist nicht scharf: ein Lauf mit 500 gleichzeitigen Anfragen direkt nach
zwei anderen hatte 1905 von 2000 ohne Antwort, bei gleicher Einstellung danach
null Fehler, und der Server antwortete weiter. Das ist die Annahme-Queue des
Kernels und der Druck auf die kurzlebigen Ports, nicht der Handler. Ohne
keep-alive kostet jede Anfrage eine Verbindung, deshalb dort die Fehler.

Server: keine Aenderung noetig. net/http fahrt jede Verbindung in einer eigenen
Goroutine, und der Handler nimmt kein globales Lock. Die Zahlen ueber Loopback
messen Go und den Kernel, nicht das Netz.

certinfo kann jetzt --resolve HOST:PORT:ADRESSE und liest damit zum Beispiel
test2.local, ohne Eintrag in /etc/hosts. Batterie: ca-sni-two-leaves nutzt das
jetzt statt eines Umwegs.

wget: mit GNU als Vorbild ergaenzt um --ca-certificate FILE (der GNU-Name fuer
curls --cacert), --resolve, --referer, --method, --user und --password. Kein -Z:
wget kennt keine parallelen Anfragen, und ein erfundenes Flag waere schlimmer als
eines, das fehlt.

Batterie: curl-parallel-count, curl-parallel-status, curl-parallel-unknownflags
(Exit 2 bei --repeat 0) und ca-sni-two-leaves. 211 Pruefungen Linux, 189 Windows,
beide 0 Fehler.

Abschlusslauf nach den parallelen Anfragen (acmesh-730), 19.11.2026:

    ./scripts/check-all.sh   216,94 s   exit 0
    battery linux            211 Pruefungen, 0 Fehler
    battery windows          189 Pruefungen, 0 Fehler
    help-audit               every command answers --help except the documented u-root gap
    go test -race            ohne Befund

Ein erster check-all-Lauf war rot, und zwar in den drei neuen --resolve-Tests
(Exit 7, keine Ausgabe). Einzeln und mit -race liefen sie gruen: unter WSL
bricht waehrend des ganzen Suitelaufs gelegentlich ein Dial ab (dieselbe
Erscheinung wie accept4 failed 110 beim .exe). Die Tests versuchen es jetzt bis
zu dreimal, bevor sie einen Fehlschlag melden; das ist im Testkommentar
begruendet, damit niemand es fuer einen stillen Retry haelt.

## Schriften und Bilder aus der joshua-Uebernahme (19.11.2026)

Schriften: `internal/webfonts` uebernommen (Lora fuer Text, Go Mono fuer Code,
Lizenzpruefung aus der Namenstabelle), `internal/pdfgen/fonts.go` registriert sie
als `FontTypeCustom`. Der goldmark-pdf-Patch holt kein Google-Fonts mehr:

    md2pdf Binary ...... 13,51 MB vorher, 12,98 MB nachher
    go list -deps ...... kein go-swiss/fonts, kein ttlcache mehr im Build
                         (in go.mod bleiben sie als indirect, weil die go.mod
                         des gepatchten Moduls sie noch nennt)
    PDF-BaseFont ....... utf8lora, utf8loraB, utf8loraI, utf8loraBI, utf8go
                         vorher utf8roboto* und Helvetica
    ohne Netz .......... Rendern geht ohne Netz, die Bytes kommen aus dem Modul

Fehler auf dem Weg, die jetzt Tests abdecken:

    pdf.WithConfig nach WithPDF ...... wirft das PDF weg, gofpdf schreibt dann
                                       mit leerer Glyphentabelle: "index out of
                                       range [80] with length 0"
    Styles.CodeBlock vergessen ....... fragt eine Google-Schrift, die es nicht gibt
    UnicodeTranslator auf UTF-8-Font .. doppelte Kodierung: "Titel über Öl"
                                       wurde zu "Titel 좥r ֬"

Bilder im docx (md2docx): Betten jetzt ein statt nur [alt] zu schreiben.

    Testseite mit bild.png (120x60) .. word/media/bild1.png, 191 Bytes
    LibreOffice -> PDF ................ pdfimages: 120x60 rgb, 1 Bild
    LibreOffice -> HTML ............... genau ein <img>
    breites Bild (2000x1000) .......... cx=contentWidthEMU, cy genau die Haelfte
    fehlende Datei, SVG ............... bleiben Ersatztext, kein Medien-Teil

Zwei Fallen, mutationsgeprueft: ohne `xmlns:wp` am Dokument sagt LibreOffice
"source file could not be loaded", und ein `w:drawing` in einem offenen `w:p`
ist ein verschachtelter Absatz, den beide Programme nicht zeigen.

## md2epub: Schriften, Bilder, Lizenzseite (20.11.2026)

md2epub gab es schon (goldmark -> XHTML, Kapitel an den H1, OPF/nav selbst
geschrieben). Gefehlt haben Schriften, Bilder und die Lizenz - jetzt drin:

    Testbuch mit bild.png (120x60) ... 575817 Bytes, davon 570 KB Schriften
      OEBPS/fonts/lora-regular.ttf .... 212196
      OEBPS/fonts/lora-bold.ttf .......  90024
      OEBPS/fonts/lora-italic.ttf .....  94204
      OEBPS/fonts/go-mono-regular.ttf . 173248
      OEBPS/images/bild1.png ..........    191
      OEBPS/style.css .................    866
      OEBPS/colophon.xhtml ............   2876
    Alle xhtml/opf wohlgeformt (xml.dom.minidom), mimetype erster Eintrag, stored
    epub2md liest das Buch zurueck: Kapitel, Bildpfad images/bild1.png und die
    Lizenzseite kommen als Markdown heraus

Der Bildweg ist derselbe wie im docx: internal/imgload entscheidet nach den
Bytes (nur PNG, JPEG, GIF; nie HTTP), fehlt das Bild, bleibt [Beschreibung]
stehen. Mutationen: Bild-Tag unveraendert durchreichen -> Test rot; Manifest-
Eintrag fuer das Bild weglassen -> Test rot.

Die Lizenzseite ist ein eigenes Dokument (colophon.xhtml) und keine Kapitel-
datei: sie ist nicht das, was der Autor geschrieben hat, steht aber im Spine,
damit ein Leser sie findet.

## pdf2md: Tabellenseite verliert nicht mehr den Rest der Seite (20.11.2026)

Fehler: sobald eine Seite Zellrechtecke hatte, gab pdfmd nur die Tabelle aus
(pdfmd.go, alter Kommentar "the rest of the page order would only repeat it").
Gemessen an unserem eigenen PDF mit acht Abschnitten, 30-Zeilen-Tabelle und
Codeblock:

    /tmp/pdf2md  (alt) ...  63 Zeilen,  504 Woerter
    /tmp/pdf2md  (neu) ... 152 Zeilen, 1186 Woerter
    pdftotext -layout  ...          1177 Woerter

Neu gilt: der Textweg entscheidet zuerst (ausgerichtete Spalten tragen jede
Zeile), die Rechtecke nur, wenn der Text allein keine Spalten ergibt. Und dann
gehoeren ihnen nur die Zeilen innerhalb einer Zelle; alles andere bleibt in
Lesereihenfolge erhalten. Die Koerpergroesse kommt von der ganzen Seite, nicht
vom Bruchstueck - sonst verliert eine Ueberschrift ihre Ebene, wenn sie allein
vor der Tabelle steht.

Mutation: den alten Kurzschluss wieder einsetzen faerbt
TestPageWithTableKeepsTheTextAroundIt rot ("page lacks ...").

## docx2md liest Bilder und Inline-Code (20.11.2026)

Vorher: ein eingebettetes Bild verschwand spurlos, Inline-Code kam ohne Ticks
heraus. Jetzt:

    docx2md -o out.md doc.docx .... out.md mit "![Ein rotes Rechteck](bild1.png)"
                                    und bild1.png daneben, 191 Bytes (wie im Paket)
    ohne -o (stdout) .............. "[Ein rotes Rechteck]" als Text, weil es
                                    keinen Ordner gibt, in den das Bild kaeme
    zwei Bilder auf einer Datei ... bild1.png, bild1-2.png (eigene Namen)
    Inline-Code ................... `inline` aus der Zeichenvorlage CodeChar
                                    oder aus einer Monospace-Schrift (Consolas,
                                    Courier, Menlo, ...)
    Kette docx -> md -> epub ...... Bild kommt mit, epub2md liest
                                    images/bild1.png zurueck

Mutationen: Bildzweig abgeschaltet -> TestPictureComesOutOfThePackage rot;
Code-Erkennung abgeschaltet -> TestInlineCodeBecomesBackticks und
TestMonospaceFaceIsCode rot.

## pdf2md liest den Strukturbaum getaggter PDFs (20.11.2026)

Ein getaggtes PDF sagt, was sein Text ist. pdfmd folgt jetzt diesem Baum, statt
Ebenen aus Schriftgroessen zu raten. Am eigenen Testdokument
(internal/pdfmd/testdata/tagged.pdf, Ausgabe von joshua html2pdf):

    vorher (nur Seiten) ....... "# Kapitel eins", Tabellenzeile als Text,
                                Liste als zwei Absaetze
    jetzt (Strukturbaum) ...... "# Kapitel eins", "## Unterkapitel",
                                "- Erster Punkt", "- Zweiter Punkt",
                                "| Name | Wert |", "| Alpha | 1 |"

Drei Fehler fielen dabei auf, alle mit Test:

    value(dict, "/S") ......... gab fuer einen Namen als Wert "" zurueck, weil
                                die Schleife beim fuehrenden "/" schon endete.
                                Folge: jede Rolle leer, der Baum war keiner.
    Schluesselsuche ............ "/S" traf auch "/StructTreeRoot" ("tructElem").
                                Jetzt muss der Name an einem Trenner enden.
    arrayItems ................ "/K [27 0 R 28 0 R]" wurde an Leerzeichen
                                zerschnitten, und die Zahl aus der Referenz
                                landete als MCID im Baum.

Dazu zwei Fehler in der Textextraktion, die erst durch den Baum sichtbar wurden:

    TJ-Array .................. der Stift wurde nicht weiterbewegt und die
                                Zahlen im Array (Kerning, Wortabstand) fielen
                                weg: "DerersteAbsatz".
    BT und Tm ................. setzten die gemerkte Textposition zurueck, damit
                                war jeder Wortabstand unsichtbar. Jetzt bleibt
                                das Ende des vorigen Stuecks bekannt; Schwelle
                                0,2 der Schriftgroesse (Wortabstand bei 12 pt: 3 pt,
                                Kerning: Bruchteile eines Punktes).

Mutationen: Baumweg abgeschaltet -> Liste und Tabelle kommen nicht mehr als
solche zurueck; MCID-Zahlen im /K ignoriert -> dito.

## HTML als zweite Sprache: epub2html und html2epub (20.11.2026)

Die Kapitel eines EPUB sind selbst XHTML, also geht es ohne Markdown-Zwischen-
schritt. Neu: `epub2html` (Buch -> eine HTML-Seite) und `html2epub` (HTML ->
Buch, ueber `epubgen.ConvertHTML`).

    epub -> html ............ doc.html + images/bild1.png, 191 Bytes wie im Paket
    html -> epub ............ chapter1.xhtml, images/bild1.png, Fonts, colophon
    epub2md zurueckgelesen .. "# Bilderprobe", "![Ein rotes Rechteck](images/bild1.png)"
    ohne -o ................. statt <img> steht "[Ersatzttext]", kein toter Verweis
    Tabelle/verschachtelte Liste/Inline-Code kommen als HTML durch (Test)

Drei Dinge, die der Umbau gebraucht hat:

    bodyOfPage .............. eine ganze Seite bringt <!DOCTYPE>, <head> und ihren
                              Titel mit; im Buch steht davon nur der Body
    colophon.xhtml .......... wird beim Zuruecklesen uebersprungen, sonst steht die
                              Lizenzseite im naechsten Buch zweimal
    Bilder .................. brauchen einen Ordner; ohne -o bleibt der Ersatztext

Mutationen: bodyOfPage aus -> Titel der Seite leckt ins Kapitel (rot);
Colophon-Ueberspringen aus -> Lizenzseite reist mit (rot).

## pdf2html: getaggtes PDF als HTML (20.11.2026)

Der Strukturbaum traegt schon die Rollen, also schreibt `pdf2html` HTML statt
Markdown. Am eigenen Fixture (testdata/tagged.pdf):

    <h1>Kapitel eins</h1>          <h2>Unterkapitel</h2>
    <ul><li>Erster Punkt</li><li>Zweiter Punkt</li></ul>
    <thead><tr><th>Name</th><th>Wert</th></tr></thead>
    <tbody><tr><td>Alpha</td><td>1</td></tr>

Ohne Strukturbaum geht es ueber den Seitenweg: der geratene Markdown-Text wird
mit goldmark zu HTML, also eine Regelmenge und ein Ergebnis.

Mutationen: TH nicht mehr als Kopfzeile gezaehlt -> TestHTMLTableHeadIsAHead rot;
Liste als Absatz geschrieben -> TestHTMLKeepsTheStructure rot ("body lacks <ul>").

Was nicht mitkommt: Bilddaten (pdfmd liest keine Bildstroeme, die Figure steht mit
ihrem Alt-Text) und Links (Ziel steht in der Anmerkung, nicht im Baum).

## html2docx: HTML direkt nach docx (20.11.2026)

Der Weg ist HTML -> Markdown -> Dokument, und das ist Absicht: der Markdown-Leser
ist der, dem dieses Werkzeug schon vertraut, ein zweiter Dokumentbauer wuerde
davon abweichen. Damit die Tabelle dabei eine Tabelle bleibt, schreibt
`htmlmd.ConvertGFM` jetzt eine GFM-Tabelle mit Trennzeile; `Convert` bleibt
unveraendert, weil fuer das Lesen die schlichte Form schoener ist.

Gemessen an /tmp/t2.html (Ueberschrift, Code, fett, Link, Tabelle mit Kopf,
verschachtelte Liste, Bild):

    docx-Paket ............... 1x <w:tbl>, 6x <w:numPr>, <w:b/>, word/media/bild1.png
    notker check ............. "check clean: 7 parts identical"
    notker read .............. 7 Absaetze, 1 Tabelle (Kopfzeile als Tabellenzeile),
                               Listeneintraege als "List Paragraph", [image]
    docx2md zurueck .......... "# Probe", Tabelle mit Trennzeile, "- eins / - tief",
                               "[Link](https://example.org)"

Zwei Fehler unterwegs: ohne Trennzeile war die Tabelle fuer goldmark kein GFM,
also wurde sie zu Pipe-Text; und der Seitentitel aus <head> wanderte als erster
Absatz ins Dokument.

Mutationen: ConvertGFM -> Convert (Tabelle weg, rot); pageBody abgeschaltet
(Titel zweimal im Dokument, rot).

Was durch Markdown nicht erhalten bleibt und deshalb auch hier nicht: Spaltenbreiten,
verbundene Zellen, Farben, Schriften, Textboxen.

## any2md: ein Leser, fuenf Aliase (21.11.2026)

Gebaut mit `GOTOOLCHAIN=auto ./scripts/build-bb.sh linux`, geprueft am Binary
gegen fuenf echte Dokumente (docx/epub mit unseren eigenen Schreibern aus einem
Markdown gebaut, PDF = internal/pdfmd/testdata/tagged.pdf, dazu eine HTML-Seite
und eine RTF-Datei):

    any2md angebot.docx ....... "# Kapitel", "Ein Absatz mit **fett**."
    any2md buch.epub .......... dito
    any2md seite.html ......... "# Seite"
    any2md brief.rtf .......... "**Fett und Text.**"
    any2md bericht.pdf ........ "# Kapitel eins"
    any2md ohne-endung ........ (Kopie der PDF) "# Kapitel eins" -> Erkennung an den Bytes
    any2md notiz.txt .......... "unknown document format (any2md reads pdf, docx, epub, rtf, html)", exit 1

Die Aliase sind gegen any2md byte-gleich (`cmp`, alle vier gruen):

    pdf2md bericht.pdf      == any2md -f pdf bericht.pdf
    docx2md -o d1.md        == any2md -o d2.md
    html2md seite.html      == any2md seite.html
    epub2md buch.epub       == any2md buch.epub
    rtf2md brief.rtf        == any2md brief.rtf

Format gepinnt, Bytes sagen etwas anderes:

    pdf2md seite.html -> "pdf2md: seite.html: not a pdf, the bytes look like html", exit 1
    any2md -o x.md seite.html brief.rtf -> exit 2 ("-o takes one document")

Gatter: `./scripts/test-akmesh.sh ./akmesh` = 211 Checks, 0 Fehler;
`./scripts/help-audit.sh --check ./akmesh` = exit 0 (any2md und die fuenf
antworten auf --help mit ihrem Text). Groesse linux: 16310396 Bytes, wie vor dem
Umbau (16310396) - die Aliase kosten kein Byte, weil sie derselbe Leser sind.

Nebenbefund aus dem Gatter: epub2md las die eigene Lizenzseite als drittes
Kapitel (Batterie epub2md-chapter-count erwartete 2, bekam 3). Ursache war die
Spine-Schleife, die nur `properties="nav"` uebersprang; jetzt auch
`path.Base(href) == "colophon.xhtml"` (acmesh-g5x).

## Gruppierte Befehlsliste (21.11.2026)

Der Build generiert mit `makebb -g` und baut selbst (`GOTOOLCHAIN=auto
./scripts/build-bb.sh linux`, danach `windows`).

    ./akmesh            -> "Supported commands are:", dann "Documents (...)",
                           dann "Files and text:", "System:", "Network:",
                           "Shell:", "Other:"; 107 Zeilen " - name"
    ./akmesh.exe        -> dasselbe, 106 Namen (tracedeps fehlt auf Windows)

    Groesse linux ...... 16359651 Bytes (vorher 16310396, +49 KB fuer Tabelle und
                         Text). Ohne `-a -gcflags=all=-l` waeren es 18182268
                         Bytes gewesen: makebb baut mit abgeschaltetem Inlining,
                         und ein go build ohne diese Flags liegt 1,87 MB darueber.
    Batterie ........... 211 Checks, 0 Fehler
    help-audit --check . exit 0

Waechter, die rot werden muessen: Patch greift nicht (build-bb.sh bricht ab),
`printSupported()` fehlt in der generierten main.go (Abbruch), Binary ohne
"Files and text:" (Abbruch), Befehl ohne Gruppe (TestEveryCommandIsPlaced).

## Produktname und Zertifikats-Issuer (22.11.2026)

Gebaut mit `AKMESH_NAME=bssdsh GOTOOLCHAIN=auto ./scripts/build-bb.sh linux`,
danach wieder mit dem Standardnamen.

    ./bssdsh ............... "Failed to run command: command is not present in bssdsh: bssdsh"
    ./bssdsh shuf --version  "shuf (bssdsh) 1.0"
    ./bssdsh jq -V .......... "jq-bssdsh-1.0 (gojq)"
    ./akmesh (danach) ....... "command is not present in akmesh: akmesh"

Der Hin- und Rueckweg ist der Punkt: bssdsh bauen, dann akmesh bauen, dann sagt
jedes Binary seinen eigenen Namen. Groesse Linux 16363747 Bytes (vorher
16359651, +4 KB fuer internal/appname), Windows 16422400.

Issuer, mit `--ca ca --org "Test GmbH"`:

    certinfo ca-cert.pem .... Subject: CN=bssdsh test CA ca,O=Test GmbH
    certinfo leaf-cert.pem .. Issuer:  CN=bssdsh test CA ca,O=Test GmbH
    zweiter Aufruf, --org "Andere AG", gleiche CA:
        "mkcert: ca-cert.pem keeps its issuer \"Test GmbH\"; -org applies to a new CA"
    ohne --org, neue CA ...... Subject: CN=bssdsh test CA ca2,O=bssdsh mkcert

Gatter: Batterie 211 Checks 0 Fehler Linux, 189 Checks 0 Fehler Windows;
help-audit --check exit 0 auf beiden. `./akmesh mkcert --help` nennt -org, den
Standard aus dem Build-Namen und den Dateinamen im Trust-Store.

Zwei Fehler unterwegs: das erste sed fuer "NAME dispatched" traf auch
`var dispatched atomic.Pointer[string]` und zerlegte register.go (Build brach mit
"syntax error" ab); jetzt ist das Muster an Anfuehrungszeichen und ` %q`
verankert. Und makebb bettet register.go beim Installieren ein, also muss nach
einem Namenswechsel neu installiert werden - der Build prueft dafuer jetzt
`not present in $NAME` im makebb-Binary statt gegen eine Liste alter Namen.

## gripgrep auf Windows (22.11.2026, Vorarbeit für ein rg-Kommando)

Gegenstand: `gg.exe` (gripgrep, github.com/yackey-labs/gripgrep v0.17.0,
windows/amd64) gegen `/usr/bin/rg` (ripgrep 15.1.0, linux/amd64), gestartet
über WSL-Interop. Beide Binaries lesen dieselben Bytes, also ist der Vergleich
der Ausgabe ein Byte-Vergleich und kein Plattformvergleich.

Gebaut mit:

    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" \
      -o binwin/gg.exe github.com/yackey-labs/gripgrep/cmd/gg   # 3313664 Bytes

Testkorpus (git-Repo, damit die Ignore-Regeln greifen): `crlf.txt` mit CRLF,
`lf.txt` mit LF, `latin1.txt` mit Bytes 0xfc/0x0f, `bin.dat` mit NUL-Bytes,
`.gitignore` sperrt `secret.txt` und das geschachtelte Verzeichnis
`sub/deep/`.

    gg.exe --files <dir>          gleiche Dateiliste wie rg, inklusive
                                  .gitignore und geschachteltem Verzeichnis
    rg -n token crlf.txt | od     beide: "value \r \n", das CR bleibt stehen
    gg.exe -n token crlf.txt|od   identisch, also CRLF wie bei rg behandelt
    latin1.txt                    0xfc geht unveraendert durch, keine
                                  UTF-8-Ersetzung, beide gleich
    bin.dat                        beide: -c meldet 1, Exitcode 0
    -n -c -l -F -w                alle Ausgaben nach sort bytegleich mit rg
    Exitcodes                     Treffer 0, kein Treffer 1, beide gleich
    relativer Pfad, "." und "sub"  funktionieren, Ausgabe mit "/" wie bei rg

Ganze Baum-Suche, warm, je drei bis fuenf Laeufe (`time`, Sekunden):

    Literal "func Run"        rg 0,021-0,025   gg 0,010-0,016
    Alternation "regexp|strings" rg 0,024-0,028 gg 0,012-0,013
    --files                   rg 0,021-0,023   gg 0,010-0,016

Faktor rund zwei zugunsten von gg auf diesem Korpus, nicht langsamer.

Nebenbefund, vorhandener Befehl: `akmesh.exe grep -r <dir>` setzt Pfade unter
Windows falsch zusammen. Gemessen im selben Korpus:

    .\akmesh.exe grep -r func sub   -> "sub/deep\\b.txt" (gemischte Trenner)
    .\akmesh.exe grep -r func .     -> "grep: ./git\\HEAD: ... nicht gefunden"
                                       fuer jede Datei in .git
    .\akmesh.exe grep -r func <abs> -> "<abs>/root\\.hermes\\..." , der ganze
                                       Pfad steht doppelt

Das CR am Zeilenende entfernt `akmesh.exe grep` anders als rg: auf beiden
Plattformen ohne `\r`, also plattformunabhaengig richtig und anders als rg,
das das CR stehen laesst.

## grep -r Anzeigepfade: Punktverzeichnisse (22.11.2026, acmesh-6nl)

Vorher (grep.go:505, doppeltes `strings.TrimPrefix`): `filepath.Walk` liefert
bereits bereinigte Namen, also ass der Trim den Punkt von `.git` und der Lauf
oeffnete `./git/HEAD`. Nachher `filepath.Rel` plus `filepath.ToSlash`, der
Anzeigetrenner bleibt fest "/".

Korpus (`$T` = frisches Verzeichnis mit `.git/HEAD` und `sub/b.txt`, `hit`):

    Linux,  akmesh grep -r hit .
      vorher:  grep: ./git/HEAD: No such file or directory   (exit 0)
      nachher: ./.git/HEAD:hit  und  ./sub/b.txt:hit          (exit 0)
    Windows, akmesh.exe grep -r hit C:\...\probe\.
      vorher:  grep: ./git\HEAD: ... nicht gefunden
      nachher: C:\...\probe\./.git/HEAD:hit, ./.git/HEAD:hit  (exit 0)
    Windows, akmesh.exe grep -r hit C:\...\probe   (absolute Wurzel)
      vorher:  <abs>/C:\...\probe\... , der Pfad doppelt
      nachher: <abs>/.git/HEAD:hit, ohne Doppelung           (exit 0)
    Windows, akmesh.exe grep -r hit C:\...\probe\sub
      nachher: <abs>\sub/b.txt:hit, Anzeigetrenner "/"        (exit 0)

Tests: TestRecursiveDotRootKeepsTheDotOfHiddenDirs und
TestRecursiveRootsAgreeWithTheirOwnSpelling (rot vor dem Fix: stderr
"grep: ./hidden/deep/h.txt: No such file or directory"). Gatter: go test ./...
gruen, gofmt sauber, Batterie 211 Checks Linux und 189 Checks Windows,
0 Fehler, help-audit --check exit 0.

## sed gegen GNU sed (22.11.2026, acmesh-4ne)

Referenz ist echtes GNU sed 4.9, nicht /bin/sed auf diesem Host (das ist
BusyBox, "This is not GNU sed version 4.0"):

    podman run --rm -i docker.io/library/debian:stable-slim sed --version

Vergleichslauf, je Fall `printf ... | ./akmesh sed <args>` gegen
`printf ... | podman run --rm -i docker.io/library/debian:stable-slim sed <args>`:

    Fall                        Argumente                                    vorher        GNU/akmesh jetzt
    a|ab auf "ab"               -E  s/a|ab/X/                                Xb            X
    Gruppe, Rückverweis         -E  s/(ab)/<\1>/                             x<1>y         x<ab>y
    ganzer Treffer              -E  s/(ab)/<&>/                              x<&>y         x<ab>y
    BRE plus                    s/a\+/X/ auf "aaa"                           aaa           X
    BRE Fragezeichen /g         s/a\?/X/g auf "ba"                           ba            XbX
    BRE Gruppe, Rückverweis     s/\(ab\)/<\1>/                               xaby (kein
                                                                              Gruppieren)   x<ab>y
    BRE Intervall               s/\(.*[0-9]\)\([0-9]\{3\}\)/\1,\2/          unverändert   1234,567
    Punkt über Zeilenumbruch    N;s/a.*b/X/ auf "a\nb"                       a\nb          X
    BRE, nackter Strich         s/a|ab/X/                                    ab            ab
    BRE Alternation             s/x\|y/Z/g                                   xyx           ZZZ
    POSIX-Klasse                s/[[:upper:]]/./g auf "aBcD"                 a.c.          a.c.

13 von 13 Fällen bytegleich mit GNU sed 4.9, davon 8 vorher abweichend.

Der Weg: `regexp.CompilePOSIX` aus dem Ticketvorschlag ist gemessen
untauglich - Go lässt im POSIX-Modus jeden Treffer fallen, der einen
Zeilenumbruch überspannt:

    CompilePOSIX("[^<]*").FindAllString("a\nb")  ->  ["a" "b"]
    Compile("[^<]*").FindAllString("a\nb")       ->  ["a\nb"]
    CompilePOSIX("a.*b").FindAllString("a\nb")   ->  []

In einem sed-Programm mit `N` und `b loop` wurde daraus eine Endlosschleife
(Go.Sed-Test TestRemoveTags, 20 s Timeout). Geforkt wird deshalb als Patch
(docs/design/patches/go-sed-gnu-semantics.patch, angewandt von
scripts/apply-go-sed-fork.sh): POSIX-linkeste, längste Wahl über die
Alternation des Musters selbst, BRE-Übersetzung, sed-Ersetzung mit \1..\9 und
&, "(?s)" auf jedem Muster, damit "." den Zeilenumbruch trifft, und
-E/-r über NewExtended/NewQuietExtended.

Grenze, die offen bleibt und im Fehlertext steht: Rückverweise im Suchmuster
(`s/\(a\)\1/X/`) brauchen einen Backtracking-Motor, den keine Go-Engine hat.

Gatter: go test ./... grün, gofmt sauber, Batterie 211 Checks Linux und 189
Checks Windows, 0 Fehler, help-audit --check exit 0. Größe linux 16371939
Bytes (vorher 16363747, also +8192), windows 16433664 (vorher 16422400).

## rg: ripgrep-Syntax auf der gripgrep-Fassade (22.11.2026, acmesh-55u)

Gegen das installierte ripgrep 15.1.0 gemessen, nicht gegen eine Erwartung.

- 26 Vergleichsfälle, Ausgabe als sortierte Menge (der Walker läuft parallel,
  die Reihenfolge ist kein Vertrag) plus Exitcode: rekursiv, -n, -c, -l, -F,
  -w, -x, -i, -S, -v, -A/-B/-C, -m, -o, -g (auch mit !), -t, -d, --hidden,
  --no-ignore, --files, --files -g, zwei -e, zwei Pfade, kein Treffer. Alle 26
  grün: `cd internal/rgcmd && go test -run TestMatchesRipgrep -v -count=1 .`
  (ohne rg im PATH überspringt der Test mit Meldung, er wird nicht still grün).
- Exitcodes: 0 bei Treffer, 1 ohne, 2 bei kaputtem Muster und bei fehlendem
  Pfad (`go test -run TestExitCodes .`).
- Probe am echten Baum:
  `diff <(./akmesh rg -n -t go 'func Run' internal | sort) <(rg -n -t go 'func Run' internal | sort)`
  -> identisch, 65 Zeilen. `./akmesh rg -c 'func ' internal` nennt 268 Dateien,
  `./akmesh rg --files .` 414 Dateien.
- rg im Sammel-Binary: `./akmesh rg --help` exit 0, `./akmesh gibtsnicht` listet
  " - rg" unter "Files and text:", `./scripts/help-audit.sh --check ./akmesh`
  exit 0.
- Windows (akmesh.exe aus dieser WSL-Shell, ohne wine):
  `./akmesh.exe rg -n 'for 16' C:/Windows/win.ini` -> `1:; for 16-bit app
  support` exit 0, CRLF bleibt im Treffer; `./akmesh.exe rg --files
  C:/Windows/System32/drivers/etc` listet 5 Dateien mit "/" als Trenner.
- Größe: linux 17080547 Bytes (vorher 16371939, +708608),
  windows 17157120 Bytes (vorher 16433664, +723456). Warnlinie 25 MB,
  harte Grenze 30 MB.
- Batterie: `./scripts/test-akmesh.sh ./akmesh` -> 211 Checks, 0 Fehler.

Was das Kommando bewusst nicht nachbaut (steht so in `rg --help`): PCRE2,
--type-add/--type-clear, --encoding, die globale gitignore-Datei
(core.excludesFile), --json und -q.

## rg --pre: Dokumente durchsuchen über any2md (22.11.2026, acmesh-idv)

Gemessen am gebauten Sammel-Binary, nicht am Entwicklungsstand.

- Ein docx (mit `akmesh md2docx` aus Markdown erzeugt) mit dem Satz
  "Der Vertrag endet am 31.12.": `./akmesh rg -n --pre any2md 'endet am 31.12' .`
  -> `./vertrag.docx:3:Der Vertrag endet am 31.12.`, Exit 0. Die Zeile 3 ist
  die dritte Zeile der Umwandlung ("# Vertrag", Leerzeile, Text), nicht eine
  Zeile im docx; so steht es auch in `rg --help`.
- Dieselbe Datei ohne `--pre`: `./akmesh rg 'endet am 31.12' .` -> kein
  Treffer, Exit 1. Der Treffer oben kommt also vom Preprocessor.
- Kaputtes PDF (Bytes mit `%PDF-1.4`, kein xref) im Verzeichnis:
  `rg: ./kaputt.pdf: no objects found`, Exit 2, Datei übersprungen. Kein
  stiller Ausfall.
- `--pre-glob '*.txt'` in einem Lauf: die .txt geht durch den Wandler
  (`any2md: unknown document format` -> Exit 2), das docx bleibt roh und wird
  nicht gefunden. Beide Richtungen in einem Lauf sichtbar.
- Externer Befehl (`--pre <programm>`, Dateipfad als letztes Argument):
  `cat` über eine .dat liefert den Treffer; der Test überspringt sich mit
  Meldung, wenn das Programm fehlt.
- Dauer für 20 docx (je ~2,9 KB, `akmesh md2docx`, bash time, 3 Läufe):
  mit `--pre any2md` 0,023-0,029 s, ohne `--pre` 0,009-0,010 s. Die Umwandlung
  kostet also rund 0,7 ms je Datei (jede Datei wird in einem Lauf genau
  einmal gewandelt; einen Plattencache gibt es nicht).
- Windows: `./akmesh.exe rg --pre any2md --pre-glob '*.ini' 'for 16'
  C:/Windows/win.ini` -> `rg: C:/Windows/win.ini: any2md: unknown document
  format ...`, Exit 2. Der Fehlerpfad des Preprocessors läuft auf Windows; ein
  Erfolgsfall mit Dokument liegt dort nicht vor, ohne eine Datei auf C: anzulegen.
- Größe: linux 17084643 Bytes (vorher 17080547, +4096),
  windows 17163264 (vorher 17157120, +6144).
- Gatter: `go test ./...` grün, gofmt sauber, Hilfe-Audit exit 0, Batterie
  211 Checks 0 Fehler, Lizenzprüfung 19 Module.

## ps: Spalten wie procps-ng 4.0.4 (22.11.2026, acmesh-vfj)

Gemessen am gebauten Binary gegen procps im Container, mit --pid=host, damit
beide denselben Prozess sehen.

- procps-ng 4.0.4 (debian stable-slim, per apt nachinstalliert) sagt:
  `ps -ef` -> `UID          PID    PPID  C STIME TTY          TIME CMD`,
  `ps aux` -> `USER         PID %CPU %MEM    VSZ   RSS TTY      STAT START   TIME COMMAND`.
  akmesh gibt jetzt dieselben Kopfzeilen in derselben Reihenfolge aus:
  `UID PID PPID C STIME TTY TIME CMD` und
  `USER PID %CPU %MEM VSZ RSS TTY STAT START TIME COMMAND`.
- Feldliste: `ps -o pid,pcpu,pmem,vsz,rss,time,start,stime,c -p PID` liefert
  `PID %CPU %MEM VSZ RSS TIME START STIME C` (START mit Sekunden wie procps
  -o start, STIME ohne).
- Werte an einem Besetzt-Prozess (`while :; do :; done`, 3 s alt):
  VSZ 1656 / 1656, RSS 948 / 948, %CPU 85,1 / 86,5 (die zwei Läufe lagen
  Sekunden auseinander, %CPU ist der Lebensdurchschnitt), C 85 / 86
  (abgeschnitten, nicht gerundet), TIME 00:01:33 / 00:01:53 aus demselben Grund.
- RSS: erst aus dem rss-Feld von /proc/pid/stat gelesen, das lag 144 KB unter
  VmRSS (804 gegen 948). procps nimmt die resident-Zahl aus /proc/pid/statm;
  nach der Umstellung sind beide gleich.
- TIME: bei -ef und im Standardaufruf immer HH:MM:SS (procps: 00:00:00), in aux
  kompakt (0:00), wie procps es zeigt.
- START/STIME: heute HH:MM:SS bzw. HH:MM, früherer Tag im selben Jahr "Nov19",
  älter "2025". Im Container stand 16:22, auf dem Host 17:22 - das ist die
  Zeitzone (UTC im Container), nicht die Uhrzeit.
- Windows (`./akmesh.exe ps aux`): Kopfzeile identisch; Prozesse, die sich
  öffnen lassen, füllen VSZ/RSS/%CPU/START (z. B. AUDIODG.EXE mit Nov07).
  Geschützte Prozesse (System, svchost) bleiben bei "-", weil OpenProcess
  abgelehnt wird. RSS kann dort größer als VSZ sein, weil Windows
  WorkingSetSize und PagefileUsage liefert und nicht virtuellen Speicher.
- Größe: linux 17096931 Bytes (vorher 17084643, +12288),
  windows 17173504 (vorher 17163264, +10240).
- Gatter: go test ./... grün, gofmt sauber, Batterie 211 Checks 0 Fehler,
  Hilfe-Audit exit 0.

## Referenz-Image fuer GNU-Vergleiche gepinnt (22.11.2026, acmesh-ytk)

Das wandernde Tag debian:stable-slim lieferte im November 2026 nacheinander
coreutils 9.1, 9.4 und 9.7. Ab jetzt steht das Image mit Digest in
docs/reference-image.txt, samt Debian-Version (13.7) und den Werkzeugversionen
(coreutils 9.7, sed 4.9, grep 3.11, tar 1.35, procps-ng 4.0.4 per apt). Neue
Messabschnitte nennen die Version des verglichenen Werkzeugs; aeltere Abschnitte
bleiben als Historie stehen.

## akmesh als minimales System im Container (22.11.2026, acmesh-w6d)

Proben mit dem gebauten Binary, nicht mit einer Erwartung.

- Der Standardbau ist dynamisch gegen musl: `ldd /akmesh` im Alpine-Container
  nennt `/lib/ld-musl-x86_64.so.1`. In debian stable-slim antwortet die Shell
  deshalb `sh: 1: /akmesh: not found` - der Loader fehlt, nicht die Datei.
- Ursache sind die cgo-Pakete `net`, `os/user`, `runtime/cgo` (gezaehlt mit
  `go list -deps`). Mit CGO_ENABLED=0 baut das Skript unveraendert; die Groesse
  faellt von 17096931 auf 17035388 Bytes.
- Dieses statische Binary laeuft in einem leeren Image (per `podman import`
  aus einer leeren tar gebaut): `/akmesh sh -c 'echo static-ok'` antwortet.
- Mit Applet-Symlinks (`/bin/ls -> /akmesh` usw.) und PATH=/bin laeuft ein
  richtiges Skript: `ls /`, `printf "b\na\n" | sort` (a, b), `ps -e`, `wc -w`
  (3), `date -u`. Dazu braucht es nur einen Mount von /proc (fuer ps) - den
  legt der Container-Laufzeit an, nicht akmesh.
- Was fehlt, sobald das Image leer ist:
  `id` bricht mit `open /etc/passwd: no such file or directory` ab (kein
  Rueckfall auf die nackte UID), `cat /etc/passwd` ebenso; curl/ssh brauchen
  /etc/resolv.conf und das CA-Bundle; /dev/null legt podman an, akmesh kann es
  nicht (kein mknod, kein mdev).
- Nicht vorhanden und fuer ein bootendes System noetig: init/PID1 (kein
  Zombie-Reaping), mount, mdev, ip/ifconfig, login/passwd, chroot, flock, fuser.
- Windows: alles aus scripts/cmds.txt baut mit; nur die Liste
  scripts/cmds-linux-only.txt (df du free hostname kill ps sync timeout uname)
  ist ausgenommen, wobei kill und ps inzwischen eigene Windows-Fassungen haben.
  Nicht uebertragbar bleiben mount, mdev, init als PID1, chroot, ip/ifconfig
  (Windows-API), login/passwd (Windows-Konten).

## id: antwortet ohne /etc/passwd, wie GNU (22.11.2026, acmesh-eqq)

Geforkt (internal/forked/id, Upstream-Commit und Hashes im Manifest), weil
u-root-id bei fehlender Datei abbricht. Vergleich im Container mit leeren
Dateien bzw. im leeren Image.

- GNU id mit leerer /etc/passwd und /etc/group (debian stable-slim, Dateien per
  -v auf leere Kopien gebunden): `uid=0 gid=0 groups=0`, Exit 0.
  `id -un`: druckt `0`, dazu `id: cannot find name for user ID 0` auf stderr,
  Exit 1.
- akmesh im leeren Image (statischer Bau, /bin/id -> /akmesh, nur /proc
  gemountet): `uid=0 gid=0 groups=0`, Exit 0; `id -un` druckt `0` plus
  dieselbe Meldung, Exit 1. Vorher: `open /etc/passwd: no such file or
  directory`, keine Ausgabe.
- Primaergruppe: u-root nahm nur syscall.Getgroups(); im leeren Image war die
  Liste leer und die Ausgabe endete bei `groups=`. Jetzt wird die GID des
  Prozesses ergaenzt, wenn sie fehlt - daher `groups=0`.
- Kombinierte Kurzflags: `id -un` scheiterte am flag-Paket
  ("flag provided but not defined: -un"); jetzt werden -g/-G/-n/-u/-r
  zerlegt, `id -un` druckt `root`, `id -Gn` die Gruppen, `id -uZ` bleibt ein
  Fehler mit Exit 2.
- Ein bekannter Nutzer behaelt seine Namen: `./akmesh id` auf dem Host
  `uid=0(root) gid=0(root) groups=0(root),...` wie vorher.
- Windows: `./akmesh.exe id` -> `uid=-1 gid=-1 groups=-1`, unveraendert
  gegenueber u-root (es gibt dort keine uid; eine Windows-Fassung ueber
  Token-SIDs waere eigene Arbeit).
- Groesse: linux 17105123 Bytes (vorher 17096931, +8192),
  windows 17178112 (vorher 17173504, +4608).
- Gatter: go test ./... gruen (einmalig flackerte
  TestDashDashStillEndsTheOptions mit fremdem stdin, einzeln und im zweiten
  Lauf gruen), Batterie 211 Checks 0 Fehler, Hilfe-Audit exit 0.

## BusyBox-Ersatz: gemessener Bedarf statt Schaetzung (22.11.2026, acmesh-w6d)

Fortsetzung des Abschnitts oben. Messsystem: Alpine 3.16, BusyBox 1.37.0
(`busybox 2>&1 | head -1`), akmesh vom 22.11. 19:51 (Linux-Bau).

Anzahl und Abdeckung:

- `busybox --list | wc -l` -> 304 Applets.
- Als Symlink auf /bin/busybox ausgeliefert (Python-Lauf ueber /bin, /sbin,
  /usr/bin, /usr/sbin: `os.readlink` endet auf `busybox`) -> 283 Applets.
  Die 21 Differenz sind Applets, die diese Installation nicht verlinkt
  (z.B. linux32, linux64, nanddump/lzop-Familie).
- `./akmesh gibtsnicht` -> 108 Befehle (Zeilen der Form " - Name").
- Schnittmenge: 71 von 283 ausgelieferten Applets, also 25 Prozent. Es fehlen
  212 Namen.
- Umgekehrt: 38 akmesh-Befehle hat BusyBox nicht - any2md, die *2md-Aliase,
  *2html, md2*, html2*, rg, jq, curl, file, patch, mkcert, policy, verify,
  strace, tracedeps, certinfo, iconv, shasum, netcat, ssh, scp.

Was dieses System wirklich aufruft (nicht geschaetzt): 60 Skripte mit
`#!/bin/sh` oder `#!/sbin/openrc-run` unter /etc/init.d, /etc/periodic,
/etc/profile.d, /usr/local/bin, /etc/apk, /etc/network, /lib/rc,
/usr/share/udhcpc sowie /etc/profile und /etc/crontabs/root (86 Dateien
gesehen, 54 davon openrc-run). Tokenzaehlung, jeweils erstes Wort eines
Segments nach ; & | ( ) und $(, Zuweisungen abgeschnitten.

Haeufigste Aufrufe, die akmesh NICHT hat (Anzahl Aufrufstellen):

    mount 30, ip 26, brctl 26, modprobe 11, sysctl 8, printf 7, umount 6,
    mknod 5, test 2, ifdown 2, rmdir 2, dmesg 2, ifconfig 2, route 2,
    hwclock 2, swapon 1, swapoff 1, su 1, chattr 1, fuser 1, chgrp 1,
    halt 1, reboot 1, fsck 1, zcat 1, blkid 1, depmod 1, pgrep 1

Haeufigste Aufrufe, die akmesh hat: echo 27, rm 21, grep 19, mkdir 18,
sed 13, sleep 13, ln 9, cat 8, awk 7, find 5, chmod 5, sync 4, cp 4,
xargs 4, mv 4, env 4, cut 3, mktemp 3, uname 3, timeout 3, wget 2,
readlink 2, hostname 2, true 2, dazu je einmal touch, dirname, dd, md5sum,
which, df, tail, ping, kill, head.

Grenze der Methode: die Zaehlung ist eine Obergrenze. Sie zaehlt auch Woerter
aus case-Zweigen, Funktionsnamen und Aufrufe, die erst in einer if-Verzweigung
gelten. Sie sagt nichts ueber Haeufigkeit zur Laufzeit; dazu gehoerte ein
Mitschnitt auf einem laufenden System, den es hier nicht gibt.

Groesse und Startzeit (300 Laeufe je Binary, while-Schleife mit echo):

- Groesse: akmesh 17105123 Bytes gegen BusyBox 808712 - Faktor 21,2,
  Mehrverbrauch 15,6 MB im Image.
- Startzeit: akmesh 2053 ms fuer 300 Laeufe (6,84 ms je Aufruf), BusyBox
  258 ms (0,86 ms). Also rund 8x und knapp 6 ms Aufschlag je Kommando.
  Fuer eine Skriptkette mit 100 Kommandos sind das 0,6 Sekunden.

Stichproben gleicher Namen (BusyBox 1.37.0 gegen akmesh):

- `ls -l f.txt`: akmesh `-rw-r--r-- 1 root root 4 Nov 22 21:56 f.txt`,
  BusyBox polstert Rechte und Groesse breiter (`-rw-r--r--    1 root     root
  ...`). Gleiche Felder, andere Spaltenbreite - Skripte, die Spalten per cut
  schneiden, brechen.
- `tar czf t.tgz f.txt` (alte Form ohne Bindestrich): BusyBox macht es,
  akmesh antwortet `tar: must supply at least one of: -c, -x, -t` und Exit 2.
  Mit `-czf` oder `-c -z -f` baut akmesh das Archiv, das BusyBox wieder
  auspackt. Altform ohne Bindestrich ist also die einzige Luecke.
- `gzip`: beide erzeugen g1.gz bzw. g2.gz, Exit 0.
- `sh`: akmesh faehrt gosh (mvdan/sh) statt ash; `echo $((1+1))`, Zuweisung
  und Ausgabe stimmen. Das ist ein anderer Dialekt, kein Nachbau: 54 der
  gescannten Skripte sind openrc-run, und /bin/sh zeigt hier auf BusyBox-ash.

Antwort: nein als vollstaendiger Ersatz, teilweise als Werkzeugkasten.

- Als Ersatz fuer busybox auf diesem System: nein. Es fehlt die ganze
  Systemklasse - kein init/PID1 mit Zombie-Reaping, kein mount, kein ip,
  kein mknod/mdev, kein ash als /bin/sh, kein login/passwd. Ohne diese fuenf
  bootet nichts, was heute bootet.
- Als Shell fuer einen Agenten: ja, mit Bedingungen. Der Agentenkern ist
  breiter als BusyBox (rg, jq, curl, file, patch, die Konverter), die
  Textwerkzeuge sind gemessen GNU-nah (sed 13 von 13, ps nach procps,
  grep -r Pfade), und die Policy greift prozessweit.
- Der Abstand ist billiger zu schliessen, als er aussieht: von den 27
  fehlenden, tatsaechlich aufgerufenen Namen bringt u-root 12 schon mit
  (mount, umount, ip, brctl, mknod, dmesg, modprobe, hwclock, blkid, reboot,
  switch_root, init) - das ist eine Zeile in scripts/cmds.txt, kein neuer
  Code. Geprueft per `ls .build/uroot/cmds/core` und `cmds/exp`; ob die
  u-root-Fassung die benutzten Unterbefehle kann, sagt erst ein Lauf im
  leeren Image.

Luecken nach Klasse (Namen, die diese Installation ausliefert und akmesh nicht
hat; erzeugt aus den Symlinks gegen die Befehlsliste, ohne Gewichtung):

- Kern (Text, Dateien, Suche), 21: ash beep bunzip2 bzcat bzip2 chgrp chown
  cksum egrep fgrep groups gunzip install od printf rmdir test tty who whoami
  zcat
- Netzwerk, 19: arp brctl ether-wake ifconfig ifenslave ip ipaddr iplink
  iproute iprule iptunnel nc netstat nslookup ping6 route traceroute udhcpc
  vconfig
- Hardware und System, 61: blkid blockdev dmesg dnsdomainname eject fbsplash
  fdisk findfs fsck fstrim getopt hwclock init insmod ionice iostat ipcrm ipcs
  killall5 klogd less loadfont loadkmap logger logread losetup lsmod lsof lsusb
  mdev mknod mkswap modinfo modprobe mount mountpoint nameif nbd-client
  partprobe pivot_root poweroff pwdx raidautorun readahead rev rfkill setconsole
  slattach su swapoff swapon switch_root sysctl syslogd top tunctl vlock watch
  watchdog zcip
- Boot und Init, 1 (der Rest der Bootkette steht oben unter Hardware): reboot
- Login und Rechte, 12: addgroup adduser chpasswd chroot crond crontab cryptpw
  delgroup deluser login mkpasswd passwd
- Ohne eigene Klasse, 98: acpid add-shell adjtimex arch arping bbconfig bc
  blkdiscard cal chvt dc deallocvt depmod dos2unix dumpkmap expand expr factor
  fallocate fatattr fbset fdflush flock fold fsync getty hd hostid inotifyd
  ipcalc ipneigh kbd_mode last link linux32 linux64 lzop lzopcat makemime mesg
  microcom mkfifo mpstat nanddump nandwrite nice nmeter nohup nologin nproc
  nsenter ntpd openvt paste pgrep pidof pipe_progress pkill pmap pscan rdate
  rdev reformime remove-shell renice resize rmmod run-parts sendmail setfont
  setkeycodes setlogcons setpriv setserial setsid sha3sum showkey shred stty sum
  traceroute6 tree ttysize udhcpc6 umount unexpand unix2dos unlink unlzop
  unshare usleep uudecode uuencode vi volname whois

## Systempaket 1: mount, umount, mknod, blkid, losetup (22.11.2026, acmesh-hdb)

Fuenf u-root-core-Befehle aufgenommen, weil w6d sie als gemessene Luecke zeigt
(mount 30 Aufrufstellen in den Init-Skripten, umount 6, mknod 5, blkid 1).

Bau und Plattform:

- Neue Zeile in scripts/cmds.txt: `linux: mount umount mknod blkid losetup`.
  Ein Praefix `linux:` markiert Namen, die nur fuer Linux bauen; der Bau filtert
  sie fuer GOOS=windows heraus, statt am fehlenden Linux-Code zu scheitern. Die
  Kennung lesen ausserdem internal/cmdlist (Test) und scripts/help-audit.sh.
- `./akmesh gibtsnicht` listet die fuenf unter System, `./akmesh.exe gibtsnicht`
  listet keinen davon (gezaehlt mit grep -c).
- Groesse Linux 17146083 Bytes (vorher 17105123, +40960), Windows 17178624
  (vorher 17178112, +512). Statischer Bau (CGO_ENABLED=0) 17092732.
- `bash scripts/help-audit.sh --check ./akmesh` exit 0. blkid antwortet auf
  --help ohne Usage-Text (u-root), steht deshalb in KNOWN_NO_HELP.

Lauf im leeren Image (Rezept references/minimal-system-probe.md, statischer Bau):

- Ohne --privileged: `mount -t tmpfs tmpfs /mnt/t` -> "operation not permitted",
  Exit 1; `mknod` ebenso. Das ist der fehlende CAP_SYS_ADMIN des Containers,
  nicht der Befehl. Der Befehl nimmt also Rechte ernst.
- Mit --privileged: mount Exit 0, Datei in den tmpfs geschrieben und gelesen,
  umount Exit 0; `mknod /tmp/nk c 1 3` Exit 0, danach `echo x > /tmp/nk` Exit 0
  (die Geraetedatei tut, was sie soll).

Stichproben gegen BusyBox 1.37.0 im Alpine-Container, gleiche Aufrufe:

- `mknod /tmp/nk c 1 3`: BusyBox legt `crw-r--r--` an (0666 und Umask 0022),
  akmesh `crw-r-----` (0660 und Umask). Gleiche Geraetenummern, andere Rechte.
- `blkid`: BusyBox druckt je Geraet `"/dev/sdd: UUID=... TYPE=..."`. akmesh
  druckt nur nackte Pfade (`/dev/loop0`, `/dev/sda`) ohne UUID und TYPE - und
  nennt sie auch dann, wenn /dev im Container gar keine Blockgeraete hat, die
  Liste kommt also nicht aus /dev.
- `losetup -f`: BusyBox druckt `/dev/loop0`. u-root-losetup kennt -f nicht:
  "flag provided but not defined: -f", Exit 2.
- Alle drei Abweichungen stehen als eigenes Ticket, weil sie Ausgabeformate
  sind, die Skripte lesen, und nicht nur fehlende Namen.

## sh: Login-Modus, Startdateien und eine Sitzung, die bleibt (22.11.2026, acmesh-4g7)

Befund vorher (am Quelltext, nicht vermutet): `internal/sh` las ohne `-c` die
ganze Standardeingabe bis EOF und fuehrte sie einmal aus; `-i` wurde geparst
und verworfen; Startdateien wurden nicht gelesen. u-root-gosh hilft nicht, sein
interaktiver Teil ist `errNotImplemented`.

Umgesetzt:

- `-l` und `--login` lesen /etc/profile, dann ~/.profile; heisst die Shell
  `bash`, ~/.bash_profile statt ~/.profile (beide zu lesen wuerde die Einrichtung
  doppelt ausfuehren).
- Ein interaktiver Aufruf ohne Login liest `$ENV`, wie POSIX es vorsieht.
- Ein fehlendes Profil ist kein Fehler (ein leeres Image hat keines); `exit` im
  Profil beendet die Sitzung mit dem Exitcode.
- Prompt aus PS1, Vorgabe `# ` fuer root und `$ ` sonst; eine von aussen
  geerbte PS1 wird entfernt; bei unfertiger Eingabe (for/if/heredoc) `> `.
- Zustand bleibt ueber Zeilen: `x=7` in einer Zeile, `echo $x` in der naechsten
  gibt `7`.
- `umask` fehlte in mvdan/sh und wird von jedem /etc/profile aufgerufen; jetzt
  als eingebauter Befehl (oktal, Abfrage und `-p`); Symbolik meldet ehrlich
  "not supported", Windows meldet "not supported on Windows".

Zwei eigene Fehler, die erst die Tests zeigten:

- Ein ganzer `*syntax.File` an `Runner.Run` bedeutet "exit": der Interpreter ist
  danach verbraucht, die naechste Zeile tut nichts. `Runner.Reset()` dazwischen
  "repariert" das nur scheinbar - Reset loescht Variablen, Optionen und das
  Verzeichnis. Richtig ist, die Statements einzeln zu fahren (`runStatements`).
- Der Interpreter puffert stdin fuer eigene Befehle und stiehlt der Sitzung eine
  Zeile; das war zu einem Drittel der Testlaeufe zu sehen. Die Leseschleife
  liest jetzt die Roh-Eingabe, und die Shell bekommt einen leeren Leser.

Belege am gebauten Binary (Linux, 17166563 Bytes, +20480 gegen 17146083;
Windows 17196544, +17920):

- Pipe: `printf 'echo eins\necho zwei\nx=7\necho x=$x\n' | ./akmesh sh -i`
  druckt `# eins`, `# zwei`, dann `# x=7`, Exit 0.
- Mehrzeilig: `for i in a b; do` zeigt `> `, danach `teil a` und `teil b`.
- Echtes Terminal (pty): Prompt `# `, getippte Zeile wird ausgefuehrt, naechster
  Prompt erscheint.
- Login mit dem echten /etc/profile (Alpine): `umask` gibt `0022` und keine
  Fehlermeldung mehr; PATH kommt aus dem Profil.
- Container (alpine, Binary eingebunden): `sh -l -c 'echo "PATH=$PATH"; umask'`
  -> PATH aus /etc/profile, `0022`; ein eigenes ~/.profile im Container setzt
  `MARK=im-container` und das ist in der Sitzung sichtbar.
- Tests: 13 Faelle in internal/sh (Reihenfolge der Profile, .bash_profile,
  fehlendes Profil, exit im Profil, Zeilenschleife, Fehler ueberlebt, PS1,
  Zustand ueber Zeilen, umask in drei Faellen, unbekannte Option).

- `sh --help` und `sh -h` drucken die Hilfe und enden mit 0 (vorher 2: der
  Hilfe-Audit meldete beide Namen zu Recht).
- Gatter: go test gruen, Hilfe-Audit exit 0, Batterie 211 Checks 0 Fehler.

Grenzen, offen als Ticket acmesh-51b: in der Sitzung liest das builtin `read`
nichts, weil die Shell einen leeren Leser bekommt; und `$0` ist in jedem Aufruf
`gosh`, weil der Dispatcher argv[0] setzt - der Login ueber den Namen `-sh` ist
damit nicht erreichbar, `-l`/`--login` ist der Weg.

## login: eine Sitzung als anderer Nutzer (22.11.2026, acmesh-7q7)

Der zweite Teil des Logins: acmesh-4g7 hat der Shell beigebracht, Profile zu
lesen; `login` bringt die Sitzung als den richtigen Nutzer ins richtige
Home-Verzeichnis.

- `login [-f] USER` liest /etc/passwd (Name, UID, GID, Home, Shell) und wechselt
  der Reihe nach: Gruppe, Zusatzgruppen (auf die eine Gruppe gesetzt), dann UID.
  Ein Fehler dabei bricht ab; es gibt keinen Rueckfall auf den aktuellen Nutzer.
- Home-Verzeichnis wird betreten; fehlt es, gibt es eine Warnung und die Sitzung
  startet in /.
- Umgebung: HOME, USER, LOGNAME, SHELL und PATH werden gesetzt, der Rest der
  Aufrufer-Umgebung bleibt, der PATH des Aufrufers ebenfalls (ein Login an der
  Konsole erbt, was getty hatte). Eine geerbte HOME des Aufrufers wird ersetzt,
  nicht verdoppelt.
- Die Shell wird mit `-l` gestartet, wenn sie sh oder bash heisst; damit liest sie
  /etc/profile und dann ~/.profile.
- Ohne `-f` verweigert login die Anmeldung mit einem Satz: in diesem Bau gibt es
  keine Passwortpruefung (kein PAM, kein /etc/shadow-Leser). Ein Login, der
  Anmeldung vortaeuscht, waere schlimmer als einer, der es sagt.
- Windows: der Befehl antwortet "not supported on Windows" (kein /etc/passwd,
  kein setuid), Hilfe mit Exit 0.

Beleg im Container (alpine, eigenes /etc/passwd eingebunden, /sh -> /akmesh):

    /akmesh login -f tester < /dev/null   -> Exit 0
    ls -l /home/tester                    -> proof, Besitzer tester uid 1000
    cat /home/tester/proof                -> "profil von tester"

Das zeigt in einem Lauf: UID/GID-Wechsel, Home als Arbeitsverzeichnis,
Login-Shell gestartet, ~/.profile gelesen - und dass die Datei dem neuen Nutzer
gehoert, nicht root.

Weitere Belege: 7 Tests in internal/login (ID-Wechsel, PATH bleibt, HOME wird
ersetzt, ohne -f verweigert, unbekannter Nutzer, Hilfe); go test gruen;
`scripts/help-audit.sh --check ./akmesh` Exit 0; Batterie 211 Checks 0 Fehler;
`./akmesh.exe login -h` antwortet ebenfalls.

Groesse: Linux 17182947 Bytes (+16384 gegen 17166563), Windows 17198080
(+2048 gegen 17196032).

## login: Passwortpruefung ueber /etc/shadow (23.11.2026, acmesh-7tx)

`login` ohne `-f` prueft jetzt ein Passwort gegen /etc/shadow. Ohne Passwort geht
es nicht weiter, und der Zustand des Kontos wird benannt.

Umgesetzt (internal/login):

- sha512-crypt ($6$) und sha256-crypt ($5$) in reinem Go, internal/login/shacrypt.go.
  Rounds werden gelesen, auf 1000 bis 999999999 begrenzt und im Ergebnis gefuehrt,
  wie glibc es tut.
- Pruefwerte stammen von der Maschine selbst, nicht aus dem Gedaechtnis: sechs
  Hashes von `openssl passwd -6/-5` (OpenSSL 3.5.5) und `perl -e 'print crypt(...)'`
  gegen glibc, darunter rounds=10000, rounds=1400 und die Rundung von rounds=10
  auf 1000. Alle sechs stimmen; je Hash wird auch das falsche Passwort abgelehnt.
- Vergleich in konstanter Zeit (subtle.ConstantTimeCompare).
- Nicht unterstuetzte Formate ($y$ yescrypt, $2$ bcrypt, $1$ md5-crypt, alte
  DES-Hashes) werden als "unsupported" gemeldet, nicht als falsches Passwort.
- /etc/shadow: gesperrt (! oder *), abgelaufen (Feld 8), ohne Passwort und eine
  fehlende Datei haben je eine eigene Antwort.
- Ohne -f: Frage "Password: ", auf einem Terminal ohne Echo (x/term), sonst eine
  Zeile von der Eingabe. Falsches Passwort und unbekannter Name ergeben denselben
  Satz und warten 2 Sekunden (failDelay, im Test auf 0).
- Das Passwort wird auch bei unbekanntem Namen gelesen, damit die Zeit nicht
  verraet, welche Namen existieren.

Befund an einer Bibliothek: github.com/GehirnInc/crypt (MIT, reines Go) rechnet
$6$/$5$ ohne rounds korrekt, schreibt bei "rounds=" aber ein doppeltes `$` und
einen anderen Hash:

    $6$rounds=10000$roundsalt$$ZJS34DsPMrYafh0uQ9RwBlcJF2Q9pr/...   (falsch)

Deshalb eigene Implementierung, keine neue Abhaengigkeit: go.mod ist wieder ohne
Fremdmodul. Der erste Versuch war ausserdem selbst falsch (P und S wurden auf ihre
Laenge gekuerzt statt so oft geschrieben, wie ihre Laenge ist; der letzte
Base64-Block nahm Byte 0 statt einer Null) - die Pruefwerte haben beides gefunden.

Belege am gebauten Binary (Linux 17195235 Bytes):

- Container, Alpine, eigenes /etc/passwd und /etc/shadow mit $6$-Hash:
  `echo falsch | akmesh login tester` -> Exit 1, "incorrect name or password",
  Laufzeit rund 2 Sekunden (gemessen: 2,594 s fuer beide Laeufe zusammen).
  `echo geheim | akmesh login tester` -> Exit 0, Shell startet als tester,
  ~/.profile schreibt /home/tester/proof mit "profil von tester".
- Echtes Terminal (pty): das Passwort wird nicht gespiegelt (Echo aus), danach
  startet die Sitzung.
- Tests: 12 Faelle in internal/login (Pruefwerte, unbekannte Formate, richtiges
  und falsches Passwort, Sperre, Ablauf, kein Echo-Pfad im Test, Hilfe).
- Gatter: go test gruen, Hilfe-Audit Exit 0, Batterie 211 Checks 0 Fehler,
  Windows meldet "login: not supported on Windows".

## sh: zwei Reste aus dem Login (23.11.2026, acmesh-7tx)

Beim Login auf einem Terminal fielen zwei Fehler auf, beide behoben:

- `sh -l` war auf einem Terminal nicht interaktiv: die Startdateien liefen mit
  der Sitzungs-Eingabe als stdin, und ein Profil, das stdin liest, leerte sie.
  Jetzt bekommt die Shell bei interaktivem Aufruf von Anfang an einen leeren
  Leser; die Zeilenschleife liest die Roh-Eingabe.
- Ein Profil, das PS1 auf "\[..\]\u@\h:\w\$" setzt, wurde woertlich angezeigt.
  expandPrompt setzt jetzt \u, \h, \w, \W, \$, \n und \\ um und entfernt die
  \[..\]-Marker. Vorher: "\\033]0;golang \\w\\a\\h:\\w\\ngolang \\$". Nachher:
  "033]0;golang /tmpaHOST:/tmp\ngolang #".

## Systempaket 2: ip und dhclient (23.11.2026, acmesh-iey)

ip ist mit 26 Aufrufstellen der zweithaeufigste fehlende Befehl gewesen
(ip link set, ip addr add, ip route add in /etc/init.d und /lib/rc), dhclient
fehlte fuer Adressen und /etc/resolv.conf im leeren Image. Beide kommen jetzt aus
u-root mit, als Linux-only markiert (`linux: ip dhclient` in scripts/cmds.txt).

Bauaenderung: `ip` liegt in u-root unter cmds/core, `dhclient` unter cmds/exp.
`scripts/build-bb.sh` sucht ein cmds.txt-Namenspaket jetzt in core und dann in
exp und bricht mit einer Meldung ab, wenn der Name in keinem von beiden steht -
vorher wurde blind `./cmds/core/$c` gebaut.

Groesse (gemessen):

Gemessen mit der `report:`-Zeile von scripts/build-bb.sh:

- Linux dynamisch: 17.5 MiB (18338019 Bytes), dynamically linked, stripped.
  Vorher 17195235 Bytes, also +1142784 Bytes (1,09 MiB); das ist der Preis von
  netlink.
- Linux statisch (CGO_ENABLED=0): 17.4 MiB (18276476 Bytes), statically linked,
  stripped. Nur dieser Bau laeuft im leeren Image.
- Windows: 16.4 MiB (17200128 Bytes), Windows PE, stripped; unveraendert, `ip`
  und `dhclient` fehlen dort (`./akmesh.exe gibtsnicht` nennt keinen der beiden
  Namen).

Belege im leeren Image (localhost/local/empty, --privileged, /proc eingebunden,
sonst keine Werkzeuge):

    ip link show                       -> lo und eth0 mit MTU, Zustand, MAC
    ip addr show lo                    -> 127.0.0.1/8, ::1/128

und in einem Lauf, also mit bestehendem Netns (die Befehle der Skripte):

    ip addr add 10.42.0.2/24 dev eth0   -> Exit 0, Adresse erscheint in addr show
    ip route add 10.99.0.0/16 dev eth0  -> Exit 0, Route erscheint in route show
    ip link set eth0 down / up          -> beide Exit 0

dhclient:

- startet, zaehlt die Schnittstellen auf, versucht DHCPv4 und DHCPv6
  (`dhclient -timeout 3 lo` im Container).
- schreibt /etc/resolv.conf: die Pfadkonstante ist ResolvConfPath =
  "/etc/resolv.conf", geschrieben in pkg/dhclient.WriteDNSSettings (0o644).
- Echter Lease, gemessen in einem eigenen podman-Netz (10.89.5.0/24,
  --disable-dns, dnsmasq als DHCP-Server in einem Nebenkontainer):

      /akmesh dhclient eth0   (im leeren Image, --cap-add NET_ADMIN NET_RAW)
      -> "Configured eth0 with IPv4 DHCP Lease IP 10.89.5.127/24"
      -> ip addr show eth0: inet 10.89.5.127/24
      -> /etc/resolv.conf:  "nameserver 10.89.5.2"

  Damit ist auch der resolv.conf-Teil von Stufe 3 im leeren Image belegt.
- Befund 1: ohne Lease endet dhclient mit Exit 0. Ein Skript, das auf den
  Exitcode schaut, haelt das fuer Erfolg.
- Befund 2: nach einem Lease laeuft dhclient weiter (Erneuerung, wie dhclient -d)
  und endet nicht von selbst; `-timeout 10` hat ihn nicht beendet, erst ein
  aeusseres `timeout 12` tat es. Ein Skript, das dhclient direkt aufruft,
  blockiert also. Beide Befunde in acmesh-er3.

Weitere Abweichung gegen iproute2: u-root druckt bei fehlender Angabe `<nil>`,
zum Beispiel `brd <nil>` in addr show und `src <nil>` in route show.

Gatter: go build und go vet gruen, `internal/cmdlist` gruen (ip und dhclient in
der Gruppe Network), Hilfe-Audit Exit 0 (`ip -h` und `dhclient -h` antworten),
Batterie 211 Checks 0 Fehler.

## u-root-Abweichungen behoben: ip und dhclient (23.11.2026, acmesh-er3)

Drei Abweichungen, alle als Patches in scripts/patch-uroot.sh (gleiche zwei
Waechter wie bei chmod: neuer Text schon da -> Schritt faellt aus, alter Text
fehlt -> Bau bricht ab).

1. ip druckte fehlende Angaben als `<nil>`: `brd <nil>` in addr show,
   `src <nil>` in route show und `via <nil>` bei einer Default-Route ohne
   Gateway. Jetzt entfaellt das Feld wie bei iproute2.
2. dhclient endete ohne Lease mit Exit 0. Jetzt Exit 2, wie GNU dhclient
   ("no working leases"). Gemessen im leeren Image ohne DHCP-Server:

       /akmesh dhclient -4 -timeout 3 -retry 1 eth0
       -> "Could not configure eth0 for IPv4: ... no matching response packet"
       -> rc=2

3. dhclient kannte -4 und -6 nicht (iproute2 schon), und ein Aufruf ohne sie
   wartete zusaetzlich auf DHCPv6, was wie ein Haenger aussah. Beide Flags sind
   jetzt da; mit -4 kehrt der Aufruf zurueck, sobald der IPv4-Lease steht.

Beleg mit echtem Lease (eigenes podman-Netz, dnsmasq als Server):

    /akmesh dhclient -4 eth0   -> rc=0, "Configured eth0 with IPv4 DHCP Lease
                                  IP 10.89.5.102/24"
    /akmesh ip addr show eth0  -> inet 10.89.5.102/24, kein <nil> in der Ausgabe
    /akmesh cat /etc/resolv.conf -> nameserver 10.89.5.2

Der gesamte Containeraluf (dhclient, ip, cat) brauchte 3,5 s.

Nebenbei richtiggestellt: dhclient liegt in u-root unter cmds/core, nicht in
cmds/exp. Die Suche in beiden Verzeichnissen bleibt trotzdem nuetzlich.

Gatter: Linux 17.4 MiB (18276476 Bytes) statisch und gestrippt, Windows 16.4 MiB
(17200128 Bytes) gestrippt, Batterie 211 Checks 0 Fehler, Hilfe-Audit Exit 0.

## sh: read in der Sitzung und $0 (23.11.2026, acmesh-51b)

Beide Reste aus acmesh-4g7 sind behoben.

1. `read` las in der Sitzung nichts. Die Ursache lag nicht im Interpreter, sondern
   im Wrapper: mvdan/sh gibt jedem stdin, der keine *os.File ist, eine Pipe mit
   einem io.Copy-Goroutinen-Helfer (interp/stdin_os.go, newStdinFile). Der Copier
   liest voraus und nimmt der Zeilenschleife die Zeilen. Im Bau war das
   unsichtbar, weil die Schleife selbst gepuffert las.
   Jetzt: bei einem Datei-Deskriptor bekommt die Shell denselben Leser, und die
   Schleife liest ungepuffert Byte fuer Byte (lineReader in internal/sh/sh.go).
   Bei einem echten Terminal oder einer Pipe ist stdin ein *os.File, also der
   Normalfall; ein Nicht-Datei-Leser (Tests) bekommt weiterhin einen leeren
   Leser, sonst liest der Copier die Sitzung leer.

2. `$0` war immer "gosh": mvdan/sh setzt das fest (interp/vars.go, Fall "0").
   Deshalb ein Fork als Patch, nach dem Muster des Go.Sed-Forks: die Aenderung
   liegt in docs/design/patches/sh-dollar-zero.patch, scripts/apply-sh-fork.sh
   spielt sie idempotent in den Modul-Speicher, keine Kopie von Fremdcode.
   Die Shell liest $0 jetzt aus der Umgebungsvariablen "0", die sh.RunAs setzt:
   der Aufrufname, im Login-Fall mit fuehrendem Minus, wie ash es macht.

Belege am gebauten Binary (Linux statisch, 17.4 MiB, gestrippt):

    akmesh sh -c 'echo "0=$0"'          -> 0=sh
    akmesh sh -l -c 'echo "0=$0"'       -> 0=-sh
    printf 'hallo welt\n' | akmesh sh -c 'read a b; echo "A=$a B=$b"'
                                        -> A=hallo B=welt
    pty-Sitzung: "read x", dann "hallo du", dann "echo X=$x"
                                        -> X=hallo du, kein Zeilenverlust,
                                           danach weiter Prompt "# "
    Container mit login -f tester       -> 0=-sh pwd=/home/tester

Tests: TestDollarZeroIsTheInvokedName (sh und -sh) und TestReadReadsInTheSession
(Pipe als *os.File) neu; 16 Tests in internal/sh gruen.

## ps: -u, --ppid, -C und eigene Spaltenkoepfe (23.11.2026, acmesh-rmx)

Neu in internal/proc: Auswahl nach Nutzer (-u/--user, Name oder numerische uid),
nach Elternprozess (--ppid PID[,PID]), nach Kommandonamen (-C NAME, exakt wie
procps, auch als Liste) und eigene Spaltenkoepfe in -o/-eo (feld=KOPF, feld=
laesst den Kopf weg). Mehrere Auswaehler werden mit AND verknuepft; -e/-A
gewinnt gegen einen Filter, wie procps es macht ("ps -e -u root" listet alles).

Dabei aufgefallen und mit korrigiert: die CMD-Spalte der Standardansicht zeigte
die ganze Befehlszeile. procps zeigt dort den Kommandonamen ("sh"), die volle
Zeile nur unter -f, -o cmd und in aux. akmesh folgt jetzt procps.

Vergleich im gepinnten Referenz-Image (debian:stable-slim, procps-ng 4.0.4),
beide mit --pid=host auf demselben /proc:

    Aufruf           procps  akmesh
    ps -u root          39      39      Zeilen ohne Kopf
    ps --ppid 1          5       5
    ps -C sh             4       4
    ps -C nosuchproc     0       0
    Koepfe: "PID TTY TIME CMD" und "PID MEINKOPF" bei beiden gleich benannt

Zwei bewusst gemessene Unterschiede: die Spaltenbreiten sind bei uns enger
(procps polstert PID und TIME breiter), und fuer eine tty, deren Geraet im
Container fehlt, druckt procps "?", wir "pts/0".

Tests: TestSelectByUserPpidAndComm (Name, uid, --ppid, -C, AND-Verknuepfung,
-e gewinnt) und TestCustomHeaderFromO (Kopf ersetzen, Kopf weglassen).

## mknod, blkid und losetup wie BusyBox (23.11.2026, acmesh-u38)

Drei Abweichungen aus acmesh-hdb, alle behoben. Gemessen gegen BusyBox 1.37.0 in
Alpine, auf derselben Maschine, im selben Lauf:

    mknod /tmp/x c 1 3     busybox: crw-r--r--   akmesh vorher: crw-r-----
                           akmesh jetzt: crw-r--r--
    losetup -f             busybox: /dev/loop0   akmesh vorher: Exit 2
                           akmesh jetzt: /dev/loop0
    blkid /dev/loop0       busybox: /dev/loop0: UUID="11112222-3333-4444-5555-666677778888" TYPE="ext4"
    (8 MiB ext4, mkfs.ext4)akmesh jetzt: dieselbe Zeile

Was dafuer gemacht wurde:

- mknod: Patch in scripts/patch-uroot.sh, 0660 -> 0666 (BusyBox nimmt 0666 ohne
  Umask weg); ein Geraeteknoten ist damit auch fuer Nicht-root lesbar.
- losetup: Patch ebenso, -f druckt das erste freie Loop-Geraet. Den Weg dorthin
  gibt es in u-root schon (pkg/mount/loop.FindDevice, das der Ein-Argument-Aufruf
  nutzt); es fehlte nur der Schalter.
- blkid: eigener Befehl in internal/blkid statt des u-root-Stubs. Der Stub druckte
  den Pfad und nur dann UUID und TYPE, wenn pkg/mount/block sie zufaellig kannte -
  auf einem gewoehnlichen Geraet also nie. Der eigene Leser prueft die Superblocks
  von ext2/ext3/ext4 (Magic 0xEF53, Unterscheidung ueber EXTENTS/64BIT/HAS_JOURNAL),
  XFS ("XFSB"), vfat (FAT12/16/32-Signatur, Seriennummer als 1234-ABCD) und swap
  ("SWAPSPACE2"), druckt Pfad: UUID="..." TYPE="..." und laesst unbekannte
  Dateisysteme als nackten Pfad stehen. Ein nicht lesbares Geraet gibt Exit 2,
  wie BusyBox. Ohne Argument listet er /sys/class/block.
  Windows meldet ehrlich "not supported on Windows".

Tests: sieben Faelle in internal/blkid (ext2, ext3, ext4, xfs, vfat, swap,
unbekannt, Zeilenformat, Exit 2 bei fehlendem Geraet) mit kuenstlichen
Superblocks; kein Loop-Geraet und kein Root noetig.

Groesse: Linux 17.4 MiB (18284668 Bytes) statisch, gestrippt; Windows 16.4 MiB
(17211392 Bytes), gestrippt. Batterie 211 Checks 0 Fehler, Hilfe-Audit Exit 0.

## cron: gibt es das in unseren Upstreams? (23.11.2026, Vorarbeit zu acmesh-8v3)

Geprueft im gepinnten u-root-Checkout (869f00f): `find . -iname '*cron*'` liefert
nichts, kein Treffer auf "crontab" im ganzen Baum - u-root hat keinen cron.
qiangli/coreutils, das wir fuer einzelne coreutils-Schalter nutzen, ist eine
coreutils-Portierung ohne cron. In go.mod und im Modulcache steht nichts mit cron.

Supercronic (aptible/supercronic, der Container-Cron, den Martin meinte):
Go, MIT, `go 1.27.3`. Brauchbare Pakete: `cronexpr` (Ausdruecke parsen, auch mit
Sekundenaufloesung) und `crontab` (crontab-Dateien lesen). Das Paket `cron` ist
kein allgemeiner Scheduler, sondern ein Laeufer an `crontab.Context` gebunden.

Gemessen in einem eigenen Proberaum, jeweils statisch mit `-s -w` (Bytes):

    leeres Programm mit fmt.Println           1523872   (Grundlast)
    + robfig/cron v3 (MIT, keine Transitives) 1708192   (+184320)
    + supercronic/cronexpr                    1912992   (+389120, zieht logrus)
    + supercronic/cronexpr und crontab        2228384   (+704512)

Dazu in der Modulgraphen von supercronic: prometheus, sentry, fsnotify - sie
landen im Bau der Pakete cronexpr und crontab nicht im Binary (nur logrus),
sie sind aber im Modulgraphen.

## Gruppen im Bau ausschliessen: exclude-group (23.11.2026, acmesh-17s)

Die Befehlsliste hatte schon Gruppen (Documents, Files, System, Network, Shell,
Other) und Profile kannten `exclude` und `keep` je Name. Neu: eine ganze Gruppe
laesst sich in einer Zeile streichen.

    # scripts/profiles/services-off.txt
    exclude-group services

Die Namen dafuer stehen nicht im Shell-Skript, sondern kommen aus der Tabelle
selbst: `internal/cmdlist/cmdlisttool <id>` druckt sie (Namen aus
`internal/cmdlist.cmdlist.go`), `scripts/build-bb.sh` zieht sie von `NAMES` und
`OURS_ALL` ab. Eine unbekannte ID bricht den Bau. Die Dienste (heute `login`,
spaeter getty, crond, syslogd/logger/logread) haben dafuer eine eigene Gruppe
`Services` neben `System`.

Gemessen:

    go run ./internal/cmdlist/cmdlisttool services      -> login
    go run ./internal/cmdlist/cmdlisttool dienste       -> unbekannte Gruppe, Exit 2
    ./scripts/build-bb.sh linux services-off
      -> "profile services-off: excluding groups services"
      -> report: akmesh-services-off is 17.4 MiB (18284668 bytes), statically linked, stripped
    ./akmesh-services-off login    -> command is not present in akmesh: login
    ./akmesh-services-off          -> Ueberschriften ohne "Services"
    ./akmesh                       -> " - login" steht in der Liste
    ./akmesh                       -> Batterie 211 Checks, 0 Fehler
    akmesh.exe                     -> 109 Befehle (unveraendert), login meldet
                                      "not supported on Windows"

Die Groesse bleibt gleich, weil `login` im Verhaeltnis zum Binary klein ist; die
Wirkung ist die fehlende Strecke und die fehlende Zeile in der Liste, nicht die
Groesse. Die vollen Groessen: Linux 17.4 MiB (18284668 Bytes) statisch, Windows
16.4 MiB (17211392 Bytes), beide gestrippt.

## Image-Bau: scripts/make-image.sh (23.11.2026, acmesh-35q)

Ein Skript baut das Image, damit das Probe-Image nicht mehr von Hand entsteht.
Statisch bauen, Symlink-Baum, tar, `podman import` - kein Dockerfile, weil die
Befehlsliste dann ein zweites Mal dastehen wuerde.

Eine Quelle fuer die Namen: das Binary druckt seine Befehle, wenn man es mit
einem unbekannten Namen aufruft. Das Skript liest genau diese Liste (Waechter:
bricht ab, wenn weniger als 50 Namen kommen) und legt fuer jeden einen Symlink
auf /bin/akmesh. Ein neuer Befehl ist damit beim naechsten Lauf im Baum.

Im Image: /bin/akmesh, 116 Symlinks, /etc/passwd, /etc/group, /etc/hosts,
/etc/resolv.conf, /etc/profile, /etc/ssl/certs/ca-certificates.crt vom Host
(oder eine Warnung), /tmp mit 1777, leere /proc /sys /dev /root /home. /dev und
/proc fuellt die Laufzeit - mdev und udev gibt es in diesem Binary nicht. /run
legt der Runtime an.

Abnahme aus dem Ticket, woertlich:

    $ podman run --rm akmesh:latest sh -c 'ls /; printf "b\na\n" | sort'
    bin dev etc home proc root run sys tmp
    a
    b

Keine Bind-Mounts, kein PATH-Gebastel: PATH=/bin steht als ENV im Image,
CMD ist /bin/sh.

Weitere Pruefungen aus dem Skript (alle Exit 0): uname -s -> Linux,
head -1 /etc/passwd -> root:x:0:0:root:/root:/bin/sh, date -> 2026-11-23,
awk -> 2, grep -c -> 1, `ps -e | wc -l` -> 4 (also sieht ps den eigenen Prozess).

Zahlen:

    Image                18.6 MB (localhost/akmesh:latest)
    Binary im Image      17.4 MiB (18284668 Bytes), statisch, gestrippt
    Symlinks in /bin     116
    5 Container-Starts   400 ms je Start (Runtime enthalten, Wandeuhr, bash EPOCHREALTIME)
    50 x /bin/true      16.45 ms je Ausfuehrung in EINEM Container
                        (Seiten des 17.4-MiB-Binaries kommen dazu)

Methode der beiden Zeiten: `EPOCHREALTIME` aus bash um die podman-Aufrufe; ohne
bash ueberspringt das Skript die Messung, weil `date +%s%N` hier nur Sekunden
gibt (busybox) und die frueheren "0 ms" genau daran lagen.

## Batterie gegen akmesh.exe (23.11.2026, acmesh-696)

Die Batterie lief erstmals gegen das Windows-Binary, aus der WSL-Shell, ohne
wine:

    ./scripts/test-akmesh.sh ./akmesh.exe    -> 189 checks, 0 failures
    ./scripts/test-akmesh.sh ./akmesh        -> 211 checks, 0 failures

Der Unterschied sind 22 Checks, die fuer .exe uebersprungen werden. Um das nicht
zu schaetzen, wurde eine Kopie des Skripts instrumentiert (jeder Check schreibt
seinen Namen in eine Datei), beide Ziele liefen und die Namenslisten wurden
verglichen. Klassen der uebersprungenen Checks:

- Rechte-Bits (6): chmod-plusx-bit, chmod-recursive-mode, chmod-verbose,
  cp-archive-mode, stat-mode, touch-stamp-year. Windows hat ACLs statt
  POSIX-Modi; `stat -c %a` und `ls -ld` zeigen dort nichts Vergleichbares.
- Landlock-Policy (13): policy-active, -read-inside, -write-inside,
  -write-only-inside-allowed, -blocks-read, -blocks-write, -blocks-network,
  -no-outside-file, -write-only-outside-denied, -check-denied, -shows-source,
  -network-message, -broken-refused. Statt ihrer laeuft auf Windows ein Check,
  der prueft, dass die Policy ehrlich abgelehnt wird (policy-refused).
- tracedeps (3 Linux, 1 Windows): ptrace gibt es nur unter Linux/amd64; auf
  Windows prueft tracedeps-says-no-windows die ehrliche Meldung.
- sh-pipe (1): der Check pipet sort, uniq und wc ueber PATH; ein
  Windows-Prozess wuerde dort die Windows-Werkzeuge nehmen. Absolut aufrufen
  geht nicht, weil ein .exe die POSIX-Pfade der Batterie nicht aufloest.

Nebenbefund, behoben: scripts/test-akmesh.sh hatte keinen Shebang. Aus einer
Shell gestartet ging es trotzdem (die Shell faellt bei ENOEXEC auf sh zurueck),
aber `timeout ./scripts/test-akmesh.sh ...` endete mit "Exec format error".
Jetzt steht `#!/bin/sh` in Zeile 1, und der Aufruf ueber timeout laeuft
(211 checks, 0 failures).

Zaehlweise: 211 ist die Zahl der Check-Aufrufe, policy-check-allowed steht
zweimal im Skript (zwei Zustaende, ein Name), deshalb 210 verschiedene Namen.

Kein Produktdefekt gefunden: alle Abweichungen sind Plattformgrenzen, die das
Skript schon benennt. Fuer Windows sind es 109 statt 116 Befehle (dhclient, ip,
losetup, mknod, mount, strace, umount fehlen), und login/blkid melden dort
ehrlich "not supported".

## init als PID 1 (23.11.2026, acmesh-b97)

Eigener Befehl internal/akinit (kein u-root-Fork: dessen init startet eine Liste
einmal, erntet nur beim eigenen Ende und ignoriert SIGTERM wie jeder PID 1).
Inittab im BusyBox-Format `id:runlevels:action:command` mit den Aktionen
sysinit, wait, once, respawn, shutdown; unbekannte Aktion oder leeres Kommando
brechen mit Zeilennummer ab. Reaping per SIGCHLD + Wait4(-1, WNOHANG), Signale
werden an die Prozessgruppe der Kinder weitergegeben, nach 3 s Grace SIGKILL,
respawn mit wachsender Pause (100 ms bis 5 s), damit ein sterbender Dienst keine
Fork-Bombe wird. Ohne /etc/inittab laeuft der uebergebene Befehl einmal und sein
Status ist der Exit-Code.

Beweis im Image (static build, 117 Namen, /etc/inittab per Bind-Mount):

    podman run -d -v inittab:/etc/inittab:ro akmesh:latest /bin/init
    /proc/1/comm                        -> init
    ps -e                               -> 1 init, sh, ps, sh, sleep; keine Z-Zeile
    Zombies (Z-Zeilen)                  -> 0          (drei once-Dienste endeten vorher)
    respawn-Zaehler /tmp/runs           -> 5 Laeufe in 3 s bei sleep 0.3
    podman logs                         -> init-start, "exited with 0" je Dienst, init-stop
    podman stop -t 10 (unser init)      -> 167 ms, Container-Exit 0
    podman stop -t 10 (busybox sleep    -> 10133 ms, Container-Exit 137
      als PID 1, ohne init)

Die letzte Zeile ist der Punkt des Tickets: ohne Init laeuft jeder Stop in die
10-Sekunden-Frist und endet mit SIGKILL; mit init ist es ein sauberes Ende in
unter einer Sekunde (Vorgabe war "unter einer Sekunde").

Tests (7, alle gruen): Inittab-Parser samt Abweisungen, Exit-Code-Durchreichung,
sysinit vor den Diensten, respawn startet neu, drei endende Kinder hinterlassen
keine Z-Zeile (direkt aus /proc gezaehlt), Backoff wartet bei Dauersterben.

Groessen: Linux dynamisch 17.5 MiB (18374883 Bytes), statisch 17.5 MiB
(18313340 Bytes), Windows 16.4 MiB (17213440 Bytes), alle gestrippt. Windows
meldet ehrlich "not supported on Windows (no PID 1; services belong to the SCM)".

Batterie 211 Checks 0 Fehler, Hilfe-Audit Exit 0, init erscheint in der Gruppe
Services.

## crond: Zeitjobs im Container (23.11.2026, acmesh-qgf)

Eigener Befehl internal/crond. Ausdruecke kommen von robfig/cron v3 (MIT, keine
Transitives), alles andere ist unser Code: crontab-Dateien, Umgebung, Neustart per
SIGHUP, Jobs starten und ihre Ausgabe.

Format: Vixie/BusyBox - fuenf Zeitfelder, dann das Kommando, dazu @hourly,
@daily, @weekly, @monthly, @yearly, @reboot und @every DAUER. Kein Sekundenfeld:
"0 0 * * * 5 echo x" laesst sich nicht von einer Zeile mit Sekundenfeld
unterscheiden, und Raten verschiebt Jobs stillschweigend. Subminuetig geht ueber
"@every 10s", das der Ausdrucksparser versteht.

Verhalten: Umgebung der crontab wird an den Job vererbt (auch das, was supercronic
auszeichnet), Ausgabe geht unveraendert nach stdout/stderr, je Job eine Zeile
"start" mit Zeit und Kommando und "end" mit Exit-Code. Ein Job, der noch laeuft,
wird nicht doppelt gestartet. Ein falscher Ausdruck wird mit Datei und Zeile
gemeldet und nicht still uebergangen. Jobs laufen durch unsere eigene Shell
(<binary> sh -c ...), damit dieselbe crontab auch unter Windows gilt, wo es kein
/bin/sh gibt. SIGTERM stoppt die Jobs (Prozessgruppe, 2 s Gnade), SIGHUP liest
die Dateien neu - auch eine neu abgelegte Datei in /etc/cron.d.

Gemessen im Image (akmesh:latest, 118 Namen):

    crond: 3 job(s) from /etc/crontab and /etc/cron.d
    /tmp/ticks nach 13 s        reboot, tick, tick   (@reboot einmal, @every 5s zweimal)
    Log                         "start echo tick >> /tmp/ticks" / "end ... (exit 0)"
    Datei job2 nach dem Start   + SIGHUP -> "crond: reloading", "3 job(s) after reload",
                                Zaehler nachgeladen 2 -> 4
    podman stop -t 10           154 ms, Container-Exit 0

Beim ersten Anlauf war der Reload blind: die Dateiliste wurde beim Start
festgehalten, eine neue Datei in /etc/cron.d wurde nie gesehen. Behoben (Dateien
und Verzeichnis getrennt, Verzeichnis bei jedem Reload neu gelesen) und mit
TestReloadSeesANewFileInTheDirectory festgenagelt; ein doppelter Pfad (-c zeigt
in dasselbe Verzeichnis) wird entdoppelt, sonst liefe jeder Job zweimal.

Tests (9): Parser mit Kommentaren, Variablen, Descriptors und Zeilennummern;
Abweisungen; Trennung von Zeit und Kommando; Exit-Code und Start/End-Marker;
vererbte Umgebung; falscher Ausdruck mit Zeile; @every wird terminiert; cron.d
ueberspringt Punktdateien und Sicherungen; Reload sieht neue Dateien.

Groessen: Linux statisch 17.5 MiB (18382972 Bytes), das sind +69632 Bytes gegen
den Bau ohne crond (18313340); Windows 16.5 MiB (17310720 Bytes), +97280 Bytes.
Beide gestrippt. Lizenzpruefung: 20 Module, alle verwendbar.

## syslogd, logger, logread (23.11.2026, acmesh-g7n)

Drei Befehle, eine Umsetzung (internal/syslog, je Befehl ein duennes Paket und
cmd-Einstieg). Format RFC 3164, wie BusyBox und jeder /dev/log-Schreiber es
erzeugt. syslogd legt die Zeile so ab, wie sie ankam - was logread zeigt, ist
das, was das Programm geschickt hat.

- syslogd: unixgram-Socket (Standard /dev/log, 0666), Datei -O (Standard
  /var/log/messages), Rotation bei -s Bytes nach NAME.0 (eine Sicherung, wie
  BusyBox' -s), uebriggebliebene Socket-Datei wird entfernt, aber nur wenn sie
  wirklich ein Socket ist; SIGTERM raeumt Socket und Datei auf.
- logger: -t TAG, -p FACILITY.LEVEL (auch Level allein oder Zahl), -s (zusaetzlich
  stderr), -S SOCKET; ohne Argument gehen die Zeilen von stdin raus, eine je
  Zeile.
- logread: -O FILE, -n ANZAHL, -f folgt; mit -f kommt erst der Bestand, dann die
  neuen Zeilen - das ist, was BusyBox' logread -f tut.
- Windows: kein /dev/log, also keine Socket-Fassade. logger schreibt mit -O FILE
  direkt in eine lokale Datei, logread liest sie, syslogd meldet ehrlich
  "not supported on Windows (no /dev/log; use logger -O FILE)". Nichts wird beim
  Host registriert.

Beweis im Image:

    /bin/syslogd -O /tmp/log/messages -s 2048 & ... logger -t probe -p local0.info "hallo welt"
    logread -O /tmp/log/messages
    <134>Nov 23 12:29:52 probe[20]: hallo welt
    <27>Nov 23 12:29:52 probe[25]: fehler text      (daemon.err = 3*8+3)

    Rotation, 120 Zeilen bei -s 2048:  messages 912 Bytes, messages.0 2033 Bytes
    (je Rotation eine Sicherung), logread -n 1 zeigt die letzte Zeile.

    logread -f:  erst "alt  vor dem folgen", dann "live  waehrend des folgens"
    - also Bestand plus Nachlauf, wie bei tail -f.

    Unter init (Inittab: syslogd und ein Ticker als respawn): ps zeigt init,
    syslogd und den Ticker, logread -n 3 gibt drei ticker-Zeilen im 2-Sekunden-Takt,
    podman stop -t 10: 210 ms, Container-Exit 0.

    Windows: akmesh.exe logger -O /tmp/winlog.txt -t wintest -p local0.warning
    "hallo von windows" -> <132>Nov 23 13:32:26 wintest[10028]: hallo von windows,
    logread liest sie, syslogd verweigert, logger ohne -O verweigert mit Hinweis.

Bewusste Abweichung zu BusyBox: logread liest die Datei, nicht den
Shared-Memory-Ring. BusyBox' Ring lebt nur, solange syslogd laeuft; eine Datei
ueberlebt einen Neustart und ist mit jedem Werkzeug lesbar.

Tests (7): Prioritaeten (Namen, Zahlen, Fehlerfaelle), Format (Tag, PID,
Leerzeichen vor Tageszahl, kein Umbruch in der Zeile), normalizeLine, Rotation
(Datei bleibt unter der Grenze, Inhalt in .0), logger ueber einen echten Socket
(Prioritaet, Tag, PID im Datagramm), logger liest stdin zeilenweise, logread -n.

Groessen: Linux statisch 17.6 MiB (18423932 Bytes, +40960 gegen den Bau mit crond
18382972), dynamisch 17.6 MiB (18485475), Windows 16.5 MiB (17335808, +25088).
Alle gestrippt. Befehle: Linux 121, Windows 114. Batterie 211/0, Hilfe-Audit 0,
Lizenzpruefung 20/20.

## Aufpasser-Logging (23.11.2026, acmesh-17s)

internal/supervise haengt sich zwischen Dienst und seine Ausgabe: es reicht jede
Zeile unveraendert an das eigene stdout bzw. stderr weiter (podman logs und die
Konsole sehen alles) und schickt sie zusaetzlich nach syslog. stdout geht als
info (PRI 14), stderr als err (PRI 11) raus, damit logread Daten nicht als Fehler
zeigt. Tag ist das Programm des Dienstes: kind.sh, ticker, selbst.

Drei Modi, geschaltet mit AKMESH_SUPERVISE: dup (Standard, durchreichen UND
weiterleiten), forward (nur weiterleiten), pass (nur durchreichen, auf den echten
Deskriptoren, nichts wird gelesen). Ein unbekannter Wert ist ein Fehler und kein
stilles Standardverhalten. init und crond nutzen denselben Code, jedes Kind hat
eine eigene Zeile, kein Kind muss etwas dafuer tun - auch fremde Binaries sind
abgedeckt.

Regeln aus dem Ticket, alle gehalten: eine Roehre, die nicht mehr abnimmt, wirft
Zeilen weg und zaehlt sie, das Kind laeuft weiter (gemessene Grenze unten);
Teilzeilen am Ende kommen raus; Zeilen ueber 4096 Bytes werden gekuerzt und mit
"(gekuerzt)" markiert; der Exit-Code des Kindes bleibt, was er war; ein Kind, das
selbst per logger schreibt, ergibt genau eine syslog-Zeile.

Beweis im Image (Inittab: syslogd, ein Kind mit 2x stdout und 3x stderr, ein
logger-Kind, ein Kind mit Exit 7):

    podman logs        eins / zwei-auf-stderr / drei / vier-auf-stderr /
                       fuenf-auf-stderr   (alle fuenf durchgereicht)
    logread            <14> kind.sh: eins
                       <14> kind.sh: drei
                       <11> kind.sh: zwei-auf-stderr
                       <11> kind.sh: vier-auf-stderr
                       <11> kind.sh: fuenf-auf-stderr
                       <13> selbst: durch logger        (genau einmal)
    init-Log           init: /bin/sh -c 'sleep 1; exit 7' exited with 7
    podman stop -t 10  219 ms / 462 ms in zwei Laeufen, Container-Exit 0

Grenze bei totem Socket, gemessen im Test (Socket aufgemacht und nie gelesen,
500 Zeilen): 278 Zeilen nahm der Socket-Puffer noch an, 217 wurden verworfen und
gezaehlt, das Kind lief in 0 ms durch. Der Aufpasser blockiert also nie, er
verliert im Extremfall Zeilen - und sagt es.

Zwei Fehler beim Beweis gefunden und behoben:
1. Der Sink wurde beim Start von init angelegt; /dev/log gab es da noch nicht,
   also wurde gar nicht weitergeleitet. Jetzt wird die Verbindung beim ersten
   Satz aufgebaut.
2. Danach fehlte die allererste Zeile des ersten Dienstes, weil syslogd noch
   startete. Jetzt versucht der Sink es fuenfmal im Abstand von 100 ms, bevor er
   eine Zeile aufgibt.

Der Preis steht im Ticket und hier: ein Kind sieht eine Roehre statt eines
Terminals, manche Programme schalten dann Farbe ab oder puffern anders. Dafuer
gibt es den Modus pass.

Tests (8): Dup reicht durch und leitet weiter (2x info, 3x err), forward bleibt
still, Teilzeile kommt raus, lange Zeile wird gekuerzt, Exit-Code, voller Sink
blockiert nicht, toter Socket blockiert nicht, AKMESH_SUPERVISE wird gelesen und
ein Tippfehler abgelehnt.

Groessen: Linux statisch 17.6 MiB (18440316 Bytes, +16384 gegen g7n 18423932),
Windows 16.5 MiB (17348608, +12800), gestrippt. Batterie 211/0, Hilfe-Audit 0,
Lizenzpruefung 20/20, 121 Befehle Linux / 114 Windows.

## getty: Login auf der Konsole (23.11.2026, acmesh-bu1)

internal/getty oeffnet das Terminal, druckt /etc/issue, fragt nach dem Namen und
uebergibt die Sitzung an internal/login im selben Prozess (kein exec auf
/bin/login, damit dieselbe Policy gilt und das Image keine zweite Datei braucht).
Eine Sitzung pro Lauf, wie agetty und BusyBox: nach dem Logout endet getty, und
init startet es per respawn neu. Eine getty, die in sich selbst schleift, wuerde
ein kaputtes Terminal ewig behalten.

Issue-Escapes: \n Hostname, \l Terminalname, \t Uhrzeit, \d Datum, \\ Backslash;
ein unbekannter Escape bleibt sichtbar stehen, damit ein Tippfehler auffaellt.
Ohne -f wird /etc/issue gelesen, ein fehlendes Issue ist kein Fehler. -t TTY oeffnet
ein Geraet (Fehler, wenn es nicht aufgeht - kein stiller Rueckfall auf stdin);
ohne -t wird stdin genommen, wenn es ein Terminal ist.

Beweis im Image (Testkonto root mit openssl passwd -6 gehasht, /etc/passwd und
/etc/shadow per Bind-Mount):

    printf 'root\ngeheim\nid -un; pwd\nexit\n' | podman run -i -t --rm ... /bin/getty
    17415ab10872 (akmesh) tty        <- Issue aus dem Image, \n und \l ersetzt
    17415ab10872 login: root
    Password:                        <- kein Echo
    # root
    /root

    falsches Passwort:
    Password:
    login: incorrect name or password
    logout (exit 1)

    unter init mit 'g::respawn:/bin/getty' und stdin /dev/null (Terminal sofort zu):
    init-Log zeigt fuenfmal "/bin/getty exited with 0" in 3 Sekunden, also
    startet init getty nach jedem Ende neu (mit Backoff).

Windows: "getty: not supported on Windows (no console login to own)" - eine
Konsolenanmeldung gehoert dem Sitzungsmanager des Hosts, und den fasst dieses
Projekt nicht an.

Tests (4): Issue-Escapes inkl. unbekanntem Escape, Frage nach dem Namen mit
verworfener Leerzeile und Uebergabe an login, Ende bei geschlossenem Terminal mit
Exit 0, nicht oeffenbares TTY ist ein Fehler.

Im Image neu: /etc/issue mit "\n (akmesh) \l", damit ein Login-Prompt zeigt, wo
man ist.

Groessen: Linux statisch 17.6 MiB (18448508 Bytes, +8192 gegen 17s 18440316),
Windows 16.5 MiB (17351168, +2560), gestrippt. Befehle: 122 Linux / 115 Windows.
Batterie 211/0, Hilfe-Audit 0, Lizenzpruefung 20/20.

## Image mit trivy gescannt (23.11.2026)

Werkzeug: trivy 0.68.2 lokal auf Alpine 3.16. Vorgehen, weil das Image nur ein
statisches Go-Binary ohne Distribution ist: `podman save` in eine tar, dann
`trivy image --input`. Ein Scan der Verzeichnisse waere dasselbe Ergebnis, die
tar zeigt aber genau das, was podman gespeichert hat. Das Skript dafuer ist
scripts/scan-image.sh (exportiert, scannt, unterdrueckt anhand .trivyignore).

Erster Lauf, Stand d813888 (go1.27.1, x/crypto v0.58.0):

    Total: 20 (UNKNOWN: 1, LOW: 1, MEDIUM: 11, HIGH: 7, CRITICAL: 0)
    stdlib go1.27.1   CVE-2026-111943 crypto/x509 MITM (Fix 1.27.3)
                      CVE-2026-97032, CVE-2026-97054 net/http DoS (Fix 1.27.4)
                      CVE-2026-56857 os: Windows junction traversal (Fix 1.27.2)
    golang.org/x/net  CVE-2026-78661 (Fix 0.62.0)
    golang.org/x/crypto GO-2026-5932 openpgp (unmaintained; Fix-Pseudoversion)
    u-root            CVE-2020-7665, CVE-2020-7669

Behoben:

- `go mod edit -go=1.27.4` und neu gebaut: `go version -m akmesh` sagt
  go1.27.4. Das raeumt alle stdlib-CVEs ab (7 HIGH und 11 MEDIUM waren
  ueberwiegend net/http, x509, os).
- golang.org/x/net auf v0.62.0, golang.org/x/crypto auf
  v0.58.1-0.20261009181718 (die im Advisory genannte Fixversion). openpgp wird
  nicht importiert (wir nutzen cryptobyte, chacha20, chacha20poly1305), die
  Aenderung ist trotzdem gratis.

Zweiter Lauf, gleiches Image neu gebaut:

    Total: 3 (UNKNOWN: 1, HIGH: 2)  -> nach .trivyignore: Total 0, unterdrueckt 2

Die zwei u-root-CVEs sind ein Fehlalarm und stehen mit Begruendung in
.trivyignore: u-root ist an Commit 869f00f6 (17.11.2026) gepinnt, die CVEs sind
in 0.9.0 (2021) behoben. Go schreibt fuer einen lokalen Ersatz aber "v0.0.0", und
diese Version kann trivy nicht einordnen - deshalb meldet es die CVEs fuer jeden
so gebauten Binary. Geprueft mit `--show-suppressed`: es sind genau diese zwei.

Secrets: sauber (--scanners secret, 0 Funde). Groesse unveraendert 17.6 MiB
statisch (18464892 Bytes); go1.27.4 kostet nichts, x/crypto ebenso wenig.
Windows neu gebaut mit demselben Toolchain: 16.6 MiB (17370112 Bytes).

## Bedarfsmessung: welche Werkzeuge fehlen wirklich (23.11.2026, acmesh-y2o)

Gemessen, nicht geschaetzt. Quellen und Umfang, damit die Zahlen einordbar sind:

- Hermes-Sitzungen mit cwd /root/akmesh: 6 Sitzungen, 3210 Nachrichten mit
  Werkzeugaufrufen, davon 2532 terminal-Aufrufe (state.db, nur gelesen).
- Shell-Historie des Hosts: 17589 Zeilen.
- Skripte und Messungen dieses Repos.
- Vergleichsliste: BusyBox 1.37.0, 405 Applets (`--entrypoint /bin/busybox --list`).

Zaehlweise: jeder Aufruf wird an &&, ||, ;, |, $() und ` zerlegt, Heredoc-Koerper
werden vorher entfernt (sonst zaehlt Python- und Go-Code als Befehl), Env-Zuweisungen
und sudo/doas/time/nohup/exec/command abgestreift, nur Namen gezaehlt, die entweder
im PATH liegen oder zu akmesh gehoeren. Shell-Builtins (cd, echo, printf, export,
exit, ...) fallen raus. Ergebnis: 104 verschiedene Befehle, 10224 Vorkommen.

Haeufig gebraucht und vorhanden (Vorkommen, Agent + Historie zusammen):

    head 1727  grep 1422  tail 1180  sed 488  ls 384  cat 360  wc 141
    tr 140    ps 114    cp 112    sleep 111  sh 110  timeout 100
    awk 95    rm 83

Damit ist der Kern bestaetigt: die Pipeline-Werkzeuge sind die, die wirklich laufen.

Fehlend, aber gebraucht - und in BusyBox-Klasse (Kandidaten fuer akmesh):

    Befehl      Agent  Historie  Aufwand  Weg
    od             29        0    M        eigener Bau (hexdump existiert, anderes Format)
    pgrep          16        0    S-M      eigener Bau (internal/proc ist da)
    unzip          10       56    M        eigener Bau (archive/zip)
    openssl        10        1    L        bewusst nicht; nur "passwd -6" ist der Bedarf
    chown           8        5    M        eigener Bau (Login liest passwd/group)
    netstat         5        0    S        u-root cmds/core, nur aufnehmen
    pkill           5        1    S        mit pgrep zusammen
    su              3       11    M        ueber internal/login
    perl            3        0    L        bewusst nicht (Sprache, kein Werkzeug)
    bash           52        3    L        bewusst nicht: GPL, wir haben sh (POSIX)
    passwd          2        0    M        ueber vorhandene sha512-crypt-Krypto
    udhcpc          2        0    -        bewusst nicht, wir haben dhclient
    dpkg/apk        2/3   0/26    -        bewusst nicht: Paketmanager der Distribution
    readelf         2        0    S        u-root cmds/exp, nur aufnehmen
    mkfs.ext4       2        0    L        bewusst nicht (Dateisystem anlegen ist nicht Agentenalltag)
    setsid          1        0    S        Syscall-Aufruf
    sum             1        0    S        kleine Pruefsumme

Fehlend, aber Host-Werkzeug, nicht Shell-Userland - bewusst nicht nachbauen:

    git 923+573, bd 553+32, go 417+438, python3 378, podman 308, gofmt 256,
    busybox 32, trivy 2.

Ein Harness, das akmesh statt einer echten Shell gibt, muss fuer diese Werkzeuge
entweder einen zweiten Weg anbieten oder die Aufgabe ablehnen - sie gehoeren nicht
in die Binary.

Gegen BusyBox gehalten: 91 Namen gemeinsam, 314 BusyBox-Applets fehlen, 31 Befehle
hat akmesh zusaetzlich (die Dokument-Konverter, jq, rg, curl, wget, policy, verify).
"91 gemeinsam" heisst nicht "91 gleich": die Semantik weicht ab (u-root find kennt
kein -maxdepth, head kein -3), das steht in den jeweiligen Abschnitten.

Vorhanden, aber nie gebraucht: 55 Befehle kamen in keiner der beiden Quellen vor.
Nach Pruefung sind davon 14 keine echten Kandidaten (echo, pwd, true, false, kill,
mv, ping, scp, tee, mktemp, wget, jq, yes, df sind Builtins oder anderswo benutzt),
und die 12 Dokument-Konverter plus die fuenf Dienste (init, syslogd, logger, logread,
policy) bleiben, weil ihr Zweck ausserhalb einer Shell-Sitzung liegt. Streichkandidaten
mit Zahl statt Gefuehl: gosh, man, more, shuf, verify (Ticket acmesh-kpp).

## Gegenprobe im Image: wo der Agent ausweicht

Neun Aufgaben im gebauten Image, jede mit dem Befehl, den ein Agent tippen wuerde:

    Aufgabe                              Ergebnis
    Binaerdaten ansehen (od)             od fehlt -> hexdump -C zeigt die Bytes, anderes Layout
    Prozess nach Namen (pgrep)           fehlt -> ps -e -o pid,comm | grep, funktioniert
    Prozess beenden (pkill, kill)        kill <pid> im sh: "kill: unsupported builtin", Exit 2,
                                         Prozess lebt weiter. /bin/kill <pid> geht (rc=0)
    Hintergrund-PID ($!)                 echo $! gibt "g1" statt einer PID (mvdan/sh-Job-ID)
    Rechte aendern (chown)               fehlt, kein Ersatz; chmod geht
    Zip entpacken (unzip)                fehlt, kein Ersatz
    Passwort-Hash (openssl passwd -6)    fehlt, kein Ersatz
    Benutzerwechsel (su)                 fehlt -> login -f root funktioniert
    Rekursive Suche (grep -r)            funktioniert
    Groesse (du -sh)                     "du: unknown option -sh"; du -s -h liefert 248K

Damit sind drei echte Defekte belegt, die keine Bedarfsfrage sind, sondern Fehler:
kill im sh (acmesh-oxw), $! gibt eine Job-ID (acmesh-tms), du ohne kombinierte kurze
Flags (acmesh-7hg). Die uebrigen Luecken sind Tickets der Klasse S bis M.

Grenzen der Messung: sechs Sitzungen sind ein Ausschnitt, die Host-Historie ist nicht
die Zielumgebung, und die Aufnahme eines u-root-Befehls ist noch kein Beweis, dass er
sich wie BusyBox verhaelt. Die Zahlen sagen, wo nachzusehen ist - nicht, dass ein
Befehl deswegen fehlen muss.

## Drei Defekte aus der Bedarfsmessung behoben (23.11.2026)

Alle drei kamen aus der Gegenprobe im Image (acmesh-y2o), nicht aus einer
Vermutung. Jeder hat einen Test, der vorher fehlschlug.

### kill im sh (acmesh-oxw)

mvdan/sh fuehrt kill in seiner Builtin-Liste und antwortet dann "unsupported
builtin"; weil es als Builtin gilt, sucht die Shell auch /bin/kill nicht. Ein
Skript konnte also gar keinen Prozess beenden. Jetzt beantwortet
internal/sh/kill_unix.go den Aufruf im Prozess: -s, -n, -SIGNAME, -9, -0, --,
mehrere PIDs, kill -l mit und ohne Nummer, ESRCH-Meldung wie ash. Unter Windows
sagt es "kill: not supported on Windows (no POSIX signals)".

Beim Testen fiel ein eigener Fehler auf: "kill -0 PID" wurde als negatives
PID-Argument gelesen, also als Prozessgruppe, und raeumte die Testgruppe mit
SIGTERM ab. In kill bedeutet ein fuehrender Strich immer ein Signal; -0 ist
Signal 0. Behoben, vier Tests.

### $! liefert die PID (acmesh-tms)

mvdan/sh vergibt virtuelle Jobs, $! antwortete "g1". Der Fork-Patch
docs/design/patches/sh-bg-pid.patch traegt die Hintergrund-Anweisung ueber den
Context zum Exec-Handler, der die echte PID nach dem Start in eine geteilte Zelle
schreibt; $! wartet kurz darauf, damit "sleep 30 & echo $!" auch ohne sleep
dazwischen stimmt. Zwei Fehler dabei gefunden: erst ging die PID verloren, weil
bgProc als Wert in die Slice kopiert wird (jetzt Zeiger auf die Zelle), dann war
$! zu frueh dran (jetzt Warten auf pidReady).

### du mit kombinierten kurzen Flags (acmesh-7hg)

internal/disk bekommt splitShortFlags: -sh wird wie bei getopt zu -s -h, -d2 zu
-d 2, lange Optionen und "-" bleiben unangetastet. Auch fuer df und free
eingehaengt, weil dort dieselbe Klasse zuschlaegt. Zwei Tests.

### Belege

Am Binary auf dem Host:

    ./akmesh sh -c 'sleep 30 & echo "pid=[$!]"'      pid=[1395474]
    ./akmesh sh -c 'sleep 30 & p=$!; sleep 0.2; kill $p'   kill ok, Prozess weg
    ./akmesh sh -c 'kill -0 $$ && echo lebt'          lebt
    ./akmesh du -sh /etc                              3.1M
    ./akmesh du -s -h /etc                            3.1M   (vorher: unknown option "-sh")
    ./akmesh du -s /etc                               3217   (1K-Bloecke wie BusyBox)

Im gebauten Image (akmesh:latest):

    $! = 7                    (PID im Container-Namensraum)
    kill $! -> kill ok        und danach "ist weg"
    kill -0 $$ -> lebt
    kill -9 $! -> sigkill ok
    kill -l                   alle 31 Signale, je 8 pro Zeile
    du -sh /etc -> 248K, du -s -h -> 248K, du -s -> 248

Windows (akmesh.exe): "kill: not supported on Windows (no POSIX signals)", der
Bau ist gruen, die Batterie laeuft.

### Zwei Umgebungsfehler, die dabei auffielen

- Der Projekt-GOCACHE hatte einen kaputten Eintrag: "could not import
  sync/atomic (open : no such file or directory)". `go clean -cache` reparieren,
  dann baut dieselbe Quelle normal.
- Der Go.Sed-Modulcache stand in einem Mischzustand (alte Datei regexp_akmesh.go
  neben dem aktuellen Patch, Folge: "longestMatcher redeclared"). Modulverzeichnis
  loeschen, `go mod download`, Patch einmal anwenden - danach ist die Suite gruen
  (build-rc 0, alle Pakete ok).

Groessen: dynamisch 18538723 Bytes, statisch 18477180 (+12288 gegen 18464892),
Windows 17375232 (+4096 gegen 17370112); alle gestrippt. 122 Befehle.

## pgrep, pkill und killall (23.11.2026, acmesh-2qr)

Bedarfsmessung: pgrep 16 Aufrufe, pkill 5. killall gab es schon (internal/proc),
aber ohne -w und -l. Neu in internal/proc/pgrep.go, alle drei teilen die
vorhandene /proc-Auswertung aus ps.go (acmesh-mq1: ein Prozessmodell).

Was gebaut ist

- pgrep: -f (ganze Kommandozeile), -x (Muster muss den Namen ganz abdecken),
  -u (Name oder Zahl), -P (Eltern-PID), -n/-o (jüngster/ältester Treffer),
  -l, -a, -c, -d SEP. Muster ist ein regulaerer Ausdruck, Exit 1 heisst "nichts
  gefunden".
- pkill: dieselben Suchschalter, Signal als -SIGNAL, -s SIGNAL oder -9,
  Vorgabe TERM. Der aufrufende Prozess wird nie signalisiert.
- killall: -w wartet, bis der Prozess wirklich weg ist (Grenze 30 s, damit kein
  Agent haengt), -l listet die Signalnamen wie kill -l.

Drei Entscheidungen, die von procps abweichen und warum

- "pgrep -P 123" und "pgrep -u root" ohne Muster gelten und listen alles, was
  der Filter trifft; ein nacktes "pgrep" bleibt ein Fehler (Exit 2). Grund: das
  sind die Formen, die Agents schreiben, und ein Fehler dort kostet mehr als
  eine breitere Antwort.
- -x sieht durch die Endung .exe, weil Windows den Prozess akmesh.exe nennt und
  der Agent akmesh tippt (wie killall es schon machte).
- -u loest eine Zahl ueber die Benutzertabelle auf: pgrep -u 0 und pgrep -u root
  sind dasselbe. Belegt: Host 25 Prozesse fuer beide, im Image 2 fuer beide.

Probe im Image (akmesh:latest, 124 Namen in /bin)

    pgrep -P $$              -> 7 8 (ohne Muster, vorher Fehlermeldung)
    pgrep -u 0 / -u root     -> je 2
    pgrep                    -> "no pattern given", Exit 2
    sleep 30 & pgrep -f "sleep 30"   -> drei Treffer (auch die Shells, deren
                              Kommandozeile das Muster enthaelt - das ist -f)
    pgrep -l -x sleep        -> 32 sleep
    pkill -x sleep           -> Exit 0, danach findet pgrep nichts mehr
    pkill -9 -f "sleep 31"   -> Exit 0
    killall -w sleep         -> Exit 0, danach 0 Prozesse
    killall slee             -> "no process found", Exit 1 (Teiltreffer trifft nicht)

Gefahr, die dokumentiert ist: -f trifft jede Kommandozeile, die das Muster
enthaelt, also auch die Shell, die pkill aufruft. Beim Bau ist genau das
passiert: ein Testlauf mit "pkill -9 -f ..." hat die eigene Prozessgruppe
abgeraeumt. pkill ueberspringt nur sich selbst (wie procps). Die Hilfe von
pkill sagt das jetzt und raet, vorher mit denselben Schaltern pgrep zu benutzen.

Zwei Fallen in der Batterie (beide behoben)

- Unter Windows startet die Batterie eine Kopie namens acmesh-under-test.exe;
  eine Pruefung auf "pgrep -x akmesh" kann dort nicht treffen. Der Name kommt
  jetzt aus $BIN.
- Windows-Ausgaben enden auf CRLF; zwei Pruefungen brauchten tr -d '\r'.

Groessen: dynamisch 18559203 (+20480), statisch 18497660 (+20480), Windows
17398272 (+23040), alle gestrippt. 124 Befehle Linux und Windows.
Batterie 219 Checks Linux, 197 Windows, beide ohne Fehler; Hilfe-Audit 0;
Lizenzen 20/20.

## Fuenf Luecken aus der Bedarfsmessung geschlossen (23.11.2026)

Alle in einem Zug gebaut, jeder mit eigenen Tests. Die Pruefungen liefen am Ende
gegen beide Ziele und im Image.

### acmesh-vgr: netstat, readelf, setsid, sum

netstat (cmds/core) und readelf (cmds/exp) kommen aus u-root, Aufnahme kostet nur
die Zeile in scripts/cmds.txt; netstat ist linux: nur, weil es die Kernel-Tabellen
liest.
setsid ist eigen (internal/setsid): SysProcAttr{Setsid:true}, Exitcode wird
durchgereicht; unter Windows die ehrliche Absage, weil dort ein Prozess nicht mit
seiner Konsole stirbt.
sum ist eigen (internal/bsdsum): BSD-Rotationssumme als Vorgabe, System-V mit -s.
Die Zahlen sind gegen BusyBox 1.37.0 festgeschrieben: "hello
" ergibt 36979 im
BSD-Modus und 542 mit -s, "abc" 16556 und 294.
readelf zeigt eine Besonderheit von u-root: es druckt JSON und kennt -h/-a nicht
(Usage of readelf: bei -h). Das ist eine Upstream-Eigenschaft, keine Luecke hier.

### acmesh-6p8: chown

-R, -h (Symlink selbst), -v, -c, Benutzer und Gruppe als Name oder Zahl, Formen
user:group, user.group, :group. Namen kommen aus /etc/passwd und /etc/group.
Windows: "not supported (no POSIX ownership; access is controlled by ACLs)".
Belegt im Image: chown 12345:12345 setzt beide Zahlen, chown -R :777 setzt nur die
Gruppe und laesst den Besitzer stehen.

### acmesh-2yc: od

-A (d/o/x/n), -t (a, c, dN, oN, uN, xN, f4/f8), -N, -j, -v, Sprungzeile als *.
Zwei eigene Fehler hat der Test gefunden: Hex und Oktal waren nicht mit Nullen
aufgefuellt ("a" statt "0a") und die Adresse hatte Leerzeichen statt Nullen.
Nach dem Fix ist die Ausgabe zeichengenau wie GNU:

    printf "hello\n" | od         0000000 062550 066154 005157 / 0000006
    printf "AB" | od -An -tx1      41 42

### acmesh-f1e: unzip

-l, -d, -o, -q, -p, einzelne Member. Zip-Slip wird entschaerft ("../" wird
entfernt), Rechte und Zeiten bleiben erhalten, verschluesselte Eintraege werden
gemeldet statt halb ausgepackt. Belegt im Image: Liste zeigt Groesse, Datum und
Name, Auspacken liefert "hi" aus hi.txt.

### acmesh-a4d: su, passwd, mkpasswd

su prueft das Kennwort ueber den vorhandenen login-Code, wechselt die IDs und
kann -c; der Exitcode kommt durch (su -c "exit 5" -> 5, su -c "id -u" root -> 0).
passwd fragt zweimal, hasht mit SHA-512 und ersetzt nur das Hash-Feld der
Shadow-Zeile; die neue Datei entsteht daneben und wird umbenannt, damit kein
halbes Shadow-File entstehen kann. mkpasswd erzeugt $6$ und $5$.

Der Hash ist gegen openssl geprueft, zeichengenau:

    mkpasswd -m sha-512 -s salz geheim  =  openssl passwd -6 -salt salz geheim
    mkpasswd -m sha-256 -s salz geheim  =  openssl passwd -5 -salt salz geheim

Zwei Fehler unterwegs, beide behoben und mit Test festgehalten:

- passwd las die beiden Zeilen mit zwei bufio-Readern; bei einer Pipe frass der
  erste die zweite Zeile und passwd endete mit "passwd: EOF". Jetzt ein Reader
  fuer beides, und auf einem Terminal term.ReadPassword.
- Das Image hatte gar kein /etc/shadow. login konnte dort nie pruefen und passwd
  nie schreiben. scripts/make-image.sh legt die Datei jetzt an, Modus 0400, root
  gesperrt ("!"), ein echter Hash kommt ueber AKMESH_ROOT_HASH (z.B. aus
  "akmesh mkpasswd -m sha-512"). Belegt im Image: Datei da, passwd root setzt
  "$6$...", falsches Kennwort ergibt "login: incorrect name or password".

Bekannte Grenze: speist man login ueber eine Pipe, kann der Kennwort-Leser die
naechste Zeile schon gepuffert haben; am Terminal (getty) tritt das nicht auf.

Groessen, alle gestrippt: dynamisch 18956515, statisch 18894972, Windows 17589248.
134 Namen im Image (vorher 124). Batterie 232 Checks Linux, 210 Windows, beide
ohne Fehler; 13 Pruefungen sind neu. Hilfe-Audit 0, Lizenzen 20/20.

## Abgleich gegen GNU: 179 Aufrufe, 67 Abweichungen (23.11.2026)

Methode: dieselben Aufrufe im gepinnten Referenz-Image
(debian:stable-slim @ sha256:cd9f2189b62dc5ce003b22ad8cb109bbc3cef8ddcc8bc13771472a6edeb16980,
coreutils 9.7, sed 4.9, grep 3.11, tar 1.35) und gegen ./akmesh, gleiches
Verzeichnis, gleiche Testdateien; verglichen Exitcode, stdout und ob stderr leer
ist. Sonde: scripts/deviation-probe.py, Testdaten erzeugt sie selbst.
Ergebnis: 132 Aufrufe im ersten und zweiten Durchgang, 47 im dritten, insgesamt
179; davon 67 abweichend. Zeitstempel-Unterschiede (Container UTC, Host CET) sind
abgezogen.

Ohne Befund: head (alle geprueften Formen), sort (11 Formen), cut (7), tr (5),
sed (10), cp/mv/rm/mkdir/ln/chmod/touch (Ergebnisbaum), stat, xargs, timeout,
split, nl, truncate, iconv, grep (-c -l -n -v -o -E -i -r -A -B -q -F -w -h).

Mit Befund, aufgeschluesselt nach Werkzeug und Ticket: docs/abweichungen-gnu.md.

## tail in den GNU-Formen (23.11.2026, acmesh-uzd)

Der Befund aus docs/abweichungen-gnu.md: tail -3, -1, -c, -q und -v endeten mit
"flag provided but not defined", weil u-root tail die Go-flag-Bibliothek benutzt
und Go -3 nicht als Zahl liest.

Gefixt als Patch gegen u-root: docs/design/patches/uroot-tail-gnu.patch, 376
Zeilen, angewendet von scripts/patch-uroot.sh (neue Funktion patch_diff, die
einen Diff idempotent anwendet). Die Lese-Logik von u-root bleibt unberuehrt; neu
sind ein eigener Argumentparser (cmds/core/tail/tail_args.go) und drei Zweige in
tail(): Bytes, von-vorne und die bisherige Zeilenlogik.

Was jetzt geht, gemessen gegen GNU coreutils 9.7 im Referenz-Image, 13 Faelle,
12 vorher abweichend, jetzt alle gleich:

    tail -3 a.txt              alpha beta gamma
    tail -1 a.txt              gamma
    tail -n 3 / -n2            wie GNU
    tail -n +2 a.txt           ab Zeile 2
    tail -c 5 a.txt            letzte 5 Bytes
    tail -c +12 a.txt          ab Byte 12
    tail -q -2 a b             ohne Kopfzeilen
    tail -v -1 a.txt           mit Kopfzeile
    tail -n 0 a.txt            nichts
    tail a.txt b.log           Kopfzeilen wie GNU
    tail -n -2 a.txt           wie GNU: die letzten zwei Zeilen

Eine Eigenheit, die bewusst mitgemacht wird: GNU liest eine negative Zahl wie
eine positive, "tail --lines=-2" heisst also die letzten zwei Zeilen, nicht
"alles ausser den letzten zwei". Akmesh macht das genauso, weil ein Agent, der
die Zahl negativ schreibt, die letzten Zeilen meint.

u-root bringt eigene Tests mit (tail_test.go); sie laufen mit dem Patch weiter
("ok github.com/u-root/u-root/cmds/core/tail"). Dafuer bleibt die alte
run()-Signatur als duenne Huelle erhalten.

Batterie: 238 Checks Linux (vorher 232, sechs neue tail-Pruefungen), 0 Fehler.
Groessen: dynamisch 18964707, Windows 17598976, beide gestrippt.

## date in den GNU-Formen (23.11.2026, acmesh-xli)

Befund: date -d, -I und --iso-8601 endeten mit "flag provided but not defined: -d",
und der Formatierungsmap von u-root fehlte %s ganz ("date +%s" druckte "%s"), %m
hatte keine fuehrende Null.

Gefixt als Patch: docs/design/patches/uroot-date-gnu.patch (338 Zeilen), ueber
scripts/patch-uroot.sh angewendet wie beim tail. Neu: cmds/core/date/date_parse.go
mit einem Parser fuer die Formen, die in Skripten vorkommen.

Was jetzt geht, gemessen gegen GNU coreutils 9.7 (22 Faelle, alle gleich):

    date -d @0 +%s                    0
    date -d 2020-01-02 +%s            1577923200
    date -d 2020-01-02T03:04:05Z +%s  1577934245
    date -d "2020-01-02 03:04" +%s    1577934240
    date -d "2 days ago" / "+3 hours" / "last week" / "next monday"
    date -I, date -Iseconds, --iso-8601=seconds
    date -R                           Mon, 02 Jan 2006 15:04:05 +0000
    date +%s, +%N, +%j, +%m/%d/%Y     wie GNU

Was bewusst nicht geht: die ganze GNU-Sprache ("third friday", "2 fortnights").
Jede nicht verstandene Zeichenkette endet mit "date: invalid date ..." und Exit
1 - eine falsche Zeit waere schlimmer als eine ehrliche Absage.

Zwei Eigenheiten, die dabei mit repariert wurden: %s fehlte (ohne %s ist -d fuer
Zeitstempel nutzlos) und %m gab "1" statt "01", was "%Y-%m-%d" zu "1970-1-01"
machte.

Ein Fehler, den die Batterie gefunden hat: --help endete bei tail mit Exit 1,
weil der eigene Argumentparser das Flag nicht kannte und das Hilfe-Gate jede
Zeile ohne usage-Antwort ablehnt. Beides ist jetzt drin (eigener usage-Text,
Exit 0), und das Gate ist wieder gruen.

Batterie: 245 Checks Linux, 223 Windows (Stand vor dem letzten Windows-Lauf),
0 Fehler; sieben neue date-Pruefungen. Groessen: dynamisch 18972899, Windows
17610240, beide gestrippt.

## grep -P ueber eine PCRE2-Portierung (23.11.2026, acmesh-b87)

Entscheidung Martins: die treuere Engine, nicht die kleinere.

Neu: internal/pcre mit Compile, Match, FindAll, hinter der genau eine
Abhaengigkeit steht (github.com/go-regexp/pcre2 v0.1.0, BSD-3).
internal/forked/grep kennt jetzt -P/--perl-regexp; die Scan-Schleife spricht ein
matcher-Interface, das beide Engines erfuellen, damit der Unterschied eine Zeile
bleibt. -i und -w wirken auch unter -P (sie setzen (?i) und \b(?:...)\b vor das
Muster).

Sicherungen in internal/pcre, weil eine Shell, die haengt, schlimmer ist als eine,
die ablehnt: matchLimit 10.000.000 Schritte, depthLimit 10.000, heapLimit
20.000.000. Ueberschreitung endet mit "match limit exceeded" und Exit 2, nicht mit
einer Endlosschleife. Nachgemessen: (a+)+$ gegen 40 a und ein b endet nach 0,35 s
mit dem Limitfehler.

Gemessen gegen GNU grep -P (coreutils/grep 3.11 im Referenz-Image), neun Faelle:
sieben gleich, zwei mit Begruendung:

    \p{Greek}     GNU ohne Locale rc 1, mit LANG=C.UTF-8 rc 0; akmesh verhaelt
                   sich immer wie UTF-8, weil es keinen Locale-Begriff hat.
                   \p{L} stimmt in beiden Faellen.
    (?=x) ohne -P  GNU liest BRE (Literal), akmesh ERE und meldet einen Fehler.
                   Siehe eigenes Ticket acmesh-4gi, das ist der groessere Fund.

Der zweite Fund wiegt schwerer als der Anlass: beim Pruefen fiel auf, dass unser
grep das Standardmuster als ERE liest, GNU aber als BRE. "grep 'a+b'" trifft bei
uns "aab", bei GNU nichts; "grep 'a\(a\)b'" trifft bei GNU, bei uns nichts.
Ticket acmesh-4gi mit beiden Messungen.

Groesse: dynamisch 18972899 -> 19456227 Bytes (+483.328, 2,5 Prozent).
Windows: 18095104 Bytes. Beide gestrippt. Der Zuwachs ist groesser als die
208 KiB aus der Einzelmessung, weil dort der Linker ungenutzte Teile wegwarf;
gemessen ist der echte Binary-Zuwachs.

Batterie: 250 Checks Linux, 209 Windows, sieben neue grep--P-Pruefungen.

## grep: Standardmuster ist BRE wie bei GNU (23.11.2026, acmesh-4gi)

Der Fund kam beim Pruefen von -P: unser grep uebersetzte jedes Muster als ERE,
GNU liest ohne -E eine BRE. Gemessen vorher und nachher, gleiche Fixture:

    Muster          vorher (akmesh)      GNU / jetzt
    a+b             Treffer "aab"        nichts, Exit 1
    a\+b            nichts               "aab"
    a\(a\)b        nichts               "aab"
    a\|b            nichts               beide Zeilen
    a\{2\}         nichts               "aab"
    (               Fehler, Exit 2       Literal, Exit 1
    [               Fehler, Exit 2       Fehler, Exit 2

Umgesetzt in internal/forked/grep/bre.go: eine Umschrift auf dem Mustertext,
rund 80 Zeilen. Jedes Muster wird einzeln umgeschrieben, dann mit | verbunden -
in GNU ist jedes -e sein eigenes BRE. -E und -P bleiben unangetastet, -F ohnehin.

Regeln der Umschrift: \( \) \| \+ \? \{ \} werden zu ihren ERE-Zeichen,
nackte ( ) | + ? { } werden maskiert, \< und \> werden zu \b (GNU-Wortgrenzen),
ein fuehrender * wird maskiert, Zeichenklassen werden unveraendert kopiert.

Gegen GNU im Referenz-Image: 12 Aufrufe, alle gleich (a+b, a\+b, a\(a\)b,
a\|b, a\{2\}, (, [, \<axb\>, dazu -E, -F, -P und -c auf denselben Fixture).

Batterie: sieben neue BRE-Pruefungen; Go-Tests decken die Umschrift-Tabelle und
die gemessenen Faelle ab. Groesse: 19460323 Bytes dynamisch (vorher 19456227,
also 4096 mehr fuer die Umschrift).

## grep: die sieben uebrigen Schalter (23.11.2026, acmesh-v6r)

Nach -P und der BRE-Umschrift fehlten noch -m, -x, -H, -a, -z sowie --include und
--exclude. Alle sieben sind jetzt drin, alle in internal/forked/grep.

    -m N, -mN       nach N Treffern je Datei aufhoeren (nicht je Aufruf)
    -x              das Muster muss die ganze Zeile treffen (^(?:...)$)
    -H              Dateiname immer mitschreiben
    -a, --text      Binaerdateien als Text lesen
    -z, --null-data Datensaetze sind NUL-getrennt, Ausgabe ebenso
    --include=GLOB  nur Dateien mit passendem Namen durchsuchen
    --exclude=GLOB  solche Dateien auslassen

Beim Bauen fiel auf, dass die Scan-Schleife fuer -z und -m umgebaut werden musste:
aus dem Schleifenkoerper wurde eine Funktion handle(record, num), die sagt, ob die
Datei zu Ende ist. -z liest die Eingabe ganz und trennt an NUL, weil ein
bufio.Scanner immer an Zeilenumbruechen trennt. --include/--exclude greifen im
Walk, also nur fuer Dateien aus einem Verzeichnis; eine auf der Kommandozeile
genannte Datei wird immer durchsucht, wie bei GNU.

Gegen GNU im Referenz-Image, zehn Aufrufe: neun gleich, einer nicht vergleichbar
(die Sonde kann Binaerausgabe nicht als UTF-8 lesen). -a von Hand nachgeprueft:
die Ausgabe ist byte-gleich mit GNU.

Ein neuer, kleiner Unterschied bleibt und ist als acmesh-bde notiert: ohne -a
meldet GNU bei Binaerdateien "binary file matches", akmesh gibt die Zeile aus,
weil es keine Binaererkennung hat. Fuer Agenten ist das brauchbarer, aber es ist
eben nicht GNU.

Batterie: sieben neue Pruefungen (264 Linux, 242 Windows). Groesse unveraendert
19460323 Bytes dynamisch, Windows 18102272.

## du: Verzeichnisbloecke, -b und -x (23.11.2026, acmesh-yd7)

Befund: du zaehlte die Bloecke der Verzeichnisse selbst nicht mit (24 statt 32 auf
der Fixture), -b aenderte nur die Einheit und lieferte weiter Bloecke (4096 statt
17), -x fehlte, und Pfade wurden ohne "./" gedruckt.

Ursache im Code: walkUsage summierte nur die Kinder, nie den Ordner selbst;
parseUnitFlags setzte -b auf Einheit 1, was die Messung nicht aendert; -x gab es
nicht.

Gefixt in internal/disk:
  * walkUsage zaehlt jetzt die eigenen Bloecke des Verzeichnisses mit (das sind
    auf den meisten Dateisystemen 4096 Bytes je Ordner).
  * usageOfB trennt die zwei Groessen: scheinbare Groesse mit -b (Verzeichnis
    zaehlt 0), belegte Bloecke sonst.
  * -x/--one-file-system: devOf liefert das Geraet, der Walk springt ueber
    alles, was auf einem anderen Geraet liegt. Auf Windows gibt es das nicht,
    dort ist -x wirkungslos (ehrlich so dokumentiert).
  * duPath verbindet ohne filepath.Join, damit "du ." wie GNU "./sub" druckt.

Gegen GNU du im Referenz-Image, zehn Aufrufe, alle gleich (sortiert verglichen,
weil GNU in Verzeichnisreihenfolge laeuft und wir sortieren):

    du, du -b, du -s, du -c, du -h, du -d1, du -x, du -b -s, du -sh, du -a

Fixture: 5000-Byte-Datei in sub/deep, zwei kleine Dateien, ein Unterordner.
GNU und akmesh: 12 ./sub/deep, 20 ./sub, 32 .; mit -b: 5000, 5002, 5016.

Offen und bewusst: die Reihenfolge der Zeilen ist bei uns sortiert, bei GNU in
Verzeichnisreihenfolge (dieselbe Klasse wie acmesh-kgi bei find).

Batterie: sechs neue Pruefungen (Windows-tauglich, weil sie auf scheinbaren
Groessen rechnen, die auf beiden Zielen gleich sind). Groesse 19468515 Bytes
dynamisch.

## tar: -O, Verzeichnis-Schraegstrich, kein Archiv in sich selbst (23.11.2026, acmesh-vc3, acmesh-9e7)

Vier Sachen waren falsch, alle gemessen gegen GNU tar 1.34 im Referenz-Image:

1. -O fehlte ("unknown option").  Jetzt: -O/--to-stdout schreibt den Inhalt nach
   stdout, mit Namen nur die genannten Dateien. Gegenprobe: gleiche Ausgabe wie
   GNU, auch bei ganzen Verzeichnissen im Archiv.
2. Ein Archiv im gepackten Verzeichnis wurde mitgepackt, waehrend es wuchs: der
   Archivinhalt enthielt sich selbst abgeschnitten, ohne Meldung.
   GNU laesst die Datei aus und sagt "tar: ./g.tar: archive cannot contain itself;
   not dumped", Exit 0. Jetzt genauso, inklusive Namen mit "./".
3. Verzeichnisse wurden ohne Schraegstrich abgelegt ("d" statt "d/"), was
   Werkzeuge verwirrt, die auf "d/" pruefen. Jetzt "d/".
4. "tar -cf x.tar ." schrieb "a.txt", GNU schreibt "./a.txt" (acmesh-9e7). Jetzt
   bleibt die Schreibweise des Arguments erhalten: "." wird "./", "./x" bleibt
   "./x", "dir" bleibt "dir".

Dabei fiel ein fuenfter Fehler auf, der nicht im Ticket stand: ein absoluter
Quellpfad brach mit "Rel: can't make /tmp/d relative to" und Exit 2 ab. GNU
schreibt "tar: Removing leading `/' from member names" und legt "tmp/d/a.txt" an.
Jetzt genauso, Warnung einmal, Exit 0.

Gegen GNU geprueft, GNU liest unsere Archive und wir lesen seine, Listen
byte-gleich:
    d/  d/a.txt  d/s/  d/s/b.txt         identisch in beide Richtungen
    ./  ./a.txt  ./g.tar  ./gnu.txt  ./sub/   identisch
    tar -xO   gleich

Beim Schreiben werden Namen jetzt immer mit "/" als Trenner abgelegt, auch aus
dem Windows-Build, weil "d\a.txt" kein GNU-tar lesen kann.

Batterie: sieben neue tar-Pruefungen (276 Linux, 253 Windows; die Pruefung mit
absolutem Pfad laeuft nur gegen den Linux-Build, weil ein WSL-Pfad fuer die
Windows-Binary kein absoluter Pfad ist). Groesse 19468515 Bytes dynamisch,
Windows 18107392.

Auf Windows fiel dabei noch auf: ein Laufwerksbuchstabe landete im Archivnamen
("C:/Users/..."），jetzt wird er entfernt wie der fuehrende Schraegstrich; und ein
Dateimodus, den Go tar nicht kodieren kann, brach das ganze Archiv ab, jetzt wird
die Datei mit Meldung uebersprungen.

## find: Ausdrucksbaum gegen GNU find 4.9 (23.11.2026, acmesh-x7f, acmesh-kgi)

Der u-root-Fork kannte nur eine flache Liste von Matchern: kein -o, keine
Klammern, keine Negation, kein Ausdrucksbaum. Damit fehlten genau die Formen,
die ein Agent schreibt. Neu gebaut (internal/forked/find): Praezedenz
! > -a > -o, Klammern, Aktionen, Default -print nur bei wahrem Ausdruck.

Neu dazu: -iname, -ipath, -size (c/w/b/k/M/G), -empty, -newer, -mtime, -mmin,
-user, -group, -perm (auch symbolisch wie -u+x), -printf, -delete, -quit,
-exec ... +, -print0, -xdev, -follow.

Gemessen mit scripts/find-probe.sh (beide Seiten durch "sh -c", sortiert
verglichen, weil die Reihenfolge von readdir kommt) auf /tmp/ffx
(a.txt 3 B, empty.txt 0 B, b.log 3 B, sub/c.txt, sub/deep):

    Aufrufe                          31
    gleich                           31
    abweichend                        0

Darunter: "( -name *.txt -o -name *.log ) -size -5c", "! -type d",
"-maxdepth 0" (nur der Startpfad), "-mindepth 1 -maxdepth 1",
"-type f -printf '%p %s\n'", "-exec echo HIT {} ;" (ein Aufruf pro Treffer),
"-perm -u+x", "-user root", "-mmin -1", "-regex", "-print0".

Reihenfolge: GNU gibt die readdir-Reihenfolge aus, nicht sortiert. Der Fork
sortiert nicht mehr, damit "-maxdepth 1" dieselbe Folge liefert (acmesh-kgi).

Fehlerfaelle: unbekanntes Praedikat, fehlender Operand und offene Klammer
enden mit Exit 2 samt Usage-Zeile, wie GNU.

Batterie: sechs neue Pruefungen (find-or, find-not-dirs, find-delete,
find-delete-gone, find-broken-expr, find-unknown-predicate).

## rg: PCRE2 ueber -P und --engine (23.11.2026, acmesh-4v0)

ripgrep nimmt -P/--pcre2 und --engine default|pcre2|auto nur mit dem
Cargo-Feature pcre2. akmesh haengt die Engine an internal/pcre (derselbe
Wrapper wie grep -P, mit Schritt-, Tiefen-, Heap- und Zeitlimit).
Neu: internal/rgcmd/pcrematcher.go (match.Matcher auf PCRE2, NonMatchingLineTerm
false, damit der Sucher zeilenweise arbeitet), --engine in parse.go.

Gemessen mit scripts/rg-probe.sh auf /tmp/ffx:

    rg -P 'a(?=a)' .              -> ./a.txt:aa   Exit 0
    rg -P 'a\Ka' .                -> ./a.txt:aa   Exit 0
    rg -P 'a++' .                 -> ./a.txt:aa   Exit 0
    rg --engine=pcre2 '(?<=b)b' . -> ./b.log:bb   Exit 0
    rg --engine=auto 'a(?=a)' .   -> ./a.txt:aa   Exit 0
    rg -Pw 'aa' .                 -> ./a.txt:aa   Exit 0
    rg 'a(?=a)' .                 -> "invalid or unsupported Perl syntax: `(?=`"  Exit 2
    rg --engine=bogus x .         -> "invalid value \"bogus\" for --engine"       Exit 2

Die Engine laeuft unter einem Mutex: der PCRE-Wrapper haelt einen MatchContext
je Muster, und ripgrep teilt einen Matcher zwischen Walk-Workern. Das ist
korrekt und langsam; gemessen wurde es nicht, weil die Aufrufe oben klein sind.

Batterie: sieben neue Pruefungen (rg-pcre-lookahead, -lookbehind, -auto,
rg-re2-rejects, rg-engine-default-rejects, rg-bad-engine, rg-pcre-word).

## wc: -L und die Spaltenbreite gegen GNU wc 9.7 (23.11.2026, acmesh-j66, acmesh-154)

-L fehlte ganz, und die Zahlen standen ohne Auffuellung nebeneinander. Beides
im eigenen Fork (internal/forked/wc) gebaut.

Die Breite folgt einer Regel, die erst die Messung zeigte: GNU nimmt fuer ALLE
Zahlenspalten eine Breite, und zwar aus dem groessten Wert aller Zaehler
(Zeilen, Woerter, Zeichen, Bytes, laengste Zeile) ueber alle Dateien und die
Summenzeile - nicht nur aus den Spalten, die dieser Aufruf druckt:

    wc -l a.txt z5k.txt     a.txt: 3 Zeilen, 9 Bytes; z5k.txt: 0 Zeilen, 5000 Bytes
    GNU                     "   3 a.txt" und "   0 z5k.txt"  (Breite 4!)

-L zaehlt wie GNU in der UTF-8-Locale: ein Zeichen ist eine Spalte, ein
Tabulator rueckt auf das naechste Vielfache von 8. Gemessen:

    wc -L a.txt       3        (drei Zeilen, laengste 3)
    wc -L tab.txt     9        ("x<TAB>y" = 9 Spalten)
    wc -L u.txt       3        ("äöü"; die C-Locale sagt hier 0)
    printf 'abcde' | wc -L    5   (ohne Zeilenende)
    wc -L a.txt tab.txt u.txt  mit Summenzeile 9

14 Aufrufe gegen GNU verglichen, alle gleich (Breite, Inhalt, Summenzeile,
einfache Datei ohne Auffuellung). Batterie: fuenf Pruefungen (wc-max-line,
wc-longest-from-stdin, wc-columns, wc-total-row, wc-single-no-pad).

## base64: -w0 und -d ohne Auffuellung gegen GNU base64 9.7 (23.11.2026, acmesh-449)

Zwei Stolpersteine, beide gemessen und behoben:

    base64 -w0 b.txt          GNU: kein Umbruch am Ende
    printf aGVsbG8 | base64 -d  GNU: "hello", Exit 0 (ohne "=")

Dazu zwei Regeln, die die Messung nebenbei klaerte:

    Leerzeichen ist Muell, kein Format: "aGVs bG8" -> GNU schreibt "hel" und
    endet mit "invalid input", Exit 1. Nur Zeilenumbruch und CR sind erlaubt.
    Mit -i verschwindet der Muell: "aGVs bG8" -> "hello", Exit 0.
    Eine Gruppe aus drei Zeichen ohne "=" dekodiert auch mit -i (Exit 0).

11 Aufrufe byte-gleich gegen GNU (od -c verglichen). Batterie: fuenf
Pruefungen (base64-w0-no-newline, -decode-unpadded, -decode-unpadded-status,
-decode-space-is-garbage, -decode-ignore-space).

## ls -t: Nanosekunden statt Sekunden gegen GNU ls 9.7 (23.11.2026, acmesh-fgu)

Der Vergleich kuerzte die mtime auf ganze Sekunden, also waren zwei Dateien aus
derselben Sekunde ein Gleichstand und der Name entschied - bei "x.tar, x.tgz,
y.txt" in dieser Sekunde also die falsche Reihenfolge.

Gemessen (GNU ls im Container auf eigenem Dateisystem, dort bleiben die
Nanosekunden erhalten):

    x.tar  .001   x.tgz  .299   y.txt  .605
    GNU ls -t   -> y.txt  x.tgz  x.tar
    vorher      -> x.tar  x.tgz  y.txt   (Name)
    jetzt       -> y.txt  x.tgz  x.tar

Ein echter Gleichstand faellt weiter auf den Namen zurueck. Ein Messversuch
ueber den /tmp-Mount des Containers taugte nicht: dort gehen die Nanosekunden
beim Binden verloren, beide Seiten zeigten dieselbe (falsche) Reihenfolge. Der
Beleg kommt deshalb aus dem Container-Dateisystem selbst und aus
TestSortByTimeComparesNanoseconds.

Batterie: zwei Pruefungen (ls-t-nanoseconds, ls-tr-nanoseconds).

## df: Kopfzeile und Spalten gegen GNU df 9.7 (23.11.2026, acmesh-jag)

Kopfzeile war "1K-blocks ... Avail ..." auch bei -h. GNU nennt die Spalte bei -h
"Size", sonst nach der Einheit, und "Avail" nur bei -h:

    df -h        Filesystem      Size  Used Avail Use% Mounted on
    df           Filesystem      1K-blocks      Used Available Use% Mounted on
    df -P        Filesystem     1024-blocks      Used Available Capacity Mounted on

Dazu die Breiten, die vorher ein starres 24/9-Raster waren: der Name steht
linksbuendig in Breite 14 oder der Breite des laengsten Namens, danach ein
Leerzeichen, und jede Zahlenspalte ist rechtsbuendig auf die Breite ihrer
eigenen Kopfzeile oder ihres laengsten Werts. Damit liest awk dieselbe Spalte
wie bei GNU.

Nicht vergleichbar war die ganze Tabelle: der Container und WSL haben andere
Mounts. Verglichen wurden Kopfzeilen und das Spaltenraster an einzelnen Mounts
(df -h /, df -h /proc, df -h /usr/src), wo beide Seiten dieselbe Zeile zeigen.

Batterie: fuenf Pruefungen (df-h-size-header, df-blocks-header, df-posix-header,
df-posix-capacity, df-fields-in-columns).

## diff -u: Zeitstempel in der Kopfzeile gegen GNU diffutils (23.11.2026, acmesh-5ug)

GNU schreibt hinter jeden Namen in der Kopfzeile einen Tabulator und die mtime:

    --- d1.txt<TAB>2026-11-23 19:44:46.581456399 +0000
    +++ d2.txt<TAB>2026-11-23 19:44:46.785086680 +0000

Nachgemessen bei uns (gleiche Dateien, lokale Zone):

    --- d1.txt<TAB>2026-11-23 20:44:46.581456399 +0100
    +++ d2.txt<TAB>2026-11-23 20:44:46.785086680 +0100

Form, Tabulator und die neun Nachkommastellen sind gleich; nur die Zone
unterscheidet sich, weil der Container in UTC laeuft. Eine Seite, die nur durch
-N entsteht, bekommt wie bei GNU die Epoche (1970-01-01 00:00:00.000000000
+0000). Der Patch selbst bleibt unveraendert; patch -p0 findet die Datei jetzt
auch ohne -i.

Batterie: zwei Pruefungen (diff-u-header-stamp, diff-u-plus-line).

Gesamtstand nach dieser Runde: 308 Pruefungen Linux, 283 Windows, 0 Fehler.

## sed -z: NUL-getrennte Saetze gegen GNU sed 4.9 (23.11.2026, acmesh-d9e)

GNU -z liest Saetze bis zum NUL und schreibt sie mit NUL statt Zeilenumbruch -
die Form, in der ein Agent "find -print0" weiterverarbeitet. Umgesetzt im
Wrapper (internal/sedawk), nicht im sed-Engine-Patch: die Engine liest Zeilen,
also wird der Strom beim Hineingehen uebersetzt (NUL -> Zeilenumbruch, ein
echter Zeilenumbruch im Satz -> 0x01 0x30, das Byte 0x01 selbst -> 0x01 0x31)
und beim Herausgehen zurueck. Die Abbildung ist umkehrbar fuer jede Eingabe.

Grenze, ehrlich: ein Skript, das einen Zeilenumbruch INNERHALB eines NUL-Satzes
mit einem Muster trifft (etwa "s/a\nb/X/"), sieht im Muster die Codierung statt
des Zeilenumbruchs. Gemessen wurde das nicht als Abweichung, weil GNU hier nur
mit einem echten Zeilenumbruch im Muster vergleichbar waere; der Fall steht in
acmesh-d9e als offener Punkt.

Gemessen mit scripts/sed-z-probe.sh (beide Seiten durch sh -c, od -c verglichen),
Eingabe "a.txt\0b c.txt\0d.txt\0":

    s/^/X/ je Satz            gleich
    s/txt/TXT/g je Satz       gleich
    s/a/A/;s/d/D/             gleich
    -zn p                     gleich
    s/ /_/                    gleich
    2d                        gleich
    $s/txt/END/               gleich
    Zeilenumbruch im Satz     gleich
    Byte 0x01 im Satz         gleich

Neun von zehn Aufrufen gleich. Der zehnte ist alt und hat mit -z nichts zu tun:
"sed 's/txt/TXT/'" ohne -z auf Daten mit NUL im Text ersetzt bei uns alle drei
Treffer, GNU nur den ersten, weil GNU die Datei als eine Zeile liest. Als
Befund notiert, nicht als Regression dieser Arbeit.

Batterie: vier Pruefungen (sed-z-prefix, sed-z-count, sed-z-delete,
sed-z-glued). Dazu zwei Go-Tests (TestZeroTerminatedRecords,
TestZeroTerminatedKeepsLineBreakInRecord).

Nachtrag zur Grenze: "$" am Satzende trifft richtig - "sed -z 's/txt$/END/'"
ersetzt in allen drei Saetzen (a.END|b c.END|d.END), wie GNU. Die Umsetzung
haengt also nicht an einem Zeilenumbruch am Satzende.

## grep und Binaerdateien gegen GNU grep 3.11 (23.11.2026, acmesh-bde)

Vorher las unser grep jede Datei als Text. GNU erkennt eine Datei an einem
Nullbyte in den ersten 8 KiB, und dann:

    grep ABC bin1                 stderr "grep: bin1: binary file matches", Exit 0
    grep -c ABC bin1              1            (zaehlt normal)
    grep -l ABC bin1 txt          bin1 und txt
    grep -L ABC bin1              nichts, Exit 0
    grep -I ABC bin1              nichts, Exit 1
    grep -a ABC bin1              die Rohzeile
    grep ABC bin1 txt             Meldung fuer bin1, Zeile fuer txt
    grep -q ABC bin1              Exit 0, nichts
    grep --binary-files=text      wie -a
    grep --binary-files=without-match  wie -I

So gebaut: isBinary liest 8 KiB, springt zurueck, und der Drucker bekommt ein
suppress-Flag, das die Treffer zaehlt, aber keine Zeile schreibt. Dabei fiel auf,
dass scan() die Trefferzeile an emit() vorbei direkt schrieb; das war der Grund,
warum die erste Fassung die Meldung UND die Rohzeile ausgab.

-L fehlte bei uns ganz und ist mitgebaut: es nennt die Dateien ohne Treffer und
endet mit 0, auch wenn nichts zu nennen ist (so gemessen).

Gemessen mit scripts/grep-binary-probe.sh, 13 Aufrufe, alle gleich. stdout und
stderr werden getrennt verglichen; im gemeinsamen Kanal haengt die Reihenfolge
von der Pufferung ab, was nichts ueber das Verhalten sagt.

Batterie: sieben Pruefungen (grep-binary-message, -silent-stdout, -rc, -a, -I,
-count, -L-rc). Dazu zwei Go-Tests (TestBinaryFileMessage,
TestFilesWithoutMatch).

## Image-Neubau nach der GNU-Runde (23.11.2026, acmesh-k6e)

Neu gebaut mit dem Stand nach wc, base64, ls -t, df, diff -u, sed -z und grep
(Binaererkennung). Belege:

    report: 19456124 bytes, statically linked, stripped (das Image nimmt den
            statischen Bau, die dynamische 19513571-Version bleibt fuer den Host)
    make-image: 134 names linked into /bin
    make-image: image size 19.8 MB, 5 container starts a 350 ms,
                50 execs von /bin/true a 14.59 ms
    trivy: bin/akmesh, gobinary, 0 Vulnerabilities, Secrets sauber

Stichproben im Container (akmesh:latest), jede mit Ausgabe:

    wc -L /a.txt                3 /a.txt      (a.txt = a, bb, ccc)
    sed -z s/^/X/ /l.nul        Ausgabe 14 Bytes, grep -c X = 1
                                (Xa.txt\0Xb.txt\0, zwei Saetze, ein "Zeilenende")
    grep ABC /b.bin             "grep: /b.bin: binary file matches", rc 0
    ls -t /t                     y.txt vor x.tar (y.txt juenger)
    df -h | head -1              Filesystem      Size Used Avail Use% Mounted on

Beim Pruefen zwei neue Luecken gefunden, nicht Teil dieses Tickets:

    od -c /tmp/txt              od: unrecognized option "-c"  (GNU druckt Zeichen)
    tr "\0" "@"                 tr: unknown escape sequence "\0"  (GNU ersetzt NUL)

## Vorbereitung der Messreihe Textwerkzeuge (23.11.2026, acmesh-efg)

Rahmen statt Einzelskript: scripts/gnu-probe.sh TOOL AUFRUF-DATEI vergleicht
stdout, stderr und Exitcode getrennt gegen das gepinnte Debian-Image. Die
Aufrufe stehen in scripts/probes/<tool>.probe, das Fixture baut
scripts/gnufix.sh in /tmp/gnufix (elf Dateien: Woerter, Felder mit Doppelpunkt
und Tabulator, Gross-/Kleinschreibung, Zahlen, Umlaute, Leerzeilen, eine Zeile
ueber 8 KiB, leer, eine Binaerdatei, ein Text ohne Zeilenende).

Beleg, dass Rahmen und Fixture zusammen laufen (erster Lauf, sort):

    sort colon.txt              gleich
    sort -r colon.txt           gleich
    sort -k2 -t: colon.txt      gleich
    sort -u words.txt           gleich
    4 gleich, 0 abweichend

Der Fehler beim ersten Lauf war meiner: das Skript wechselt ins Fixture und las
die Probe-Datei danach relativ - jetzt wird der Pfad vorher absolut gemacht. Ein
Lauf ohne gelesene Aufrufe endet mit 2 statt mit "0 gleich".

Zuschnitt und Regeln stehen in docs/design/messreihe-textwerkzeuge.md, die
Einzel-Tickets in acmesh-efg (Dach) und sechs Geschwister.

## sort und uniq gegen GNU (23.11.2026, acmesh-6bq)

Rahmen: scripts/gnu-probe.sh, Fixture scripts/gnufix.sh.

sort: 25 Aufrufe, alle gleich GNU coreutils 9.7. Abgedeckt: Grundsortierung,
-r, -k2, -k2,2 mit -t:, -t: -k3, -u, -n, -nr, -n -k1, -f, -d, -s, -b auf
Leerzeilen, leere Datei, letzte Zeile ohne Umbruch, Umlaute, -c (Exit bei
unsortierter und sortierter Datei), -V, -h, -k2n, -u -k1,1, Eingabe von stdin,
-z, --version-sort. sort war schon unser eigenes Paket; die Messung hat nichts
zu reparieren gefunden.

uniq: 8 von 16 Aufrufen wichen ab, das war u-roots Fassung. Vier Fehler, alle
gebaut (jetzt internal/forked/uniq, mit u-roots Copyright):

    -c        GNU druckt die Zahl in sieben Spalten und dann ein Leerzeichen
              ("      1 b"), u-root druckte "1<TAB>b".
    -f N      fehlte ganz: die ersten N Blaetter und Felder ignorieren.
    -s N      fehlte ganz: die ersten N Zeichen ignorieren, nach -f.
    -w N      fehlte ganz: hoechstens N Zeichen vergleichen.
    -z        fehlte ganz: NUL-getrennte Saetze, das Gegenstueck zu find -print0.
    --lang    die langen Schreibweisen (--count, --repeated, --unique,
              --ignore-case, --skip-fields, --skip-chars, --check-chars,
              --zero-terminated) und zusammengesetzte Flags wie -ci.

Dazu ein Fund, der beim Messen selbst passierte: GNU uniq nimmt INPUT [OUTPUT],
kein Verzeichnis von Eingaben. "uniq -c words.txt colon.txt" schreibt das
Ergebnis nach colon.txt und gibt nichts aus - mein erster Entwurf las mehrere
Dateien als einen Strom, was das Fixture zerstoerte. Jetzt wie GNU, mit
Exit 1 bei einem dritten Operanden.

Belege: sort 25/25 gleich, uniq 17/17 gleich, drei Go-Tests
(TestGNUBehaviour mit 12 Faellen, TestZeroTerminated, TestBadOptionIsStatusTwo)
und acht Batteriepruefungen. Batterie 329 Linux / 306 Windows, help-audit gruen.

Zwei Probe-Aufrufe mussten umgeschrieben werden, weil sie das Fixture
beschrieben (uniq mit zwei Operanden). Der Ersatz laeuft ueber eine
Ausgabedatei und "cat", damit beide Seiten dasselbe messen.

## ugrep als Vorbild für Archive: Semantik gemessen (23.11.2026, acmesh-5nn)

Anlass: Plan in docs/design/rg-archive.md. ugrep 7.8.5 ist auf diesem Host aus
dem Alpine-Repo installiert (`apk add ugrep`), Auskunft von `ugrep --version`:
`+avx2; -P:pcre2jit; -z:zlib,bzip2,lzma,lz4,zstd,brotli,bzip3,7z,tar/pax/cpio/zip`.
Fixtures mit 7z gebaut (zip), tar czf für .tar.gz, alle in einem Quellordner
`src/` mit a.txt, b.zip{inner.txt}, nested.zip{deep.zip{deep.txt}},
c.tar.gz{doc.txt}, doc.txt.

- `ugrep -z -n 'hallo' src` (Default --zmax=1): Treffer in a.txt, b.zip{inner.txt},
  c.tar.gz{doc.txt}; für das Archiv im Archiv kommt
  `Binary file src/nested.zip{deep.zip} matches` - also NICHT still
  übersprungen, sondern als binär gesucht und gemeldet.
- `ugrep -z --zmax=2 -n 'hallo' src`: zusätzlich
  `src/nested.zip{deep.zip:deep.txt}:1:hallo tief`. Die Ebenen trennt ein
  DOPPELPUNKT, keine zweite Klammer.
- Drei Ebenen, Archiv als Argument: `ugrep -z --zmax=3 -n 'hallo' lvl1.zip`
  -> `{lvl2.zip:lvl3.zip:three.txt}:1:hallo drei`. Das äußerste Archiv steht
  nicht in den Klammern.
- zip{tar{}}: `ugrep -z --zmax=2 -n 'hallo' mix.zip` ->
  `{inner.tar:intar.txt}:1:hallo im tar`.
- `-l` und `-c` nennen dieselben Etiketten (`src/b.zip{inner.txt}`), auch die
  binäre Meldung wird als Datei gezählt.
- Ohne Treffer: Exit 1. Ohne `-z`: keine Treffer, Exit 1, kein Hinweis.
- Kaputtes zip (`PK\x03\x04murks`): `ugrep: cannot decompress kaputt.zip: an
  error was detected in the zip compressed data`, Exit 1.

## cut, comm, split, tee gegen GNU (23.11.2026, acmesh-y16)

cut: 20 Aufrufe, alle gleich. -d/-f in allen Formen (1, 1,3, 2-, 1-2, f5),
--complement, -s, -c, -b, --output-delimiter, fehlende Felder, leere Datei,
letzte Zeile ohne Umbruch, stdin, --delimiter=/--fields=.

tee: 6 Aufrufe, alle gleich (Durchreichen, -a, zwei Dateien, -i,
--append, /dev/null).

comm: war u-roots Fassung, 7 von 9 Aufrufen wichen ab. Neu als Fork
internal/forked/comm mit u-roots Copyright:

    -12/-13/-23/-123  u-root nutzte das flag-Paket, also nur -1 -2 -3 einzeln.
    --total           fehlte: GNU haengt "4\t6\t0\ttotal" an.
    --check-order     fehlte.
    --output-delimiter=STR  fehlte.
    Leerzeilen        u-root warf jeden Satz weg, dessen Ausgabe zwei Tabs war -
                      genau die leere gemeinsame Zeile. Dazu kuerzte es die
                      Tabs am Ende, GNU behaelt sie ("\t\t" fuer eine leere
                      gemeinsame Zeile).
    Unterdrueckte Spalte  u-root setzte die Tabs trotzdem, GNU nicht:
                      "comm -12" gibt die gemeinsamen Zeilen ohne Tabs aus.
    -                 meint stdin.

Jetzt 9 von 9 gleich.

split: 10 Aufrufe, 9 gleich; --verbose fehlte ("creating file 'xaa'"), ist
gebaut. 10 von 10 gleich.

Ein Befund ausserhalb des Tickets, der beim Messen auffiel: unsere cat-Meldung
lautet "cat: can't open 'xac': No such file or directory", GNU "cat: xac: No
such file or directory". Als Ticket notiert.

Batterie: zwoelf neue Pruefungen (cut 6, comm 4, split 2, tee 2).

## xargs gegen GNU findutils 4.9.0 (23.11.2026, acmesh-ji5)

19 Aufrufe, zuerst 9 abweichend. xargs war schon ein Fork von u-root; die
Fehler steckten in der Auswertung, nicht im Ablauf:

    Optionen nach dem Befehl  "xargs sh -c 'exit 5'" wurde als xargs-Option -c
                              gelesen: 127 statt der Kinderausfuehrung. Nun
                              endet die Auswertung am ersten Wort, das keine
                              Option ist (GNU liest Befehl und alles danach).
    Anfuehrungszeichen         "'a b'" kam mit den Quotes an, GNU gibt "a b"
                              als ein Argument. Eigener Zerleger: Blanks
                              trennen, ' und " halten zusammen, \ nimmt das
                              naechste Zeichen.
    -a FILE                   fehlte.
    -i[kurz]                  fehlte (veraltet, Synonym zu -I{}).
    -L N / -l                 fehlte: eine Ausfuehrung je N Zeilen.
    -E EOF / -e EOF           fehlte.
    --max-args=1 usw.         die langen Schreibweisen fehlten ganz.
    Exit 123                   folgte erst, wenn der Befehl wirklich lief.

Dazu zeigte die Messung eine Reihenfolge-Falle bei -t: GNU druckt "echo a",
dann a, dann "echo b", dann b; unsere Fassung druckte beide Spurzeilen zuerst,
weil sie vor dem Belegen des freien Platzes schrieb. Der Platz wird jetzt zuerst
genommen.

Stand: 19 von 19 gleich. Das ist der erste Befehl dieser Reihe, dessen Ablauf
stehen blieb und nur die Auswertung neu war.

Belege: sieben Batteriepruefungen (n1, -I, Quotes, -a, Optionen nach dem Befehl,
Exit 123, -E) und sechs Go-Tests. Auf Windows bleibt die Gruppe aus, weil dort
kein eigenes echo-Programm als Kind laeuft; die uebrigen Windows-Messungen
bleiben unberuehrt. Batterie 350 Linux / 320 Windows, beide 0 Fehler.

## awk gegen mawk 1.3.4 (23.11.2026, acmesh-722)

Rahmen: scripts/gnu-probe.sh, scripts/probes/awk.probe, 87 Aufrufe. Referenz
ist das awk des gepinnten Debian-Images: mawk 1.3.4 20250131 (mit
`awk -W version` belegt), nicht gawk - das Image hat kein gawk.

Ergebnis: 83 von 87 gleich. Unser awk ist goawk 1.31.0 (in go.mod gepinnt),
also kein Eigenbau; die Abweichungen stammen alle aus dieser Bibliothek:

    RSTART vor match       mawk: leer, goawk: 0. `print substr(...), RSTART`
                           gibt bei mawk "bcd ", bei uns "bcd 0".
    1/0                    mawk: +inf, Exit 0; goawk: "division by zero",
                           Exit 2. gawk verhaelt sich wie goawk.
    unbekannte Funktion    mawk "function xor never defined", goawk
                           "parse error at 1:13: undefined function \"xor\"".
    ** (Potenz)            mawk: Syntaxfehler; goawk rechnet 2**3 = 8. Eine
                           Obermenge, nach der Regel unschaedlich.

Alle drei echten Abweichungen stehen als Ticket acmesh-fl3 mit der Frage
mawk folgen oder dokumentieren. Bewusst nicht gebaut: gawk-Erweiterungen wie
BEGINFILE, --posix, -i inplace.

Abgedeckt waren unter anderem: Muster und Aktionen, -F mit Zeichen und mit
Tabulator, NF/NR/FNR/FILENAME, BEGIN/END, -v, -f progfile, printf in allen
Formatbreiten, gsub/sub/match mit RSTART/RLENGTH, split, index, substr in allen
Lagen (auch negativ), toupper/tolower, Arrays mit delete und length,
Feldzuweisung und NF=, OFS/ORS/FS, getline aus Datei und aus Pipe, next,
do-while, Funktionen mit Parametern, ENVIRON, die Mathefunktionen,
Zahlenformate (1e3, .5, 07/08) und der Vergleich "10" gegen 9.

Batterie: acht neue Pruefungen (print, -F, NR, END, gsub, printf, Array, -v).

Zwei Fehler in meiner eigenen Batteriearbeit, beide beim Gegenpruefen gefunden:
die awk-Pruefungen standen vor der Zeile, die c1.txt anlegt (leere Ausgabe statt
Fehlerbild), und unter Windows schreibt goawk CRLF, weshalb jede awk-Pruefung
jetzt vor dem Vergleich `tr -d '\r'` nutzt - so wie die uebrigen Pruefungen auch.
Batterie 358 Linux / 328 Windows, beide 0 Fehler.

## head und tail, Grenzfaelle gegen GNU (24.11.2026, acmesh-fqj)

Erst ein eigener Fehler: die erste Aufrufdatei mischte head und tail. Der Rahmen
scripts/gnu-probe.sh legt nur EINEN Namen in den PATH, also liefen die
tail-Aufrufe gegen das tail des Hosts (BusyBox 1.37.0, an seiner Meldung
erkannt). Getrennt in scripts/probes/head.probe (20 Aufrufe) und tail.probe
(17 Aufrufe).

head: 18 von 20 gleich, zwei Fehler, beide gebaut:
    -z           fehlte ganz; GNU liest damit NUL-getrennte Saetze
                 (head -z -n1 z.nul gibt "a.txt\0").
    Zeilenende   unser head druckte jeden Satz mit einem angehaengten Umbruch.
                 Bei einer Datei, die ohne Umbruch endet, kam so ein Zeichen
                 mehr heraus als bei GNU (gemessen an z.nul mit od -c: GNU endet
                 nach dem letzten \0, wir hatten ein \n dazu). Jetzt gehen die
                 Saetze roh hinaus, so wie sie gelesen wurden.
Jetzt 20 von 20 gleich.

tail: 16 von 17 gleich, die einzige Abweichung ist -z. Dazu faellt bei der
Meldung auf, dass u-root sie ueber log.Fatalf ausgibt: "2026/11/24 00:10:56
tail: invalid option -- 'z'". Ein Datum vor einer Fehlermeldung kennt kein
GNU-Werkzeug. Beides als Ticket: tail -z mit der Frage Fork oder Patch (P2) und
der Zeitstempel als eigene Sache (P3), weil er in zwoelf u-root-Befehlen der
Liste steckt (cat, more, tail, tee, mv, rm, ln, mktemp, realpath, cpio, gzip,
readelf).

Was sonst gleich war: -n in allen Schreibweisen (-2, -n2, -n 2, --lines=2,
-n0, -n -1), +N bei tail, -c in Bytes und mit negativem Wert, -q und -v,
Koepfe bei zwei Dateien, leere Datei, letzte Zeile ohne Umbruch, stdin,
mehr Zeilen als die Datei hat, --help.

Batterie: elf neue Pruefungen (head 8, tail 3).

Batterie 370 Linux / 340 Windows, beide 0 Fehler, help-audit gruen.
Groessen: 19534051 Bytes Linux dynamisch, 18176000 Bytes Windows, beide
gestrippt (head hat nichts gekostet, der Umbau ist gleich gross).

## tr und od gegen GNU (24.11.2026, acmesh-3qy / bly / 4b7)

Referenz GNU coreutils 9.7 im gepinnten Image. tr 22 Aufrufe, od 20 Aufrufe.

tr: zuerst 3 Abweichungen, alle gebaut.
    \0            "unknown escape sequence '\0'": unser tr kannte nur die
                  benannten Escapes. Jetzt liest es oktal wie GNU (\0 NUL,
                  \12 Zeilenumbruch, \101 das A), bis zu drei Stellen, Wert
                  modulo 256. Damit gehen "tr '\0' '@'" und "tr -d '\0'".
    [:class:]     eine Klasse zaehlte nur, wenn sie den ganzen Satz ausmachte.
                  "tr '[:upper:][:digit:]' 'a'" blieb deshalb wirkungslos; GNU
                  bildet das A und die 1 auf "a" ab. Jetzt werden Klassen
                  ueberall im Satz aufgeloest, in aufsteigender Reihenfolge.
Stand 22 von 22 gleich.

od: zuerst 6 von 20, dann 18, jetzt 20 von 20. Drei Ursachen.
    Kurzformen    -c, -b, -x, -o, -d, -s und -a fehlten ganz ("unrecognized
                  option '-c'", Exit 1). Jetzt sind sie eine Abkuerzung fuer
                  -t c, o1, x2, o2, u2, d2 und a, und sie lassen sich buendeln:
                  -An -tc, -cd, -w4.
    Spaltenbreiten "od -t u1" druckte vier Spalten statt drei. Gemessen sind
                  die Breiten von GNU: u 3/5/10/20, d 4/6/11/20, o 3/6/11/22,
                  x 2/4/8/16, Buchstaben und Zeichen je 3. Die Adresse ist bei
                  o und d siebenstellig, bei x sechsstellig ("000008").
    Mehrere Typen "-t x1o1" gab je Typ eine eigene Adresse aus. GNU setzt die
                  Adresse einmal je Block und rueckt die folgenden Zeilen um
                  ihre Breite ein; ausserdem richtet es die Spalten ueber alle
                  Typen an der breitesten aus. Beides ist gebaut.
    -w            Bytes je Zeile fehlte, jetzt vorhanden.

Nebenbei zwei Messfehler meinerseits: "-A n" schien die erste Spalte nicht
aufzufuellen, bis ich die GNU-Ausgabe byteweise mit od -tx1 gelesen habe (drei
Leerzeichen, dann das Zeichen) - die Annahme war falsch und ist verworfen.
Ebenso war "tr '\101' 'Z'" auf "a" als Eingabe eine falsche Erwartung: \101 ist
das A.

Batterie: zwoelf neue Pruefungen (tr 5, od 7). Damit sind die beiden P2-Tickets
aus dem Imagebau erledigt: od -c (acmesh-4b7) und tr \0 (acmesh-bly).

Batterie 382 Linux / 352 Windows, beide 0 Fehler, help-audit gruen.
Groessen: 19538147 Bytes Linux dynamisch, 18181120 Bytes Windows, beide
gestrippt (+8192 Linux und +5120 Windows gegen den Stand vor diesem Block).

## tail -z und die Meldung beim Oeffnen (24.11.2026, acmesh-bmr)

Das Image wurde vorher neu gebaut: 19.8 MB, akmesh:latest, trivy 0 (bin/akmesh,
keine Funde, keine Secrets). Der Stand davor stammte von vor grep -P, uniq,
comm, xargs, awk, head, tr und od.

tail: die Probe hatte 17 Aufrufe, und der einzige Abweichler war -z. Gebaut ist
    -z            ein Satz endet am NUL, wie bei GNU (tail -z -n2 auf
                  "a\0b\0c\0d\0" gibt "c\0d\0"; Trennzeichen geht durch alle
                  Modi: Rueckwaertslesen, Vorwaertslesen, +N).
    Meldungen     u-root schrieb sie ueber log.Fatalf, also mit Datum und
                  Uhrzeit davor. Jetzt "tail: invalid option -- 'Y'" und
                  "tail: cannot open 'nofile.txt' for reading: No such file or
                  directory", Exit 1. Der Text nach dem Doppelpunkt ist der des
                  Systems: unter Windows steht dort der deutsche Satz, deshalb
                  vergleicht die Batterie ihn nur unter Linux.
Der Leser meldet unabhaengig davon die deutsche Systemmeldung - das ist Go und
kein Fehler des Programms.

Der Patch liegt in docs/design/patches/uroot-tail-gnu.patch (jetzt 535 Zeilen)
und wurde gegen den Pin 869f00f in einer frischen Kopie als anwendbar geprueft.
Vier neue Batteriepruefungen (tail -z zwei Faelle, unbekannter Schalter,
fehlende Datei).

## Zeitstempel und cat-Meldung (24.11.2026, acmesh-jlk4 / acmesh-2rl)

Elf Befehle meldeten Fehler ueber log.Fatal, also mit "2026/11/24 00:10:56 " vor
der Zeile. Mit dem neuen Patch docs/design/patches/uroot-messages-gnu.patch
(cat, more, tee, mv, rm, ln, mktemp, realpath, cpio, gzip, readelf) schreibt
jeder Befehl jetzt selbst:

    fmt.Fprintf(os.Stderr, "NAME: %v\n", err); os.Exit(1)

Vorher: "2026/11/24 00:10:56 rm: remove nofile: no such file or directory"
Nachher: "rm: remove nofile: no such file or directory", Exit 1. Kein Datum mehr
in keiner der elf Meldungen; der Patch ist gegen den Pin 869f00f in einer
frischen Kopie als anwendbar geprueft und in scripts/patch-uroot.sh eingetragen.

cat dazu genauer (acmesh-2rl): GNU nennt Datei und Systemsatz, ohne Go-Wortlaut,
und faengt nach einer fehlenden Datei nicht an. Gemessen im gepinnten Image:

    GNU     cat nofile            -> "cat: nofile: No such file or directory", 1
    GNU     cat nofile hi.txt     -> die Meldung, dann "hi", Exit 1
    vorher  cat nofile            -> "cat: can't open 'nofile': No such file..."
                                    (u-root) bzw. "cat: open nofile: no such ..."
                                    nach dem Zeitstempel-Patch
Jetzt gibt unser cat "cat: nofile: No such file or directory" aus, kopiert die
uebrigen Dateien weiter und endet mit 1. Der Systemsatz wird wie bei glibc mit
grossem Anfangsbuchstaben geschrieben.

Drei neue Batteriepruefungen (cat fehlt, cat kopiert weiter, Status 1); die
Meldungstexte werden nur unter Linux verglichen, weil Windows den deutschen
Systemsatz liefert.

Batterie 389 Linux / 357 Windows, beide 0 Fehler, help-audit gruen.
Groessen: 19546339 Bytes Linux dynamisch, 18183168 Bytes Windows, beide
gestrippt (+8192 gegen den tail-Stand).

## nl, tac und seq gegen GNU (24.11.2026, acmesh-efg)

Referenz GNU coreutils 9.7 im gepinnten Image. Erste Messung: nl 11 von 21,
tac 7 von 11, seq 10 von 16. Alle drei Befehle waren die u-root-Fassungen ohne
die GNU-Schalter. Sie sind jetzt eigene Implementierungen in internal/nl,
internal/tac und internal/seq (die alten Pakete internal/nl und internal/tac
sind ersetzt, seq ist neu und steht in OURS_ALL).

nl: 21 von 21 gleich. Was fehlte und jetzt da ist
    -v, -i        erster Wert und Schrittweite
    -l            N Leerzeilen als eine zaehlen
    -h, -f        Nummerierung fuer Kopf und Fuss, dazu -b pREGEX
    -d '::'       Trennzeile druckt als leere Zeile, Abschnitt wechselt
    -n, -w, -s    ln/rn/rz, Breite, Trenner
    Meldungen     "invalid body numbering style: 'x'" mit dem GNU-Zusatz
                  "Try 'nl --help' for more information." und Exit 1
    Randfall      Zeilen ohne Nummer werden um eine Spalte breiter eingerueckt
                  als die Zahl breit ist; so steht der Text unter dem Text.

tac: 11 von 11 gleich.
    -b            Trennzeichen beginnt den Satz statt ihn zu beenden; an
                  "a\nb\nc\n" gibt das "\\n\\nc\\nba", byteweise gegen GNU geprueft
    -s            inklusive Escapes (\n, \t, \0, oktal) und -r fuer regulaere
                  Ausdruecke
    leerer -s     GNU gibt die Eingabe unveraendert aus (ein Satz, nichts zu
                  drehen); zuerst hatte ich hier zeichenweise gedreht, das war
                  falsch und ist korrigiert
    Meldung       "tac: failed to open 'nofile' for reading: No such file or
                  directory" wie GNU, Exit 1

seq: 16 von 16 gleich.
    -s,           die angeklebte Form; die flag-Paket-Fassung starb an "-s,"
    -f 'x%02g'    das Null-Flag auf %g, das Go nicht kennt, wird von Hand
                  aufgefuellt (x01 x02 x03)
    Genauigkeit   "seq 1.0 3" gibt 1.0 2.0 3.0, "seq 0.5 0.5 2" gibt
                  0.5 1.0 1.5 2.0, ganze Zahlen ohne Nachkommastellen
    -w            gleiche Breite mit fuehrenden Nullen (08 09 10)
    Meldungen     "seq: invalid floating point argument: 'x'" und "seq: missing
                  operand", beide mit dem Try-Zusatz, Exit 1, ohne Zeitstempel

Vierzehn neue Batteriepruefungen. Zwei eigene Fehler dabei: die Pruefungen
liefen, bevor ihre Fixtures angelegt waren, und eine Pruefung las c1.txt, das
ein frueherer Block mit anderem Inhalt ueberschreibt - sie hat jetzt ihre eigene
Datei.

Batterie 403 Linux / 371 Windows, beide 0 Fehler, help-audit gruen.
Groessen: 19554531 Bytes Linux dynamisch, 18190848 Bytes Windows, beide
gestrippt (+8192 gegen den cat-Stand; seq bringt eigene Formatierung mit).

## awk: die drei Restpunkte aus der Messung vom 23.11.2026 (acmesh-3xs)

Alle drei kommen aus der Bibliothek goawk 1.31.0, nicht aus unserem Code.

(3) unbekannte Funktion - gebaut. goawk sagte "awk: parse error at 1:11:
    undefined function \"xor\"", mawk sagt "function xor never defined". Die
    Meldung wird jetzt uebersetzt: "awk: function xor never defined", Exit 2
    wie bei mawk. Nur diese eine Meldung, alle anderen bleiben goawks.

(1) RSTART und RLENGTH vor dem ersten match - bleibt, wie es ist. mawk druckt
    nichts (uninitialisiert), wir und gawk drucken 0. Beide Verhalten sind in
    awk legal: die Variable ist leer, und in einem Test ist "" so falsch wie 0.
    mawk hier zu folgen hiesse, goawk zu patchen, ohne dass ein Skript einen
    Unterschied merkt - nicht gemacht, sondern hier festgehalten.

(2) 1/0 - bleibt, wie es ist. mawk druckt "+inf" und endet mit 0, wir melden
    "awk: division by zero" mit Exit 2. gawk meldet ebenfalls einen Fehler;
    mawk ist hier die Ausnahme. Ein Skript, das auf +inf baut, ist seltener als
    eines, das sich auf einen Fehlerstatus verlaesst, und ein stiller
    Unendlich-Wert verdeckt einen Rechenfehler. Auch dieser Punkt ist damit
    entschieden und nicht offen.

Eine neue Batteriepruefung fuer die Funktionsmeldung.

Batterie 404 Linux / 372 Windows, beide 0 Fehler, help-audit gruen.
Groessen: 19554531 Bytes Linux dynamisch, 18191360 Bytes Windows, gestrippt.

Image am Ende der Runde noch einmal gebaut, nachdem nl, tac, seq, cat und awk im
Binaerstand sind: akmesh:latest 19.8 MB, trivy 0.68.2 meldet 0 Schwachstellen
in bin/akmesh, 0 Secrets.

## sh: History und Zeilenbearbeitung (24.11.2026)

Am PTY gemessen, nicht am Code erraten.

History: keine. "fc -l" und "history" geben "unsupported builtin" mit Exit 2,
$HISTFILE ist leer, und nichts schreibt eine Datei.

Zeilenbearbeitung: keine, nur was das Terminal selbst tut. Pfeil hoch kommt
als "^[[A" beim Befehl an ("\\x1b[A": executable file not found in $PATH, Exit
127), Tab fuegt ein woertliches Tabulatorzeichen ein ("ech\\t" statt
Vervollstaendigung), Ctrl-R gibt es nicht. Die Ruecktaste wirkt, weil die
Tastatur im kanonischen Modus selbst loescht - das ist das Terminal, nicht die
Schale. Ctrl-D beendet die Schleife wie erwartet.

Ctrl-C: stoert. "sleep 5" und "while true; do :; done" laufen nach ^C weiter,
es kommt kein Prompt zurueck; eingegebene Zeilen werden nur noch vom Terminal
gespiegelt. Zweimal reproduziert, jeweils 2,5 s gewartet.

## Eigenes apk-Repository, durchgebaut (24.11.2026)

In einem Alpine-3.22-Container (apk-tools 2.14) einmal komplett durchgespielt,
weil die Frage war, wie schwer ein eigenes Repo mit akmesh-Paketen ist.

Gebaut wurde ein Beispielpaket akmesh-hello: APKBUILD mit rund 25 Zeilen
(build() legt ein Skript ab, package() kopiert es nach /usr/bin).

Schritte und Zeiten
    abuild-keygen -n -q         RSA-Schluessel, landet in ~/.abuild
    abuild -r -q                baut akmesh-hello-0.0.1-r0.apk, 1481 Bytes
    apk index -o APKINDEX.tar.gz *.apk
    abuild-sign APKINDEX.tar.gz  ergibt 983 Bytes, tar enthaelt
                                 .SIGN.RSA.builder-*.rsa.pub und APKINDEX

Installation gegengeprueft: Schluessel nach /etc/apk/keys, dann
"apk add --repository /tmp/repotest/repo --allow-untrusted akmesh-hello" ->
"(1/1) Installing akmesh-hello (0.0.1-r0)", danach druckt akmesh-hello
"hallo aus dem eigenen paket", "apk info" nennt Beschreibung und Version.

Vier Fallstricke, alle gemessen
    1. Repo-Layout: <repo>/<arch>/APKINDEX.tar.gz. Lag der Index direkt im
       Basisverzeichnis, sagte apk "opening <verzeichnis>: No such file or
       directory" - es sucht <verzeichnis>/<arch>/.
    2. Mit --root rechnet apk Repository-Pfade im Zielbaum; ein Repo auf dem
       Host ist dann nicht erreichbar, es muss im Ziel liegen.
    3. abuild braucht den Benutzer in der Gruppe abuild, sonst
       "User builder is not a member of group abuild".
    4. abuilds Standard-makedepends build-base muss installiert sein, sonst
       "builddeps failed" ohne weiteren Hinweis.
Handgebauter Weg ohne abuild (control.tar.gz + data.tar.gz aneinanderhaengen)
wurde ebenfalls versucht: der Index entstand, apk nahm das Paket aber nicht an.
Der Weg ueber abuild ist der belastbare.

## apk ohne root (24.11.2026)

Frage war, ob apk root braucht, wenn der Zielbaum dem ausfuehrenden Benutzer
gehoert. Gemessen, jeweils als Benutzer martin in einem ihm gehoerenden Baum.

apk-tools 2.14.9 (Alpine 3.22), apk add --root <baum> --initdb: laeuft durch,
installiert das Paket, schreibt world und installed, meldet aber
"ERROR: 2 errors updating directory permissions" - es will Verzeichnisse auf
root:root setzen und darf nicht. Die Dateien gehoeren danach dem Benutzer
(1000:1000), nicht root.

apk-tools 3.0.9 (Alpine 3.24), zusaetzlich --usermode: laeuft ohne Fehler
durch, "(1/1) Installing akmesh-hello (0.0.1-r0)", "OK: 43 B in 1 packages",
Datei 1000:1000, /etc/apk/world und /lib/apk/db/installed vollstaendig.
apk 3 --help nennt --usermode ("Create usermode database with --initdb") und
--no-chown als veralteten Alias dafuer.

Was ohne root weiterhin nicht geht: Eigentuemer auf andere Benutzer setzen
(chown), Geraetedateien anlegen (mknod), Datei-Capabilities setzen, und
Skripte per chroot im Ziel ausfuehren. Fuer eigene Pakete aus statischen
Go-Programmen braucht es nichts davon.

## Taugt unsere sh fuer apk-Paketskripte? (24.11.2026)

Acht echte Skripte aus dem Alpine-3.22-Repo gezogen (control-Strom der Pakete
per Python aus den gzip-Stroemen geschnitten): busybox .post-install,
.trigger, .post-upgrade; ca-certificates .trigger, .post-deinstall; dbus
.pre-install, .post-install, .trigger.

Ausfuehrung mit akmesh sh, PATH auf Stubs umgebogen, die jeden Aufruf
protokollieren - damit die Skripte mit absoluten Zielen (/etc/ssl/certs) nichts
anfassen. Ergebnis: alle acht laufen durch, Exit 0, kein Syntaxfehler. Die
Konstrukte, die vorkommen (for/case in, $(command -v ...), Parameter-Expansion,
readlink -f, Zeilenfortsetzung, && und ||) versteht unsere sh.

Was die Skripte aufrufen und was akmesh davon hat
    vorhanden: mkdir, find, sed, awk, sort, uniq, xargs, readlink, cat, rm
    fehlt:     adduser, addgroup, rmdir
    nicht unser Geschaeft: busybox, dbus-uuidgen, dbus-send, depmod
               (kommen mit dem jeweiligen Paket)

Nebenbefund: akmesh sh kennt kein -n (Syntaxpruefung); dash und ash koennen das.
Der Lauf braucht also ein echtes Skript, nicht -n.

Grenze dieser Messung: gemessen ist die Vertraeglichkeit der Shell und die
Liste der Befehlsnamen, nicht die Wirkung der Skripte im Zielbaum. Ein echter
Lauf braucht chroot und damit root.

## Ctrl-C in der interaktiven Shell (24.11.2026, acmesh-43qq)

Vorher: ^C beendete die Shell. Go beendet sich bei SIGINT, wenn niemand den
Signal abfaengt; das Terminal spiegelte danach nur noch Eingaben. Am PTY
gemessen: "sleep 5", ^C, danach kam nie ein Prompt, und "echo lebt" wurde nur
gespiegelt.

Jetzt: die interaktive Shell faengt os.Interrupt ab (internal/sh/interrupt.go).
Je Anweisung gibt es einen eigenen Kontext; ein Signal bricht ihn ab, die
Schleife setzt $? auf 130, schreibt einen Zeilenumbruch und einen neuen Prompt.

Gemessen am PTY nach dem Bau
    sleep 5, ^C        -> "^C", neuer Prompt, Sitzung lebt
    while true; do :; done, ^C -> "^C", neuer Prompt, Sitzung lebt
    ^C waehrend des Tippens  -> Zeile verworfen, naechster Befehl laeuft
    exit 3             -> Shell endet weiterhin mit 3

Drei Grenzen, ehrlich
    1. Wird eine reine Builtin-Schleife abgebrochen, markiert mvdan/sh den
       Runner als beendet. Die Schleife baut ihn dann neu auf, mit Variablen,
       Verzeichnis und Parametern; Shell-Funktionen gehen dabei verloren.
    2. $? steht nach ^C auf 0, ash hinterlaesst 130. Der Versuch, (exit 130)
       nachzuschieben, hat den Status nicht gesetzt - offen.
    3. ^C waehrend des Tippens zeigt den neuen Prompt erst mit der naechsten
       Eingabe: Go wiederholt den lesenden Systemaufruf nach EINTR selbst.
       Die Zeile ist trotzdem verworfen, der Befehl davor ist abgebrochen.

Tests: internal/sh/interrupt_test.go (drei Faelle, ueber it.handle ohne echten
Signal an den Testprozess). Batterie 404 Linux, Windows siehe unten.

Batterie 404 Linux / 372 Windows, beide 0 Fehler, help-audit gruen.
Groessen: 19562723 Bytes Linux dynamisch, 18199552 Bytes Windows, beide
gestrippt (+8192 und +2048 gegen den Stand davor).

## Benutzerwerkzeuge und rmdir (24.11.2026, acmesh-uxf9)

Vorbild: busybox 1.37.0 auf alpine:3.22 fuer adduser, addgroup, deluser,
delgroup (Martins Entscheidung: "bei den user und group befehlen koennen und
wollen wir uns an busybox / alpine linux orientieren"). rmdir folgt GNU
coreutils 9.7 im gepinnten Image, weil --ignore-fail-on-non-empty und der
Wortlaut "failed to remove" von dort kommen.

Gebaut: adduser, addgroup, deluser, delgroup, rmdir. Die GNU-shadow-Werkzeuge
(useradd, groupadd, userdel, groupdel) wurden bewusst NICHT gebaut: im
Alpine-Grundsystem gibt es sie nicht, wer dort arbeitet tippt adduser.

Gemessenes BusyBox-Verhalten, das die Umsetzung traegt:
    addgroup -S sysg          -> naechste FREIE id im Systemfenster (100..999),
                                 nicht die naechste nach der hoechsten
    addgroup -g 4321 -S x     -> "addgroup: gid '4321' in use", Exit 1
    addgroup dup              -> "addgroup: group 'bbgrp' in use", Exit 1
    adduser -S -D -H -h /dev/null -s /sbin/nologin -G grp -g gecos name
                              -> uid aus dem Systemfenster, gid der Gruppe, und
                                 der Name landet zusaetzlich in der Mitgliederliste
    adduser ohne -G           -> legt eine Gruppe gleichen Namens an, gid = uid
    adduser -D -H             -> /home/name als Feld, aber kein Verzeichnis
    deluser --remove-home     -> Zeilen aus passwd und shadow weg, aus allen
                                 Gruppen entfernt, eigene Gruppe weg, Home weg
    delgroup <primar-Gruppe>  -> "'svc' still has 'mk' as their primary group!"
    delgroup USER GROUP       -> nimmt nur das Mitglied heraus

Zeichengleicher Beweis gegen BusyBox, gleiche Ausgangsdateien (Alpine-Basis):
    addgroup -S klogd; adduser -S -D -H -h /dev/null -s /sbin/nologin -G klogd -g klogd klogd
    akmesh   klogd:x:100:101:klogd:/dev/null:/sbin/nologin  | klogd:x:101:klogd | klogd:!:20781:0:99999:7:::
    busybox  klogd:x:100:101:klogd:/dev/null:/sbin/nologin  | klogd:x:101:klogd | klogd:!:20781:0:99999:7:::
Das sind die Zeilen aus busybox .post-install und dbus .pre-install.

rmdir gegen GNU coreutils 9.7 im gepinnten Image gemessen:
    rmdir leeres Verzeichnis        -> Exit 0, still
    rmdir volles                    -> "rmdir: failed to remove 'e': Directory not empty", Exit 1
    --ignore-fail-on-non-empty      -> Exit 0, still
    rmdir fehlt                     -> "rmdir: failed to remove 'x': No such file or directory"
    rmdir ohne Argument             -> "rmdir: missing operand" + Try ... , Exit 1
    rmdir -v                        -> "rmdir: removing directory, 'x'"
    rmdir -p a/b/c                  -> entfernt c, b, a; ein voller Elternpfad
                                       heisst "failed to remove directory 'a': ..."
                                       (zweiter Wortlaut von GNU)

Eigene Entscheidungen, offen benannt:
    1. AKMESH_ROOT praefixt /etc/passwd und Co. Ohne das wuerde ein Paket-
       skript unter fremder Wurzel die Konten des Hosts aendern. Zusatz gegen-
       ueber busybox, und der Grund, warum die Batterie ueberhaupt testen darf.
    2. Ohne -D wird das Passwort nicht abgefragt, sondern die Zeile bleibt auf
       "!" gesperrt. busybox ruft hier passwd; ein Prompt an einer Pipe haengt.
    3. In der Mitglieder-Meldung steht der aufgerufene Name ("adduser: unknown
       group x"). busybox schreibt dort immer "addgroup:", auch wenn adduser
       laeuft - ein Fehler in der Meldung, den wir nicht kopieren.
    4. rmdir -p endet am Wurzelverzeichnis, statt es zu versuchen. GNU meldet
       dort "failed to remove directory '/': Device or resource busy".

Tests: internal/userdb (Parser, Append, Entfernen), internal/useradd (sieben
Faelle, Wegwerf-/etc), internal/rmdir (vier Faelle). Batterie: 14 neue
Pruefungen, 420 Linux / 372 Windows, beide 0 Fehler.

## apk: Bibliothek gegen Eigenbau, Groessenmessung (24.11.2026, acmesh-xwcm)

Gemessen, bevor entschieden wird. Ein Hallo-Programm, das nur
chainguard.dev/apko/pkg/apk mit fs.DirFS und WithArch oeffnet:

    leer (package main, func main() {})       1.619.109 Bytes
    mit apko apk, ungestrippt                 28.756.312 Bytes
    mit apko apk, gestrippt (-s -w)           19.611.911 Bytes
    also Zuwachs gestrippt                    rund 18.4 MB

Unser ganzes Binary ist heute 19.615.971 Bytes, gestrippt. Die Bibliothek
verdoppelt es und reisst die harte Grenze in scripts/build-bb.sh (30 MB).
Sie zieht k8s.io/apimachinery und sigs.k8s.io/release-utils mit, das ist
Image-Bau, nicht Paketinstallation.

Entscheidung: eigener schlanker Weg (Weg C aus dem frueheren Gespraech),
kein apko. Ein .apk sind zwei bis drei gzip-Streams, die APKINDEX.tar.gz ist
dasselbe Format - Lesen, Pruefen und Entpacken sind in Go ohne Fremdbaum
machbar. Was wir dafuer selbst schreiben muessen, steht im Ticket.

Nicht gemessen (offen, gehoert nachgetragen, wenn es soweit ist): Zeit fuer ein
Repo mit 20 Paketen. Die Groesse allein entscheidet hier schon.

## apk-Unterbefehl: Installieren aus einem signierten Repo (24.11.2026, acmesh-xwcm)

Entscheidung: eigener Weg, keine apko-Bibliothek. Zahl und Begruendung stehen
oben im Abschnitt "apk: Bibliothek gegen Eigenbau" (18,4 MB Zuwachs gestrippt).
Unser apk kostet im Binary 163.036 Bytes: 19.718.371 statt 19.555.335.

Format, gemessen an einem echten abuild-Paket (abuild 3.15.0-r1, alpine:3.22)
    akmesh-hello-0.0.1-r0.apk   1479 Bytes, drei gzip-Member
        Member 0  Signatur (.SIGN.RSA.<key>.rsa.pub)
        Member 1  control (.PKGINFO)  428 Bytes entpackt
        Member 2  data                43 Bytes Nutzinhalt
    APKINDEX.tar.gz              979 Bytes, zwei Member (Signatur, APKINDEX)

Zwei Hashregeln, beide hier zum ersten Mal belegt
    C:Q1... im Index   sha1 ueber den ROHEN control-Member, base64
    datahash           sha256 ueber den ROHEN data-Member, hex
Die ganze Datei zu hashen ergab bei einem voellig intakten Paket eine
"checksum mismatch" - der Index sagt Q14c9VPfT2oca91ogSYgnRWrVgY5g=, sha1 der
Datei ist Q14GsHeDspV+THLx14tbD2Oy5sttQ=. Nur der control-Member trifft.

Signatur
    abuild-sign signiert SHA1 ueber die Bytes NACH dem Signatur-Member (RSA
    PKCS1v15); apk prueft SHA1 und SHA256. Beides wird versucht. Ein Block von
    einem Schluessel, den wir nicht haben, heisst UNTRUSTED und wird abgelehnt,
    wie apk es tut - das war ein Fehler in der ersten Fassung: das Vorhandensein
    einer Signatur wurde fuer eine geprueft Signatur gehalten.

Gzip-Falle (kostete den ersten Durchlauf)
    gzip.Reader liest mit bufio VORAUS, also war "wie viele Bytes hat dieses
    Member verbraucht" zu gross und jeder Hash zeigte auf falsche Bytes. Der
    Unit-Test mit einer selbstgebauten Datei merkte nichts, weil sie nur ein
    Member hatte. Richtig: Header von Hand lesen, dann flate ueber bytes.Reader
    (der implementiert flate.Reader, also kein Puffer, exakte Laenge).

Ende-zu-Ende belegt
    Repo in alpine:3.22 mit abuild gebaut, apk index + abuild-sign signiert.
    In der Wegwerf-Wurzel:
        (1/1) Installing akmesh-hello (0.0.1-r0)
        OK: 43 B in 1 package
    Datei /usr/bin/akmesh-hello (43 B, Mode 755) liegt da und laesst sich
    ausfuehren; /etc/apk/world enthaelt "akmesh-hello"; /lib/apk/db/installed
    traegt P:V:A:S:I:T plus F:/R:/Z:/a: je Datei. Ohne Schluessel im Ziel:
    "UNTRUSTED signature", Exit 1.

Was die erste Fassung NICHT tut (bewusst, eigenes Ticket)
    - keine Konflikte, keine Versionsoperatoren in depends, keine Provider-
      Prioritaeten jenseits von provides
    - keine Paketskripte (Stufe 1): ein Paket mit Skripten wird ohne
      --no-scripts abgelehnt, mit --no-scripts installiert es nur die Dateien
    - keine Paketsignatur, nur Indexsignatur und Hashes
    - kein mknod fuer Geraete (braucht root), solche Eintraege werden gezaehlt
    - search liest /etc/apk/repositories des Hosts, nicht des Ziels

Tests: internal/apkcmd mit echten Dateien aus abuild (testdata/real), dazu
sechs Faelle mit selbstgebautem Repo (Installieren, Abhaengigkeit zuerst,
del schuetzt Abhaengige, Hashfehler, Versionen). Batterie: 8 neue Pruefungen,
428 Linux / 372 Windows, beide 0 Fehler.


## apkbuild: Pakete und Repos selbst bauen (24.11.2026, acmesh-oolz)

Drei Unterbefehle, alle in Go, ohne abuild und ohne fakeroot:
    apkbuild keygen -o KEY [--bits 2048]      RSA-Schluessel, dazu KEY.pub
    apkbuild build --manifest M --source DIR -o OUT [--key KEY]
    apkbuild index -o APKINDEX.tar.gz PKG... [--key KEY]   (erweitert vorhandene Indizes)
Das Manifest ist eine Zeile "key = value" pro Feld (pkgname, pkgver, pkgrel, pkgdesc,
url, license, maintainer, arch, depends, provides, replaces, source_date_epoch,
script = .post-install:pfad). Ein unbekannter Schluessel ist ein Fehler, damit ein
Tippfehler nicht still ein Feld verliert.

Drei Regeln, alle gegen echtes apk-tools gemessen
1. Signiert wird sha1 ueber den FERTIGEN komprimierten Control-Member. Beleg: der
   entschluesselte RSA-Block eines abuild-Pakets enthaelt genau diesen Wert; ueber
   Control plus Daten zu signieren ergibt "-129 BAD signature".
2. Signatur- und Control-tar duerfen KEINE tar-Endbloecke (zwei Nullbloecke) haben.
   apk liest alle gzip-Member als einen tar-Strom; beim zweiten Nullblock liest es
   weiter und haelt den ersten Block des naechsten Members fuer einen Header
   ("-74 BAD archive"). abuild macht dasselbe mit "abuild-tar --cut".
   Gemessen: 0 Nullbloecke OK, 1 OK, 2 und mehr -74.
3. apk-tools 3 verlangt eine eingebettete Checksumme je Datei: PAX-Eintrag
   "APK-TOOLS.checksum.SHA1" = sha1 des Dateiinhalts. Ohne sie: "file format is
   obsolete (e.g. missing embedded checksum)", gemessen mit 3.0.9. apk 2.x
   ignoriert den Eintrag.

Belege Ende zu Ende
    apk verify 2.14.9 (alpine:3.22): 0 - OK
    apk add 2.14.9 aus UNSEREM Index plus dl-cdn alpine main:
        (3/3) Installing akmesh-hi (0.1.0-r0)   (busybox als Abhaengigkeit mitgeholt)
        Datei laeuft, /etc/apk/world enthaelt akmesh-hi
    apk add 3.0.9 (alpine:3.24): OK: 1449 KiB in 3 packages, keine Warnung
    (vor der PAX-Checksumme: "1 error; failed to extract usr/bin/akmesh-hi")
Groessen: unser Paket 1010 Bytes bei 42 Bytes Inhalt, unser Index 893 Bytes;
zum Vergleich abuild-Paket mit gleichem Inhalt 1193 Bytes, abbuild-Index 983 Bytes.

Grenzen
- Paketskripte werden mitgeschrieben (.PKGINFO plus Skriptdatei im Control), aber
  ihre Ausfuehrung durch apk im Ziel ist nicht gemessen.
- Kein Konflikt-/Replaces-Handeln beim Bauen geprueft; die Felder landen im Index.
- Der Index traegt keine Architekturpruefung; verschiedene Archs im selben Index
  gaebe es zurecht als eine Liste.


## Rollout-Fragen am echten apk gemessen (24.11.2026, acmesh-o6ja)

Zwei Versionen desselben Pakets (rotest 1.0.0-r0, 2.0.0-r0) in einem Index,
gebaut mit apkbuild, apk-tools 2.14.9 in alpine:3.22:
    apk add rotest                 -> Installing rotest (2.0.0-r0)     world: rotest
    apk add rotest=1.0.0-r0        -> Downgrading 2.0.0-r0 -> 1.0.0-r0 world: rotest=1.0.0-r0
    apk upgrade                    -> OK: 0 MiB in 1 packages, bleibt 1.0.0-r0
    apk add rotest (ohne Version)  -> laesst den Pin stehen
    apk add rotest=2.0.0-r0        -> world: rotest=2.0.0-r0
Kanal per Etikett: @stable /pfad in /etc/apk/repositories, `apk add rotest@stable`
    -> (1/1) Installing rotest@stable (2.0.0-r0), world: rotest@stable
Nebenbefund und Fehler: der Index war nach dem Namen geschluesselt und
verschluckte beim zweiten Bau die aeltere Version ("1 packages" statt 2).
Behoben: Schluessel ist Name-Version; Regressionstest TestIndexKeepsOldVersions.


## apkreport: Bericht je Rechner (24.11.2026, acmesh-slyv)

Ein Befehl, eine JSON-Zeile je installiertem Paket, in eine Datei, die der
Aufrufer nennt. Kein Eventlog, keine Registry, keine Cloud.

    apkreport [-p DIR] [-o FILE] [--host NAME] [--kanal NAME]
              [--health ok|fail|skip] [--apk-exit N] [-q]

Quellen: <root>/lib/apk/db/installed fuer Paket und Version, /etc/apk/world fuer
den Kanal (Eintrag "pkg@stable") und fuer Pins, die alte Berichtsdatei fuer
"vorher" (die neueste Zeile je Paket, deren health nicht fail ist).

Gemessen an einer Wurzel, in die unser apk akmesh-hello installiert hat:
    {"zeit":"2026-11-24T11:33:12Z","host":"demo","paket":"akmesh-hello",
     "version":"0.0.1-r0","ergebnis":"ok","health":"skip","apk_exit":0}
Feldbedeutung: ergebnis ist "n/a" ohne --apk-exit, sonst ok/fail nach Exit-Code;
health ist skip, wenn kein Check lief. Ein Pin (pkg=1.0.0-r0) ist kein Kanal und
laesst das Feld leer.

Tests: drei Faelle mit gefaelschter Wurzel (Zeile je Paket, Kanal aus world,
"vorher" aus der Datei samt neuem Stand 3.0.0-r0 gegen 2.0.0-r0, falscher
Health-Wert wird abgelehnt). Batterie: 5 neue Pruefungen, 439 Linux / 372
Windows, beide 0 Fehler.

Grenzen: der Bericht weiss nichts ueber das Ergebnis eines apk-Laufs, das ihm
nicht genannt wird (--apk-exit); "letzte gute Version" ist deshalb nur so gut
wie die Aufrufe, die den Bericht schreiben. Der Waechter (acmesh-2p44) muss also
nach jedem Lauf schreiben, nicht nur bei Aenderungen.



## Fremde Pakete und apk-Versionen: drei Fragen gemessen (24.11.2026)

Frage: koennen wir Alpine-Pakete installieren?
    ./akmesh apk -p /tmp/z3 -X https://dl-cdn.alpinelinux.org/alpine/v3.24/main
        --no-scripts add busybox
    -> (1/2) Installing musl (1.2.6-r3)
       (2/2) Installing busybox (1.37.0-r31)
       OK: 1.4 MiB in 2 packages
    Dateien liegen im Zielbaum, Signatur gegen die echten Alpine-Schluessel in
    <root>/etc/apk/keys geprueft (kein --allow-untrusted):
    chroot /tmp/z3 /bin/busybox echo ... -> "busybox laeuft im Zielbaum"
    Gelesene Indizes: 3.22/main "5647 packages (signed by
    alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub)", 3.24/main 5963.
    Pakete MIT Skripten werden ohne --no-scripts bewusst abgelehnt, mit klarer
    Meldung (".post-install .post-upgrade .trigger ... this akmesh runs none").

Frage: bauen wir Pakete, die apk 3 sinnvoll verarbeitet?
    Paket mit .post-install, gebaut mit apkbuild, installiert von apk 3.0.9:
        Executing scprog-1.0.0-r0.post-install
        OK: 1449 KiB in 3 packages
        /x/daten/postinstall.txt enthaelt "post-install lief"
    Vorher, ohne Shell im Zielbaum, scheiterte dasselbe Skript mit
    "execve: No such file or directory" und Exit 127 - das ist die Umgebung,
    nicht das Format: apk fuehrt Skripte im Zielbaum aus.
    Abhaengigkeiten, Kanaldaten, Groessen, Rueckweg: siehe apkbuild-Abschnitt.

Frage: spart apk-3-only Arbeit?
    Nein. Die Regeln sind dieselben: ein Control-tar mit zwei Endbloecken wird
    von apk 3.0.9 ("unexpected end of file") genauso abgelehnt wie von 2.14.9
    ("-74 BAD archive"). Unsere SHA1-Signatur (.SIGN.RSA.) und unser Index
    werden von beiden angenommen, ebenso die PAX-Checksumme je Datei (2.x
    ignoriert sie).
    Was apk-3-only sparen wuerde, sind wenige Zeilen im Verifier (SHA1-Zweig
    entfaellt) - der Preis waere, kein Ziel auf 3.20-3.22 mehr zu koennen, die
    heute noch apk-tools 2.14 haben. Empfehlung: beide weiter tragen, weil beide
    mit denselben Bytes zufrieden sind.



## Go, build-base und Python aus den echten Alpine-Repos (24.11.2026)

Frage: koennen wir mit unserem apk eine Werkzeugkette installieren, obwohl wir
Paketskripte nicht ausfuehren? Gemessen gegen dl-cdn.alpinelinux.org
(alpine:3.24), jeweils mit --no-scripts, Schluessel in <root>/etc/apk/keys:

    go           17 Pakete, 368.3 MiB   -> go version go1.26.11 linux/amd64 (im chroot)
    build-base   24 Pakete, 268.1 MiB   -> gcc (Alpine 15.2.0) 15.2.0, uebersetzt
                                           ein C-Programm, das Programm laeuft
    python3      17 Pakete,  35.1 MiB   -> Python 3.14.10, json, sqlite3 und ssl
                                           importierbar
Laufzeit der build-base-Installation: 1m6s fuer 268 MiB.

Grenzen, ehrlich gemessen
- go braucht GOROOT=/usr/lib/go, weil es /proc/self/exe nicht lesen konnte (in
  diesem chroot lag kein /proc); in einer echten Installation setzt das die
  Umgebung bzw. ein Skript.
- chroot braucht ein schreibbares /tmp, sonst scheitert der Linker
  ("cannot open output file /tmp/t") - kein Problem unseres apk, aber ein
  Hinweis fuer jeden Zielbaum.
- Skripte laufen nicht (--no-scripts): was ein .post-install normalerweise tut
  (ldconfig, Zertifikatsverknuepfungen, Bytecode) faellt weg. Bei musl faellt
  das oft nicht auf, bei ca-certificates schon.

Nebenbefund und behoben: der HTTP-Client brach bei 30 s Gesamtzeit ab
("context deadline exceeded" bei Paket 16/24 von build-base). Jetzt: Zeitgrenze
10 Minuten fuer den Rumpf, 30 s fuer den Verbindungsaufbau, 60 s bis zum
Antwortkopf. Danach lief dieselbe Installation in 66 Sekunden durch.



## Rust aus dem echten Alpine-Repo (24.11.2026)

    ./akmesh apk -p /tmp/r1 -X .../v3.24/main -X .../v3.24/community --no-scripts add rust
    -> (22/22) Installing rust (1.96.1-r0), OK: 576.2 MiB in 22 packages, 2m34s
    chroot /tmp/r1 /usr/bin/rustc --version
    -> rustc 1.96.1 (31fca3adb 2026-06-26) (Alpine Linux Rust 1.96.1-r0)
    hallo.rs uebersetzt und im chroot ausgefuehrt:
    -> "rust laeuft in der zielwurzel"
Cargo ist ein eigenes Paket (usr/bin/cargo fehlte nach "rust"); es wurde nicht
mitgemessen.



## apkguard: Upgrade, Health-Check, ein Rueckfall (24.11.2026, acmesh-2p44)

Ablauf, Ende zu Ende gemessen mit unserem apk als aufgerufenes apk (Symlink
/tmp/demo/bin/apk -> akmesh) und einem eigenen Repo mit scprog 1.0.0-r0 und
2.0.0-r0 ueber unseren httpd:

    apkguard -p root -o bericht.jsonl --apk .../apk --health 'exit 1'
      (1/1) Upgrading scprog (1.0.0-r0 -> 2.0.0-r0)
      apkguard: health check failed: exit 1
      (1/1) Downgrading scprog (2.0.0-r0 -> 1.0.0-r0)
      apkguard: rolled back scprog=1.0.0-r0        exit 1
    danach: apk info scprog -> scprog-1.0.0-r0
    bericht.jsonl.state -> {"rollback_used":true,"pakete":["scprog=1.0.0-r0"]}
    zweiter Lauf: "health failed ... rollback was already used; standing still",
    kein zweiter Rueckfall, keine Endlosschleife.

Der Bericht traegt genau eine Zeile je Paket und Lauf (nach dem Rueckfall den
alten Stand), weil apkguard erst nach dem Rueckfall schreibt.

Drei echte Fehler kamen dabei heraus und sind behoben
1. "apk add pkg=1.0.0-r0" ignorierte den Pin und nahm die neueste Version; ohne
   Pin kein Rueckfall. Jetzt waehlt ein Gleichheits-Pin genau diese Version,
   sonst "apk: pkg=9.9.9-r0 (no such version)".
2. "apk upgrade" fand nichts, weil add eine installierte Version immer als
   erledigt ansah; jetzt vergleicht add und meldet Upgrading/Downgrading im
   apk-Wortlaut (gemessen gegen apk-tools 2.14.9: "Downgrading scprog
   (2.0.0-r0 -> 1.0.0-r0)").
3. Ein Downgrade hinterliess mehrere P:-Eintraege fuer dasselbe Paket in
   /lib/apk/db/installed; apkreport zaehlte das Paket dreimal. WriteInstalled
   entdoppelt jetzt nach Namen (der letzte Stand gewinnt), Regressionstest
   TestWriteInstalledKeepsOneEntryPerName.

Grenzen: apkguard raeumt beim Rueckfall keine Dateien der neuen Version weg
(das Paket wird ueber die alte entpackt); der Bericht kennt nur den Exit-Code
von apk, nicht die genaue Ursache eines Fehlschlags.



## apk-Skripte laufen in akmesh's eigener Shell (24.11.2026, acmesh-gk2i)

Gemessen, nicht behauptet. Paket mit .post-install, gebaut mit apkbuild,
installiert mit unserem apk gegen ein lokales Repo:

    (1/1) Installing scrprog (1.0.0-r0)
      Executing scrprog-1.0.0-r0.post-install
    danach liegt "<root>/postinstall.txt" mit "post-install fuer 1.0.0-r0" und "ok",
    auf dem Host gibt es /postinstall.txt nicht.

Echtes Alpine-Paket mit Skripten, das vorher abgelehnt wurde:
    ./akmesh apk -p /tmp/bb7 -X .../v3.24/main add busybox
    -> Executing busybox-1.37.0-r31.post-install, OK: 1.4 MiB in 2 packages
    -> /bin 82 Eintraege, /usr/bin 136, chroot /tmp/bb7 /bin/sh laeuft:
       "echo test | head -1" -> test

Wie es arbeitet
- Der Skripttext geht durch mvdan/sh (derselbe Interpreter wie "akmesh sh").
- Absolute Pfade im Skript werden auf den Zielbaum umgeschrieben ("/etc/x" ->
  "<root>/etc/x"), relative gelten gegen das aktuelle Verzeichnis; Ausbrueche wie
  "../../etc/passwd" werden abgelehnt ("leaves the target root").
- Oeffnen geht durch einen Handler, der jeden Pfad prueft; /dev/null und
  /dev/zero zeigen auf das Geraet des Hosts, weil Zielbaeume selten Knoten haben.
- Externe Programme: als root per chroot im Zielbaum (dort gesucht ueber die
  uebliche PATH-Reihenfolge), ohne root mit klarer Meldung abgelehnt
  ("needs root (chroot into ...)"; "--no-scripts" als Ausweg).
- Vor dem Lauf werden die Standardverzeichnisse angelegt (bin, sbin, usr/bin,
  usr/sbin, etc, var/tmp, tmp mit 1777, dev mit /dev/null als root); ohne sie
  scheiterte busybox' post-install beim Verlinken ("/usr/bin/xxd: No such file").
- Frische Installation fuehrt .pre-install/.post-install aus, ein Ersetzen
  .pre-upgrade/.post-upgrade.

Grenzen
- Landlock und Pfadpruefung greifen fuer den akmesh-Prozess; ein per chroot
  gestartetes Programm laeuft im Zielbaum, aber mit denselben Rechten wie wir
  (kein eigener Landlock-Domain). Ein Skript ist also nur so vertrauenswuerdig
  wie die Quelle, auch wenn es den Host nicht mehr per Pfad erreicht.
- Trigger (.trigger) und Deinstallationsskripte laufen noch nicht.
- Ohne root keine externen Programme; Pakete wie ca-certificates brauchen sie.

Batterie: 5 neue Pruefungen (Skript laeuft, Inhalt, kein Host-Schreibzugriff,
--no-scripts laesst das Skript aus), 452 Linux / 372 Windows, 0 Fehler.



## apk-Kanaele: ein Repo je Kanal, Wahl per Etikett (24.11.2026, acmesh-ke0r)

Ein Repo je Kanal, gebaut mit apkbuild; auf dem Ziel steht in
/etc/apk/repositories:

    @stable /tmp/chan/stable/repo
    @testing /tmp/chan/testing/repo

Gemessen mit unserem apk, chprog 1.0.0-r0 in stable und 2.0.0-r0 in testing:

    apk add chprog@stable   -> Installing chprog (1.0.0-r0), world: chprog@stable
    apk upgrade             -> OK: nothing to upgrade   (bleibt im Kanal)
    apk add chprog@testing   -> Upgrading chprog (1.0.0-r0 -> 2.0.0-r0),
                               world: chprog@testing
    apk upgrade             -> OK: nothing to upgrade
                                 (2.0.0-r0, im neuen Kanal aktuell)

Regeln, die daraus im Code stehen
- repositories-Zeilen duerfen "@tag url" sein; der Tag haengt am Index.
- "pkg@tag" sucht nur in diesem Kanal; ohne Tag zaehlt jedes Repo.
- apk upgrade bewegt ein Paket nicht zwischen Kanaelen: das Etikett aus
  /etc/apk/world bestimmt, wo gesucht wird.
- Ein Kanalwechsel ersetzt die world-Zeile, statt eine zweite anzulegen.
- Die Abhaengigkeitsaufloesung kennt Etiketten ebenfalls ("dep@tag").

Nebenbefund und behoben: EntryName hat "@" nicht abgeschnitten, deshalb galt
ein Kanalpaket als kanallos und apk upgrade holte die neuere Version aus dem
anderen Kanal. apkreport liest den Kanal jetzt aus der rohen world-Zeile.

Batterie: 6 neue Pruefungen (Installation im Kanal, world-Zeile, Upgrade bleibt,
Wechsel, world nach Wechsel, Programm laeuft), 458 Linux, 0 Fehler.



## Lokale Paketdatei installieren (24.11.2026)

    ./akmesh apk -p /tmp/lt2 add /tmp/lokal.apk
    -> (1/1) Installing chprog (2.0.0-r0), OK: 21 B in 1 package
       world: chprog            (kein Pfad, wie bei apk)
       21 B ist die tatsaechlich geschriebene Groesse

Ohne den passenden Schluessel im Zielbaum:
    apk: /tmp/lokal.apk: UNTRUSTED signature (use --allow-untrusted)
    mit --allow-untrusted: installiert.

Regeln
- Erkannt wird ein Name, der auf .apk endet und als Datei existiert.
- Die Signatur wird wie bei einem Index gegen die Schluessel in
  <root>/etc/apk/keys geprueft; unbekannt oder fehlend heisst UNTRUSTED und
  verlangt --allow-untrusted.
- Abhaengigkeiten eines lokalen Pakets werden aus den konfigurierten Repos
  aufgeloest; ohne Repos meldet apk, welche Abhaengigkeit fehlt.
- Nebenbefund und behoben: die Groesse wurde bisher aus dem Index genommen; jetzt
  zaehlt, was Extract wirklich schreibt (davor "OK: 0 B" fuer lokale Pakete).

Batterie: 5 neue Pruefungen (Installation, world-Name, UNTRUSTED, --allow-untrusted,
Datei liegt im Baum), 463 Linux.



## apk update und apk upgrade mit lokalem Dateipfad (24.11.2026)

Was das echte apk macht (alpine:3.24, apk-tools 3.0.9), gemessen:

    apk update /p.apk   -> ignoriert den Pfad, aktualisiert die Indizes, rc 0
    apk upgrade /p.apk  -> ERROR: Package '/p.apk' not found, rc 1

Unser Verhalten:

    apk update /pfad/paket.apk
      apk: /pfad/paket.apk is a local package, update does not need it (install it with apk add)
      apk: WARNING: no repositories configured
      rc 0                       (kein Fehlschlag, wie bei apk)

    apk add /pfad/paket-1.0.0-r0.apk      -> Installing chprog (1.0.0-r0)
    apk upgrade /pfad/paket-2.0.0-r0.apk  -> (1/1) Upgrading chprog (1.0.0-r0 -> 2.0.0-r0)
                                             OK: 21 B in 1 package
                                             /usr/bin/chprog sagt danach 2.0.0

Regeln
- apk upgrade mit Argumenten ist "upgrade nur diese": es laeuft ueber denselben Weg
  wie add, also mit Versionsvergleich, Kanal und Skripten; eine Datei wird dabei
  wie ein Paketname behandelt. Ein Pfad, den apk selbst mit "not found" abweist,
  wird bei uns angenommen - eine Erweiterung, kein Widerspruch.
- apk update kennt keine Pakete: ein Pfad wird benannt und ignoriert, der Exitcode
  bleibt 0; ohne Repos kommt apk's "WARNING: no repositories configured" statt eines
  Fehlers.

Batterie: 4 neue Pruefungen (Upgrade mit Datei, Version in der Datenbank,
Hinweis bei update, Exitcode 0), 467 Linux, 0 Fehler.



## apk unter Windows: was laeuft, was nicht (24.11.2026)

Gemessen mit ./akmesh.exe (Windows-PE) gegen Baeume unter \\wsl.localhost\...:

Laeuft
    ./akmesh.exe apk -p <root> add <pfad>\paket.apk      -> Installing, rc 0
    Repo per -X oder @tag-Zeile in <root>\etc\apk\repositories
    -> (1/1) Installing chprog (1.0.0-r0), OK: 42 B in 1 package, rc 0
    ./akmesh.exe apk -p <root> list
    -> chprog-1.0.0-r0 x86_64 installed
    Signaturen, Index, Datenbank (installed, world), Kanaledefinitionen: alles
    wie auf Linux, weil nur Dateien gelesen und geschrieben werden.

Laeuft nicht, und sagt es ehrlich
    Symlink im Paket:
      apk: usr/bin/symlink: symlinks are not available here (symlink ... Dem Client
      fehlt ein erforderliches Recht.); a package for this target must ship plain
      files                                    -> rc 1
    Paketskript, das ein fremdes Programm aufruft:
      apkscript: running other programs is not supported on Windows (there is no
      chroot); use --no-scripts to install the files only      -> rc 1
      mit --no-scripts: OK: 27 B in 1 package, rc 0, Dateien liegen im Baum.

Weitere Unterschiede
- Ausfuehrungsrechte (x-Bit) ueberleben das Windows-Dateisystem nicht; eine Datei
  mit 0755 landet als 0644. Wer Programme startet, muss das wissen.
- Die Architektur des Ziels ist "x86_64" (oder AKMESH_APK_ARCH); vorher prueften
  wir sie gar nicht. Neu: ein Paket mit arch = aarch64 wird abgelehnt
  ("package is for aarch64, this target is x86_64"), "noarch" bleibt erlaubt.
- Ein Windows-Repo geht also: Pakete mit apkbuild bauen, arch z. B.
  windows_amd64, Verzeichnis <repo>/windows_amd64/APKINDEX.tar.gz, auf dem Ziel
  AKMESH_APK_ARCH=windows_amd64, und in den Paketen nur regulaere Dateien und
  Skripte ohne fremde Programme.

Nebenbefund und behoben: apkbuild hat Symlinks stillschweigend verworfen (sie
landeten nicht im tar, weil sie nicht in der Dateiliste standen). Jetzt sind sie
im Paket, und unser apk legt sie auf Linux als Symlink an.

Batterie: 3 neue Pruefungen (Symlink im Paket, Symlink im Zielbaum, fremde
Architektur abgelehnt), 470 Linux / 372 Windows, 0 Fehler.



## Rechte unter Windows: apk nutzt winmode (24.11.2026)

Zu Martins Punkten a/b/c:

c) chmod/winmode - jetzt auch im apk.
    Auf einem echten NTFS-Pfad (C:\temp-akm):
      ./akmesh.exe apk -p C:\temp-akm add chprog-1.0.0-r0.apk
      ./akmesh.exe ls -l C:\temp-akm\usr\bin
      -> -rwxr-xr-x 1 WORKGROUP\user - 21 ... chprog
      ./akmesh.exe chmod 700 ...\chprog
      -> -rwx------ ...
    Vorher schrieb apk nur die Datei; 0755 aus dem tar ging verloren. Jetzt ruft
    Extract nach jedem Eintrag winmode.SetQuiet, und apkbuild liest beim Bauen
    winmode.Get, damit ein unter Windows gebautes Paket die Rechte mittraegt.

    Grenze, gemessen: auf einem WSL-Pfad (\\wsl.localhost\golang\tmp\...) bleiben
    die Rechte -rw-rw-rw-, auch nach chmod. Dort laesst sich der ACL-Eintrag nicht
    schreiben; das ist keine apk-Frage, sondern die Eigenheit des Netzpfsads.

b) Symlinks in Windows-Paketen: kein Handlungsbedarf, weil wir von Windows fuer
    Windows bauen; ein solches Paket enthaelt keine Symlinks. Enthaelt es doch
    welche, sagt apk es und bricht mit rc 1 ab, statt Dateien stillschweigend
    wegzulassen.

a) Unsere Shell unter Windows: Skripte laufen darin (mvdan/sh, wie akmesh sh).
    Was fehlt, sind die Programme, die ein Skript aufruft (mkdir, cp, ln, rm sind
    in keiner Shell Builtins). Auf Linux springt chroot ein, auf Windows gibt es
    keins. Ticket acmesh-3vco: solche Namen gegen unsere eigene Befehlstabelle
    aufloesen und im Prozess ausfuehren - PrefixPaths hat die Pfade dann schon in
    den Zielbaum geschrieben.

Batterie unveraendert 470 Linux / 372 Windows, 0 Fehler.



## Abhaengigkeiten mit Operatoren, Konflikte, Trigger (24.11.2026, acmesh-gk2i)

Befund: openssh-client liess sich nicht installieren -
    apk: libcrypto3=3.1.0 (no such version)
Ursache: "libcrypto3>=3.1.0" wurde als Pin gelesen (=), also wurde genau 3.1.0
gesucht. apk kennt >=, <=, >, <, = und "~" (gleiche Haupt.Nebenversion).

Jetzt:
    ./akmesh apk -p /tmp/real3 -X .../v3.24/main add openssh-client
    -> 9 Pakete, OK: 19.1 MiB in 9 packages
       darunter libcrypto3 3.5.9-r1 (erfuellt >=3.1.0) und libedit/zlib ueber so:
    Konflikt:
    ./akmesh apk -p /tmp/real3 ... add openssh-client-krb5
    -> apk: openssh-client-default must not be installed
       (openssh-client-krb5 conflicts with it)
    Unerfuellbare Forderung:
    add 'libcrypto3<3.0' -> apk: libcrypto3 (no package satisfies <3.0) for the command line

Regeln im Code
- parseDep kennt "!name" (Konflikt), "@kanal", und die Operatoren; so:- und
  cmd:-Namen laufen ueber provides, deren Version in "so:libcrypto.so.3=3" steht
  (ohne Angabe gilt die Paketversion). Bei mehreren Anbietern gewinnt die hoehere
  Prioritaet (k: im Index), dann die neuere Version.
- Ein installiertes Paket bleibt stehen, wenn seine Version die Forderung erfuellt.

Trigger
- .trigger laeuft nach der Installation des Pakets, in unserer Shell, mit den
  bekannten Pfadregeln. Vereinfachung gegenueber apk: apk fuehrt einen Trigger
  aus, wenn ein spaeter installiertes Paket Dateien unter den im .trigger
  genannten Pfaden aendert; wir fuehren ihn beim eigenen Paket aus.

Batterie: 4 neue Pruefungen (Operator waehlt 2.0.0 statt 1.0.0, Trigger laeuft,
Triggerinhalt, unerfuellbare Forderung gemeldet), 474 Linux, 0 Fehler.



## Deinstallationsskripte und Geraeteknoten-Hinweis (24.11.2026)

apk holt beim Entfernen das Paket erneut aus dem Repo, um .pre-deinstall und
.post-deinstall auszufuehren. Ein Zielbaum, der nicht am Netz haengt, kann das
nicht. Deshalb legt unser apk die beiden Skripte beim Installieren ab:

    <root>/lib/apk/db/scripts/<name>-<version>.pre-deinstall
    <root>/lib/apk/db/scripts/<name>-<version>.post-deinstall

Gemessen mit einem Paket, dessen .post-deinstall "/deinstall.txt" schreibt:

    apk -p root -X repo add deinstprog   -> Skript liegt in lib/apk/db/scripts
    apk -p root del deinstprog           -> "Executing deinstprog-1.0.0-r0.post-deinstall",
                                            /deinstall.txt existiert, Skriptdatei weg

Grenze: apk speichert die Skripte nicht im Zielbaum; wer mit apk danach
deinstalliert, findet sie dort nicht. Das ist eine Ergaenzung von uns, keine
Nachbildung.

Geraeteknoten: Extract hat Geraeteknoten bisher stillschweigend uebersprungen.
Jetzt steht es im Klartext:

    apk: <pkg>: 1 device node(s) not created (dev/console); that needs root and mknod

Batterie: 3 neue Pruefungen (Skript abgelegt, Skript lief, Skriptdatei entfernt),
477 Linux, 0 Fehler.

Nebenbefund (nicht von dieser Arbeit): go test ./internal/forked scheiterte an
fehlenden Herkunftszeilen (TestForkProvenance) - Marker fuer comm, find, grep/bre
und uniq ergaenzt. Zwei andere Tests scheitern unveraendert auch ohne diese
Aenderung: TestTacSeparatorAndRegexp und TestDiffAndPatchRoundTrip (diff haengt
einen Zeitstempel an den Kopf). Dafuer ist ein eigenes Ticket vorgesehen.



## Skripte rufen unsere eigenen Befehle (24.11.2026, acmesh-3vco)

mkdop, cp, rm, ln sind in keiner Shell Builtins, sondern Programme. Bisher lief ein
Skript nur dann weiter, wenn der Zielbaum das Programm selbst hatte (Linux: ueber
chroot, also nur als root). Unter Windows ging es gar nicht.

Jetzt: findet apkscript das Programm im Zielbaum nicht, ruft es unser eigenes
Binary mit dem Namen als erstem Argument auf ("akmesh mkdir <pfad>"). Die Pfade
traegt das Skript bereits mit dem Zielbaum-Praefix (PrefixPaths), es wird also
nichts ausserhalb angefasst. Die Auswahl ist bewusst eng: nur Datei- und
Textwerkzeuge (mkdir, cp, rm, ln, chmod, sed, grep, tar, ...). Ein Dienst, eine
Shell oder ein Netzbefehl bleibt abgelehnt.

Gemessen, Linux, Zielbaum ohne Programme:
    Paket otprog, .post-install: mkdir -p /var/lib/owntool; echo ok > /owntool.txt
    -> /var/lib/owntool existiert, /owntool.txt enthaelt "ok", "OK: ... in 1 package"

Gemessen, Windows (echtes akmesh.exe, Ziel \\wsl.localhost\...):
    derselbe Befehl
    -> "Executing mktprog-1.0.0-r0.post-install", mkdir legt var/lib/xyz an,
       mkrc.txt liegt im Zielbaum, "OK: 2 B in 1 package", rc 0

Zwei Fehler kamen dabei heraus, beide behoben
- Der Shell-Parser frass die Backslashes eines Windows-Pfads: aus
  \\wsl.localhost\golang\tmp\wsc2 wurde wsl.localhostgolangtmpwsc2. Jetzt werden
  die Pfade mit Vorwaertsschraegstrichen geschrieben, die Windows genauso versteht.
- Ein bereits praefixierter Pfad wurde ein zweites Mal praefixiert (der
  Praefixvergleich scheiterte an "/" gegen "\"). Inside() reinigt beide Seiten
  vor dem Vergleich.

Grenze: laeuft im selben Prozessbaum, nicht im Zielbaum; ein Programm, das der
Zielbaum selbst mitbringt, wird weiterhin bevorzugt (Linux, als root).



## Shell: History und Zeilenbearbeitung (24.11.2026, acmesh-mc52)

Bisher las die interaktive Shell nur ganze Zeilen: kein Zuruecknehmen von Tippfehlern,
keine Pfeiltasten, keine History. Jetzt gibt es einen Zeileneditor, der nur an einem
echten Terminal aktiv wird (Rohmodus ueber golang.org/x/term, das auch Windows kann);
an einer Pipe, in Skripten und in Tests bleibt der alte Leser, damit sich am
nicht-interaktiven Verhalten nichts aendert.

Tasten
    Pfeil links/rechts, Pos1/Ende, Entf, Ruecklauf
    Pfeil hoch/runter: History
    Ctrl-A/E Anfang/Ende, Ctrl-B/F ein Zeichen, Ctrl-K bis Ende loeschen,
    Ctrl-U ganze Zeile, Ctrl-W letztes Wort, Ctrl-L Bildschirm leeren
    Ctrl-C: Zeile verwerfen, Sitzung laeuft weiter; Ctrl-D auf leerer Zeile: Ende

History
    Datei aus AKMESH_HISTFILE, sonst ~/.akmesh_history, 1000 Zeilen, 0600.
    Leere Zeilen und unmittelbare Wiederholungen werden nicht gespeichert.
    Ohne HOME und ohne AKMESH_HISTFILE bleibt die History im Speicher.

Gemessen (echtes PTY, Python-pty-Treiber, ./akmesh sh):
    echo hallo                      -> "hallo", Prompt wieder da
    echo abc, Ctrl-B Ctrl-B, X      -> Zeile wird "echo aXbc", Ausgabe "aXbc"
    echo eins zwei, Ctrl-W, drei    -> "echo eins drei", Ausgabe "eins drei"
    Pfeil hoch, Enter               -> letzter Befehl laeuft erneut
    /tmp/h3.txt nach dem Lauf       -> "echo eins drei", "echo neu", "exit"

Tippen am Zeilenende schreibt nur das neue Zeichen, statt die ganze Zeile neu
zu zeichnen; ein Screenreader liest die Zeile also nicht bei jedem Tastendruck
neu vor. Loeschen am Ende nutzt Ruecklauf-Leerzeichen-Ruecklauf.

Tests: TestHistoryRoundTrip (Reihenfolge, Wiederholung, Limit),
TestHistoryWithoutFileIsQuiet, TestNoEditorOnAPipe.



## PS2 und PS4 in unserer Shell (24.11.2026, acmesh-89s9)

PS2, der Prompt einer fortgesetzten Zeile, wird jetzt gelesen: an einem Terminal
zeigt der Zeileneditor ihn als naechste Zeile an, ohne Terminal druckt der Leser
ihn. Gemessen im PTY mit PS2="WEITER> ":

    echo 'a
    WEITER> b'
    -> a, b

PS4, der Praefix einer xtrace-Zeile, gilt ebenfalls. mvdan/sh schreibt dafuer
fest "+ " und kennt PS4 nicht (interp/trace.go), deshalb formt ein kleiner
Schreiber (internal/sh/ps4.go) den Praefix um. Gemessen:

    printf 'PS4="TRACE> "\nset -x\necho hi\nset +x\necho ohne\n' | ./akmesh sh
    -> TRACE> echo hi
       hi
       TRACE> set +x
       ohne

Grenze, ehrlich: mvdan legt nicht offen, ob xtrace an ist ("$-" steht nicht in
seinen Variablen). Die Umformung haengt deshalb allein an PS4 - bei "+ " (dem
Standard) passiert nichts, bei allem anderen beginnt jede verfolgte Zeile mit
"+ ". Folge: ein Befehl, dessen Ausgabe mit "+ " beginnt, bekommt den Praefix
ersetzt, solange PS4 vom Standard abweicht. Das ist die Grenze der Umformung,
keine Nachbildung von ash.

Batterie: neue Pruefung sh-ps4.



## diff: normales Format als Standard, tac -r trennt am Treffer (24.11.2026, acmesh-31ab)

Zwei rote Tests, beide ein echter Befehlsfehler.

diff
Bisher schrieb unser diff immer das vereinheitlichte Format (mit Zeitstempel im
Kopf), auch ohne -u. GNU diff 3.10 im Referenz-Image schreibt ohne -u das
normale Format:

    $ diff a.txt b.txt
    2c2
    < zwei
    ---
    > ZWEI

Jetzt ist das der Standard; -u liefert weiter das vereinheitlichte Format mit
Kopf und Zeitstempel. Gemessen gegen GNU 3.10, gleiche Eingaben, gleiche Ausgabe:

    Aenderung   "2c2", "< zwei", "---", "> ZWEI"
    Loeschung   "2d1", "< b"
    Einfuegung  "2a3", "> X"
    leere Datei "0a1,5" bzw. "1,5d0"

Der Test prueft jetzt beides: ohne -u die normale Form, mit -u den Kopf
"--- a.txt<TAB>Zeitstempel". diff -r -N gegen eine nur einseitig vorhandene
Datei ergibt "1d0" und "< x" wie GNU.

tac
Bei -r -s REGEX schrieb unser tac den Musterttext selbst als Trenner
("b[0-9]+a[0-9]+"), GNU nimmt den Treffer. Jetzt trennt es an den Treffern und
haengt den Treffer an den Satz:

    printf 'a1b22c' | tac -r -s '[0-9]+'   ->  cb22a1

Grenze, gemessen: GNU tac 9.7 teilt bei direkt benachbarten Treffern anders
("a1b2c3" mit -s '[0-9]' gleich, "a1b22c" mit '[0-9]+' liefert GNU "c2b2a1").
GNU sucht rueckwaerts und laesst dabei Treffer ueberlappen; wir teilen vorwaerts
in einem Durchgang. Die Treffer selbst und die Reihenfolge stimmen, die
Aufteilung bei benachbarten Treffern weicht ab - dokumentiert, nicht stillgelegt.

Batterie: diff-normal-default, diff-normal-lines, tac-regex-sep; 483 Linux.



## grep -c auf einer Binaerdatei, sed und NUL (24.11.2026, acmesh-a8c)

Die Frage im Ticket: NUL als Zeilentrenner. Gemessen gegen GNU grep 3.11 und
GNU sed 4.9 im Referenz-Image, Eingabe "txt\0txt\0txt\n":

    sed 's/txt/TXT/'        GNU: TXT\0txt\0txt   unser: gleich   (NUL bleibt Satzinhalt)
    sed -z, sed -n          unveraendert
    grep txt                beide: "binary file matches", rc 0
    grep -a -c txt          beide: 1
    grep -z -c txt          beide: 3
    grep -c txt             GNU: 3, unser bisher: 1  <- der Fehler

GNU zaehlt eine Binaerdatei ohne -a bei -c satzweise mit NUL als Trenner, obwohl
-z nicht gesetzt ist ("xxx\0xxx\0xxx\n" mit "grep -c x" ergibt 3, mit
"-a -c x" nur 1). Jetzt tut unser grep dasselbe: der Zaehlpfad schaltet fuer
diesen Fall auf den -z-Satz um, womit -v, -w und -x ihre Bedeutung behalten.

sed war nicht zu aendern: es liest NUL bereits als gewoehnliches Byte im Satz.

Batterie: grep-count-binary, grep-count-binary-a, sed-nul-not-separator.



## sed -z: Zeilenumbruch im Satz und der Endtrenner (24.11.2026, acmesh-0l4)

Zwei Abweichungen, gemessen gegen GNU sed 4.9 im Referenz-Image.

1. Ein "\n" im Skript traf den Zeilenumbruch im NUL-Satz nicht, weil der
   Uebergang den Umbruch zu den zwei Bytes 0x01 0x30 maskiert. Jetzt wird das
   Skript bei -z genauso abgebildet, damit Muster und Ersetzung beide wirken:

       printf 'a\nb\0c\n' | sed -z 's/a\nb/X/'   GNU: X\0c\n   unser: gleich

2. Wir haengten am Ende immer einen NUL an. GNU behaelt die Eigenschaft der
   Eingabe: ein letzter Satz ohne Trenner bleibt ohne Trenner. Der Schreiber
   haelt den letzten NUL deshalb zurueck und schreibt ihn nur, wenn mehr folgt
   oder die Eingabe selbst mit NUL endete:

       printf 'a\0b\0' | sed -z 's/a/A/'   GNU und unser: A\0b\0

Grenze, ehrlich gemessen: "N" verbindet in GNU die Saetze mit einem echten
Zeilenumbruch, in unserer Engine mit dem Zeilentrenner der Engine. Sichtbar an

       printf 'a\nb\n' | sed -z 'N;s/\n/+/'
       GNU:   a\nb\n      (das N ergaenzt keinen Umbruch, s trifft nicht)
       unser: a+b\n        (N ergaenzt einen Umbruch, den s dann ersetzt)

Der Umbruch im Skript (Punkt 1) ist damit richtig, die Bedeutung von N in -z
nicht. Steht als Grenze hier und im Ticket; nicht stillgelegt.

Batterie: sed-nul-not-separator (od-Vergleich), 486 Pruefungen Linux.



## sed: l, T, Q und z ergaenzt (24.11.2026, acmesh-qxaf)

Der Befund stand im Ticket: "sed -n l datei" scheiterte mit "Unknown command 'l'".
GNU sed 4.9 gibt damit die Zeile escaped aus. Beim Nachsehen fehlten vier
Befehle: l, T, Q und z.

Umsetzung: die Engine ist jetzt ein Fork von github.com/rwtodd/Go.Sed (MIT) in
internal/gosed, upstream-Commit ba712dc84b62, sonst byte-gleich; nur die vier
Befehle und das Abfangen eines leeren Sprungziels sind von uns, jede Stelle im
Kopf der Datei gekennzeichnet. Die Lizenz liegt bei, und die Lizenzliste in
docs/design/akmesh.md nennt sie. Vorher kam die Engine aus dem Modul-Cache.

Gemessen gegen GNU sed 4.9, gleiche Eingabe, gleiche Ausgabe:

    printf 'abc\n'          | sed -n l   abc$
    a<TAB>b<0x01>c<0x7f>d    | sed -n l   a\\tb\\001c\\177d$
    a<BACKSLASH>b            | sed -n l   a\\\\b$
    200 x                    | sed -n l   Umbruch nach 69 Zeichen, dann BACKSLASH
    s/a/A/;T end;s/.*/no/;:end             no, b, c
    sed 2Q auf a,b                         a
    sed z;s/^/X/ auf a,b                   X, X
    T missing                              sed: unknown label missing (wie GNU's Fehler)

Auch behoben: "T" ohne Label liess den Parser abstuerzen (index out of range);
der Lexer las das Label eines T-Zweigs nicht als Label.

Nicht umgesetzt, weil es mehr braucht als den Befehl: F (Dateiname im Muster-
raum - unsere Engine kennt den Dateinamen nicht), e und s///e (fuehren Programme
aus), s///w (schreibt in eine Datei). Steht im Ticket als Rest.

Tests: TestSedListCommand, TestSedBranchIfUnchanged, TestSedQuitAndZap,
TestSedUnknownLabelStillFails; Batterie sed-l-escape, sed-T-branch, sed-Q-quit,
sed-z-zap.

## apk: replaces und Trigger-Pfade (24.11.2026, acmesh-8h9j)

Zwei Reste aus gk2i, beide mit eigenen Paketen gemessen.

replaces
Paket newtool mit "replaces = oldtool" tritt an dessen Stelle: beim Installieren
verschwindet der Eintrag oldtool, Dateien, die newtool nicht selbst mitbringt,
werden entfernt, gleichnamige Dateien gehoeren danach newtool.

    vorher:  usr/bin/oldtool (oldtool), usr/share/doc/old.txt
    apk add newtool-1.0.0-r0.apk
             "Replacing oldtool (1.0.0-r0) with newtool (1.0.0-r0) (1 file removed, 0 kept)"
    nachher: usr/bin/oldtool = "neu" (von newtool), usr/share/doc/new.txt,
             old.txt weg, apk list zeigt oldtool nicht mehr

Trigger
Ein Trigger besteht aus zwei Teilen, wie bei apk: die Pfade stehen als
"triggers = usr/share/mime" im .PKGINFO, die Handlung im Steuerdatei-Member
.trigger. Beides legen wir unter lib/apk/db/scripts/<paket>.trigger bzw.
.trigger-paths ab, weil die apk-Datenbank keinen Schluessel fuer die Pfade hat
(unser Zusatz, im Code vermerkt).

Die Pfade stehen nicht in der APKINDEX (das Format hat kein Feld dafuer), also
liest apk sie beim Installieren aus dem .PKGINFO im Paket selbst; das ist die
Stelle, an der apk add sie auch hernimmt.

Gemessen: trigpkg (triggers = usr/share/mime, Skript schreibt /trigger.txt)
allein installiert - kein Lauf, weil es selbst nichts unter usr/share/mime
schreibt. Danach writer installiert, das usr/share/mime/new.xml mitbringt:

    (1/1) Installing writer (1.0.0-r0)
      Executing trigpkg-1.0.0-r0.trigger
    OK: 5 B in 1 package
    /trigger.txt = trigger-ran

Grenze: der Vergleich ist ein Pfad-Praefix-Vergleich, keine Mustererkennung;
"usr/share/mime/*" als Pfad wirkt wie "usr/share/mime". Der Trigger laeuft nur
fuer Pakete, deren .trigger-Pfade in diesem Lauf beruehrt wurden, und nicht
nach einem apk del.

Batterie: apk-replaces-file-gone, apk-replaces-file-kept, apk-replaces-record-gone,
apk-trigger-quiet-own, apk-trigger-fires.


## rg -z: Archive durchsuchen (acmesh-5nn, 24.11.2026)

Vergleichswerkzeug: ugrep 7.8.5, /usr/bin/ugrep, Alpine-Repo, seit 23.11.2026
auf diesem Host. Vorlage: ein Verzeichnis mit t.tar (a.txt, b.txt), t.tar.gz
(derselbe tar), z.zip (in/a.txt, in/b.md), nested.zip (inner.zip mit deep.txt,
top.txt), c.txt.gz und n.tar (c.txt.gz); gebaut mit tar, gzip und python3
zipfile. Alle Laeufe im selben Verzeichnis, ohne Pfadangabe relativ.

    ugrep -z hello t.tar        -> {a.txt}:hello alpha / {b.txt}:hello beta
    ugrep -z hello t.tar.gz     -> {a.txt}:hello alpha / {b.txt}:hello beta
    ugrep -z hello z.zip        -> {in/a.txt}:hello inner
                                   {in/b.pdf}:%PDF hello pdf
    ugrep -z hello nested.zip   -> {top.txt}:hello alpha
                                   Binary file nested.zip{inner.zip} matches
    ugrep -z --zmax=2 hello nested.zip
                                -> {inner.zip:deep.txt}:hello deep
    ugrep -z -l hello z.zip     -> z.zip{in/a.txt} / z.zip{in/b.md}
    ugrep -z -c hello z.zip     -> z.zip{in/a.txt}:1 / z.zip{in/b.md}:1
    ugrep -c hello a.txt        -> 1
    ugrep -z hello a.txt.gz     -> hello alpha
    ugrep -z hello .            -> a.txt:hello alpha
                                   z.zip{in/a.txt}:hello inner
                                   Binary file nested.zip{inner.zip} matches
                                   t.tar{a.txt}:hello alpha
                                   a.txt.gz:hello alpha
                                   t.tar.gz{a.txt}:hello alpha
    ugrep -z --zmax=0 ...       -> ugrep: invalid argument --zmax=0, rc 2
    ugrep -z --zmax=100 ...     -> ugrep: option --zmax argument exceeds upper
                                   limit, rc 2
    gz im tar, --zmax=1         -> keine Ausgabe, rc 1
    gz im tar, --zmax=2         -> {c.txt.gz}:hello alpha

Daraus uebernommen: Etikettebenen mit Doppelpunkt, ein nur komprimiertes
Argument druckt nackte Zeilen, ein Archiv auf der Kommandozeile laesst bei
ugrep den Archivnamen im Treffer weg (im Walk steht er davor). Wir drucken
immer das volle Etikett (t.tar{a.txt}, auch bei -l und -c), weil ein Treffer
sonst nicht auflösbar ist - die einzige bewusste Abweichung in der Ausgabe.
Golden: TestAgainstUgrep vergleicht bei einem Walk ueber . die Etiketten und
Exitcodes; ohne ugrep auf PATH meldet er sich als uebersprungen.

Groessen aus der report-Zeile des Baus (-s -w, gestrippt), vorher aus einem
Arbeitsbaum auf 6645339 (beide Baeue mit derselben Toolchain und demselben
Satz):

    linux   vorher 19.0 MiB (19923171 Bytes) -> nachher 19.1 MiB (19988707 Bytes), statically linked, stripped
    windows vorher 17.7 MiB (18525184 Bytes) -> nachher 17.7 MiB (18592768 Bytes), Windows PE, stripped

Beide bleiben unter der Warnlinie 25 MB (die harte Grenze ist 30 MB); der
Zuwachs sind 65 536 Bytes Linux und 67 584 Bytes Windows.

Laufzeit, 20 docx (je ein Absatz) in akte.zip (52 095 Bytes), -l, bester von
drei Laeufen auf dem gebauten linux-Binary:

    ./akmesh rg -z --pre any2md -l 'endet am 31.12' akte.zip   0.02 s, rc 0, 20 Etiketten
    ./akmesh rg -z -l 'endet am 31.12' akte.zip                0.00 s, rc 1

Trefferform: akte.zip{akte/d1.docx}. Ohne --pre bleibt der docx-Text unsichtbar
(Gegenprobe im selben Lauf), wie bei acmesh-idv.

Batterie: 499 Linux / 386 Windows, 0 Fehler; die neuen Pruefungen sind
rg-z-tar-label, rg-z-tar-list, rg-z-tar-no-hit, rg-z-bad-zmax. help-audit
--check ./akmesh endet mit 0, -z und --zmax stehen im rg-Hilfetext.

## Build: Inlining an (acmesh-5gkk, 24.11.2026)

Aenderung: `-gcflags=all=-l` aus der go-build-Zeile in scripts/build-bb.sh
entfernt, sonst dieselben Schalter (`-mod=vendor -a -ldflags "-s -w -buildid=
-X akmesh/internal/appname.Name=..." -trimpath`), dieselbe Toolchain (go 1.27.4
linux/amd64), beide Ziele hintereinander gebaut. Die "vorher"-Binaries lagen
noch aus dem vorigen Bau vor und wurden vorher beiseite gelegt.

Groessen aus der report-Zeile:

    linux   vorher 19.1 MiB (19988707 Bytes) -> nachher 21.5 MiB (22511843 Bytes), +2523136 Bytes
    windows vorher 17.7 MiB (18592768 Bytes) -> nachher 19.6 MiB (20598784 Bytes), +2006016 Bytes

Beide unter der Warnlinie 25 MB (harte Grenze 30 MB). Der Bau meldet den
Zuwachs selbst ("size: akmesh grew by ...").

Laufzeit, bester von drei Laeufen, beide Binaries nacheinander im selben
Verzeichnis:

    grep -rn 'func main' corpus            (29.2 MB in 1491 Dateien)
        mit Inlining aus (vorher) 0.17 s  ->  mit Inlining an 0.12 s   (-29 %)
    awk '{s[$1]+=$2} END{print s["k1"]}' awk.txt   (300 000 Zeilen)
        mit Inlining aus (vorher) 0.06 s  ->  mit Inlining an 0.04 s   (-33 %)

Vorlage: corpus mit python3 erzeugt (1491 .go-Dateien, je ~200 Textzeilen plus
"func main()"), awk.txt mit 300 000 Zeilen "kN M" (random.seed(7)).

Batterie: 499 Linux / 386 Windows, 0 Fehler. help-audit --check ./akmesh rc 0.

## Profilgroessen fuer die Aufteilung (24.11.2026)

Wegwerf-Profile (`scripts/profiles/zz-*.txt`, nach der Messung geloescht),
linux amd64, go 1.27.4, Inlining an, gestrippt; Zahlen aus der report-Zeile:

    voll (heute)                                 22511843 Bytes  21,5 MiB
    fs  (alles ausser Netz)                      17723619 Bytes  16,9 MiB
    nur Text und Dateien, 37 Namen               15728867 Bytes  15,0 MiB
    nur Shell (sh, gosh)                         15130851 Bytes  14,4 MiB
    nur Netz (10 Namen)                          13127907 Bytes  12,5 MiB
    nur Dokumente (14 Namen)                     10432739 Bytes  10,4 MiB
    nur apk (4 Namen)                             9208035 Bytes   8,8 MiB
    nur Dienste und Benutzer (14 Namen)           4407523 Bytes   4,2 MiB
    ein eigener Befehl (pwd)                      3363043 Bytes   3,2 MiB
    ein u-root-Befehl (more)                      2437347 Bytes   2,3 MiB

Befehl je Zeile: `GOTOOLCHAIN=auto ./scripts/build-bb.sh linux <profil>`.
Die Schlussfolgerung (Paketgrenze in internal/tools, vier Binaries) steht in
docs/design/split.md.

Nebenbefund und behoben: der Zweig fuer Profile mit Tags war seit 2fa3a8c
kaputt. Dort stand `export GOFLAGS=` und `export GOWORK=off"-tags=$TAGS"`, also
ein ungueltiger Workspace-Wert; jeder Bau mit `tags` (fs, ext, fs-nocpio)
brach mit "exit status 1" ab, ohne Meldung. Nach dem Zuruecksetzen von
GOFLAGS auf `-tags=$TAGS` und GOWORK auf den eigenen Workspace baut fs wieder:
vorher Abbruch, nachher 17723619 Bytes.


## Paketgrenze in internal/tools (acmesh-58me, 25.11.2026)

Umbau ohne Verhaltensaenderung: die schweren Befehlsgruppen (apk, Netz, Shell,
jq) liegen in eigenen Paketen mit eigener Tabelle, `internal/tools` behaelt den
Sockel. Der gemeinsame Einstieg (Policy, Hilfe-Gatter) steht in
`internal/cmdrun`; `internal/cmds` ist die Sammeltabelle fuer Tests.

Gemessen mit Wegwerf-Profilen (`scripts/profiles/zz-*.txt`, danach geloescht),
linux amd64, go 1.27.4, Inlining an, gestrippt; Zahlen aus der report-Zeile,
"vorher" aus der Messung vom 24.11.2026 im Abschnitt darueber:

    nur Text (37 Namen)   15728867 -> 8028387 Bytes
    nur Shell (sh, gosh)  15130851 -> 4817123 Bytes
    nur apk (4 Namen)      9208035 -> 9208035 Bytes
    voll                  22511843 -> 22507747 Bytes

Befehle:

    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux zz-text
    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux zz-apk
    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux zz-sh

Testbatterie, neuer Gruppenmodus (`-g NAME`), linux:

    documents  38 Pruefungen, 0 Fehler
    files     246 Pruefungen, 0 Fehler
    system    148 Pruefungen, 0 Fehler
    network    21 Pruefungen, 0 Fehler
    shell       5 Pruefungen, 0 Fehler
    services    0 Pruefungen (die Batterie hat keine Faelle fuer die Daemons)
    voll      499 Pruefungen, 0 Fehler

Ein einzelner Befehl geht auch: `./scripts/test-akmesh.sh ./akmesh -g rg` sind
11 Pruefungen, `-g sed` auf dem Windows-Binary 12. Die Gruppen- und
Befehlsnamen kommen aus der Liste, die das Binary fuer einen unbekannten Namen
ausgibt; ein unbekannter Name endet mit Exit 2 statt mit 0 Pruefungen.

Windows kann dieselbe Aufteilung: derselbe Schnitt, dasselbe Profil

    GOTOOLCHAIN=auto ./scripts/build-bb.sh windows zz-text
    -> report: akmesh-zz-text.exe is 6.9 MiB (7268352 bytes), Windows PE, stripped

Der Schnitt haengt also nicht an den Build-Tags des Linux-Zweigs; die Bloecke
sind gewoehnliche Pakete und gelten fuer beide Ziele. Vorher-Wert fuer Windows
liegt nicht vor (die Analyse vom 24.11.2026 hat nur linux gemessen).

## Zweiter Schnitt: sed/awk und diff/patch als eigene Bloecke (acmesh-rnyu, 25.11.2026)

Wegwerfprofile in `scripts/profiles/zz-*.txt` (danach geloescht), linux amd64,
go 1.27.4, Inlining an, gestrippt, Zahlen aus der report-Zeile:

    Text mit sed/awk/diff/patch   8028387 -> 7860451 Bytes
    Text ohne sie und ohne tar    6881507 Bytes
    nur cat                       2457827 Bytes
    nur cat und tar               3752163 Bytes
    nur grep                      4210915 Bytes
    nur crond                     3911907 Bytes
    voll                         22507747 Bytes (unveraendert)
    voll, Windows                20593152 Bytes

Was die Zahlen sagen: pcre2 (grep -P) kostet rund 1,75 MiB, der Dienst-Unterbau
mit robfig/cron rund 1,45 MiB, Go.Sed und goawk zusammen rund 0,8 MiB. tar
kostet allein neben cat 1,29 MiB, im Text-Profil aber nur 164 KiB, weil die
Dateiwerkzeuge seine Abhaengigkeiten schon bezahlen. Die Textwerkzeuge sind
damit nicht der schwere Teil des Sockels - die naechsten beiden Schnitte sind
Dienste (acmesh-rk8i) und pcre2.

Befehle:

    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux zz-text   # keep ...
    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux zz-base   # ohne sed/awk/diff/patch
    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux zz-cat    # keep cat
    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux zz-grep   # keep grep
    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux zz-crond  # keep crond

## apk: atomares Schreiben und Selbst-Update (acmesh-vrt1, acmesh-ieh3, 25.11.2026)

Vorher, gemessen in `/root/.hermes/cache/scratch/selfup` (linux, WSL2):

    Schreibversuch auf ein laufendes Binary   -> "Text file busy"
    rename ueber dasselbe laufende Binary     -> gelingt, Prozess laeuft weiter

Daraus folgen die beiden Aenderungen: Nutzdateien werden als Temp-Datei im
Zielverzeichnis geschrieben und per rename eingesetzt (acmesh-vrt1); das eigene
Binary wird vor dem Ersetzen einmal gestartet (acmesh-ieh3).

Groesse des vollen Binaries nach den beiden Aenderungen (linux amd64, go 1.27.4,
Inlining an, gestrippt, aus der report-Zeile):

    22507747 -> 22511843 Bytes   (+4096 Bytes fuer die Pruefung)

Windows: 20600320 Bytes.

Kosten der Pruefung, gemessen mit `./akmesh true` (das ist der Befehl, den die
Pruefung selbst startet), je drei Laeufe:

    0.00 s   0.00 s   0.00 s

Die Pruefung ist damit im Rauschen; sie kostet einen Prozessstart.

Batterie: 499 Pruefungen linux, 0 Fehler; Hilfe-Audit 0. Neue Go-Tests:
TestWriteMemberKeepsTheOldFileWhenTheCopyFails, TestWriteMemberReplacesRunning
Executable, TestExtractDefersTheRunningBinary, TestAddChecksTheOwnBinaryBefore
ReplacingIt (zwei Faelle: gute Fassung wird eingesetzt, kaputte laesst die alte
stehen und endet mit 1).

## RTF: Blöcke, Tabellen, Links, Listenebenen (acmesh-crc9, 25.11.2026)

Dieselbe Datei (2x2-Tabelle, ein HYPERLINK-Feld, eine zweistufige Liste),
gelesen vom Binary vor und nach dem Umbau.

Vorher, `./akmesh any2md datei.rtf`:

    # Rueckfluss

    Vor der Tabelle.

    NameWertAlphaEinsBetaZweiNach der Tabelle.

    Ein  im Satz.

Nachher, `./akmesh any2md datei.rtf`:

    # Rueckfluss

    Vor der Tabelle.

    | Name | Wert |
    | --- | --- |
    | Alpha | Eins |
    | Beta | Zwei |

    Nach der Tabelle.

    Ein [Verweis](https://example.com/x) im Satz.

    1. Eins
      - Zwei

    Ende.

Gesucht, `./akmesh rg --pre any2md Verweis datei.rtf`: vorher kein Treffer
(der Linktext war weg), nachher `Ein [Verweis](https://example.com/x) im Satz.`

Groesse des vollen Binaries (linux amd64, go 1.27.4, Inlining an, gestrippt):

    22511843 -> 22540515 Bytes   (+28672 Bytes fuer Parser und Tabellenschreiber)
    Windows:     20600320 -> 20625920 Bytes

Batterie: 507 Pruefungen linux (vorher 499; neu: 6 x rtf2md Tabelle/Link/Liste,
2 x rg --pre auf demselben Dokument), 0 Fehler. Hilfe-Audit 0.
`go test ./internal/rtfmd` mit den alten Fixtures unveraendert gruen; neun neue
Tests fuer Tabelle, Zeile ohne \\cell, Link mit und ohne Ziel, Listenebenen,
Link-Ziel mit Leerzeichen, \\ucN-Ersatz im Textlauf, fremde Code page.

## Zweiter Verteiler akmesh-docs (acmesh-h3ux, 25.11.2026)

`cmd/akmesh-docs` mit eigener Tabelle in `internal/doccmd`, gebaut in
`scripts/build-bb.sh` neben dem vollen Binary (linux und windows, gestrippt,
Inlining an):

    akmesh-docs      11612387 Bytes  11.1 MiB
    akmesh-docs.exe  11817984 Bytes  11.3 MiB
    (voll, zum Vergleich: 22540515 / 20625920 Bytes)

Die Erwartung im Ticket war 10-11 MiB gegen 15,0 MiB fuer ein Text-Binary; die
Messung liegt mit 11,1 MiB knapp darueber und deutlich unter dem vollen Binary.

Wovon die Groesse kommt, gemessen als Wegwerf-Tabellen (gleiche Flags, gestrippt):

    volle Tabelle (14 Namen + rg)                 11612387
    ohne rg                                       10264803   (rg:   1347584)
    ohne die Schreiber (md2pdf, md2docx, md2epub,  6070499   (Schreiber: 5541888)
      html2docx, html2epub)
    ohne die Leser (any2md, *2md, pdf2html,       11550947   (Leser: 61440)
      epub2html)

Die Leser kosten in diesem Binary fast nichts, weil die Schreiber dieselben
Bibliotheken ziehen (goldmark, goldmark-pdf, gofpdf, Schriftarten, go-epub,
docx). Wer nur liest, also any2md plus rg, liegt bei 6,1 MiB - deshalb ist der
Vorschlag "Schreiber in ein eigenes Paket" als Ticket acmesh-... vermerkt.

Batterie mit Befehlsliste (`-c`, neu):

    ./scripts/test-akmesh.sh ./akmesh-docs -g documents -c "<14 Namen + rg>"
    linux:   57 Pruefungen, 0 Fehler
    windows: 57 Pruefungen, 0 Fehler

Volles Binary unveraendert: 22540515 Bytes, Batterie 507 Pruefungen, 0 Fehler.
Die Gruppe `documents` der vollen Batterie hat 44 Pruefungen; die 13 weiteren
hier kommen von den rg-Pruefungen, die bei `-g documents` nicht mitlaufen.

Zwei Nachbesserungen an der Batterie, die erst der zweite Verteiler zeigte:

- `-c/--commands LIST` gibt die Befehlsliste vor, statt sie dem Binary
  abzufragen; ein Verteiler ohne Gruppen-Sonde braucht das.
- Der rg-`-z`-Tar-Fixture wurde bisher mit dem eigenen `tar` gebaut. Ein
  Teil-Binary hat kein tar, die Pruefung schlug dann am Fixture fehl, nicht an
  rg. Jetzt faellt der Aufbau auf das tar des Wirts zurueck.

## Leser und Schreiber getrennt (acmesh-1zzk, 25.11.2026)

`internal/doccmd` fuehrt nur noch die Leser (any2md, pdf2md, docx2md, epub2md,
rtf2md, html2md, pdf2html, epub2html, md2txt-l) und rg; die fuenf Schreiber
(md2pdf, md2docx, md2epub, html2docx, html2epub) stehen in `internal/writecmd`.
Der Verteiler selbst (Namensaufloesung, Liste, Policy) liegt in
`internal/multicall` und wird von beiden benutzt, damit sie nicht auseinander
laufen. Gebaut, gestrippt, Inlining an:

    akmesh-docs       6070499 Bytes   5.8 MiB   (vorher 11612387)
    akmesh-docs.exe   6206976 Bytes   5.9 MiB
    akmesh-write      9609443 Bytes   9.2 MiB
    akmesh-write.exe  9796096 Bytes   9.3 MiB
    akmesh           22540515 Bytes  21.5 MiB   (unveraendert)

Die Trennung bringt fuer den Lesefall 5.5 MiB weniger, fuenfzig Prozent des
bisherigen Text-Binaries. Das Schreib-Binary ist mit 9.2 MiB fast so gross wie
beide zusammen abzueglich Basis: es zahlt die Laufzeit und goldmark selbst, die
im Leser schon stecken.

Batterie, je mit `-c` Befehlsliste, linux:

    akmesh-docs   -g documents -c "<9 Leser + rg>"   42 Pruefungen, 0 Fehler
    akmesh-write  -g documents -c "<5 Schreiber>"    15 Pruefungen, 0 Fehler
    akmesh        voll                              507 Pruefungen, 0 Fehler

Zwei Nachbesserungen an der Batterie, die die Trennung erzwungen hat: eine
Pruefung, die ihre Ausgabe zurueckliest, nimmt sich das Leser-Binary von
nebenan (`read_doc`), eine Leser-Pruefung, die ein PDF oder EPUB als Fixture
braucht, das Schreib-Binary von nebenan (`write_doc`). Beim vollen Binary und
bei den jeweils zustaendigen Teil-Binaries ist das dasselbe Binary wie vorher.

Antwort auf die Frage im Ticket: ein Harness, das Dokumente liest, braucht die
Schreiber nicht - 5.8 statt 9.2 MiB. Wer Berichte erzeugt, installiert
zusaetzlich akmesh-write.

## Dienste als eigener Block (acmesh-rk8i, 25.11.2026)

`internal/toolsvc` fuehrt die sieben Namen der Gruppe "Services": init, getty,
login, crond, syslogd, logger, logread. Die Umsetzungen (internal/akinit,
internal/getty, internal/login, internal/crond, internal/syslog) bleiben, wo sie
sind; die sieben Zeilen in `internal/tools/registry.go` sind weg, cmd/<name>
ruft `toolsvc.Run`. Damit ist die Blockgrenze auch eine Linkergrenze, wie bei
den anderen Bloecken seit a310842.

Neutralitaet, gemessen per Zwischenbau (A/B, gleiche Flags, gestrippt, linux):

                              vor dem Verschieben   nach dem Verschieben
    volles Binary                      22540515             22540515
    Profil nur cat                      2457827              2457827
    Profil nur crond                    4317411              4317411

Das Verschieben aendert an Groessen nichts - es macht die Grenze nur explizit
und gibt der Gruppe eine eigene Tabelle.

Die frueher notierte Zahl 3911907 fuer "nur crond" (25.11., vor tar/sed/Aufteilung)
gilt nicht mehr; 4317411 ist der Stand heute. Der Unterschied von rund 405 KB
kommt aus dem Code der Dienste (Crontab-Verzeichnis, Signale), nicht aus dem
Block - der Vergleich oben zeigt, dass das Verschieben selbst nichts kostet.
crond kostet damit 1.86 MB gegen ein Binary mit nur cat.

Batterie: 520 Pruefungen linux (vorher 507), 0 Fehler; neu ist die Gruppe
services mit 13 Pruefungen, die vorher gar keine hatte:

    init/getty/login/crond/syslogd/logger/logread -h   je eine Pruefung
    logread-all, logread-tail                          gespeicherte Zeilen und -n
    crond-bad-line, crond-bad-line-names-it            kaputte Crontab, Exit 1 und Zeile
    logger-no-socket                                   Fehler statt stillem Verschwinden
    syslogd-chain                                      syslogd schreibt, logger sendet, logread liest

## grep -P bleibt, und es ist echtes PCRE2 (acmesh-cv6h, 25.11.2026)

Die Frage im Ticket war, ob `grep -P` ueberhaupt gebraucht wird oder ob eine
Go-Regexp mit klarer Fehlermeldung reicht. Antwort nach Messung und Code:
`-P` bleibt, und es ist keine Notloesung.

- `internal/forked/grep` haengt `-P` an `internal/pcre`, und das ist
  github.com/go-regexp/pcre2 v0.1.0, reines Go ohne cgo. Lookahead,
  Lookbehind, `\K` und possessive Quantoren laufen, gemessen in der Batterie
  mit vier Pruefungen: grep-pcre-lookahead, grep-pcre-k, grep-pcre-possessive,
  grep-pcre-bad-pattern (Exit 2 mit Meldung).
- Die Entscheidung steht schon in docs/pcre-recherche.md (25.11.): pcre2 statt
  regexp2, weil regexp2 die .NET-Engine ist und genau `\K` und die possessiven
  Quantoren nicht kennt - also die Faelle, fuer die ein Agent `-P` ueberhaupt
  tippt.
- groesse: Profil nur grep 4 210 915 Bytes gegen Profil nur cat 2 457 827
  Bytes, also rund 1,75 MiB fuer grep samt PCRE2 und der forked-Grep-Umsetzung.
  Eine Fassung ohne `-P` waere nur ueber einen eigenen Block zu haben
  (grep-pcre), und der kostet mehr Pflege als er spart, solange grep im Sockel
  liegt und dort ohnehin gebraucht wird.
- Verhalten unveraendert: kein stiller Rueckfall auf die Go-Engine. Ein Muster,
  das PCRE2 nicht uebersetzt, endet mit 2 und nennt den Fehler. `--engine`
  gibt es nur bei rg, nicht bei grep - das ist GNU-konform.

## Netz- und Shell-Binary und ein Verteiler-Fehler (25.11.2026)

`internal/netcmd` (curl, wget, ssh, scp, httpd, mkcert, verify, certinfo) und
`internal/shellcmd` (sh, gosh, apk, apkbuild, apkreport, apkguard) mit
`cmd/akmesh-net` und `cmd/akmesh-shell`; beide ueber denselben Verteiler
`internal/multicall`. Gebaut, gestrippt, linux:

    akmesh        22540515 Bytes  21.5 MiB
    akmesh-docs    6070499 Bytes   5.8 MiB
    akmesh-write   9609443 Bytes   9.2 MiB
    akmesh-net    10477795 Bytes  10.0 MiB
    akmesh-shell   8986851 Bytes   8.6 MiB
    Summe         57.68 MiB in fuenf Binaries (voll steckt in jedem mit drin)

Batterie, je mit `-c` Befehlsliste, linux:

    akmesh-net    -c "curl wget ssh scp httpd mkcert verify certinfo"   25, 0 Fehler
    akmesh-shell  -c "sh gosh apk apkbuild apkreport apkguard"          62, 0 Fehler
    akmesh  voll                                                       520, 0 Fehler

Drei Befunde, die erst die Teil-Binaries zeigten:

1. `httpd` ohne `-f` koppelt sich ab, indem es dasselbe Binary mit `httpd -f ...`
   erneut startet, und nimmt den Befehlsnamen aus `os.Args[0]`. Der
   u-root-Verteiler setzt `os.Args[0]` auf den Befehlsnamen, der eigene Verteiler
   tat es nicht - das Kind startete als `akmesh-net -f ...`, der Verteiler las
   `-f` als Befehl, und der Server gab eine pid aus und bediente nie. Behoben in
   `internal/multicall` (os.Args wird vor dem Aufruf auf den Befehlsnamen
   gesetzt), Test `TestCommandSeesItsOwnName`; akmesh-net danach 25 Pruefungen,
   0 Fehler.
2. Ein apk-Installationsskript ruft `mkdir`, und mkdir liegt im Sockel:
   akmesh-shell braucht akmesh fuer die Befehle, die ein Skript aufruft. Die
   Pruefung apk-script-own-mkdir laeuft deshalb nur, wenn das gepruefte Binary
   mkdir wirklich kann (`mkdir -p` auf ein Probedirectory, nicht `--help`: bei
   u-root endet `--help` mit 1 und haette die Pruefung still verschluckt).
3. Beide Binaries brauchen fuer ihre Ruecklesepruefungen ein Nachbar-Binary
   (read_doc/write_doc), sichtbar in den Pruefungszahlen: net 25 statt mehr,
   shell 62.

### Zwei Images (25.11.2026)

    ./scripts/make-image.sh           akmesh:latest        22.8 MB
    ./scripts/make-image.sh --split   akmesh-split:latest  57.8 MB

Beide geprueft mit podman (ls /, sort, uname, cat /etc/passwd, date, awk, grep,
ps -e mit Prozessen). Im geteilten Image zeigt der Symlink auf das richtige
Binary: /bin/any2md -> akmesh-docs, /bin/md2pdf -> akmesh-write, /bin/curl ->
akmesh-net, /bin/sh -> akmesh-shell, /bin/cat -> akmesh; any2md -h und md2pdf -h
antworten ueber den Symlink.

    Startdauer, 5 Laeufe:   ein-Binary 1034 ms, geteilt 703 ms
    50 x /bin/true:         23.82 ms           20.22 ms

Ein Fehlversuch, der hier hingehört: der erste Bau des Ein-Binary-Images lief
gleichzeitig mit dem Windows-Bau und scheiterte an fehlenden Dateien im
gemeinsamen .build-Ordner. Zwei Bauten im selben Baum vertragen sich nicht; der
zweite Lauf allein war gruen.

Windows, dieselben fuenf Binaries, gestrippt (`./scripts/build-bb.sh windows`):

    akmesh.exe        20625920 Bytes  19.7 MiB
    akmesh-docs.exe    6207488 Bytes   5.9 MiB
    akmesh-write.exe   9796096 Bytes   9.3 MiB
    akmesh-net.exe    10759168 Bytes  10.3 MiB
    akmesh-shell.exe   9252864 Bytes   8.8 MiB

### Teil-Binaries unter Windows, und zwei Batterie-Fehler (25.11.2026)

    akmesh-net.exe    -c "curl wget ssh scp httpd mkcert verify certinfo"   25, 0 Fehler
    akmesh-shell.exe  -c "sh gosh apk apkbuild apkreport apkguard"           3, 0 Fehler
    akmesh-write.exe  -c "md2pdf md2docx md2epub html2docx html2epub"       15, 0 Fehler
    akmesh-docs.exe   -c "<9 Leser + rg>"                                   42, 0 Fehler

Die Shell-Gruppe hat unter Windows nur drei Faelle (sh-echo, sh-var, sh-status):
die apk-Pruefungen brauchen eine Wurzel und laufen dort nicht.

Drei Fehler auf dem Weg dorthin, alle in der Batterie, alle gemessen:

1. httpd-detach-stopped schlug fehl, weil die Nachbarsuche im Temp-Ordner der
   .exe-Kopie suchte - dort liegt kein zweites Binary. Jetzt merkt sich die
   Batterie den Pfad, den der Aufrufer genannt hat (ORIG_BIN).
2. Danach schlug es wieder fehl, weil ohne Endung gesucht wurde: neben
   akmesh-net.exe liegt akmesh (Linux) und akmesh.exe (Windows), und das
   Linux-Binary gewann - dessen kill erreicht eine Windows-pid nicht. Die Suche
   nimmt jetzt $NSUF (.exe, wenn das gepruefte Binary eines ist).
3. Zwei Laeufe gleichzeitig vertragen sich nicht: waehrend der Shell-Lauf lief,
   aenderte ich das Skript, und beide Laeufe brachen mit Syntaxfehlern ab. Die
   Ergebnisse solcher Laeufe sind keine Messung.

Der eigentliche Grund fuer eine ganze Serie von Fehlschlaegen war die Umgebung,
nicht der Code: WSL verlor die Interop-Registrierung, jede .exe endete mit
"Exec format error", auch cmd.exe. Zurueck mit

    echo ':WSLInterop:M::MZ::/init:PF' > /proc/sys/fs/binfmt_misc/register

Danach waren net und shell sofort gruen. Die Registrierung haelt nur eine Weile;
sie muss unmittelbar vor dem Lauf stehen.

## Go-Pruefkette ueber den ganzen Baum (25.11.2026)

Anlass: alle Pruefungen aus `go-idioms` einmal komplett, nicht nur vet und test.
Toolchain zuerst: go.mod fuehrt go 1.27.4, installiert war go1.27.4, und go.dev
bot nichts Neueres an - es gab nichts anzuheben.

Fuenf Schritte, je ein Commit:

    7456eca  brotli 1.2.6 -> 1.2.7, klauspost/compress 1.17.4 -> 1.20.2
    1a20ae2  gofmt sedawk, Selbstzuweisung in diffpatch (vet)
    6b8a0a4  go fix ueber 101 Dateien, +231/-340 Zeilen
    b3e88e6  34 unbenutzte Deklarationen entfernt
    3b7a36f  abgekuendigte APIs, httpd-Fehlerpfad, Rest von staticcheck

Ergebnis nach dem letzten Schritt: gofmt leer, go build leer, go vet leer,
go test -count=1 ./... gruen, staticcheck ohne einen Fund, govulncheck
"No vulnerabilities found", Batterie 520 Pruefungen 0 Fehler.

Was die Werkzeuge fanden, das kein Test gezeigt haette:

- govulncheck, zwei erreichbare Schwachstellen: GO-2026-6888 in
  andybalholm/brotli 1.2.6 (behoben in 1.2.7) und GO-2026-6865 in
  klauspost/compress 1.17.4 (behoben in 1.20.2), beide ueber xargs und iconv
  erreichbar. Nach dem Anheben meldet govulncheck nichts mehr.
- staticcheck, ein echter Fehler: internal/httpd kaufte im CA-Zweig
  `signer, err := newSNISigner(...)`, und das `err = s.ServeTLS(...)` danach
  schrieb in diese verschattete Variable - ein Fehler von ServeTLS mit eigenem
  Zertifikat wurde also verschluckt. Jetzt heisst die innere Variable sErr.
- staticcheck, 34 unbenutzte Deklarationen, darunter vier Funktionen in apkcmd,
  ein ganzer unbenutzter Typ samt zwei Methoden in sh, drei Funktionen in odump
  und zwei in pdfmd. Zwei Dateien (tools/platform_unix.go und
  platform_windows.go) enthielten nur noch diese beiden toten Funktionen und
  sind entfallen.
- go fix: strings.Cut 40 Stellen, strings.SplitSeq 41, errors.AsType 11,
  slices.Backward 2, for i := range n 13, min/max 14. Sauber, Tests gruen.
- Fuenf GNU-Fehlertexte (tr, useradd) tragen absichtlich Zeilenumbruch und
  Ausrufezeichen; sie sind mit //lint:ignore ST1005 samt Grund versehen, statt
  den Wortlaut zu verbiegen.

Groesse nach allem, linux, gestrippt:

    akmesh        22573283   (vorher 22540515, +32 KB durch compress 1.20.2)
    akmesh-write   9617635
    akmesh-net    10485987
    akmesh-shell   9015523

### WSL-Image (25.11.2026)

    ./scripts/make-wsl-image.sh

    report: akmesh is 21.5 MiB (22511740 bytes), statically linked, stripped
    143 Namen nach /bin gelinkt
    CA-Bundle 224008 Bytes
    Rootfs 178 Eintraege, tar 22 835 200 Bytes

Im Rootfs per chroot geprueft, alle Pruefungen bestanden:

    sh -c 'echo shell-ok'                      shell-ok
    sh -l -c 'echo $PATH'                      /usr/local/sbin:...:/bin
    grep -c . /etc/passwd                      3
    grep '^akmesh:' /etc/passwd                akmesh:x:1000:1000:...
    akmesh ls /etc                             group hosts nsswitch.conf ...
    akmesh uname -s                            Linux
    echo akmesh | akmesh su akmesh -c 'id -un' akmesh

Das Netzwerk ist bewusst nicht konfiguriert: Ubuntu-24.04 und golang tragen in
/etc/wsl.conf nur [boot] bzw. [automount], und WSL schreibt beiden die
resolv.conf mit "nameserver 10.255.255.254" plus den Windows-Suchdomaenen. Das
Image setzt generateResolvConf = true und generateHosts = true, also dasselbe.

Befund: unser sh kennt "-l -c", aber nicht "-lc". Die Pruefung im Skript nutzt
deshalb die getrennte Form.

### WSL-Import und erster Start (25.11.2026)

    WSL-Version 3.0.5.0, Kernel 6.18.58.1-1
    wsl --import akmesh C:\temp\akmesh \\wsl.localhost\golang\root\akmesh\akmesh-wsl.tar
    -> erfolgreich, DISTRO akmesh in "wsl -l -v"

    wsl -d akmesh -- id                uid=1000(akmesh) gid=1000(akmesh) groups=1000(akmesh)
    wsl -d akmesh -- sh -c 'echo $USER $HOME'   akmesh /home/akmesh
    wsl -d akmesh -- uname -s -r       Linux 6.18.58.1-microsoft-standard-WSL2
    wsl -d akmesh -- akmesh curl -s -o /dev/null -w '%{http_code}' https://example.com
                                       https=200
    /etc/resolv.conf (von WSL geschrieben)      nameserver 10.255.255.254
                                               search example.local fritz.box

C:-Mount: "wsl: Failed to mount C:\" bei jedem Start. Sonde an /bin/mount, die
jeden Aufruf mitschrieb, wurde nie ausgefuehrt; ohne das mount der Distribution
bleibt der Fehler gleich. In der golang-Distro steht /mnt/c als
"9p ... aname=drvfs;path=C:\;...;trans=fd". Unser mount kennt drvfs nicht
(ENODEV). automount deshalb aus; Start danach ohne Warnung.

### C:-Mount in der WSL-Distro (25.11.2026)

Vorzustand: "wsl: Failed to mount C:\" bei jedem Start, /mnt/c leer.
Kernel-Log (alle Distros teilen den Ringpuffer, gelesen aus golang):

    WSL (1 - init(akmesh)) ERROR: UtilCreateProcessAndWait:744: /bin/mount failed with status 0x200

0x200 ist Exitcode 2 - unser mount kannte drvfs nicht. WSL ruft also
"/bin/mount --internal-only -t drvfs C: /mnt/c -o ..." (belegt in
src/linux/init/drvfs.cpp, MountFilesystem) und drvfs selbst ist der
Einstiegspunkt "mount.drvfs" von /init (argv[0]).

Mit dem neuen internal/mount:

    /bin/mount -t drvfs C: /mnt/c -o uid=1000,gid=1000
    -> /proc/mounts: C: /mnt/c 9p rw,relatime,
       aname=drvfs;path=C:;uid=1000;gid=1000;symlinkroot=/mnt/,cache=0x5,
       access=client,msize=65536,trans=fd,rfd=3,wfd=3

Nach Neustart der Distro ohne Handgriff:

    wsl -d akmesh -- sh -c 'ls /mnt/c | head -3'    $Recycle.Bin, $WINDOWS.~BT, BG
    wsl -d akmesh -- sh -c 'grep -c "/mnt/c " /proc/mounts'   1
    wsl -d akmesh -- sh -c '/mnt/c/Windows/System32/cmd.exe /c echo interop-ok'   interop-ok

Batterie danach 520 Pruefungen, 0 Fehler; staticcheck leer.

Nebenbefund: unser ln versteht "-sf" nicht zusammengezogen (wie sh "-lc"),
sondern nur "-s -f".

### Login-Shell in WSL (25.11.2026)

    C:\Users\user>wsl -d akmesh
    Failed to run command: command is not present in akmesh: -sh

WSL startet die Shell aus /etc/passwd mit argv[0]="-sh". Nach dem Patch in
scripts/build-bb.sh (Strich nur fuer das Nachschlagen abschneiden, an beiden
Namensstellen):

    ./akmesh -sh -c 'echo login-ok'     login-ok
    wsl -d akmesh  (stdin /dev/null)    keine Meldung mehr, Login-Shell startet

Nebenbefund: unser ln versteht "-sf" nicht zusammengezogen (nur "-s -f").

### WSL-Image: Alpine-Pakete, su und Prompt (25.11.2026)

Image nach den Aenderungen: 25 968 640 Bytes, 186 Eintraege, /bin/su setuid
(mode 4755, 3 129 504 Bytes aus cmd/su), 5 apk keys.

    apk update                                   OK: 28559 distinct packages available
    echo akmesh | su -c "apk add tree"           musl 1.2.6 + tree 2.3.2, OK: 1.4 MiB in 2
    tree --version                               tree v2.3.2
    su -c "apk add go"                           go 1.27.4-r0, 752.8 MiB in 17 Paketen
    go version                                   go version go1.27.4 linux/amd64
    su -c "apk add rust cargo"                   rustc/cargo 1.100.0-r0, 870.9 MiB in 24
    rustc --version                              rustc 1.100.0 (Alpine Linux Rust 1.100.0-r0)

chmod vorher: "value out of range: invalid octal value 4755 ... <= 0777" und
"invalid mode: 'u+s'". Nachher: 4755 -> -rwsr-xr-x, u+s -> -rwsrwxrwx,
1777 -> -rwxrwxrwt.

Prompt: defaultPrompt liefert jetzt nutzer@rechner:verzeichnis$ (in einer PTY
gesehen: root@HOST:/root/akmesh#).

Befund: in der WSL-Distro kommen Variablenzuweisungen aus /etc/profile nicht an
(echo im Profil zeigt sie, danach sind sie weg), im chroot bleiben sie. Ticket
angelegt; der Prompt haengt deshalb nicht mehr an PS1.

### Prompt zweizeilig (25.11.2026)

In einer PTY mit der neuen Binary, ohne PS1 in der Umgebung:

    ESC]0;HOST /root/akmesh BEL  HOST:/root/akmesh NL akmesh# 

Also Fenstertitel, dann Rechner und Pfad, dann in neuer Zeile Nutzer und Zeichen.
Binary in der Distro und im Bau gleich (md5 fce9dad35cbed4d0dfa69c09131b4284),
damit zeigt auch "wsl -d akmesh" diese Form.

### Login-Shell, Prompt und Home in WSL (25.11.2026)

Ursache der fehlenden Startdatei-Wirkung: argv[0]="-sh" wurde beim Dispatch auf
"sh" gekuerzt, die Shell las kein Profil.

    /tmp/x/-sh -c 'echo "0=[$0] PS1=[$PS1]"'   vorher: 0=[sh] PS1=[]
    /tmp/x/-sh -c 'echo "0=[$0] PS1=[$PS1]"'   nachher: 0=[-sh] PS1=[\u@\h:\w\$ ]
    /bin/sh -l -c 'echo "PS1=[$PS1] PWD=[$PWD]"'  PS1=[\u@\h:\w\$ ] PWD=[/home/akmesh]

Prompt folgt dem Verzeichnis (PTY, ohne PS1 in der Umgebung):

    cd /tmp  -> HOST:/tmp / akmesh# 
    cd       -> HOST:~ / akmesh#      (HOME=/tmp/emptyhome im Test)

Vorher blieb der Prompt auf dem Startverzeichnis stehen und wurde pro Befehl
zweimal gedruckt.

Home in der Distro nach dem Reparaturschritt: drwxr-xr-x 2 akmesh akmesh.
"mkdir projects" darin geht; vorher (root:root) "permission denied".

### Prompt folgt dem Verzeichnis, keine Status-Nachrede (25.11.2026, zweite Runde)

Der Prompt las os.Getwd und $PWD statt "pwd" der Shell; beides bleibt auf dem
Startverzeichnis stehen, weil cd den Runner bewegt und nicht den Prozess. Jetzt
fragt er die Shell: \w in PS1 und der Standard-Prompt nehmen das Ergebnis von
"pwd". In der Distro mit argv[0]=-sh, interaktiv:

    HOST:~ / akmesh$ cd pr          cd: no such file or directory: "pr"
    HOST:~ / akmesh$ cd projects
    HOST:~/projects / akmesh$ pwd   /home/akmesh/projects

Vorher stand nach dem cd weiter "HOST:~" und hinter jedem Fehlschlag zusaetzlich
"sh: exit status 1"; das ist jetzt still, wie in ash (nur der Befehl selbst
meldet). Die Anfuehrungszeichen in der cd-Meldung stammen aus %q in mvdan/sh und
sind als eigenes Ticket notiert.

### Tab-Vervollstaendigung im Zeileneditor (25.11.2026)

Vorher behandelte der Editor Tab gar nicht. Jetzt: erstes Wort aus PATH, sonst
Pfade aus dem Verzeichnis der Shell (gefragt per pwd), Verzeichnisse mit
Schraegstrich, eindeutiger Name mit Leerzeichen, Mehrdeutiges aufgelistet.
Gemessen in einer PTY mit HOME=/tmp/ctest (dort ./privat und ./projects):

    cd pr<Tab>      privat/  projects/      (Zeile bleibt "cd pr")
    oj<Tab>         -> "cd projects/"       (nach dem obigen Tab)
    Enter, pwd      /tmp/ctest/projects
    Prompt          HOST:~/projects / akmesh$

Fuenf neue Tests im Paket sh (TestComplete*), alle gruen. Binary in der Distro
ist dasselbe (md5 ea278a0e3341aae6da7bb621c647f41a), tar 25 978 880 Bytes.

### clear (25.11.2026)

Neu als eigener Befehl (internal/clear, cmd/clear, Registry und Hilfetext).
Ohne Terminalinfo, mit ANSI:

    ./akmesh clear      ->  ESC[H ESC[2J ESC[3J ESC[H
    ./akmesh clear -x   ->  ESC[H ESC[2J ESC[H        (Scrollback bleibt)
    ./akmesh clear -q   ->  exit 2, Meldung "unrecognised option"

In der Distro nach dem Tausch: akmesh clear | od -c -> 033 [ H 033 [ 2 J 033 [ 3 J 033 [ H.
help-audit --check gruen. Tar 25 978 880 Bytes, 187 Eintraege.

### Namen brauchen einen Link in /bin (25.11.2026)

Nach dem Tausch von /bin/akmesh allein war "clear" unbekannt, obwohl das Binary
ihn enthaelt; der Link /bin/clear fehlte. scripts/wsl-links.sh legt ihn an:

    rm -f /bin/clear; sh /tmp/links.sh
    akmesh-wsl-links: 1 new links in /bin (from /bin/akmesh)
    clear -x | od -c   ->  033 [ H 033 [ 2 J 033 [ H     (auch als akmesh)

Das Skript benutzt rm und ln getrennt, weil unser ln zusammengezogene Kurzflags
verweigert (acmesh-kf91).

### Portables Windows-Buendel (26.11.2026)

    ./scripts/make-windows-bundle.sh
    make-windows-bundle: akmesh-portable (136 names), akmesh-portable.zip (8363937 bytes)
    akmesh.exe  20 672 512 B Windows PE statisch gestrippt
    Start auf Windows: cmd /c "cd /d C:\temp\amtest2 && start.cmd -c \"ls | head -4\""
      -> vier Home-Dateien, HOME=C:\Users\user, rc=0
    bin\ nach dem ersten Start: 136 Hardlinks
    ./sh.exe -c 'echo 0=$0'  ->  0=sh            (Vertreiler schneidet ".exe" ab)
    ./clear.exe -x | od -c   ->  033 [ H 033 [ 2 J 033 [ H

Vorher, mit dem alten Verteiler: sh.exe -> "command is not present in akmesh: -c".
Mit dem ersten Profil (Doppelpunkt im PATH): "ls: executable file not found in $PATH".

### Buendel-Struktur, zweite Fassung (26.11.2026)

Wurzel enthaelt nur start.cmd, README.txt, etc\, bin\, terminal\; das Binary liegt
in bin\akmesh.exe. Auf Windows nach frischem Kopieren:

    start.cmd -c "ls | head -2"      zwei Home-Dateien, rc=0
    echo 0=$0                        0=-sh
    ls bin | wc -l                   137 (akmesh.exe + 136 Namen)
    Zip 8 364 162 Bytes

Was NICHT nachzustellen war: Martins Meldung, das erste "ls" in einer frisch
gestarteten Sitzung sei "command not found" gewesen, danach (nach pwd und help)
habe es funktioniert. Drei frische Ordner ohne Linkvorrat, ein Lauf mit
gepiptem stdin und der Lauf oben mit echter Konsole per -c: ueberall ging das
erste ls. Offen, welcher Wortlaut kam.

### apk mit winget als Quelle, auf Windows gemessen (26.11.2026)

Bündel: root\etc\apk\repositories enthält nur `winget`; start.cmd setzt
AKMESH_ROOT=<bundle>\root und legt bin, root\usr\bin und root\bin vorne an den PATH.

    apk search yq
      apk: winget: searching winget for "yq" (the Windows package manager)
      yq   MikeFarah.yq   4.54.3
      ...

    apk add jqlang.jq
      apk: winget: jqlang.jq is not an apk package; winget installs jqlang.jq
      apk: winget: this changes this Windows machine (winget's own folders), not the apk root
      Gefunden jq [jqlang.jq] Version 1.8.2
      ... Befehlszeilenalias hinzugefügt: "jq"
      Erfolgreich installiert

    apk list --all | grep jqlang      ->  jqlang.jq [winget]
    apk del jqlang.jq                 ->  Erfolgreich deinstalliert

Beobachtungen:
- winget export schreibt nur die PackageIdentifier, keine Version; deshalb steht
  in "apk list --all" keine Version, wo winget keine liefert.
- `jq --version` in derselben Sitzung meldet "jq-akmesh-1.0 (gojq)": unser eigenes
  bin\ steht vor WindowsApps im PATH. Akmesh-eigene Namen gewinnen also gegen
  winget-Pakete gleichen Namens; das ist Absicht und in der Doku genannt.
- winget gibt es nur als App Execution Alias in WindowsApps; exec.LookPath findet
  ihn, weil der Ordner im PATH steht.

### PATH-Reihenfolge im Buendel, gedreht (26.11.2026)

Vorher stand bin\ vorne, ein installiertes Werkzeug verlor also gegen ein
gleichnamiges aus akmesh. Jetzt:

    root\usr\bin;root\bin;WinGet\Links;WinGet\Packages\*;WindowsApps;bin\;%PATH%

gemessen in C:\temp\amtest3 nach `apk add jqlang.jq`:

    jq --version     jq-1.8.2            (winget-Paket gewinnt)
    ls -d $AKMESH_ROOT   root            (eigenes ls, unveraendert)
    find --help      Usage: find ...     (akmesh-find, nicht System32\find.exe)

Wichtig fuer den Bau: winget legt portable Pakete in
%LOCALAPPDATA%\Microsoft\WinGet\Packages\<id>_<quelle>_<hash>\ und haengt
DIESES Verzeichnis an die Benutzer-PATH (HKCU\Environment, gemessen bei jq);
WinGet\Links bleibt leer. start.cmd sammelt die Paketordner deshalb selbst ein,
statt sich auf den geerbten PATH zu verlassen.

### Benutzername im Buendel (26.11.2026)

Vorher: `echo $USER` leer, der Prompt sagte "root", `whoami` sagte user.
Jetzt (C:\temp\amtest3):

    echo $USER        user
    echo $LOGNAME     user
    whoami            user
    Prompt            HOST:C:\Users\user  NL  user$

`id` bleibt auf Windows bei uid=-1 gid=-1 groups=-1: dort gibt es keine uid.
Als Ticket acmesh-1779 notiert, weil drei Befehle damit drei Antworten auf eine
Frage geben.

### Erhoehte Rechte im Buendel (26.11.2026)

Windows kennt keinen root; "als Administrator" heisst erhoehtes Token. Die Shell
fragt es beim Kernel ab (GetCurrentProcessToken().IsElevated) und setzt das
Zeichen im Prompt danach.

gemessen, normale Sitzung (C:\temp\amtest3):

    echo exit | bin\akmesh.exe sh -l -i
    HOST:C:\Users\user  NL  user$

Der erhoehte Fall braucht eine UAC-Bestaetigung auf dem Bildschirm und wurde
deshalb hier nicht gemessen; die Verzweigung ist durch einen Test mit
umgestellter isElevated-Funktion abgedeckt (user# / martin#).

### Lokales .apk im Buendel (26.11.2026)

Eine von Hand gebaute .apk (control.tar.gz mit .PKGINFO + data.tar.gz), arch = x86_64:

    apk add --allow-untrusted hello2.apk
      (1/1) Installing hello (1.0-r0)
      OK: 6 B in 1 package
    ls $AKMESH_ROOT/usr/bin     hello.txt
    apk list                    hello-1.0-r0 x86_64 installed
    apk del hello               (1/1) Purging hello (1.0-r0)  OK: 6 B freed

Fund dabei: `apk add ./hello-win.apk`, waehrend die Datei nicht da war, wurde als
Name an winget weitergereicht ("Es wurde kein Paket gefunden"). Behoben: ein Wort
mit Pfadtrenner, fuehrendem Punkt oder Doppelpunkt geht nie an winget
(looksLikePath), es endet als "no such package".

### WSL-Netzwerkpfade im Buendel (26.11.2026)

Gegen die laufende Distro akmesh, aus C:\temp\amtest3 heraus:

    ls '\\wsl.localhost\akmesh\etc'          apk group hostname
    ls '\\wsl$\akmesh\etc'                   apk group hostname
    ls //wsl.localhost/akmesh/etc            apk group hostname
    cat '\\wsl.localhost\akmesh\etc\hostname'   HOST
    cd '\\wsl.localhost\akmesh\home'         rc=0, pwd = \\wsl.localhost\akmesh\home
    echo probe > '\\wsl.localhost\akmesh\tmp\probe.txt'   rc=0, danach lesbar
    ls /c/Windows                            cannot access '/c/Windows'

Also: UNC-Pfade gehen unveraendert durch, Backslash wie Slash; die
MSYS-Schreibweise /c/ ist nicht vorhanden und wird nicht uebersetzt.

### Pfadtrenner im Buendel (26.11.2026)

    ls C:\Windows            ls: cannot access 'C:Windows'   (Backslash = Escape)
    ls 'C:/Windows'          AppReadiness, BitLockerDiscoveryVolumeContents
    cd C:/Windows; pwd       rc=0, pwd = C:\Windows
    apk -p C:/temp/amtest3/root list    laeuft
    echo probe > C:/temp/amtest3/bs-probe.txt   Datei da
    echo $PATH (Anfang)      C:\Users\user/.local/bin;C:\TEMP\amtest3\root\usr\bin;...

Der PATH-Eintrag aus profile.sh ist gemischt (Windows-HOME plus /.local/bin);
Windows akzeptiert das, weil beide Trenner in Pfaden erlaubt sind.

### Modulpfad auf GitHub umgestellt (26.11.2026)

    module github.com/gurucoyote/akmesh        (vorher: module akmesh)

234 Go-Dateien umgeschrieben (nur echte Paketpfade; "akmesh/apk" als User-Agent
und "akmesh/0.1 (curl compatible)" blieben stehen), ldflags in build-bb.sh auf
-X github.com/gurucoyote/akmesh/internal/appname.Name.

    gofmt -l            leer
    go vet ./...        leer
    go build ./...      ok (linux und windows)
    go test ./...       gruen
    Batterie Linux      520 checks, 0 failures
    Batterie Windows    394 checks, 0 failures
    akmesh              21.6 MiB (22610044 bytes), statically linked, stripped
    akmesh.exe          19.8 MiB (20764672 bytes), Windows PE, stripped

Groesser als vorher (22548604 bzw. 20708352 Bytes), weil der Modulpfad in
Buildinfo und Fehlertexten laenger ist.

### Frischer Klon baut allein (26.11.2026)

    git clone /root/akmesh /tmp/akmesh-clone
    cd /tmp/akmesh-clone
    go build ./...              ok (linux)
    GOOS=windows go build ./... ok
    go test ./internal/apkcmd ./internal/sh   ok

Im Klon fehlen .build, .gopath und alle Artefakte (ignoriert); der Bau laeuft
trotzdem, das Repo ist also fuer sich vollstaendig.

### Veroeffentlicht: github.com/gurucoyote/akmesh (26.11.2026)

    gh --version                  2.32.1 (2023-07-24)
    gh auth status                gurucoyote, Token-Scopes gist, read:org, repo, workflow
    gh repo create gurucoyote/akmesh --public --source . --remote origin --push
    gh repo view                  visibility PUBLIC, defaultBranch main, isEmpty false
    git rev-list --count HEAD     426 Commits gepusht
    gh api repos/...             license BSD-3-Clause, size (KB) 0 im ersten Abruf
    Inhalt oben: .beads .gitattributes .gitignore .trivyignore AGENTS.md LICENSE
                 NOTICE README.md cmd docs examples go.mod go.sum internal learnings.txt

Kein Geheimnis in der Veroeffentlichung: die einzigen langen Hashes sind
Testvektoren aus internal/login/crypt_test.go ("Hello world!", "anderes");
Passwoerter kommen nur ueber die Umgebungsvariable AKMESH_ROOT_HASH ins Image.

### Vor der Veroeffentlichung bereinigt (26.11.2026)

- Die vier eingecheckten mkcert-Testzertifikate (a.local-*, test1.local-*)
  sind aus der Versionskontrolle entfernt und in .gitignore; die Tests erzeugen
  sie bei jedem Lauf neu (go test ./internal/mkcert gruen). Ticket acmesh-gbyt
  damit erledigt.
- Rechner-, Arbeitsgruppen- und Kontonamen in Doku und Tickets durch Platzhalter
  ersetzt (HOST, WORKGROUP\user, user, example.local). Ein Rest bleibt: in einem
  Kommentar des geschlossenen Tickets acmesh-89s9 steht "root@BSNB67:/tmp/pstest$"
  als Beispiel-Prompt; bd importiert die bereinigte Fassung nicht nach.
- Keine echten Zugangsdaten: die langen Hashes sind Testvektoren aus
  internal/login/crypt_test.go, Passwoerter gehen nur ueber AKMESH_ROOT_HASH ins
  Image, und es gibt keine Token- oder Schluesselmuster (ghp_, sk-, BEGIN PRIVATE).

### Prompt-Zeilenumbruch im Raw-Modus (26.11.2026)

Gemessen mit einem PTY, bash -i gegen akmesh sh -i, dieselbe Steuerung:

    bash     ... BSNB67:/tmp \r \r\n golang # echo hallo Welt ...
    vorher   ... BSNB67:/tmp \n root# echo hallo Welt            (nur LF)
    jetzt    ... BSNB67:/tmp \r\n root# echo hallo Welt

Ursache: der Zeileneditor setzt das Terminal auf raw, und raw schaltet die
\n -> \r\n-Uebersetzung ab. Ein \n bewegt den Cursor nur nach unten, nicht an den
Zeilenanfang; die zweite Prompt-Zeile begann deshalb an der Spalte, an der die
erste endete (im frueheren Mitschnitt: 25 Leerzeichen vor "akmesh$"). Jetzt
macht promptText aus jedem \n ein \r\n, an einer Stelle (promptString,
promptString2, render).

Zweite Aenderung: die erste Zeichnung einer Prompt-Zeile schreibt nur den
Prompt, wie ash/bash, statt "\r\x1b[K" davor. Das \r mit Loeschung haette die
letzte Ausgabezeile eines Befehls ohne abschliessendes Newline weggewischt; ein
Screenreader liest eine so neu geschriebene Zeile zweimal. Ab der zweiten
Zeichnung (Bearbeiten mitten in der Zeile) bleibt "\r\x1b[K" richtig.

Belegt: mitten in der Zeile tippen ("echo ab", Pfeil links, "X") laeuft als
"aXb"; Buersten 520/0 Linux, 394/0 Windows.

### Prompt beginnt jetzt immer an Spalte 0 (26.11.2026)

Gemessen, Windows-Buendel, stdin als Pipe:

    vorher   \x1b]0;...\x07BSNB67:C:\Users\...\r\nSpernau$ <Ausgabe>\n<Prompt>
    jetzt    \r\x1b]0;...\x07BSNB67:C:\Users\...\r\nSpernau$ <Ausgabe>\n\r<Prompt>

Der Prompt traegt jetzt ein \r vorweg, aber kein \x1b[K mehr: das \r setzt die
Spalte auf 0, gleichgueltig ob das Terminal ein \n selbst als "runter und an den
Zeilenanfang" behandelt (Windows-Konsole laut Microsoft-Doku: LF = move down one
line and to the left margin) oder nicht (raw pty, dort schreiben wir \r\n). Das
\x1b[K der frueheren Fassung haette die letzte Ausgabezeile eines Befehls ohne
abschliessendes Newline geloescht; ein Screenreader liest so eine Zeile doppelt.

Eigene Meldungen der Shell enden weiter mit \n; auf Windows ist das richtig, in
der WSL-Distro uebersetzt die pty.

Bestaetigt von Martin am 26.11.2026, 18:25, im Windows-Buendel (start.cmd):
NVDA folgt dem Eingabecursor nach einem Befehl wieder. Vorher blieb der
Lesecursor am Prompt mit dem getippten Befehl stehen.

## narwal: Messungen liegen im eigenen Projekt

Die Zahlen zu narwal stehen seit 06.12.2026 in ~/narwal/docs/measurements.md
(22 Abschnitte, aus dieser Datei uebernommen). Hier bleiben nur die Messungen,
die akmesh selbst betreffen - etwa die Groesse des Sammelbinarys mit narwal.

## Obscura unter Windows aus dem Release-Zip (03.12.2026, Windows 11)

Binaries liefen direkt vom WSL-Pfad, keine Kopie auf `C:`; aufgerufen als
`cmd.exe` aus der WSL-Shell. Bezug: `docs/obscura-windows.md`.

    obscura.exe --version
    obscura 0.2.8

    obscura.exe fetch https://example.com --dump text
    Page loaded: https://example.com/ - "Example Domain", danach der Seitentext

    obscura.exe fetch https://example.com --screenshot \\wsl.localhost\golang\...\shot.png
    Screenshot written: ... (63715 bytes); PNG-Kopf: 1280 x 720

    obscura.exe scrape https://example.com -e "document.title" -q
    JSON, results[0].title = "Example Domain", total_time_ms 729

    obscura.exe scrape ... (Ordner nur mit obscura.exe und den zwei DLLs)
    Error: Worker binary not found at ...\obscura-worker.exe. Build with: cargo build --release

    obscura.exe fetch http://127.0.0.1:9/ --dump text
    Error: Request blocked: Access to private/internal IP address 127.0.0.1 is not allowed
    (Hinweis auf --allow-private-network / OBSCURA_ALLOW_PRIVATE_NETWORK=1)

    obscura.exe serve --port 9333 --host 127.0.0.1
    (Invoke-WebRequest http://127.0.0.1:9333/json/version).Content
    {"Browser":"Chrome/158.0.8127.108","File-Path-Style":"windows",
     "Protocol-Version":"1.3","User-Agent":"... Chrome/158.0.0.0 Safari/537.36"}

    ./akmesh.exe sh -c "//wsl.localhost/golang/root/.../obscura-win/obscura.exe --version"
    obscura 0.2.8

    ./akmesh.exe sh -c 'export PATH="//wsl.localhost/.../obscura-win;/mnt/c/Windows/System32"; obscura.exe fetch https://example.com --dump markdown'
    Page loaded: https://example.com/ - "Example Domain" ...

Zwei Nebenbefunde: `serve` lief nach dem Schließen seiner Konsole weiter und
ließ sich nur per PID beenden (`taskkill /IM obscura.exe` meldete "Prozess
nicht gefunden", der Port 9333 lauschte weiter); Port 9333 war danach von einem
Chrome mit `--remote-debugging-port=9333` belegt, Obscuras Vorgabe ist 9222.

## id auf Windows nennt den Windows-Benutzer (03.12.2026, Windows 11)

Vorher (binaries vom 03.12., 17:45) meldete id nur die Leerstellen, die die
Unix-Aufrufe auf Windows beantworten:

    ./akmesh.exe id
    uid=-1 gid=-1 groups=-1
    ./akmesh.exe id -un
    -1
    id: cannot find name for user ID -1
    ./akmesh.exe sh -c 'echo USER=$USER; echo LOGNAME=$LOGNAME'
    USER=Spernau
    LOGNAME=Spernau
    (whoami ist das von Windows: BSNB67\Spernau)

Nachher (aus dem Token: Benutzer-SID und primaere Gruppe, die Zahl ist die
Relative ID, also der letzte Teil der SID, der Name kommt aus der
Kontendatenbank):

    ./akmesh.exe id
    uid=3678(Spernau) gid=513 groups=513
    ./akmesh.exe id -u
    3678
    ./akmesh.exe id -un
    Spernau
    ./akmesh.exe id -g
    513

Die Gruppe 513 bleibt ohne Namen, weil Windows selbst sie hier nicht aufloest
(`whoami /groups` zeigt fuer die SID "Unbekannter SID-Typ"): 513 ist
"Domain Users", und ohne erreichbare Domaene kommt kein Name. GNU druckt in
diesem Fall ebenfalls nur die Zahl.

Linux bleibt unveraendert (Vergleich mit GNU coreutils auf dem Host):

    ./akmesh id
    uid=0(root) gid=0(root) groups=0(root),1(bin),2(daemon),...
    id
    uid=0(root) gid=0(root) groups=0(root),0(root),1(bin),...

Der einzige Unterschied ist die doppelte Grundgruppe, die GNU mitzaehlt und
akmesh nicht - unveraendert seit dem Fork.

## sh: zusammengezogene Kurzflags und die cd-Meldung (03.12.2026)

Zwei Bugs aus dem Shell-Bestand, beide am gebauten Binary gemessen.

Zusammengezogene Kurzflags (acmesh-q9am). Vorher:

    ./akmesh sh -lc 'echo hallo'
    sh: unsupported option "-lc"        (Exit 2)

Jetzt werden nur Buchstaben, die die Shell kennt (c, i, l, e, x), aus einem
zusammengezogenen Wort in Einzelflags zerlegt; ein Wort mit fremdem Buchstaben
bleibt eins und wird weiter als Ganzes gemeldet:

    ./akmesh sh -lc 'echo hallo'      -> hallo
    ./akmesh sh -ec 'false; echo danach'  -> nichts, Exit 1 (errexit greift)
    ./akmesh sh -exc 'true'           -> stderr zeigt "+ true", Exit 0
    ./akmesh sh -lZ                   -> sh: unsupported option "-lZ", Exit 2

-e und -x gab es vorher gar nicht auf der Kommandozeile; sie gehen jetzt als
interp.Params("-e")/-x an mvdan, ebenso wie die Positionsparameter.

cd-Meldung (acmesh-u1ad). Vorher kam der Pfad in Go-Anfuehrungszeichen und
hinten:

    ./akmesh sh -c 'cd /nichtes'
    cd: no such file or directory: "/nichtes"

Jetzt, wie bash und ash (Ziel zuerst, ohne Anfuehrungszeichen):

    ./akmesh sh -c 'cd /nichtes'
    cd: /nichtes: No such file or directory        (Exit 1)

Die Korrektur steckt in mvdan's changeDir, also als dritter Patch im Fork:
docs/design/patches/sh-cd-errors.patch, angewendet von
scripts/apply-sh-fork.sh. "cd: empty directory path" bleibt, weil es kein Ziel
nennt.

Batterien: Linux 545 Pruefungen 0 Fehler und Windows 397 Pruefungen 0 Fehler,
je drei neue Faelle (sh-joined-flags, sh-joined-errexit, sh-cd-message).

## mvdan/sh auf v3.15.0 (03.12.2026, acmesh-21i6)

Ziel war, die Builtins zu bekommen, die wir bisher selbst beantworten mussten,
ohne den Verhaltensvertrag zu verlieren. Ausgangsstand: v3.14.1, Linux-Batterie
545 Pruefungen, Windows 397, test-ssh 18, Shell-Block 8.7 MiB (9081059 Bytes).

Vorab in einer Kopie des Repos gemessen:

    go.mod auf mvdan.cc/sh/v3 v3.15.0, dann
    go build ./...            -> Exit 0
    GOOS=windows go build ./... -> Exit 0

Also keine API-Aenderung an dem, was akmesh benutzt. Gegen die unveraenderte
3.15 scheiterten genau die Tests unserer drei Patches, sonst nichts:

    TestDollarBangIsARealPID        $! = "g1", not a pid
    TestCDNamesTheTargetWithoutQuotes  cd: no such file or directory: "/gibt/es/nicht"
    TestDollarZeroIsTheInvokedName  $0 = "gosh", want sh

Patches, alle gegen 3.15 neu aufgelegt (scripts/apply-sh-fork.sh):

- sh-dollar-zero: unveraendert in der Bedeutung, Hunk 170 Zeilen weiter unten.
- sh-bg-pid: 132 Zeilen -> 9 Zeilen. 3.15 berichtet die echte PID selbst
  (bg.started, bgProcID), aber nur solange kein CallHandler gesetzt ist
  (runner.go: "r.execHandlerIsDefault && r.callHandler == nil"). akmesh setzt
  einen (kill, umask), upstreams Arbeit war damit abgeschaltet. Der Patch laesst
  genau diese Bedingung fallen.
- sh-cd-errors: umgezogen auf checkDir, das changeDir und die Dir-Option rufen;
  eine Stelle, zwei Aufrufer. Meldung unveraendert GNU-foermig.

kill, geteilt (Vorgabe Martin: Goroutine-Jobs und echte Prozesse):

    ./akmesh sh -c 'sleep 5 & jobs'
    [1]+  Running                    sleep 5 &
    ./akmesh sh -c 'sleep 5 & kill %1; sleep 0.2; jobs'
    [1]+  Terminated                 sleep 5

Job-Specs (%, %% , %+, %-) gehen an das Builtin; PIDs an unseren Handler
(syscall.Kill), mit -s, -n, -SIG und -0. -l/-L an das Builtin. Upstream lehnt
PIDs ab (findJob: "no such job", TODO #171). Grenze: bei gemischtem Aufruf ist
der Exit-Status der des Builtins.

umask bleibt unser Handler, gemessen mit einem Probelauf gegen die unveraenderte
3.15 (interp ohne CallHandler, Skript "umask 077; touch /tmp/umaskprobe.txt"):

    Mode nach umask 077 und externem touch: 0644

Upstream haelt die Maske nur im Interpreter (r.umask, Start 022) und setzt nie
die Prozessmaske, externe Programme erben sie also nicht. Bei uns:

    ./akmesh sh -c 'umask; umask 077; umask'
    0022
    0077

und ein Test pinnt es: TestUmaskReachesChildren erwartet 0600 nach 077 und touch.

Groesse (report-Zeilen von scripts/build-bb.sh):

- Linux-Shell-Block: 8.9 MiB (9359587 Bytes) gegen 8.7 MiB (9081059 Bytes).
- Windows-Shell-Block: 9.2 MiB (9635840 Bytes) gegen 8.9 MiB (9351168 Bytes).

set -m meldet weiter `invalid option: "-m"`: 3.15 hat Jobliste und kill, aber
keinen Monitor-Modus und keine Prozessgruppen (kein Setpgid, tcsetpgrp, SIGTSTP).

Batterien: Linux 547 Pruefungen 0 Fehler und Windows 399 Pruefungen 0 Fehler,
je zwei neue Faelle. Sie laufen auf beiden Zielen auf demselben Skript:
sh-jobs startet eine Shell-Schleife im Hintergrund (`while true; do :; done &`)
und erwartet `Running`; sh-job-kill prueft danach `wait %1` auf 143
(128 plus SIGTERM), weil `jobs` unmittelbar nach dem kill noch `Running` zeigen
kann. Die erste Fassung mit `sleep 30 &` war unter Windows irrefuehrend, dort
gibt es kein sleep. help-audit: sauber, nur die dokumentierte u-root-Luecke.
test-ssh: 18 Pruefungen, 0 Fehler. go test ./... gruen.

## Jobkontrolle, erster Schritt: Prozessgruppe und Terminal (04.12.2026, acmesh-1255)

Vorbedingung, gemessen:

- Ohne Terminal (Pipe): `pid=1589545 ppid=1589544 pgrp=sess=1589544 tty=0`, die
  Shell ist kein Sitzungsfuehrer.
- Unter einem PTY, in dem das Kind `setsid` macht (pty.fork, tmux, expect):
  `pid=pgrp=sess=1589648 tty=34820`; bash unter demselben PTY genauso.
- `internal/login` ruft nirgends `Setsid`/`TIOCSCTTY`; ein getty gibt es in der
  Befehlsliste nicht.

Verhalten am PTY (Test in internal/sh, gleiche Pruefung vor und nach dem Patch):

    ohne Patch: the terminal's foreground group is the shell's own group 1590718
    mit Patch:  Uebergabe an die Gruppe des Programms, danach Rueckgabe an die Shell

Die Uebergabe ist noch opt-in (`AKMESH_JOB_CONTROL=1`), weil Strg-Z fehlt: ein
angehaltenes Programm endet nie und os/exec meldet keinen Stop.

Zwei Messungen, die den Weg bestimmt haben:

- `unix.IoctlSetInt(fd, TIOCSPGRP, pgid)` antwortet ENOTTY; derselbe Aufruf als
  roher `syscall.Syscall(SYS_IOCTL, ...)` mit `int32` wirkt. x/sys hat fuer Linux
  kein `Tcsetpgrp`.
- Die Rueckgabe aus der Hintergrundgruppe scheitert mit ENOTTY, solange ein
  Go-Signalhandler fuer SIGTTOU installiert ist (`signal.Notify`); mit
  `signal.Ignore(SIGTTOU)` um den Aufruf gelingt sie (so macht es bash).
  Probe mit derselben Gruppe, die das TTY schon hatte: ebenfalls ENOTTY, also
  kein Zielwert-Problem; TIOCGPGRP auf demselben Deskriptor fehlerfrei;
  `/proc/self/stat` Feld 7 = 34820 (steuerndes Terminal), sess == pid.

Weitere Falle: neue Dateien im Modulcache sieht `go list` nicht, auch wenn `ls`
sie zeigt - die Helfer des Patches sitzen deshalb in `os_unix.go`,
`os_windows.go`, `os_other.go`. Und: die beiden Ziele nie parallel bauen, beide
Builds benutzen git im gepinnten u-root-Checkout ("Another git process seems to
be running").

## Strg-Z im jobControl-Zweig (04.12.2026, acmesh-1255)

Probelauf ausserhalb des Repos (eigenes Modul): `sleep 30` mit
`SysProcAttr{Setpgid}`, dann `SIGTSTP`, dann
`Wait4(pid, &st, WUNTRACED|WNOHANG, nil)` -> pid zurueck, err nil,
`st.Stopped()` wahr. Ein Stop ist in Go also sichtbar.

Im PTY-Test danach: `sleep 30`, Strg-Z (0x1a), Shell antwortet wieder
(`echo` kommt an). Vorher blockierte `cmd.Wait` bis zum Programmende, die Shell
fror ein.

Offen: der Handler liefert 148 (128+SIGTSTP), in der Shell steht `$?` = 0.

Batterien mit diesem Stand: Linux 547 Pruefungen 0 Fehler, Windows 399
Pruefungen 0 Fehler. Groesse: Shell-Block Linux 8.9 MiB (9371875 Bytes),
Windows 9.2 MiB (9638400 Bytes).

## Das Prompt verschluckte $? (04.12.2026, acmesh-1255)

`false`, dann `echo $?` auf der naechsten Zeile: **0** statt 1. Ursache:
`promptString` fuehrt `printf '%s' "$PS1"` und `pwd; printf ...` im selben Runner
aus; deren Status blieb als `$?` stehen. Behoben mit `holdStatus` (Status merken,
nach dem Prompt per `(exit N)` zuruecksetzen). Danach: 1 wie erwartet, und nach
Strg-Z 148 (128+SIGTSTP). Tests: `TestStatusSurvivesThePrompt`,
`TestJobControlCtrlZReturnsThePrompt`.

### Batterien nach dem Strg-Z-Schritt (04.12.2026)

- Linux: 547 Pruefungen, 0 Fehler; Shell-Block 8.9 MiB (9375971 Bytes).
- Windows: 399 Pruefungen, 0 Fehler; Shell-Block 9.2 MiB (9639936 Bytes),
  Meldung `"id": executable file not found in $PATH` ist die dokumentierte
  Windows-Luecke.


## fg und bg (04.12.2026, acmesh-1255)

Gemessen im PTY-Test, beide mit `AKMESH_JOB_CONTROL=1`:

- `sleep 1`, Strg-Z, `fg` -> Job laeuft zu Ende, `$?` = 0.
  (`TestJobControlFgResumes`)
- `sleep 30`, Strg-Z, `bg`, `fg`, Strg-C -> Job endet durch SIGINT, `$?` = 130,
  die Shell lebt weiter. (`TestJobControlBgThenFg`)

Falle davor: nach dem Stop gab `fg` den Job sofort als 130 zurueck, weil
`exec.CommandContext` beim Abbruch des Anweisungs-Kontexts SIGINT an das
angehaltene Kind schickte. Mit `cmd.Cancel = nil` im jobControl-Zweig laeuft der
Job weiter, bis die Shell es entscheidet.

Groessen: Shell-Block Linux 8.9 MiB (9384163 Bytes), Windows 9.2 MiB (9640448
Bytes).

## jobs mit angehaltenen Jobs (04.12.2026, acmesh-1255)

Im PTY-Test mit `AKMESH_JOB_CONTROL=1`: `sleep 30`, Strg-Z, `jobs` zeigt
`[1]+  Stopped  sleep 30`; nach `bg` zeigt `jobs` `[1]+  Running  sleep 30 &`;
nach Ende des Jobs ist die Liste leer (kein Eintrag bleibt stehen).
(`TestJobControlJobsListsStopped`)

## Batterien mit jobs (04.12.2026)

Stand nach dem jobs-Einbau, Commit 829d487:

- Linux: 547 Pruefungen, 0 Fehler; Shell-Block 9.0 MiB (9392355 Bytes).
- Windows: 399 Pruefungen, 0 Fehler; Shell-Block 9.2 MiB (9640448 Bytes);
  Meldungen `"hostname"/"id": executable file not found in $PATH` sind die
  dokumentierten Windows-Luecken.

## Jobkontrolle als Standard, am echten Binary geprueft (04.12.2026)

`akmesh sh -i` unter einem echten PTY (pty.fork, Kind ist Sitzungsfuehrer),
Skript `/root/.hermes/cache/scratch/jc_probe.py`:

- Standard (keine Variable): Strg-Z haelt an und meldet `Stopped ... sleep 30`,
  `jobs` zeigt `[1]+  Stopped  sleep 30`, `bg` meldet `[1]+ sleep 30 &`,
  `fg` holt den Job zurueck, Strg-C beendet ihn, `$?` = 130, danach ist die
  Jobliste leer.
- `AKMESH_JOB_CONTROL=0`: keine Stop-Zeile, `jobs` leer, `bg` ohne Wirkung -
  das alte Verhalten.

Batterien zum Umschalt-Commit ffc4162: Linux 547 Pruefungen, 0 Fehler
(Shell-Block 9.0 MiB, 9392355 Bytes); Windows 399 Pruefungen, 0 Fehler
(Shell-Block 9.2 MiB, 9640448 Bytes).

## ssh: User aus ~/.ssh/config (04.12.2026, acmesh-lyd0.5)

- `scripts/test-ssh.sh` mit dem neuen Binary: 20 checks, 0 failures (vorher 18).
- Gegenprobe mit dem alten Windows-Binary ohne die Aenderung:
  `FAIL ssh-config-user  want: ssh: deploy@127.0.0.1:2313  got: ssh: BUSYS\Spernau@127.0.0.1:2313`
  - der Standardbenutzer schlug den Config-User, genau der Fehler aus dem Ticket.
- `go test ./internal/net/`: ok (2.296s), vier neue Unit-Tests zur Aufloesung.

## ssh: Anmeldung ueber ssh-agent und keyboard-interactive (04.12.2026, acmesh-lyd0.1)

- `go test ./internal/net/` mit drei neuen Tests gegen einen ssh-Server im
  Testprozess: keyboard-interactive meldet sich an; ein Schluessel, den nur der
  Agent haelt (HOME leer), meldet sich an; mit -i bleibt der Agent draussen; ohne
  alles kommt weiterhin "no usable key".
- `scripts/test-ssh.sh ./akmesh`: 21 checks, 0 failures (neu: ssh-agent-key gegen
  einen echten sshd mit echtem ssh-agent; die Pruefung ueberspringt das
  Windows-Binary, weil es keinen unix-Socket erreicht).
- `akmesh` Linux 22.2 MiB (23285987 Bytes), statisch nicht: dynamisch gelinkt,
  gestrippt, wie die anderen Bloecke.

## ssh: StrictHostKeyChecking=accept-new (04.12.2026, acmesh-lyd0.2)

- `go test ./internal/net/`: vier neue Tests - erster Kontakt schreibt genau eine
  Zeile, zweiter Kontakt laesst die Datei unveraendert, abweichender Key bricht mit
  "does not match" und dem ssh-keygen-Hinweis ab, "no" schreibt nichts, streng
  bleibt streng.
- `scripts/test-ssh.sh ./akmesh`: 25 checks, 0 failures (neu: accept-new schreibt
  beim ersten Kontakt eine Zeile, beim zweiten keine weitere).
- Gegenprobe mit dem alten Windows-Binary:
  `FAIL ssh-accept-new-one-line  want: 1  got: 0` (und dieselbe Zeile noch einmal
  nach dem zweiten Kontakt) - das alte Binary schrieb nichts, wie im Ticket beschrieben.
- `akmesh` Linux 22.2 MiB (23294179 Bytes), dynamisch gelinkt, gestrippt.

## ssh: Abbruch laufender Kommandos (04.12.2026, acmesh-lyd0.4)

Geprueft mit `scripts/test-ssh.sh ./akmesh` gegen einen echten sshd (29 checks,
0 failures), neu vier Pruefungen:

- `timeout -s INT 2 akmesh ssh ... 'sleep 300; echo spaet'` -> Status 130,
  danach laeuft auf dem Ziel kein `sleep 300` mehr (`pgrep -fc` = 0).
- Remote ignoriert SIGTERM (`trap "" TERM; sleep 300`): nach der Frist von 5
  Sekunden SIGKILL und Status 255, alles unter 20 Sekunden.
- `akmesh` Linux 22.2 MiB (23294179 Bytes), dynamisch gelinkt, gestrippt; die
  Groesse blieb gleich, die neuen Zeilen `ssh: terminated` stehen im Binary
  (`strings -a akmesh | grep -c 'ssh: terminated'` = 2).
- `go test ./internal/net/`: ok.

## ssh: ProxyJump (04.12.2026, acmesh-lyd0.3)

`scripts/test-ssh.sh ./akmesh` gegen einen echten sshd, der als eigener Sprung
dient: 34 checks, 0 failures. Neu:

- `-J root@127.0.0.1:PORT` liefert die Ausgabe des Ziels ("durch den Sprung").
- `-J hop,hop` (Kette aus zwei Hops) ebenso ("durch zwei Spruenge").
- Toter Hop `127.0.0.1:1`: Status 255, erste Zeile nennt `jump host 127.0.0.1:1`.
- `ProxyJump` im Host-Block plus `-o ProxyJump=none`: die Verbindung geht direkt
  durch, der Eintrag ist aufgehoben.

Falle beim Bauen (gemessen, behoben): die Zwischenverbindung darf nicht
geschlossen werden, waehrend die naechste ueber sie laeuft - sonst
`use of closed network connection`. Die Kette bleibt offen, geschlossen wird der
aeusserste Client.

Dazu `TestParseJumpChain` fuer die Formen (user@, Port, Kette, IPv6 in Klammern,
`none`). `akmesh` Linux 22.2 MiB (23314659 Bytes), dynamisch gelinkt, gestrippt.

## Batterien nach der ssh-Arbeit (04.12.2026)

Commits bis 398be97. Beide Ziele, sequenziell:

- Linux: `go test ./...` ohne Fehler; Hilfe-Audit "every command answers --help
  except the documented u-root gap"; Batterie 547 Pruefungen, 0 Fehler;
  `scripts/test-ssh.sh` 34 Pruefungen, 0 Fehler; `akmesh` 22.2 MiB
  (23314659 Bytes), dynamisch gelinkt, gestrippt.
- Windows: Batterie 399 Pruefungen, 0 Fehler; `scripts/test-ssh.sh` 29
  Pruefungen, 0 Fehler; `akmesh.exe` 20.1 MiB (21109248 Bytes),
  `akmesh-net.exe` 10.3 MiB (10830848 Bytes), `akmesh-shell.exe` 9.2 MiB
  (9640448 Bytes), alle Windows PE, gestrippt.

Zwei Pruefungen, die nur Linux fahren duerfen, mit Grund:

- Der ssh-agent-Test braucht einen unix socket, den das Windows-Binary nicht
  erreicht.
- Die Abbruch-Pruefungen schicken Strg-C per `timeout -s INT`. Ein PE-Prozess
  bekommt aus WSL kein unix-SIGINT; auf Windows kommt Strg-C als Console-Event
  und Go macht daraus os.Interrupt, denselben Weg. Aus WSL ist das nicht
  pruefbar, deshalb ueberspringt das Skript die vier Pruefungen fuer .exe.
  Erster Lauf ohne den Sprung: drei Fehlschluesse, Status 1 statt 130/255 -
  genau dieser Grund.


## Zwei wackelige Tests (04.12.2026, acmesh-twjt und acmesh-mwnr)

- `TestKillEndsAProcess` prueft jetzt den Zustand statt eine Zeit anzunehmen:
  die Schleife fragt `/proc/<pid>/stat` (Z gilt als tot) bis zu 5 Sekunden lang,
  statt direkt nach `kill` zu urteilen. 20 Laeufe hintereinander gruen, waehrend
  nebenher der Linux-Bau und `go test ./...` liefen.
  Die alte Fassung liess sich hier auch unter sechs Besetzschleifen nicht
  reproduzieren (10 Laeufe) - der Fehlschlag vom 03.12. kam aus dem vollen
  parallelen `go test ./...`; deshalb ist der Fix am Code belegt (Zustandswechsel
  statt Zeitfenster), nicht durch eine Wiederholung des Fehlers.
- `TestNoZombies`: akinit gab den Status des zuletzt *geernteten* Kindes zurueck,
  also eine Zeitreihenfolge. Jetzt entscheidet die Startreihenfolge: jedes Kind
  traegt `seq`, `reapAll` merkt sich Status und Nummer des hoechsten `seq`.
  Neuer Test `TestExitStatusFollowsStartOrder` (erstes Kind endet spaeter mit 3,
  zweites sofort mit 0 -> Status 0): mit der alten Regel rot (`exit 3, want 0`),
  mit der neuen gruen. `go test ./internal/akinit -count=20` gruen, auch neben dem
  schweren Bau.

Batterien nach den zwei Testfixen (Commit d857d0e): Linux 547 Pruefungen,
0 Fehler, `akmesh` 22.2 MiB (23318755 Bytes); Windows 399 Pruefungen, 0 Fehler,
`akmesh.exe` 20.1 MiB (21109248 Bytes).

## ln: gebuendelte Kurzflags (04.12.2026, acmesh-kf91)

Vorher: `./akmesh ln -sf /tmp/ziel /tmp/verknuepfung` -> "flag provided but not
defined: -sf", Status 2, Hilfe statt Link (u-roots ln las seine Flags mit dem
flag-Paket). Jetzt eigener Fork (internal/forked/ln).

- `./akmesh ln -sf /tmp/nichtda /tmp/lnprobe` setzt den Symlink, Status 0;
  `ln -sf` auf einen vorhandenen Namen ersetzt ihn.
- Sieben Go-Tests in internal/forked/ln: Buendel -sf/-sv, Ersetzen nur mit -f,
  -t DIR, -r (relativ "../ziel"), -r ohne -s abgelehnt, fehlender Operand und
  unbekannter Schalter Status 2, harter Link, baumelnder Symlink.
- Batterie: Linux 555 Pruefungen, 0 Fehler (vorher 547); `akmesh` 22.2 MiB
  (23318755 Bytes). Windows 403 Pruefungen, 0 Fehler (vorher 399); `akmesh.exe`
  20.1 MiB (21111296 Bytes).
- Windows, korrigiert: das /tmp dieser Shell ist ein WSL-Dateisystem, dort geht
  kein Link ("Die Anforderung wird nicht unterstuetzt"). Ueber Interop auf dem
  Windows-Temp (%TEMP%) geht es aber sehr wohl - die Batterie holt den Pfad mit
  `cmd.exe /c echo %TEMP%`, legt dort `akmesh-ln-$$` an und raeumt es wieder weg:
  `ln -fv <C:.../eins> <C:.../fest>` Status 0 mit "fest -> eins", der harte Link
  traegt beide Namen (link count 2).
- Symlinks bleiben auf Windows ein Privileg: `ln -sf` scheitert mit "Dem Client
  fehlt ein erforderliches Recht", Status 1 - nicht 2, das Buendel wird also
  verstanden. Die Batterie prueft genau das (Status 0 oder 1, nie 2).
- Batterie Windows damit 404 Pruefungen, 0 Fehler (vorher 403).

## apk: mehrere winget-Quellen (04.12.2026, acmesh-mdd8)

Vorher benutzten `add`, `del` und `info` nur die erste Zeile (`configuredWinget(o)[0]`,
`wingetRepos[0]`); mit "winget" und "winget:msstore" in der Repo-Datei wurde die
zweite still ignoriert. Jetzt fragt `wingetResolveAll` die Quellen in der
Reihenfolge der Datei, die erste, die den Namen kennt, gewinnt.

- Neuer Test `TestSecondWingetSourceIsAsked` mit Stub-winget: die Quelle `winget`
  antwortet leer, `msstore` kennt jq. Erwartet: beide werden gefragt, und die
  Deinstallation laeuft mit `--source msstore`. Mit der alten [0]-Regel rot
  ("jq: no package of that name"), jetzt gruen.
- `go test ./...` gruen; Batterien Linux 555 Pruefungen 0 Fehler (`akmesh` 22.2 MiB,
  23322851 Bytes), Windows 404 Pruefungen 0 Fehler (`akmesh.exe` 20.1 MiB,
  21112832 Bytes).

## WSL-Verwaltung und narwal-Durchreichen (04.12.2026, acmesh-4uu2)

- `./akmesh wsl-list` auf diesem Rechner: vier Distributionen, Default-Stern bei
  Ubuntu-24.04, `akmesh` dabei (Stopped, Version 2). Auch `./akmesh.exe wsl-list`
  antwortet so; damit ist die UTF-16-Entschluesselung von wsl.exe belegt.
- Batterie: Linux 559 Pruefungen 0 Fehler, Windows 408 Pruefungen 0 Fehler;
  `akmesh` 22.3 MiB (23355619 Bytes), `akmesh.exe` 20.2 MiB (21163008 Bytes).
- Ein eigener Go-Test je Weg mit einem Stub statt wsl.exe, weil ein Test nicht auf
  einem Windows-Host laufen kann: 7 in internal/wsl, 10 in internal/wslcmd, 5 in
  internal/wslrun (Pfaduebersetzung, -it abgelehnt, keine Distribution ohne
  Terminal, kein WSL, Distribution ohne /bin/akmesh).
- Offen: die Abnahme am echten Ziel. `/bin/akmesh` in der vorhandenen Distribution
  `akmesh` stammt vom 26.11. und kennt narwal nicht ("command is not present"),
  also muss erst ein frisches Image importiert werden (scripts/make-wsl-image.sh,
  dann wsl-init). Erst danach sind `narwal ps`, `pull` und ein Bind-Mount mit
  C:-Pfad messbar.

## pasta als Netz der Box: Stand der Messung (04.12.2026, acmesh-vapx)

Gemessen mit `pasta 2025_06_11.0293c6f` (Alpine-Paket passt) auf diesem Host.

- Aufruf der Box: `pasta --netns /proc/<pid>/ns/net --dns-forward 10.0.2.3
  --runas 0:0 -t <host>:<box>`. Die Befehlszeile steht in `pasta.log` der Box, die
  PID in `pasta.pid`, `narwal stop` beendet sie mit; `ip rule` ist vor und nach
  einem Lauf gleich, pasta braucht keine Regel und keinen Root.
- **Eigenes Netz statt Host-Adressen:** `--config-net` kopiert Adresse und Namen
  der Host-Schnittstelle in die Box (gesehen: `eth2 192.168.178.59/24`). Deshalb
  konfiguriert die Box ihre Seite selbst (`configurePastaNet`, netlink): sie
  wartet auf die von pasta angelegte Schnittstelle und gibt ihr `10.0.2.15/24`
  mit Standardroute ueber `10.0.2.2`. Gemessen: `ip -o a` zeigt
  `2: eth2 inet 10.0.2.15/24`, danach `wget http://example.com` liefert die Seite.
- **/dev-Nodes:** die Box hatte kein `/dev/null` (Mknod scheitert im Userns ohne
  CAP_MKNOD und wurde still uebersprungen); jetzt wird in diesem Fall die
  Geraetedatei des Hosts gebunden. Gemessen: `ls -l /dev/null` zeigt das
  Zeichengeraet, `echo test > /dev/null` und ein Hintergrundbefehl laufen.
- **-p mit pasta ist abgelehnt, nicht versprochen:** `narwal run --net pasta -p ...`
  endet mit 2 und nennt `--net boxnet` als Weg. Grund: siehe naechster Punkt.
- **Port-Weiterleitung, Stand:** der Host hat den Listener
  (`netstat -lnt`: `tcp 0 0 :::18096 ... LISTEN`), `curl -v` verbindet sich und
  schickt die Anfrage (`Connected ... > GET / HTTP/1.1`), und in der Box lauscht
  der Dienst (`:::8080`). Ein Austausch von Nutzdaten ist **nicht belegt**: die
  Versuche mit BusyBox `nc -e`/`nc -l` in der Box lieferten keine Antwort. Der
  Box-Loopback allein geht (gemessen: `nc` in der Box empfaengt von `nc` in der
  Box in beide Richtungen), der Weg vom Host in die Box nicht: ein Server, der
  die Verbindung protokolliert, sah sie nie. `pasta --debug` zeigt beim
  Verbindungsversuch kein eingehendes Ereignis; `--freebind` hat daran nichts
  geaendert. Mit `--config-net` (dann kennt pasta die Zieladresse) kommt der
  Verkehr ebenfalls nicht an, dafuer kopiert pasta die Host-Adresse in die Box,
  und `--no-copy-addrs` ist als veraltet wirkungslos (gemessen: `eth2` traegt
  danach `192.168.178.59/24` **und** `10.0.2.15/24`). Der Byte-Weg gilt damit als
  offen, nicht als erledigt.
- Als root gestartet wechselt pasta sonst zu `nobody` und kann den Namespace
  nicht oeffnen ("Permission denied"); deshalb `--runas 0:0`, wenn der Aufrufer
  root ist. Ein Lauf als normaler Benutzer ist noch nicht gemessen.

## pasta-Version gehoben: keine Aenderung am Port-Verhalten (04.12.2026, acmesh-vapx)

- `apk upgrade passt`: `2025.06.11-r0` -> `2026.10.02-r0` (`pasta --version`:
  `pasta 2026_10_02.cba3570`).
- Mit der neuen Version dasselbe Bild: `-p 18160:8080`, Host-Listener vorhanden
  (`:::18160`), `curl` bekommt keine Daten, der Dienst in der Box sieht keine
  Verbindung. Auch mit `--config-net` (pasta kennt dann 10.0.2.15) keine Daten.
- Gegenprobe "pasta verbindet auf den Host statt in die Box": auf dem Host
  lauschte ein `nc` auf demselben Port 8080; auch von dort kam nichts an.
- pasta im Standardmodus (ohne `--netns`) laesst sich auf diesem Host gar nicht
  starten: als root wechselt es zu `nobody` und meldet "Failed to join network
  namespace: Permission denied"; mit `--runas 0:0` scheitert es an
  "Couldn't write to /proc/<pid>/uid_map: Operation not permitted".
  `unshare -Ur true` funktioniert dagegen (Status 0), es liegt also an pasta,
  nicht an fehlenden User-Namespaces.
- Ergebnis: `-p` bleibt fuer `--net pasta` abgelehnt (Exit 2, Hinweis auf
  `--net boxnet`); das eigene Netz 10.0.2.15/24 und der ausgehende Verkehr sind
  unveraendert belegt.

## Funktionaler Stand der narwal-Netze (04.12.2026)

Gemessen auf diesem Host, Dienst in der Box jeweils ein lauschender `nc`.

- `none`: keine Adresse ausser `lo`; kein Weg nach draussen (erwartet).
- `host`: die Box sieht die Host-Schnittstelle (`eth2 192.168.178.59/24`), also
  das Host-Netz ohne Trennung.
- `boxnet`: `narwal net-init` legt die Bruecke `nwnarwal0` mit `10.42.0.1/16`
  an, die Box bekommt `10.42.0.2/16`. **Ohne `--egress` kommt sie nicht heraus**
  (gemessen: `wget: download timed out`, `ip_forward=0`, keine MASQUERADE-Regel);
  mit `narwal net-init --net narwal0 --egress` stehen `ip_forward=1` und genau
  eine MASQUERADE-Regel, danach liefert `wget http://example.com` die Seite.
- `boxnet`, eingehend: der Host erreicht die Box nicht. `ping 10.42.0.14` meldet
  100 % Verlust, `ip neigh` zeigt `10.42.0.14 ... INCOMPLETE`, und `-p` auf
  `10.42.0.14:8080` liefert keine Daten, obwohl der Host-Listener steht
  (`:::18182 LISTEN`) und der Dienst in der Box antwortet (`nc` in der Box an
  `127.0.0.1` gibt seine Antwort aus).
- `pasta`: eigene Adresse `10.0.2.15/24`, Standardroute ueber `10.0.2.2`,
  ausgehend samt DNS belegt; eingehend nicht, `-p` ist deshalb abgelehnt (Exit 2).
  ICMP an das pasta-Gateway bleibt unbeantwortet (1 Paket gesendet, 0 empfangen).
- Eigene Netze: `narwal network create testnet` legt sie an, aber
  `narwal run --net testnet` antwortet `--net "testnet" is not supported (none,
  host, boxnet or pasta)` - die angelegten Netze sind fuer `run` nicht nutzbar.

## Netze in Ordnung gebracht (04.12.2026, acmesh-vapx)

- **Verteilter Port war kaputt, jetzt belegt:** der Weiterleiter schloss die
  Verbindung zum Ziel, sobald der Client fertig gesendet hatte, statt nur die
  Schreibseite (TCP half-close). Gemessen vorher: durch den Weiterleiter kam
  nichts zurueck, direkt am Ziel schon; nachher `curl http://127.0.0.1:18270/`
  gegen eine Box, deren `nc` eine HTTP-Antwort schickt: `hallo`.
- **`narwal run -d | ...` haengt nicht mehr:** der Weiterleiter bekam die
  Standardausgabe des Aufrufers, und der abgesetzte Kindprozess hielt die Pipe
  offen; jeder Lauf in einer Pipe lief in den Timeout. Jetzt schreibt der
  Weiterleiter in `forward-<port>.log` der Box, und eine abgesetzte Box bekommt
  `/dev/null` als stdin. Batteriepruefung `narwal-detach-pipe-endet`.
- **Eigenes Netz bekommt ein freies Subnetz:** `network create testnet2` ohne
  `--subnet` vergab vorher narwal0s `10.42.0.0/16` mit demselben Gateway
  `10.42.0.1`; zwei Bruecken mit gleicher Adresse, Boxen mit doppelten IPs.
  Jetzt sucht `freeSubnet` das naechste freie (vorhandene Konfigurationen und
  die Adressen der Host-Schnittstellen zaehlen mit): `testnet2` bekommt
  `10.43.0.0/16`, Gateway `10.43.0.1`.
- **`network create` als root baut die Bruecke gleich mit**, sonst nennt es den
  `net-init`-Schritt. Gemessen: `ip -o a show nwtestnet2` zeigt sofort
  `10.43.0.1/16`.
- **Netze sind getrennt:** mit `ip_forward=1` routete der Host zwischen den
  Bruecken, eine Box aus narwal0 erreichte eine Box in testnet2. Jetzt je
  Brueckenpaar eine DROP-Regel in beide Richtungen
  (`-A FORWARD -i nwnarwal0 -o nwtestnet2 -j DROP` und umgekehrt), beim
  Entfernen eines Netzes wieder abgeraeumt. Gemessen: gleiche Netzverbindung
  `von-r1`, aus dem anderen Netz `nicht-erreichbar`.
- **Zwei Boxen im eigenen Netz** erreichen sich per Name nach der
  Hosts-Datei: `nc -w 3 <ip> 9000` liefert `von-r1`.
- **pasta: der fehlende Schalter war `--config-net`** (siehe den Abschnitt
  unten). Der frueher hier notierte Befund "pasta liefert eingehend nichts" war
  richtig gemessen und falsch gedeutet: pasta gab den Verkehr auf, weil es die
  Gastadresse nie selbst gesetzt hatte und deshalb nicht wusste, wohin eine
  eingehende Verbindung gehoert. Mit `--config-net` und `-a`/`-g` kommt sie an.

## pasta: `--config-net` war der fehlende Teil (04.12.2026, acmesh-vapx)

Der Hinweis kam aus dem podman-Quelltext: in `containers/common`,
`libnetwork/pasta/pasta_linux.go`, beginnt die pasta-Befehlszeile mit
`cmdArgs := []string{"--config-net"}` - podman laesst pasta die Gegenseite
konfigurieren, immer.

akmesh hatte `--config-net` bewusst weggelassen, weil es die Host-Adresse in die
Box kopierte (`eth2 192.168.178.59/24`), und die Box stattdessen selbst
konfiguriert (`configurePastaNet`). Damit hatte pasta aber keine Kenntnis von der
Gastadresse: ausgehender Verkehr lief (die Box routet ueber 10.0.2.2), eingehender
wurde vom Host angenommen und von pasta verworfen.

Jetzt: `--config-net -a 10.0.2.15/24 -g 10.0.2.2 --dns-forward 10.0.2.3`. Die
Adresse kommt als Argument mit, deshalb kopiert pasta die Host-Adresse nicht.
`configurePastaNet` und der Exit 125-Pfad sind entfallen, pasta richtet die Box
selbst ein.

Gemessen mit `pasta 2026_10_02.cba3570`:

- `narwal run -d --name pd1 --net pasta -p 18310:8080 alpine nc -lk -p 8080 ...`
  und `curl http://127.0.0.1:18310/` liefert `hallo`.
- `ip -o -4 a show eth2` in der Box: `inet 10.0.2.15/24`, dazu eine globale
  IPv6-Adresse, die pasta setzt.
- `wget -qO- http://example.com` in der Box liefert die Seite (ausgehend und DNS
  unveraendert in Ordnung).
- Die Befehlszeile steht im `pasta.log` der Box:
  `pasta --netns /proc/<pid>/ns/net --config-net -a 10.0.2.15/24 -g 10.0.2.2
  --dns-forward 10.0.2.3 --runas 0:0 -t 18310:8080`.

`-p` ist damit fuer `--net pasta` freigegeben; die alte Absage und ihre beiden
Batteriepruefungen sind ersetzt durch `narwal-pasta-port-angenommen`,
`narwal-help-nennt-pasta` und `narwal-help-nennt-publish`.

## Hilfe nachgezogen (04.12.2026)

`narwal --help` und die kurze Befehlstabelle nennen jetzt alle vier Netze
(`none|host|boxnet|pasta`), `-p`, `--network`, das freie Subnetz bei
`network create`, die Trennung der Netze und `--egress` bei `net-init`. Batterie:
Linux 563 Pruefungen 0 Fehler, Windows 408 Pruefungen 0 Fehler, help-audit sauber.

## pasta als normaler Benutzer: laeuft nicht (05.12.2026, acmesh-vapx)

Genau der offene Punkt aus dem Ticket, gemessen als nobody (uid 65534),
`NARWAL_ROOT=/tmp/narwal-u/store`, `TMPDIR=/tmp/narwal-u`:

- `narwal pull alpine:3.20` als nobody geht, das Bild liegt im eigenen Store.
- `narwal run -d --name pd-u1 --net pasta -p 18311:8080 alpine:3.20 nc -lk -p 8080`
  startet die Box, sie steht auf Up.
- pasta stirbt sofort, `pasta.log` sagt: `Couldn't switch to pasta namespaces:
  Operation not permitted`. Kein Listener auf 18311, kein Ausgang, kein DNS.
- Aufgeraeumt per `stop` und `rm`: kein pasta-Prozess zurueck, `iptables -S`
  vorher und nachher gleich (12 Regeln).

Ursache: Die Box bekommt mit CLONE_NEWUSER eine eigene User-Namespace
(`internal/narwal/start.go`), der Netz-Namespace gehoert ihr. pasta startet
aber aus dem narwal-Elternprozess in der Host-User-Namespace. Als root hat
der das CAP_SYS_ADMIN in der Init-Namespace und kommt ueberall hinein, als
nobody hat es dort kein Recht, also EPERM beim setns. `--runas 0:0` gibt es
nur fuer root-Aufrufer (`internal/narwal/pasta.go`), das aendert daran nichts.
`nsenter -t <boxpid> -n` als nobody scheitert genauso
(`setns(): Operation not permitted`), ein Eintreten von aussen geht nicht.

Fix-Richtung, noch nicht gebaut: pasta muss aus einer Umgebung starten, die
CAP_SYS_ADMIN in der User-Namespace der Box hat, also aus der Box selbst
heraus (die Box-Init forkt pasta vor dem Exec) oder der narwal-Elternprozess
steigt vorher in eine eigene User-Namespace ab, wie podman rootless es tut.
Bis dahin bleibt `pasta als normaler Benutzer` offen, ein Box-Start als
nobody mit `--net pasta` ist heute ein stiller Fehlschlag der Box, nicht
ein ehrlicher Exit 1.


## sendmail-Befehl gebaut (05.12.2026, acmesh-0qo7)

Eigener Bau mit net/smtp aus der Go-Standardbibliothek, kein u-root-patch:
im gepinnten u-root gibt es kein sendmail.

Schnittstelle (Flag-Matrix gegen BusyBox sendmail und postfix sendmail(1)):
unterstuetzt sind -t (Empfaenger aus To/Cc/Bcc, Bcc wird vor Zustellung
entfernt), -f Absender, -F Name (nur wenn From: fehlt), -i und -o* als
angenommen und ignoriert, Empfaenger als Argumente. Nicht uebernommen:
-s (gehoert zu mail, nicht zu sendmail), -C, -p, -bm, -bs, -bp (kein Beleg
in beiden Quellen). Unbekannte Schalter nennen die unterstuetzten und
enden mit Exit 2, kein Empfaenger endet mit Exit 2.

Zustellung: AKMESH_SMTP_HOST (Standard localhost), AKMESH_SMTP_PORT
(25 Klartext, 465 implizites TLS, 587 STARTTLS), AKMESH_SMTP_USER und
AKMESH_SMTP_PASS fuer AUTH PLAIN. Vor dem Socket laeuft policy.CheckHost,
wie bei curl und wget (Batterie-Check policy-blocks-sendmail).

Belege: `go test ./internal/sendmail/` gruen (5 Tests gegen einen Fake-SMTP
auf 127.0.0.1, darunter -t mit To/Cc/Bcc und entferntem Bcc, -f, kein
Empfaenger ohne Server-Kontakt, unbekannter Schalter, ignorierte -oem/-oi/
-odb/-i). Linux-Binary gebaut (22,9 MiB, dynamisch verlinkt, stripped),
`help-audit --check` sauber, Batterie `./scripts/test-akmesh.sh ./akmesh`:
585 Pruefungen 0 Fehler.
Windows: Das volle Multicall-Binary laesst sich derzeit nicht bauen, weil
die Compose-Arbeit vom 05.12.2026 (cfb68fe und Folge) linux-only-Funktionen
aus compose_up.go aus der nicht getaggten compose.go aufruft
(profileActive, runComposeUp und weitere). Das ist vorbestehend und hat mit
sendmail nichts zu tun, dafuer ein eigenes Ticket. sendmail selbst ist
fuer Windows gebaut und gelaufen: GOOS=windows go build ./cmd/sendmail,
--help Exit 0, -Z mit Ablehnung und Schalterliste, kein Empfaenger Exit 2.

## Windows-Build repariert (05.12.2026, acmesh-96ro)

Das Windows-Multicall-Binary baute nicht, weil die nicht getaggte
internal/narwal/compose.go linux-only-Funktionen aus compose_up.go
(go:build linux) aufrief: profileActive, runComposeUp, runComposeDown,
runComposePs, runComposeLogs, runComposeExec. Eingefuehrt durch die
Compose-Arbeit vom 05.12.2026 (cfb68fe und Folge).

Behebung: compose.go traegt jetzt //go:build linux wie alle anderen
Compose-Dateien. Einziger Aufrufer ist der Linux-Dispatcher in narwal.go,
unter Windows geht alles ohnehin ueber narwal_windows.go an WSL weiter.
Kein Stub, keine tote Funktion.

Belege: GOOS=windows go build ./internal/narwal/ ok, Linux-Paket ok,
go test ./internal/narwal/ gruen. Windows-Bau erfolgreich: akmesh.exe
21,3 MiB (21251072 Bytes), Windows PE, stripped; sendmail --help Exit 0,
kein Empfaenger Exit 2. Batterie auf dem Windows-Ziel:
./scripts/test-akmesh.sh ./akmesh.exe: 411 Pruefungen 0 Fehler.

## kuhl als eigener Block (06.12.2026, acmesh-duda)

Die JavaScript-Runtime ist ein eigenes Repository (github.com/gurucoyote/kuhl,
Checkout ueber KUHL_DIR, Vorgabe ../kuhl). akmesh bindet sie als Modul ein und
kopiert nichts.

Bauform: internal/toolnode mit dem Namen kuhl, cmd/kuhl als duennes main, Merge
in internal/cmds, cmdlist-Gruppe "Scripts" (id scripts). scripts/build-bb.sh
nimmt KUHL_DIR als drittes Modul in die erzeugte go.work auf; makebb vendort es
mit (vier Zeilen in .build/gen/vendor/modules.txt).

Name: nur kuhl (Entscheidung Martin, 06.12.2026). Ein Tabelleneintrag "node"
waere kein Alias, sondern ein zweiter Befehl; der Alias entsteht beim Aufrufer.
Gemessen: ein Wrapper /usr/local/bin/node mit "exec kuhl \"$@\"" liefert
node -p "process.version" -> v22.11.0, require("path") funktioniert, und
"akmesh-kuhl node" meldet "command is not present".

Groesse: goja plus Runtime kosten gestrippt rund 14,5 MB gegen ein Hallo-Binary;
in der full-Binary sind viele Pakete schon da (net/http, crypto, regexp,
compress), deshalb addiert sich das nicht einfach. Gemessen mit einem Profil,
das alles plus die Runtime baut: 34.472.163 Bytes gegen 24.023.267, also
10.448.896 Bytes (10,45 MB, 9,96 MiB) Zuwachs. Damit liegt die full-Binary ueber
dem harten Limit von 30 MB, deshalb schliesst full.txt die Gruppe scripts aus
und es gibt ein eigenes Profil node.txt.

Gemessen (linux, gestrippt, -s -w):

    ./scripts/build-bb.sh linux full        akmesh             24.023.267 Bytes  22,9 MiB
    ./scripts/build-bb.sh linux full-kuhl   akmesh-full-kuhl   34.472.163 Bytes  32,9 MiB (ueber dem Limit, Messprofil)
    ./scripts/build-bb.sh linux kuhl        akmesh-kuhl        22.241.507 Bytes  21,2 MiB

kpm im eigenen Profil (06.12.2026), nach dem Teilen von Adapter und Paket:

    ./scripts/build-bb.sh linux kuhl        akmesh-kuhl        22.253.795 Bytes  21,2 MiB
    ./scripts/build-bb.sh linux kpm         akmesh-kpm         17.432.803 Bytes  16,6 MiB
    beide Kommandos in einem Binary        wuerde 26.570.979 Bytes kosten (25,3 MiB)

Standalone gestrippt: kpm 11.120.905 Bytes (11,1 MB), kuhl 15.712.521 Bytes
(15,7 MB). akmesh-kpm ist 6,3 MB groesser als das kpm-Binary allein, weil
akmesh die uebrigen Werkzeuge mitbringt.

Die full-Binary ist byte-gleich zur vorherigen (24.023.267), ihre Liste hat
keine Gruppe Scripts, und "akmesh node" meldet "command is not present".

Geprueft im akmesh-kuhl-Binary: kuhl --version gibt v22.11.0; kuhl -p "1+2"
gibt 3; ein Skript aus stdin mit "- a b" sieht process.argv.slice(2) als
["a","b"] wie node; require("stream") laedt; process.exit(3) liefert Exit 3;
ein fehlendes Skript liefert Exit 1 mit "kuhl: cannot find module"; --help nennt
den Namen kuhl. Der Wrapper-Alias (siehe oben) verhaelt sich identisch.

Nachtrag 06.12.2026 (acmesh-b0d6): sendmail fehlte in der cmdlist-Tabelle,
deshalb war TestEveryCommandIsPlaced rot und sendmail stand unter "Other".
Jetzt steht es im Block Network (alphabetisch zwischen scp und ssh).
Gemessen am neu gebauten Binary: eine unbekannte Befehlsliste nennt sendmail
unter Network; sendmail --help Exit 0, unbekannter Schalter -Z Exit 2, ohne
Empfaenger (-t, nur Subject) Exit 2; go test ./internal/cmdlist/ gruen.

## Download-Profile: Kern, Kern+Netz, nur Dateien (06.12.2026)

Wegwerf-Profile (`scripts/profiles/zz-*.txt`, nach der Messung geloescht),
linux amd64, go 1.27.4, gestrippt; Zahlen aus der report-Zeile:

    nur Dateien und Text (65 Namen, Gruppe files)           14651619 Bytes  14,0 MB
    Kern: files + system + shell (117 Namen)                16748771 Bytes  16,0 MB
    Kern + Netz (128 Namen)                                 21528803 Bytes  20,5 MB
    voll (152 Namen)                                        24031459 Bytes  24,0 MB

Befehl je Zeile: `./scripts/build-bb.sh linux zz-core` / `zz-corenet` / `zz-min`.

Deltas: Dateien liegen bei 14,0 MB, Shell und System kosten 2,5 MB, das Netz
4,5 MB (TLS-Stapel), Dokumente und Container zusammen 2,5 MB.


## Dockerfile aus dem Download (06.12.2026)

- voll, statisch (CGO_ENABLED=0): 23969916 Bytes, 22,9 MB, gestrippt
- voll, dynamisch (Vorgabe ohne CGO_ENABLED=0): 24031459 Bytes, 24,0 MB
- `podman build -f Dockerfile -t akmesh:dockerfile-test .`: Erfolg, Abbild 24,2 MB
- `podman run --rm akmesh:dockerfile-test ps`: Kopfzeile PID TTY TIME CMD, ps ist PID 1
- `podman run --rm akmesh:dockerfile-test sh -c 'ls /bin | wc -l; echo hallo'`: 152 und hallo
- `podman run --rm akmesh:dockerfile-test curl -s -o /dev/null -w %{http_code} https://example.com`: 200

## Download-Schnitte nach Faehigkeit (06.12.2026)

Gebaut mit CGO_ENABLED=0, linux/amd64, gestrippt; Groesse aus der report-Zeile,
Namen gezaehlt aus der Liste, die das Binary selbst druckt:

    akmesh-core    files shell inspect             92   15884412 Bytes  15,9 MB
    akmesh-net     core + fetch                    96   18735228 Bytes  18,7 MB
    akmesh-remote  net + remote privileged        109   21012604 Bytes  21,0 MB
    akmesh-docs    docs                            14   10420348 Bytes  10,4 MB
    akmesh         alles ohne kuhl und kpm        150   23969916 Bytes  24,0 MB

Befehl: `./scripts/build-bb.sh linux core` (usw.), Grenztest: `./scripts/test-tiers.sh .`
ergab 124 Checks, 0 Fehler.

## sqlite3-Kommando: Golden-Basis und Engine-Abweichungen (06.12.2026)

Referenz und Erzeugung:

    sqlite3 --version
    # 3.50.2 2025-06-28 14:00:48 (Debian-Build, /usr/bin/sqlite3)
    sh internal/sqlite3/testdata/make-golden.sh
    # 44 Fälle, je cmd, out, err, code; zweiter Lauf nach diff -r identisch

Normalisiert werden nur der temporäre Arbeitspfad (zu `<work>`) und die
Laufzeitzeile von .timer (zu `<timer>`); alles andere ist byte-gleich.

Engine: modernc.org/sqlite v1.64.0, SQLite 3.54.1, CGO_ENABLED=0, geprüft per
`select sqlite_version()` in einer Probe mit database/sql.

### Nutzung in unseren Sitzungen

Abfrage auf /root/.hermes/state.db (416.795 Nachrichten):

    select count(*) from messages
      where content like '%sqlite3%' or tool_calls like '%sqlite3%';
    # 1370 Zeilen, davon 952 Tool-Aufrufe mit sqlite3 in den Argumenten

Flags in diesen echten Aufrufen: -readonly 53, -json 22, -header 19,
-column 15, --version 6, -noheader 2, -separator 1, --help 1.
Dot-Befehle in echten Aufrufen: .dump 5, .read 4. Andere Treffer wie .cursor,
.execute, .loads stammen aus Python-Code und sind gefiltert.

Grenze: gezählt werden gespeicherte Tool-Aufrufe; ein Befehl in einem Heredoc
zählt einmal pro Nachricht, nicht pro Ausführung.

### Shell-Verhalten, an den Fällen gemessen

- Der Exitcode ist der SQLite-Ergebniscode: 8 bei readonly, 19 bei
  UNIQUE-Verletzung, 1 bei Öffnen, Parse-Fehler und unbekanntem Dot-Befehl.
- `.import` legt bei fehlender Tabelle eine an, nimmt die Kopfzeile als
  Spaltennamen (alle TEXT) und überspringt sie; `.schema imported` zeigt das.
- `.mode csv` schreibt CRLF am Zeilenende.
- `.dump` schreibt Steuerzeichen als `unistr('\u000a')` und generierte Spalten
  mit einem Wert. Der Dump aus 3.50.2 läuft in 3.54.1: 4 users, note mit
  Newline, 2 Zeilen in gen.
- `.databases` und `.show` nennen den absoluten Pfad (im Golden `<work>`).
- `.timer` schreibt die Laufzeit nur für Statements aus stdin.
- `.dbinfo` fehlt in diesem Referenz-Build ("unknown command"), ebenso
  `.archive`, `.recover`, `.dbdata`; `.dbtotxt` scheitert an fehlendem
  sqlite_dbpage. `.expert`, `.sha3sum`, `.session` und `.selftest` sind im
  Debian-Build vorhanden.

### Engine 3.54.1 gegen Shell 3.50.2

- FTS3/FTS4 fehlen in modernc: `create virtual table t4 using fts4(a)` endet
  mit "no such module: fts4"; fts5, rtree und geopoly laufen.
- LIKE auf BLOB: `select x'41' like 'A'` gibt 1 in 3.50.2 und 0 in 3.54.1
  (SQLITE_LIKE_DOESNT_MATCH_BLOBS).
- `pragma compile_options`: MAX_VARIABLE_NUMBER 250000 gegen 32766;
  SECURE_DELETE und USE_URI nur in 3.50.2; DEFAULT_MEMSTATUS=0,
  ENABLE_DBPAGE_VTAB, ENABLE_SNAPSHOT, ENABLE_STAT4 und MAX_SCHEMA nur in
  3.54.1; FTS3, FTS3_PARENTHESIS und FTS4 nur in 3.50.2.
- `select json_object('a', x'00ff00')` scheitert in beiden mit
  "JSON cannot hold BLOB values"; die Shell gibt Blobs im -json-Modus als Text
  aus, unabhängig davon.
- `unistr()` und `json_group_array()` sind in beiden vorhanden.

### Ausgabemodi und Format-Dot-Befehle (acmesh-s1hn.4, 06.12.2026)

Verglichen mit `sqlite3` 3.50.2 im Referenz-Image, Fixture mit INTEGER,
TEXT mit Umlaut, NULL, Leerstring und BLOBs. Byte-gleich sind:

    list, csv, tabs, line, column, table, box, markdown, json,
    quote, insert, html, ascii

sowie die Dot-Befehle `.mode`, `.headers`, `.separator`, `.nullvalue`,
`.width` (auch negative Breite = rechtsbündig), `.output`, `.once`, `.print`,
`.echo` und `.crlf`. Befehl: `diff` der Ausgaben von `./akmesh sqlite3` und
`/usr/bin/sqlite3` mit denselben Argumenten.

Gemessene Eigenheiten, die übernommen sind:

- Ein leeres Ergebnis gibt in allen Spaltenmodi und in json gar nichts aus
  (keine Kopfzeile, kein `[]`).
- `.mode csv` schreibt CRLF; das Flag `-csv` schreibt LF.
- `.mode csv SEP` ignoriert das Trennzeichen in 3.50.2 (gemessen mit `;`
  und `|`); mehr als ein Argument ergibt `extra argument`.
- `.crlf on` ändert auf Linux nichts und schreibt `crlf is OFF` nach stderr
  (Quelle: shell.c.in, Zweig ohne `_WIN32`).
- `line`-Modus richtet die Namen auf mindestens fünf Spalten aus, sonst auf
  die Länge des längsten Namens.
- Mehrzeilige Werte werden in column/table/box/markdown als zusätzliche
  Zeilen mit Rahmen bzw. Einrückung gedruckt.

Abweichung: im `line`-Modus lässt die Referenz bei bestimmten
Werte-Kombinationen die erste Zeile ungepolstert (gemessen: `select 1 as a,
'x' as b`); akmesh polstert einheitlich. Bei mehrzeiligen Werten ist die
Ausrichtung im `line`-Modus ebenfalls einheitlich statt wie im Original.

Windows: `./akmesh.exe sqlite3` auf einer Datei unter `/mnt/c/Windows/Temp`
schreibt und liest; auf einer Datei unter dem WSL-`/tmp` (9p) meldet die
Engine `database is locked`. Das ist die Lock-Semantik über 9p, nicht das
Kommando; Testdateien für Windows gehören auf einen Windows-Pfad.

### Daten-Dot-Befehle (acmesh-s1hn.5, 06.12.2026)

Umgesetzt und gegen `sqlite3` 3.50.2 byte-gleich geprüft (Fixture aus
make-golden.sh, Befehl jeweils `diff` der Ausgabe mit demselben Argument):

- .tables [LIKE], .indexes [LIKE], .schema [PATTERN], .fullschema,
  .databases, .show, .read FILE, .import FILE TABLE, .dump [PATTERN...],
  .backup ?DB? FILE, .restore ?DB? FILE, .save FILE, .open ?OPTION? FILE,
  .changes, .timer, .stats.

Gemessene Eigenheiten, die übernommen sind:

- .schema hängt "IF NOT EXISTS" nur an Tabellen, deren gespeichertes SQL den
  Namen in Anführungszeichen trägt (z.B. von .import angelegt); einfache
  Namen bleiben wie gespeichert. Views bekommen in .schema den Kommentar
  /* name(spalten) */, in .fullschema nicht; .fullschema endet mit
  "/* No STAT tables available */".
- .tables richtet auf die längste Namenslänge aus und füllt 80 Spalten; die
  letzte Spalte einer Zeile wird nur auf die Namenslänge gepolstert.
- .import legt eine fehlende Tabelle als "CREATE TABLE IF NOT EXISTS" mit
  allen Spalten TEXT an, überspringt die Kopfzeile und schaltet für die
  folgende Ausgabe den Zeilentrenner auf LF (auch wenn .mode csv vorher CRLF
  gesetzt hatte). Fehlende Datei: "Error: cannot open \"name\"" ohne
  Betriebssystemtext.
- .open auf eine nicht öffnable Datei meldet den Fehler und arbeitet mit
  einer Ersatz-In-Memory-Datenbank weiter ("Notice: using substitute
  in-memory database instead of ..."), Exit 0.
- .databases druckt für :memory: den leeren Dateinamen als "".
- .dump: BEGIN/COMMIT-Rahmen, INSERT mit unistr() für Steuerzeichen, BLOBs
  als X'hex', generierte Spalten ausgelassen. Virtuelle Tabellen: Warnzeile
  "/* WARNING: Script requires that SQLITE_DBCONFIG_DEFENSIVE be disabled */",
  PRAGMA writable_schema=ON/OFF und ein INSERT in sqlite_schema statt CREATE;
  Shadow-Tabellen mit IF NOT EXISTS; sqlite_sequence wird mitgedumpt.
- .backup/.restore über die backup-API der Engine; .save ist derselbe Weg.
- .timer schreibt "Run Time: real S user S sys S" nur für Anweisungen aus
  stdin (argv-Anweisungen nicht), .changes schaltet nur den Schalter.

Abweichungen: keine in den verglichenen Fällen. Die Golden-Fälle
020-027, 030-035, 042, 046 und 063 sind mit der akmesh-Binary byte-gleich
(nach der vorhandenen Normalisierung von Arbeitspfad und Timer).

Offen (nicht Teil dieses Tickets): `scripts/test-tiers.sh .` meldet 29
Fehler, vor allem "akmesh-net: ssh is present" und fehlende Kernbefehle in
akmesh-net; die Binaries der Profile stammen aus dem Bau, akmesh-core ist
älter als der letzte Bau. Das ist vom sqlite3-Kommando unabhängig und
gehört als eigenes Ticket geprüft.

### Größe nach dem Einbau des Kommandos (06.12.2026)

Gebaut mit scripts/build-bb.sh für beide Ziele, Werte aus der report-Zeile
bzw. aus `ls -l` nach dem Bau:

Stand nach acmesh-s1hn.6 (Modi und Daten-Dot-Befehle eingebaut):

    akmesh       linux/amd64   27.947.235 Bytes   27,9 MB (26,7 MiB)   dynamisch, gestrippt
    akmesh.exe   windows/amd64 24.858.624 Bytes   24,9 MB (23,7 MiB)   PE, gestrippt

Zuwachs gegenüber dem Stand ohne sqlite3: Linux 3.977.319 Bytes, Windows
3.606.016 Bytes (gemessen an den vorherigen Bauten 23.969.916 bzw. 21.252.608
Bytes). Die Linux-Binary liegt damit über der Warnlinie von 25.000.000 Bytes
(acmesh-94e.15, acmesh-m5j, acmesh-54s.1). Der Schnitt für die Downloads
gehört zu acmesh-s1hn.7.

### Profil-Binaries und Bindung (acmesh-x1zx, 07.12.2026)

Zwei Ursachen, beide am gebauten Artefakt belegt:

1. Bindung. Die Shell dieses Rechners hat CGO_ENABLED=1 (gemessen: go env
   CGO_ENABLED -> 1). Ohne eigene Vorgabe linkte go os/user und net gegen musl,
   jedes Profil wurde dynamisch ("interpreter /lib/ld-musl-x86_64.so.1"), und
   test-tiers meldete fünf "is not static"-Fehler. scripts/build-bb.sh setzt
   jetzt CGO_ENABLED=0; keiner der Befehle braucht cgo. Danach meldet der Bau
   für alle fünf Profile "statically linked".
2. Namenskollision. Ein Profilbau schrieb akmesh-core/-net/-remote/-docs, ein
   voller Bau schreibt die Split-Binaries akmesh-docs, akmesh-net,
   akmesh-shell, akmesh-write in dasselbe Verzeichnis. Nach einem vollen Bau
   las test-tiers die Split-Binaries als Profil-Binaries und meldete 28 Fehler
   ("akmesh-docs: sh is present, and it must not be" usw.). Profile heißen
   jetzt akmesh-profile-<name> (Windows: .exe); scripts/package-release.sh und
   scripts/test-tiers.sh folgen dem Namen.

Nach beiden Korrekturen, gemessen mit ./scripts/test-tiers.sh .

    akmesh-profile-core    linux/amd64  15.966.332 Bytes  (15,2 MiB)  statisch, gestrippt
    akmesh-profile-net     linux/amd64  18.821.244 Bytes  (17,9 MiB)  statisch, gestrippt
    akmesh-profile-remote  linux/amd64  21.098.620 Bytes  (20,1 MiB)  statisch, gestrippt
    akmesh-profile-docs    linux/amd64  10.420.348 Bytes  ( 9,9 MiB)  statisch, gestrippt
    akmesh                 linux/amd64  27.885.692 Bytes  (26,6 MiB)  statisch, gestrippt
    akmesh.exe             windows/amd64 24.898.048 Bytes (23,7 MiB)  PE, gestrippt

Ergebnis: test-tiers . meldet "129 checks, 0 failures"; --profile full auf
akmesh.exe meldet "12 checks, 0 failures (full)". Golden-Batterie sqlite3
danach erneut 44 von 44 auf beiden Zielen.

### Golden-Batterie (acmesh-s1hn.6, 06.12.2026)

scripts/test-sqlite3-golden.sh spielt die 44 aufgezeichneten Fälle aus
internal/sqlite3/testdata/cases gegen eine übergebene Binary ab und vergleicht
stdout, stderr und Exitcode byteweise. Aufruf:

    ./scripts/test-sqlite3-golden.sh ./akmesh
    ./scripts/test-sqlite3-golden.sh ./akmesh.exe
    ./scripts/test-akmesh.sh ./akmesh -g sqlite3

Ergebnis beider Ziele: "cases: 44, failures: 0". Die Batterie hängt als
Prüfung sqlite3-golden in scripts/test-akmesh.sh, damit sie mit der Binary des
jeweiligen Ziels läuft.

Normalisiert werden nur die maschinenabhängigen Teile, jede mit Grund:

- Arbeitsverzeichnis und Datenbankpfad werden zu <work>; auf Windows wird auch
  die Form mit Rückwärts-Schrägstrichen ersetzt, die .databases dort druckt.
- Die Zeile "Run Time: real ... user ... sys ..." von .timer wird zu
  "Run Time: <timer>".
- Die Versionszeile von -version wird auf beiden Seiten zu <version>, weil die
  Engine 3.54.1 ist und die Referenz 3.50.2 (Engine-Abweichung, siehe oben).
- Steuerzeichen im aufgezeichneten stdout stehen in Caret-Schreibweise (^A);
  der Lauf wird vor dem Vergleich genauso umgeschrieben. Tabulator, Zeilenende
  und Wagenrücklauf bleiben roh.

Gegenprobe: mit einer absichtlich veränderten Erwartung (eine Zeile an
case 001 angehängt) meldet die Batterie "cases: 44, failures: 1", sie ist also
nicht blind.

Einzige bewusste Abweichung: Fall 052 (unbekannter Dot-Befehl). akmesh nennt
die unterstützten Dot-Befehle und endet mit 2, die Referenz sagt nur
"unknown command" und endet mit 1. Die Erwartung des Falls trägt den
akmesh-Text, damit die Abweichung sichtbar bleibt statt still zu bestehen.

### Download-Schnitt (acmesh-s1hn.7, 06.12.2026)

Entscheidung Martin: sqlite3 fährt nur im vollen Download mit. Capability db,
kein Profil nennt keep-cap db. Am gebauten Binary geprüft:

- akmesh-core (92 Namen): sqlite3 fehlt, 66 Prüfungen, 1 Fehler (statisch, siehe
  unten). Befehl: ./scripts/test-tiers.sh --profile core ./akmesh-core
- akmesh-docs (14 Namen): sqlite3 fehlt. Befehl: ./scripts/test-tiers.sh
  --profile docs ./akmesh-docs
- akmesh (voll): sqlite3 vorhanden, 12 Prüfungen, 1 Fehler (statisch).

Der eine Fehler je Profil ist die Bindung: die lokalen Linux-Bauten sind
dynamisch (musl), test-tiers verlangt statisch. Das betrifft alle Profile gleich
und ist vom sqlite3-Schnitt unabhängig; die Release-Workflow-Bauten sind davon
zu trennen. Für die kleineren Profile core und docs wurden die Binaries mit
./scripts/build-bb.sh linux core bzw. linux docs gebaut; dabei meldet der Bau
"keeping capabilities files shell inspect (92 names)" bzw. "docs (14 names)".

Während der Batterie kamen vier Verhaltenslücken ans Licht, die jetzt
implementiert und durch Fälle belegt sind: .parameter set/list/unset/clear mit
Bindung, der Fehlerpfeil unter Syntaxfehlern, -echo für SQL aus der
Kommandozeile, und .once, das auf die nächste Anweisung aus Skript oder stdin
wartet (nicht auf -cmd). Die Spaltenmodi brechen bei .width um, Tabulatoren
werden dabei auf das Achtspaltenraster expandiert.

### Policy-Durchsetzung: Thread-Falle und Starter (acmesh-ztjc, 07.12.2026)

Gebaut mit ./scripts/build-bb.sh linux bzw. windows; Größen aus der
`report:`-Zeile des Baus:

- akmesh 26,6 MiB (27852924 Bytes), statisch gelinkt, gestrippt
- akmesh.exe 23,7 MiB (24852480 Bytes), Windows PE, gestrippt

Vorzustand (aus der vorigen Sitzung, Sitzung 00:00-00:27, am akmesh-shell):
`cat <verboten> | head -1` 50 von 50 Malen erlaubt, ohne Pipe 30 von 30 Malen
abgewiesen; `runtime.LockOSThread()` allein ließ 20 von 20 Pipelines weiterlesen.

Nach dem Starter, Policy-Datei `pol.json` mit read/write nur auf ein
temporäres Verzeichnis:

    for i in $(seq 1 50); do AKMESH_POLICY=$P ./akmesh sh -c 'cat $F/secret.txt | head -1'; done
    -> 50 verweigert, 0 gelesen
    for i in $(seq 1 30); do AKMESH_POLICY=$P ./akmesh cat $F/secret.txt; done
    -> 30 verweigert, 0 gelesen
    AKMESH_POLICY=$P ./akmesh ls /root                    -> permission denied, rc=2
    AKMESH_POLICY=$P ./akmesh policy --check $E/ok.txt    -> rc=0
    AKMESH_POLICY=$P ./akmesh policy --check $F/secret.txt-> rc=1
    AKMESH_POLICY=/tmp/badpol.json ./akmesh echo hallo    -> Exit 1, "unexpected EOF"
    AKMESH_POLICY=/tmp/gibtsnicht.json ./akmesh echo hallo-> Exit 1

Kosten des Starters, 100 Aufrufe `./akmesh echo x`:

    ohne Policy: 0,84 s
    mit Policy:  1,96 s

Das sind rund 11 ms mehr pro Befehl (zwei zusätzliche exec).

Batterie und Tests mit diesem Stand: ./scripts/test-akmesh.sh ./akmesh 587
Prüfungen, 0 Fehler; ./akmesh.exe 413 Prüfungen, 0 Fehler; go vet ./... 0,
go test ./... 0 Fehler. Der neue Test internal/policy/landlock_enforcement_test.go
fährt 20 Pipelines am Kind (0,52 s) und ist ohne den Fix rot.

### date: Wochentagsformen gegen GNU (acmesh-c8vp, 07.12.2026)

Verglichen mit GNU coreutils 9.7 aus dem Referenz-Image
(docs/reference-image.txt), das Datum dort per faketime auf einen festen
Bezugstag gestellt:

    podman run --rm IMAGE sh -c 'faketime "2026-12-05 12:00:00" date -d "next monday" +%F'

Gemessen an drei Bezugstagen (Sa 05.12., So 06.12., Mo 07.12.2026), je sieben
Wochentage mit und ohne "next"/"last". GNU-Regel, aus den Messwerten:

- "monday" = der erste Montag an oder nach heute, heute zählt als heute.
- "next monday" = eine Woche später nur dann, wenn heute Montag ist; sonst
  derselbe Tag wie "monday". Am Samstag ist "next monday" also der 07.12.
- "last monday" = immer eine Woche vor "monday".
- Ein Wochentag ergibt Mitternacht. "today", "yesterday", "tomorrow" und
  "2 days ago" behalten die Uhrzeit.

Das Handbuch (29.6) liest sich anders; das Binary verhält sich so, und das
Binary war der Massstab. Die Abnahme im Ticket (am Samstag "next monday" =
14.12.) stammte aus der Handbuch-Lesart und ist damit widerlegt.

Am gebauten Binary gegen GNU, heute Montag, 12 Formen (monday, next monday,
last monday, sunday, next sunday, last sunday, tuesday, next tuesday, last
tuesday, saturday, last saturday, next saturday): 12 gleich, 0 Abweichungen.
Befehl je Form:

    ./akmesh date -d "<form>" "+%F %a"   gegen
    podman run --rm IMAGE date -d "<form>" "+%F %a"

Test: cmds/core/date/date_parse_test.go im Patch uroot-date-gnu.patch, 23
Wochentagsfälle plus drei Uhrzeitfälle mit festem Bezugstag; mit der alten
Rechnung rot ("last monday" from 2026-12-07: got 2026-12-07, GNU says
2026-11-30; time of day is 12:30:00, GNU returns midnight), mit dem Fix grün.
Batterie mit diesem Stand: Linux 587 Prüfungen, 0 Fehler.

### makebb: ENOENT beim Kopieren nach .build/gen/vendor (acmesh-pc7v, 07.12.2026)

Reproduziert, nicht geraten. Ein laufender Bau wurde gestört, indem der
Generierungsordner genau während der Generierung gelöscht wurde:

    ./scripts/build-bb.sh linux &            # bis "Build environment" im Log steht
    sleep 8 && rm -rf .build/gen

Ergebnis, wörtlich:

    Preserving bb generated source directory at /root/akmesh/.build/gen due to
    error: collecting and putting dependencies in place failed: writing package
    github.com/gurucoyote/akmesh/internal/anymd failed: error writing Go file to
    ".../vendor/github.com/gurucoyote/akmesh/internal/anymd/run.go": open
    .../run.go: no such file or directory

Damit ist das scheinbar zufällige Paket erklärt: es ist das Paket, dessen Datei
gerade geschrieben wurde, als der Baum verschwand. Den Baum entfernt der nächste
Bau selbst - `scripts/build-bb.sh` ruft vor makebb `rm -rf .build/gen`. Zwei
Bauten gleichzeitig (oder ein Wiederholungsversuch, während der erste noch
läuft) löschen einander also den Boden weg; makebb selbst ist nicht schuld.

Fix: eine Sperre über `.build/build.lock` (mkdir, PID darin). Ein zweiter Bau
endet mit

    build-bb: another build is running (pid 3288473); one build at a time

und Rückgabewert 1, der laufende Bau bleibt ungestört. Eine Sperre von einem
abgebrochenen Lauf (PID lebt nicht) wird übernommen; geprüft mit einer Sperre auf
PID 999999, der folgende Windows-Bau lief durch. Am sauberen Lauf geprüft: der
Linux-Bau mit gesetzter Sperre daneben endete mit rc=0, die Sperre war danach
weg.

Batterie mit diesem Stand: ./scripts/test-akmesh.sh ./akmesh 587 Prüfungen,
0 Fehler; ./akmesh.exe 413 Prüfungen, 0 Fehler. Die beiden Zeilen
"hostname: executable file not found" und "id: executable file not found" in der
Windows-Ausgabe gehören zu Prüfungen, die dort so erwartet werden.


### sqlite3: .limit und .timeout gegen die Referenz (acmesh-hggz, 07.12.2026)

Referenz: /usr/bin/sqlite3, 3.50.2 2025-06-28 14:00:48 (64-bit), auf diesem
Host. Engine: modernc.org/sqlite v1.64.0, SQLite 3.54.1.

Gemessene Referenz (Ausgabe wörtlich, Stellen als / gezählt):

    sqlite3 :memory: ".limit"
                  length 1000000000
              sql_length 1000000000
                  column 2000
              expr_depth 1000
         compound_select 500
                 vdbe_op 250000000
            function_arg 1000
                attached 10
     like_pattern_length 50000
         variable_number 250000
           trigger_depth 1000
          worker_threads 0

Der Name steht rechtsbündig in 20 Spalten (14 Leerzeichen vor "column"), dann
ein Leerzeichen, dann der Wert; das gilt in jedem Ausgabemodus (.mode csv,
json, column, line gemessen - überall dieselbe Polsterung).

    sqlite3 :memory: ".limit length 5"     -> "              length 30", rc=0
    sqlite3 :memory: ".limit LENGTH"       -> Name klein geschrieben, Wert wie
                                              bei ".limit length"
    sqlite3 :memory: ".limit length abc"   -> 30 (atoi: kein Zahlwert = 0)
    sqlite3 :memory: ".limit trigger_depth -3" -> 1000 (negativ = nur lesen)
    sqlite3 :memory: ".limit bogus"        -> stderr: unknown limit: "bogus"
                                              enter ".limits" with no arguments
                                              for a list.   rc=1
    sqlite3 :memory: ".limit length 5 6"   -> stderr: Usage: .limit NAME
                                              ?NEW-VALUE?   rc=1
    .timeout 5000 / .timeout abc / .timeout -> keine Ausgabe, rc=0

Die Engine selbst (über das Kommando `.limit` gemessen, 07.12.2026):

    length 1000000000            attached 10                 parser_depth 2500
    sql_length 1000000000        like_pattern_length 50000    schema 10000000
    column 2000                  variable_number 32766        trigger_steps 65000
    expr_depth 1000              trigger_depth 1000
    compound_select 500          worker_threads 0
    vdbe_op 250000000
    function_arg 1000

Fünfzehn Namen statt zwölf: 3.54.1 hat parser_depth, schema und trigger_steps
zusätzlich, und variable_number ist 32766 statt 250000. Deshalb ist ".limit"
ohne Argument kein Golden-Fall; die Einzelformen sind es (064 bis 067).

Falle der C-API: Xsqlite3_limit liefert beim Setzen den ALTEN Wert. Gemessen im
Paket mit ".limit length 5" gefolgt von ".limit length": erst 1000000000, dann
30. Die Referenz zeigt 30, sie liest also nach dem Setzen erneut; das tut
akmesh auch (lim.go).

Golden-Batterie mit diesem Stand: 49 Fälle, 0 Fehler, Linux
(./scripts/test-sqlite3-golden.sh ./akmesh); die fünf neuen Fälle sind 064, 065,
066, 067 und 070.

Falle des Erzeugers: make-golden.sh schreibt ALLE Fälle neu und überschreibt
dabei die handgepflegte Erwartung von 052-error-dot (akmesh-Text statt
Referenztext). Nach jedem Lauf `git diff` auf testdata/cases prüfen und 052 aus
dem Repo zurückholen, dann nur den Befehlslisten-Text fortschreiben.

### sqlite3: .eqp gegen die Referenz (acmesh-ke6e, 07.12.2026)

Referenz /usr/bin/sqlite3 3.50.2, Engine 3.54.1. Fixture: users mit Index
users_name (internal/sqlite3/testdata/fixture.sql).

Form, gemessen:

    .eqp on    -> "QUERY PLAN" und darunter der Baum, vor den Zeilen des
                  Statements; Statements ohne Spalten (INSERT, DDL) bekommen
                  keinen Plan
    Baum       -> "|--" für eine Zeile mit Geschwistern darunter, "`--" für die
                  letzte, Einrückung drei Spalten je Ebene, Fortsetzungsbalken
                  "|  " für Vorfahren, die nicht die letzte sind
    .eqp full  -> nach dem Plan die VDBE-Tabelle (addr, opcode, p1..p5, comment);
                  in akmesh nicht implementiert und abgelehnt
    .eqp maybe -> stderr: ERROR: Not a boolean value: "maybe". Assuming "no".  rc=0
    .eqp       -> stderr: Usage: .eqp off|on|trace|trigger|full                rc=1

Darstellung gleich, Text der Engine nicht: für eine UNION-Abfrage sagt 3.50.2
"COMPOUND QUERY / LEFT-MOST SUBQUERY / UNION USING TEMP B-TREE", die Engine
3.54.1 sagt "MERGE (UNION) / LEFT / RIGHT". Der Baum ist derselbe, nur die
Zeilen heißen anders. Deshalb trägt Fall 072 die Engine-Texte als Erwartung (so
wie 052 den akmesh-Text trägt); make-golden.sh überschreibt beide, nach jedem
Lauf also 052 und 072 aus dem Repo zurückholen.

Golden-Batterie mit diesem Stand: 53 Fälle, 0 Fehler, Linux.

### sqlite3: .dbconfig und .filectrl gegen die Referenz (acmesh-bvvf, 07.12.2026)

Referenz /usr/bin/sqlite3 3.50.2, Engine 3.54.1, frische Datei aus
internal/sqlite3/testdata/fixture.sql.

.dbconfig:
- ohne Argument 21 Zeilen, alphabetisch, Name rechtsbündig auf 19 Spalten, dann
  ein Leerzeichen, dann on oder off.
- Vorgaben der Referenz, die nicht die der Engine sind: defensive on,
  load_extension on, trusted_schema off. akmesh setzt die drei beim Öffnen, sonst
  wäre die Liste an drei Stellen falsch.
- ".dbconfig NAME" druckt den Stand; ".dbconfig NAME WERT" setzt und druckt den
  Stand danach. Namen sind groß/klein-empfindlich (DEFENSIVE ist unbekannt).
- Wert: on/off/yes/no/1/0; eine Zahl ungleich null gilt als on, ein Wort, das
  kein Boolean ist, bekommt `ERROR: Not a boolean value: "x". Assuming "no".` und
  gilt als off; zusätzliche Argumente werden ignoriert.
- Unbekannter Name: `Error: unknown dbconfig "x"` und
  `Enter ".dbconfig" with no arguments for a list`, rc 0.

.filectrl:
- ohne Argument die Liste der neun Ops mit `Available file-controls:` und je
  zwei Leerzeichen Einrückung, rc 1; mit `--help` dieselbe Liste, rc 0.
- Setzform ohne Ausgabe: chunk_size SIZE, lock_timeout MILLISEC.
- Form mit Ausgabe des Werts danach: persist_wal, psow, reserve_bytes,
  size_limit; reine Abfrage: data_version, has_moved, tempfilename.
- Fehlender Pflichtwert oder überzähliges Argument: `Usage: .filectrl NAME ...`
  auf stdout, rc 1. Unbekannter Name: zwei Zeilen auf stderr, rc 0.

Abweichungen, alle drei aus der Go-Dateischicht (die Go-Dateischicht von modernc):
- ".filectrl psow" ohne Argument: Engine 0, Referenz 1. Der Wert ist die Vorgabe
  der Schicht, nicht etwas, das der Befehl setzt.
- ".filectrl size_limit" und ".filectrl lock_timeout": die Engine antwortet
  SQLITE_NOTFOUND (12). akmesh schreibt
  `.filectrl NAME: not implemented by this engine (result code 12)` auf stderr,
  statt eine Zahl zu erfinden; die Referenz zeigt -1 bzw. schweigt.
- ".filectrl tempfilename": der Name ist zufällig, deshalb kein Golden-Fall.

Golden-Batterie mit diesem Stand: 66 Fälle, 0 Fehler, Linux; .dbconfig-Liste
per diff gegen die Referenz Zeile für Zeile gleich.

### sqlite3: .clone und .dbtotxt gegen die Referenz (acmesh-zsqq, 07.12.2026)

.clone FILENAME (gebaut):
- Eine neue Datei bekommt Schema und Zeilen der Quelle; je Schemaobjekt eine
  Zeile "<name>... done", in Schema-Reihenfolge (gemessen an einer Datei mit
  Tabellen, Index, View und Trigger).
- Ohne Argument oder mit zwei Argumenten: `Usage: .clone FILENAME` auf stderr,
  rc 1. Existiert die Datei schon: `File "x" already exists.`, rc 0. Ziel nicht
  anlegbar: `Cannot create output database: unable to open database file`, rc 0.
- Weg: kein sqlite3_backup_init in der modernc-Bibliothek (nicht exportiert),
  also ATTACH und Kopie. Tabellen werden zuerst angelegt und sofort gefüllt,
  danach Index, View und Trigger - so feuert kein Trigger auf den kopierten
  Zeilen.

.dbtotxt (Stand 07.12.2026 gebaut, siehe eigenen Abschnitt weiter unten):
- Die Referenz /usr/bin/sqlite3 3.50.2 hat die Tabellenwertfunktion
  sqlite_dbpage nicht und antwortet: `| size 16384 pagesize 4096 filename
  unk.db` und `ERROR: no such table: sqlite_dbpage`, rc 1.
- Unsere Engine hat sqlite_dbpage (SELECT count(*) FROM sqlite_dbpage -> 4).
  Damit gäbe es keinen Vergleichswert: entweder wir drucken wie die kaputte
  Referenz (also nichts) oder wir erfinden ein Format, das niemand gemessen hat.
  Inzwischen ist eine Referenz mit DBPAGE_VTAB gebaut; .dbtotxt ist gebaut und
  byte-gleich belegt (eigener Abschnitt am Ende).

Beleg: Go-Tests TestCloneCopiesSchemaAndRows und TestCloneUsage grün; Golden 66
Fälle, 0 Fehler auf Linux und Windows.

### sqlite3: .intck und .lint gegen die Referenz (acmesh-399f, 07.12.2026)

Referenz /usr/bin/sqlite3 3.50.2, Engine 3.54.1.

.lint:
- ohne Unterbefehl: `Usage lint sub-command ?switches...?`, `Where sub-commands
  are:` und `    fkey-indexes`, auf stderr, rc 0.
- `.lint fkey-indexes` druckt je Fremdschlüssel ohne passenden Index eine Zeile
  `CREATE INDEX 'TABELLE_SPALTEN' ON 'TABELLE'('sp1', 'sp2'); --> vater(a,b)`;
  die Namensform ist Tabelle plus Spaltennamen mit Unterstrich, die Spaltenliste
  in einfachen Anführungszeichen und mit Komma-Leerzeichen getrennt, die
  Vaterliste ohne Leerzeichen.
- Gedeckt ist ein Schlüssel nur, wenn ein Index mit genau diesen Spalten beginnt:
  ein Index auf (x) deckt den Schlüssel (x,y) nicht, das tut auch die Referenz
  nicht. Auf der Fixture-Datei antwortet die Referenz leer, akmesh auch.

.intck STEPS_PER_UNLOCK:
- Ablauf wie die Referenz: PRAGMA integrity_check Zeile für Zeile, Fehlerzeilen
  auf stdout, am Ende `N steps, M errors`; ohne Argument, mit 0 oder einem Wort
  `Usage: .intck STEPS_PER_UNLOCK` auf stderr, rc 1.
- Die Zahl der Schritte ist nicht vergleichbar: die Referenz zählt die Arbeit
  ihres eigenen Durchlaufs (33 Schritte auf der Fixture, 18 auf einer kleineren
  Datei, unabhängig von STEPS_PER_UNLOCK), akmesh zählt Zeilen des Checks
  (2 auf jeder gesunden Datei). Die Bedeutung der Zeile - Fehlerzahl null -
  stimmt; die Zahl davor ist die jeweils eigene Zählung. Deshalb kein
  Golden-Fall für .intck, dafür TestIntckReportsZeroErrors und TestIntckUsage.

Golden-Batterie mit diesem Stand: 68 Fälle, 0 Fehler auf Linux und Windows.

### sqlite3: .explain gegen die Referenz (acmesh-ke6e, 07.12.2026)

Referenz /usr/bin/sqlite3 3.50.2, Engine 3.54.1. Messbefehl jeweils
`printf ".explain ...\n" | sqlite3 :memory:` und dasselbe gegen den akmesh-Bau.

Form der Ausgabe:
- Feste Spaltenbreiten 4, 13, 4, 4, 4, 13, 2, 13, nachgemessen an der
  Trennlinie `----  -------------  ----  ----  ----  -------------  --  -------------`
  und an `EXPLAIN SELECT 1;` (addr, opcode, p1, p2, p3, p4, p5, comment).
- Spaltennamen im Kopf werden auf ihre Breite gekuerzt (`longcolumnname` ->
  `long`), Werte nie; ein laengerer Wert behaelt mindestens ein Leerzeichen vor
  der naechsten Spalte (`1234567 2`). Die Kopfzeile fuellt alle Spalten auf,
  Datenzeilen lassen die letzte Spalte ohne Fuellzeichen.
- Mehr als acht Spalten: die neunte und jede weitere fehlt in Kopf und Zeilen
  (`SELECT 1 AS c1, ..., 9 AS c9` zeigt c1 bis c8, dann nichts).
- `.width` wird im Explain-Modus ignoriert (`.width 10 20` aendert nichts).

Zustand:
- Die Shell startet mit `explain: auto` (nacktes `.show`). Deshalb druckt ein
  blosses `EXPLAIN SELECT 1;` schon die Bytecode-Tabelle, und
  `EXPLAIN QUERY PLAN SELECT 1;` den Baum `QUERY PLAN` / `` `--SCAN CONSTANT ROW``.
- `.explain` ohne Argument heisst `on`; `on`, `yes`, `1` schalten den Modus auf
  explain, `off`, `no`, `0` gehen nur dann auf list zurueck, wenn der Modus
  explain war (ein csv-Modus bleibt csv).
- `auto` gilt nur klein geschrieben; ein anderes Wort erzeugt
  `ERROR: Not a boolean value: "X". Assuming "no".`, schaltet explain ab, laesst
  den Modus stehen, rc 0.
- Im Modus explain wird auch `EXPLAIN QUERY PLAN` als Vier-Spalten-Tabelle
  gedruckt; nur in auto erscheint dort der Baum.
- `.show` meldet `explain: on` nur, solange der Modus explain ist, sonst `auto`
  oder `off`. Die eqp-Zeile meldet jetzt den echten Zustand (vorher fest "off").

Belege: Golden-Faelle 090 bis 096 (feste Breiten auf der Fixture, .show-Zeile,
Bytecode von `EXPLAIN SELECT 1`, Baum von `EXPLAIN QUERY PLAN SELECT 1`, der
Fehlertext, neun Spalten, ueberlange Werte); Go-Tests TestExplainOnDrawsFixed-
Widths, TestExplainAutoIsTheDefault, TestExplainAutoDrawsQueryPlanAsTree,
TestExplainOffReturnsToList, TestExplainBadValueSwitchesOff,
TestExplainCutsEveryColumnAfterTheEighth, TestExplainShowLine,
TestExplainShowIsOffAfterAnotherMode, TestShowReportsEqp, TestSqlKeywords.

Nicht verglichen, sondern als eigene Abweichung notiert: nach `.explain on` und
`.mode column` listet die Referenz in `.show` `headers: on`, den Modus als
`column --wrap 60 --wordwrap off --noquote` und `width: 0 `; akmesh meldet
`headers: off`, `column` und eine leere width-Zeile. Das betrifft `.show` und
`.mode`, nicht `.explain`, und ist aelter als dieser Befehl (eigenes Ticket).
Der Bytecode von `EXPLAIN SELECT 1` ist zwischen 3.54.1 und 3.50.2 gleich; bei
zusammengesetzten Plaenen (UNION) weichen die Engine-Texte ab, wie bei .eqp.

### sqlite3: .auth gegen die Referenz (acmesh-qvbf, 07.12.2026)

Referenz /usr/bin/sqlite3 3.50.2, Engine 3.54.1. Verglichen mit
`printf ".auth ON\n..." | sqlite3 :memory:` gegen denselben Lauf mit akmesh;
19 Faelle (DDL, Index, View, Trigger, Funktionen, Transaktion, ATTACH/DETACH,
PRAGMA, Quoting, .output, Fehler-SQL, -cmd, .open, doppeltes .auth, .show)
waren byte-gleich in stdout, stderr und Exit-Code.

Form:
- Je Entscheidung eine Zeile auf stdout, im aktuellen Ausgabeziel (.output
  schickt sie in die Datei): `authorizer: ACTION arg1 arg2 database trigger`.
- Fehlende Argumente stehen als `NULL`; Texte sind C-gequotet, also mit
  Backslash-Escapes (`"we\"ird\"x"` fuer den Tabellennamen `we"ird"x`).
- Aktionsnamen sind die SQLite-Konstanten ohne Praefix, 1 bis 33:
  CREATE_INDEX ... DROP_VIEW, INSERT, PRAGMA, READ, SELECT, TRANSACTION,
  UPDATE, ATTACH, DETACH, ALTER_TABLE, REINDEX, ANALYZE, CREATE_VTABLE,
  DROP_VTABLE, FUNCTION, SAVEPOINT, RECURSIVE.
- Die Argumente sind je Aktion die der C-API: READ Tabellenname, Spalte,
  Datenbank, Trigger; SAVEPOINT "BEGIN"/"RELEASE"/"ROLLBACK", Name.
- Der Authorizer der Referenz lehnt nie ab: jede Entscheidung ist SQLITE_OK,
  .auth beobachtet nur. Deshalb gibt es keine Syntax, die etwas verbietet.
- `.auth` ohne Argument oder mit zweitem Argument: `Usage: .auth ON|OFF` auf
  stderr, rc 1. Ein Wort, das kein Boolean ist, ergibt die Referenz-Zeile
  `ERROR: Not a boolean value: "X". Assuming "no".`, schaltet ab, rc 0.
- `.open` oeffnet eine neue Verbindung ohne Authorizer (gemessen): nach .open
  kommen bis zum naechsten .auth keine Zeilen. akmesh setzt den Zustand beim
  Wechsel entsprechend zurueck.
- `.show` hat keine auth-Zeile (gemessen: keine Treffer).

Callback-Weg (loest zugleich die Frage aus acmesh-gef2):
- Xsqlite3_set_authorizer nimmt eine C-Funktion; moderne Treiber registrieren
  keine. modernc's eigener Treiber zeigt das Muster: cFuncPointer() macht aus
  einem Go-Funktionswert einen uintptr (Funktionswert ist ein Zeiger auf den
  Code, der in einem Nur-Lese-Abschnitt liegt), der Zustand reist als pArg in
  Gestalt des DB-Handles mit, die Zuordnung Handle -> Printer steht in einer
  Map hinter einem Mutex. Closures duerfen nicht uebergeben werden.
- Ohne Registrierung antwortet der Trampolin mit SQLITE_DENY (fail closed).
- Bei Verbindungsende wird der Eintrag geloescht (engine.close ruft
  authForget), damit eine wiederverwendete Adresse nicht auf einen alten
  Printer zeigt.

Belege: Golden-Faelle 097 bis 102 (SELECT, DDL mit Index und View, off, Usage,
Fehlerwert, Quoting im Namen); Go-Tests TestAuthPrintsDecisionsOnStdout,
TestAuthUsage, TestAuthBadValue, TestAuthStopsAfterOpen, TestAuthLineFormat,
TestAuthTrampolineFailsClosed, TestAuthActionNames.

### sqlite3: .trace gegen die Referenz (acmesh-gef2, 07.12.2026)

Referenz /usr/bin/sqlite3 3.50.2, Engine 3.54.1. Verglichen mit
`printf ".trace ...\n..." | sqlite3 :memory:` gegen denselben Lauf mit akmesh;
17 Faelle (Ziele stdout/stderr/Datei, alle Schalter einzeln und kombiniert,
.trace ohne Argument, off, unbekannte Option, unerreichbare Datei, Trigger,
mehrzeiliges SQL, .output, .open, -cmd, zwei Ziele nacheinander) waren
byte-gleich in stdout, stderr, rc und Dateiinhalt. Nur die Nanosekundenzahl
von --profile schwankt (Beispiel: 0 ns gegen 1000000 ns), deshalb kein
Golden-Fall dafuer, sondern TestTraceProfileFormat auf die Form.

Ziele und Zustand:
- `.trace stdout|stderr|DATEI`; eine Datei wird bei jedem Aufruf neu angelegt
  (os.Create, kein Anhaengen). Das Ziel bleibt bis zum naechsten Ziel.
- Die Schalter werden bei jedem Aufruf neu gelesen: --stmt (Vorgabe), --profile,
  --row, --close; --expanded setzt Parameterwerte ein, --plain nimmt das
  zurueck. Ohne Maskenschalter gilt nach jedem Aufruf wieder --stmt, ein
  frueheres --profile ist dann weg; `.trace` ohne Argument macht dasselbe.
- `off` schaltet ab und schliesst die Datei. Eine unerreichbare Datei meldet
  `Error: cannot open "x"` auf stderr, laesst den Trace wie er war, rc 0.
- Eine unbekannte Option meldet `Unknown option "--x" on ".trace"`, rc 1.

Form:
- Je Ereignis eine Zeile mit dem Statement-Text; ein fehlendes Semikolon wird
  ergaenzt (gemessen mit SQL auf der Kommandozeile ohne Semikolon). Text mit
  Semikolon bleibt einmalig; Triggerkoerper erscheinen als `-- TRIGGER tr;` und
  `-- INSERT INTO log VALUES(new.a);`.
- --profile haengt ` -- N ns` an dieselbe Zeile und kommt nach der Ausfuehrung
  (also nach den Zeilen der Abfrage).
- --row druckt den Text je Ergebniszeile, vor der Zeile selbst; Statements
  ohne Zeilen erzeugen nichts.
- Statement-Ereignisse ohne Text werden uebersprungen: SQLite fuehrt beim
  Ausfuehren eines DDL interne Statements ohne SQL-Text aus, und die Referenz
  druckt dafuer nichts. akmesh filtert dieselben Ereignisse (leerer Text).
- --close druckt `-- closing database connection`; das passiert auch beim
  Wechsel per .open und am Prozessende nach den Ergebniszeilen (gemessen).
- Die Trace-Zeilen gehen an das gewaehlte Ziel, nicht an das .output-Ziel:
  `.output f` lenkt nur die Ergebnisse um.

Bewusste Abweichung: `.parameter` haelt die Werte in einer Go-Map, die
Referenz in einer Tabelle temp.sqlite_parameters. Mit Trace sieht man bei der
Referenz deren CREATE/REPLACE/SELECT, bei akmesh nicht; die eingesetzten Werte
bei --expanded sind dieselben. Deshalb traegt der Golden-Fall 104 keine
.parameter-Zeilen.

Callback-Weg: derselbe wie bei .auth (hooks.go): Trampolin als
Paketfunktion, funcPointer, DB-Handle als pArg, Zuordnung im gemeinsamen
Register. Die Nanosekunden von --profile werden mit libc.Xmemcpy in ein int64
kopiert, weil go vet den direkten Deref eines uintptr ablehnt (CI ruft
`go vet ./...`). Das --close-Ereignis kommt waehrend sqlite3_close_v2, deshalb
loescht engine.close die Registrierung erst danach.

Belege: Golden-Faelle 103 bis 110; Go-Tests TestTraceDefaultPrintsStatements,
TestTraceAddsMissingSemicolon, TestTraceExpandedReplacesNullParameters,
TestTraceRowPerRow, TestTraceProfileFormat, TestTraceOff,
TestTraceUnknownOption, TestTraceMissingFile, TestTraceNoArgumentResetsMask,
TestTraceFileTarget, TestTraceStopsAfterOpen.

### sqlite3: .show und die Moduszeile gegen die Referenz (acmesh-j9yz, 07.12.2026)

Referenz /usr/bin/sqlite3 3.50.2. Verglichen wurde `.show` nach jedem der
dreizehn Modi, nach jedem gleichnamigen Kommandozeilenschalter, nach .width
(positiv, negativ, mehrere), nach .separator mit Steuerzeichen, und die
Ausgabedaten nach Moduswechseln. Felder echo, eqp, explain, headers, mode,
nullvalue, output, colseparator, rowseparator, stats, width, filename in
dieser Reihenfolge, je Feld ein Leerzeichen nach dem Doppelpunkt.

Gemessene Regeln:
- Die Moduszeile nennt bei column, table, box und markdown die Umbruch-
  einstellungen: `column --wrap 60 --wordwrap off --noquote`. Das Kommando
  .mode setzt wrap 60; die Schalter -column, -table, -box, -markdown lassen
  wrap 0 stehen (`.show` zeigt `--wrap 0`). Unser .mode nimmt --wrap und
  --wordwrap nicht an; die Zeile zeigt deshalb immer die Vorgaben 60/off.
- .mode column schaltet headers ein, und das bleibt ueber spaetere Modi
  erhalten. Der Schalter -column tut das nicht (headers off).
- tabs ist im C-Shell der Listenmodus mit Tabulator: `.show` meldet
  `mode: list` und `colseparator: "\t"`. Der Schalter -tabs ebenso.
- .mode ascii setzt colseparator "\037" und rowseparator "\036" (die
  ASCII-Formatierung selbst haengt nicht daran).
- Die Trenner folgen nur bei list, csv, tabs, quote und ascii dem Modus; die
  uebrigen Modi lassen sie stehen (gemessen: .mode tabs, dann .mode column
  behaelt den Tabulator; .mode csv, dann .mode insert behaelt "," und CRLF).
  Die Datenausgabe folgt dem (geprueft mit .mode csv/.mode insert und
  .mode tabs/.mode column).
- Die width-Zeile schreibt nach jeder Breite ein Leerzeichen, auch nach der
  letzten: `width: 5 7 `. Ohne Breiten bleibt es bei `width: `.
- Werte in Anfuehrungszeichen werden wie in output_quoted_string geschrieben:
  \t \n \r \f als Buchstabe, \\ und \" maskiert, alle anderen Steuerzeichen
  dreistellig oktal ("\001", "\013", "\033", "\177").

Belege: sechs neue Golden-Faelle 111 bis 116; Go-Tests
TestShowModeLineForTableModes, TestShowModeLineTabs, TestShowColumnSetsHeaders,
TestShowAsciiSeparators, TestShowWidthLineHasTrailingSpace,
TestQuoteCStringControlCharacters. 28 Vergleichsfaelle (Modi, Schalter,
Breiten, Trenner, Datenausgaben) byte-gleich.

Offen bleibt, bewusst nicht in diesem Ticket: .mode column --wrap N und
--wordwrap werden abgelehnt (die Zeile zeigt dann die Vorgaben), und der
Fehlertext von .mode nennt die von akmesh unterstuetzten Modi statt der
Referenzliste (qbox, tcl fehlen; gewollt, damit ein abgelehnter Aufruf die
unterstuetzten Formen nennt).

Nachtrag zur filename-Zeile: Sie gibt den Namen so wieder, wie er uebergeben
wurde (relativ bleibt relativ, absolut bleibt absolut), nicht den Basenamen -
gemessen mit `sqlite3 /tmp/j9/db.sqlite ".show"` gegen `sqlite3 db.sqlite
".show"`. make-golden.sh uebergibt die Datenbank deshalb jetzt wie die
Golden-Batterie als absoluten Pfad ($work/db.sqlite), damit beide Seiten
denselben Namen sehen; die Faelle 025, 026, 091 und 111 bis 116 tragen
<work>/db.sqlite.

### sqlite3: .eqp-Beschriftungen bei Verbundabfragen (acmesh-yu5o, 07.12.2026)

Gemessen 07.12.2026 mit `EXPLAIN QUERY PLAN` gegen /usr/bin/sqlite3 3.50.2 und
akmesh (Engine 3.54.1), je Abfrage derselbe Text ohne .eqp-Baum:

    UNION                UNION ALL            INTERSECT            EXCEPT
ref  COMPOUND QUERY       COMPOUND QUERY       COMPOUND QUERY       COMPOUND QUERY
     LEFT-MOST SUBQUERY   LEFT-MOST SUBQUERY   LEFT-MOST SUBQUERY   LEFT-MOST SUBQUERY
     UNION USING TEMP     UNION ALL            INTERSECT USING      EXCEPT USING TEMP
     B-TREE                                    TEMP B-TREE          B-TREE
ak   MERGE (UNION)        COMPOUND QUERY       MERGE (INTERSECT)    MERGE (EXCEPT)
     LEFT                 LEFT-MOST SUBQUERY   LEFT                 LEFT
     RIGHT                UNION ALL            RIGHT                RIGHT

UNION ALL stimmt woertlich; bei den drei Operatoren, die eine Temp-B-Tree
brauchen, beschriftet die neuere Engine den Knoten als MERGE (<Op>) und die
beiden Kinder als LEFT und RIGHT, die aeltere als COMPOUND QUERY mit
LEFT-MOST SUBQUERY und "<Op> USING TEMP B-TREE". Der Text kommt aus der
Engine, nicht aus der Shell; akmesh zeigt ihn unveraendert (dieselbe Linie wie
bei den .limit-Konstanten: Abweichung benennen statt Zahl oder Text erfinden).
Golden-Fall 072 traegt deshalb den akmesh-Text und ist als Eigenbeleg
kommentiert, nicht als Referenzbeleg.

### sqlite3: .dbtotxt gegen eine Referenz mit DBPAGE_VTAB (acmesh-zsqq, 07.12.2026)

Die Verteiler-Referenz 3.50.2 hat sqlite_dbpage nicht. Fuer die Messung wurde
die Amalgamation 3.50.2 von sqlite.org gebaut (2025-06-28, dieselbe ID wie
/usr/bin/sqlite3):

    curl -sO https://sqlite.org/2025/sqlite-amalgamation-3500200.zip
    unzip sqlite-amalgamation-3500200.zip
    cd sqlite-amalgamation-3500200
    gcc -O1 -DSQLITE_ENABLE_DBPAGE_VTAB -DSQLITE_ENABLE_DBSTAT_VTAB \
        -DSQLITE_ENABLE_BYTECODE_VTAB -o sqlite3ref shell.c sqlite3.c \
        -lm -lpthread -ldl

Das Format steht in shell.c (shell_dbtotxt_command) und wurde nachgebaut:
Kopfzeile "| size N pagesize P filename NAME"; je Seite "| page N offset O"
erst vor der ersten nicht-leeren Zeile; je 16 Bytes "|  <offset>:" mit 16
Hexpaaren, drei Leerzeichen und den 16 sichtbaren Zeichen (Space bis Tilde
ausser { } " und \, sonst Punkt); am Ende "| end NAME". Leere 16-Byte-Zeilen
entfallen. Der Name kommt aus PRAGMA databases (Spalte 3, Basename); diese
Engine antwortet darauf ohne Zeilen, deshalb steht dort wie bei der Referenz
"unk.db". page_size und page_count kommen aus den Pragmas; page_count unter 1
endet still mit rc 1.

Verglichen (byte-gleich in stdout, stderr und rc): einfache Tabelle, zwei
Seiten, 500 Zeilen mit Blobs, page_size 1024, page_size 512 mit { } " \ ~ im
Text, 9-KB-Blob, WAL-Datenbank, leere Datei (rc 1, keine Meldung).

Gemessene Abweichung: eine verbundene :memory:-Datenbank dumpt akmesh
vollstaendig, die Referenz bricht mit "ERROR: out of memory" ab, weil ihre
sqlite_dbpage auf der Speicher-Datenbank nicht arbeitet. akmesh behaelt das
nuetzlichere Verhalten; fuer eine leere :memory:-Datenbank gibt auch akmesh rc 1
zurueck (ohne Meldung).

Belege: Golden-Faelle 117 bis 120, aufgenommen mit SQLITE_DBPAGE=<Referenzbau>
(SQLITE_DBPAGE ungesetzt laesst make-golden.sh sie unangetastet). Die Faelle
legen ihre Datenbank selbst an (fresh.db, fresh2.db, fresh3.db, zero.db), damit
der Dump nicht vom Golden-Fixture abhaengt; die SQLITE_VERSION_NUMBER, die jeder
Schreibvorgang in Seite 1 bei Offset 96 stempelt, falten make-golden.sh und die
Batterie auf beiden Seiten zu "<engine-version>", wie schon die Versionszeile.
Go-Tests
TestDbToTextBasicShape, TestDbToTextVisibleCharacters, TestDbToTextEmptyFile,
TestDbToTextEmptyMemory, TestDbToTextMemoryWithTable.

### mount: fehlender Zielpunkt und mountwin (acmesh-y3ej, 07.12.2026)

Gemessen auf diesem Rechner (WSL, akmesh als root):

- `./akmesh mount -t tmpfs none /tmp/mnttest/a/b` legte beide Ordner an und
  mountete; rc 0, `ls -ld` zeigt drwxrwxrwt auf dem neuen Punkt. Der Anlass
  steht im Ticket: ohne das Anlegen kam "mount: 9p: no such file or directory",
  eine Meldung ueber das Dateisystem, die den fehlenden Ordner meinte.
- `./akmesh mountwin` (ohne Argument) meldete `D: at /mnt/d` und
  `X: at /mnt/x`, rc 0; /proc/self/mounts fuehrt beide als 9p drvfs und
  `ls /mnt/d` zeigt den Inhalt des Sticks (boot_out.txt, code.py - CircuitPython).
  Ein zweiter Lauf meldet "mountwin: nothing new; a drive that is not connected
  stays out", rc 0.
- `./akmesh mountwin d` bei bereits gemountetem D: meldet dasselbe und rc 0;
  ein ausdruecklich genanntes Laufwerk, das nicht hochkommt, ergibt rc 1
  (Go-Test TestRunNamedDriveFails).

mountwin liest /proc/self/mounts und laesst bereits gemountete Punkte aus, statt
ein EBUSY zu provozieren. Es ist Linux-only wie mount (OURS_ALL nur fuer
GOOS=linux), Gruppe System, Faehigkeit privileged.

### sshd gegen OpenSSH 10.0p2 (acmesh-ws19, 07.12.2026)

Gemessen auf diesem Rechner mit /usr/bin/ssh (OpenSSH_10.0p2) und akmesh ssh
gegen `akmesh sshd -p 2299 -h <tmp>/hostkey -d`:

- `ssh ... 'printf hi; exit 7'` -> "hi", Status 7; `akmesh ssh ... 'printf ak;
  exit 3'` -> "ak", Status 3. Ein Rohr `echo x | ssh ... 'cat'` kommt an.
- `ssh -tt ... 'stty size; tty'` gibt /dev/pts/8; ein PTY mit ausdruecklicher
  Groesse 24x80 liefert "24 80" (Go-Test TestPTYAndWindowSize).
- Fremder Schluessel: "Permission denied (publickey)", Status 255; im -d-Log
  steht "refused ssh-ed25519 key SHA256:... for root" mit Fingerprint.
- sftp: "subsystem request failed on channel 0", scp ohne -O endet mit 255;
  `scp -O` legt die Datei an (altes scp-Protokoll, der Server laeuft
  "scp -t <ziel>").
- -h ist die Hostkey-Datei wie bei OpenSSH, --help die Hilfe; das war zuerst
  falsch herum und der Server startete nicht (der Fehler kam als usage-Zeile).
- Ohne -d schweigt der Server; mit -d nennt er Adresse, Anmeldung, Kommando,
  abgelehntes Subsystem.

Bewusste Abweichungen: kein SFTP (Entscheidung Martin 07.12.2026), kein
Sonderfall fuer root, Passwort-Auth standardmaessig aus, und der Windows-Build
enthaelt sshd nicht (kein PTY ohne ConPTY).

Beleg: scripts/test-ssh.sh um 12 Pruefungen erweitert (46 gesamt, 0 Fehler);
Go-Tests TestExecKeepsExitStatus, TestStderrSeparate, TestUnknownKeyRefused,
TestPTYAndWindowSize, TestSubsystemRefused, TestHostKeyGeneratedOnce,
TestOptionErrors.

### README-Befehlstabelle nachgezaehlt (07.12.2026)

Anlass: mountwin und sshd kamen dazu, die Tabelle nannte 152 Befehle. Gezaehlt
aus der Liste des Binaries selbst (`./akmesh --nonexistent` gibt die Gruppen
aus; Zaehlung je Gruppe per Skript): Documents 14, Files and text 66,
System 47, Services 7, Network 11, Shell 2, Other 1, Containers 1 - zusammen
149 im Linux-Vollbau. Die Tabelle nennt jetzt diese Zahlen, mountwin und sshd
stehen bei System (Linux-only, wie mount).

### README-Groessen und Images neu gemessen (07.12.2026)

Nach dem Binary-Aufruf ohne Argumente und den neuen Befehlen wurde die README
gegen den frischen Build gestellt. Alle Zahlen mit `stat -c %s`, die Images mit
`podman images` nach `./scripts/make-image.sh` (bzw. `--split`):

    akmesh           28.029.052 Bytes  26,7 MiB (Linux, statisch, gestrippt)
    akmesh.exe       24.930.816 Bytes  23,8 MiB
    akmesh-docs       6.078.588 Bytes   5,8 MiB / 5,9 MiB (.exe)
    akmesh-write      9.584.764 Bytes   9,1 MiB / 9,4 MiB
    akmesh-net       10.510.460 Bytes  10,0 MiB / 10,3 MiB
    akmesh-shell      9.351.292 Bytes   8,9 MiB / 9,2 MiB
    akmesh:latest                      28,4 MB
    akmesh-split:latest                63,9 MB

Der Bau warnt selbst: "size: akmesh is 28029052 bytes, over the warning line of
25000000". Das steht jetzt in der README beim Aufruf ohne Argument, damit die
Zahl nicht als Nebensache gelesen wird.

Der leere Aufruf wurde dafuer geaendert: `akmesh` ohne Angabe listet die Tabelle
auf stdout und endet mit 0; ein falscher Name nennt den Fehler und die Liste auf
stderr und endet mit 1. Vorher endete beides mit 1 und der Fehler stand auch beim
leeren Aufruf da. Der Patch dazu ist
docs/design/patches/gobusybox-grouped-list.patch (zwei Hunks, mit `patch -N`
angewandt, damit ein zweiter Bau in derselben Baumstruktur nicht scheitert).
Neue Batterie-Pruefungen: bare-call-status, bare-call-quiet, bare-call-lists,
bare-call-many, unknown-call-status, unknown-call-names-it, unknown-call-lists,
symlink-form.

### Schwestern und Dokumentensuche, belegt (07.12.2026)

Anlass: die README soll sagen, fuer wen akmesh gedacht ist und was die
Schwestern beitragen. Dafuer wurde gemessen, nicht zitiert:

Dokumentensuche mit rg in einem Archiv:

    mkdir /tmp/ds; printf '# Vertrag\n\nDer Vertrag endet am 31.12.\n' > in.md
    akmesh md2docx -o vertrag.docx in.md
    (zip mit vertrag.docx und note.txt: akte.zip, per python zipfile gebaut,
     weil es auf diesem Rechner kein zip-Kommando gibt)
    akmesh rg -z 'endet am 31.12' akte.zip        -> rc 1, kein Treffer
    akmesh rg -z --pre any2md 'endet am 31.12' akte.zip
      -> akte.zip{vertrag.docx}:Der Vertrag endet am 31.12., rc 0
    akmesh rg --pre any2md 'endet am 31.12' v.pdf  -> Der Vertrag endet am 31.12.

Die Hilfe von rg nennt fuer -z genau: zip, jar, tar, tar.gz, tar.bz2, gz, bz2.

any2md erkennt das Format an den Bytes (help: "The format is read from the
bytes, so the file name does not matter"), die fuenf *2md-Namen pinnen es.

narwal ist auch im Windows-Binary vorhanden: `akmesh.exe narwal run` antwortet
"no narwal distribution in WSL; registered: Ubuntu-24.04, alpine, golang,
akmesh". Die README nannte narwal vorher "Linux only"; das war falsch und ist
jetzt "auf Linux direkt, unter Windows ueber WSL".

kuhl und kpm stehen in internal/cmdlist in der Gruppe Scripts, die der
Vollbau ausschliesst ("profile full: excluding groups scripts"); `akmesh kuhl`
gibt es im Binary deshalb nicht. kuhl laeuft als eigenes Binary und ist laut
seinem README ein Prototyp ohne ESM, native Addons und npm-CLI (dafuer kpm).

### Versionsnummer im Binary (acmesh-8lx1, 07.12.2026)

Konvention in docs/design/release.md: Tags vMAJOR.MINOR.PATCH, MINOR bei
Aenderung der Befehlsliste oder eines dokumentierten Verhaltens, PATCH fuer
Fixes und Doku; 0.2 ist die erste Nummer, die ein Download tragen darf (es gab
kein 0.1-Release, weil narwal damals noch im akmesh-Repository lag).

Gemessen mit AKMESH_VERSION=v0.2.0 (Linux) bzw. ohne (Windows):

    $ AKMESH_VERSION=v0.2.0 ./scripts/build-bb.sh linux
    $ ./akmesh --version          -> akmesh v0.2.0, rc 0
    $ ./akmesh -V                 -> akmesh v0.2.0
    $ ./akmesh-docs --version     -> akmesh-docs v0.2.0
    $ ./akmesh-net -V             -> akmesh-net v0.2.0
    $ ./akmesh-write --version    -> akmesh-write v0.2.0
    $ ./akmesh-shell --version    -> akmesh-shell v0.2.0
    $ ./scripts/build-bb.sh windows
    $ ./akmesh.exe --version      -> akmesh dev

Der Symlink-Fall: ln -s /root/akmesh/akmesh /tmp/lsx; /tmp/lsx --version ->
akmesh v0.2.0, /tmp/lsx ls README.md -> README.md. Ein Name, der ein Befehl ist,
behaelt seine eigenen Flags: ./akmesh ls --version sucht weiter nach einer Datei
namens --version, wie ls es soll.

Technik: der volle Bau bekommt -X main.buildName/-X main.buildVersion (der
generierte Verteiler ist package main und kann internal/version nicht
importieren); die Split-Binaries laufen ueber internal/multicall und bekommen
-X internal/version.Version. package-release.sh gibt AKMESH_VERSION an
build-bb.sh weiter. Neue Batterie-Pruefungen: version-flag-status,
version-flag-shape, version-short-agrees, version-leaves-command-alone (599
Pruefungen Linux, vorher 595).

### Release-Workflow: fremde Binaries ausfuehren (acmesh-eqs0, 07.12.2026)

Erster echter Lauf von release.yaml (Tag v0.2.0) zeigte zwei Fehler, die vorher
nie auffielen, weil es noch kein Release gab:

    net on linux-arm64: 18 checks, 17 failures  (18 von 18 Befehlen "fehlen")
    core on windows-amd64: 61 checks, 60 failures

Ursache: test-tiers.sh startete das zu pruefende Binary direkt; ein arm64-ELF und
ein PE32+ laufen auf dem x86_64-Linux-Runner nicht, jede Probe war leer und wurde
als "Befehl fehlt" gelesen.

Behoben in scripts/test-tiers.sh: eine Probe (__tiers_probe__) entscheidet, ob
das Binary hier startet; wenn nicht, laeuft ein .exe ueber wine (WINEDEBUG=-all,
CR aus der Antwort geschnitten), ein fremdes ELF ueber qemu. Laesst sich beides
nicht starten, bricht die Pruefung mit einer klaren Zeile ab statt 60 Fehlschläge
zu melden. Im Workflow: docker/setup-qemu-action@v3 fuer linux-arm64,
apt-get install wine fuer windows-amd64.

Lokal nach dem Fix: ./scripts/test-tiers.sh --profile core ./akmesh-profile-core.exe
-> 61/0; --profile full ./akmesh -> 12/0; --profile core ./akmesh-profile-core
-> 61/0.

Zweiter Befund: ein verschobener Tag startet den Workflow nicht erneut
(force-push von v0.2.0 auf den neuen Commit 2c02a32 erzeugte keinen Lauf).
Deshalb hat release.yaml jetzt workflow_dispatch mit Eingabe version; der Lauf
um 20:23 wurde per gh workflow run release -f version=v0.2.0 gestartet.

### netstat ist Linux-only (acmesh-eqs0, 07.12.2026)

Der Windows-Lauf des Tier-Checks meldete "netstat is missing" im net-Schnitt.
Beleg auf beiden Zielen:

    $ ./scripts/build-bb.sh windows net; ./akmesh-profile-net.exe | grep netstat
    (keine Zeile)
    $ ./scripts/build-bb.sh linux net;   ./akmesh-profile-net | grep netstat
     - netstat

Grund steht in scripts/cmds.txt: "netstat reads the kernel tables in /proc,
which Windows does not have" (linux: netstat). test-tiers.sh erwartet netstat
deshalb nur bei einem ELF und verlangt bei einem .exe das Gegenteil; README nennt
jetzt fuenf Linux-only-Befehle statt vier.

### Zehn Linux-only-Befehle, gemessen (acmesh-eqs0, 07.12.2026)

    $ ./akmesh    > /tmp/lin.txt      # Linux-Vollbau, Liste der Befehle
    $ ./akmesh.exe > /tmp/win.txt     # Windows-Vollbau, Liste der Befehle
    $ comm -23 <(grep "^ - " /tmp/lin.txt | sed 's/ - //' | sort) \
               <(grep "^ - " /tmp/win.txt | sed 's/ - //' | sort)
    dhclient ip losetup mknod mount mountwin netstat sshd strace umount

Kein Befehl, den Windows zusaetzlich haette (die Gegenrichtung von comm ist
leer). Die README nannte vorher vier, dann fuenf Linux-only-Befehle; richtig sind
zehn. Grund je Gruppe: drvfs (mount/umount/mountwin), Blockgeraete (losetup/
mknod), netlink (ip/dhclient), /proc (netstat), ptys und /etc/passwd (sshd),
ptrace (strace).

test-tiers.sh prueft das jetzt plattformgerecht: netstat, mount, umount und ip
sind im .exe als abwesend erwartet, im ELF als vorhanden. Lokal: net 18/0 und
remote 21/0 auf beiden Zielen.

### Erster Release v0.2.0 veroeffentlicht (acmesh-eqs0, 07.12.2026)

Lauf 47912484546 (workflow_dispatch, version=v0.2.0) endete mit success; publish
legte https://github.com/gurucoyote/akmesh/releases/tag/v0.2.0 an.

    $ gh release view v0.2.0 --json assets -q '.assets[].name' | wc -l
    16        # 5 Profile x 3 Ziele = 15 Archive, dazu SHA256SUMS

Am heruntergeladenen Paket geprueft, nicht am Arbeitsbaum:

    $ gh release download v0.2.0 --pattern 'akmesh-v0.2.0-linux-amd64.tar.gz'
    $ sha256sum -c SHA256SUMS        -> OK
    $ tar xzf akmesh-v0.2.0-linux-amd64.tar.gz; ./akmesh-v0.2.0-linux-amd64/akmesh --version
    akmesh v0.2.0
    $ ./akmesh-v0.2.0-linux-amd64/akmesh | wc -l
    165       # Befehlsliste, wie im Arbeitsbaum
    Paketinhalt: LICENSE, README.md, Dockerfile, akmesh

    $ gh release download v0.2.0 --pattern 'akmesh-v0.2.0-windows-amd64-core.zip'
    $ ./akmesh-v0.2.0-windows-amd64-core/akmesh.exe --version
    akmesh v0.2.0
    $ ./akmesh-v0.2.0-windows-amd64-core/akmesh.exe | grep -c '^ - '
    92        # core-Schnitt unter Windows

Im Workflow geprueft: gofmt/vet/tests; Tier-Check je Paket (linux nativ, arm64
ueber qemu, Windows auf windows-latest). Ein Job, der nicht starten kann, ist ein
Fehlschlag, kein Skip.

### akmesh als .apk, von Hand gebaut (07.12.2026)

Erster vollstaendiger Durchlauf mit dem veroeffentlichten v0.2.0-Binary, Werkzeug
ist unser eigenes apkbuild:

    $ ./akmesh apkbuild keygen -o akmesh.rsa            -> akmesh.rsa und .pub (2048)
    $ ./akmesh apkbuild build --manifest m --source src -o repo/x86_64
      repo/x86_64/akmesh-0.2.0-r0.apk (11984739 bytes, 28045436 installed)
    $ ./akmesh apkbuild index -o repo/x86_64/APKINDEX.tar.gz repo/x86_64/*.apk --key akmesh.rsa
      repo/x86_64/APKINDEX.tar.gz (941 bytes, 1 packages)
    $ tar tzf APKINDEX.tar.gz   -> .SIGN.RSA.akmesh.rsa.pub, APKINDEX, DESCRIPTION
    $ apk -p root3 -X repo add akmesh   (root3 enthaelt nur etc/apk/keys/akmesh.rsa.pub)
      (1/1) Installing akmesh (0.2.0-r0)
    $ root3/usr/bin/akmesh --version    -> akmesh v0.2.0

Falle, die der Lauf gezeigt hat: der erste Index war ohne --key gebaut, also
unsigniert. `apk update` hat den als UNTRUSTED in den Cache gelegt, und danach
scheiterte auch `add` mit "UNTRUSTED signature", obwohl der Index inzwischen
signiert war. In einer frischen Wurzel (root3) installierte derselbe Repoordner
sofort. Beim ersten Veroeffentlichen muss der Index also signiert sein, sonst
haengen Clients an ihrem Cache.

Der Client prueft den datahash des Pakets: eine .apk mit einem geaenderten Byte
wird abgelehnt (Batterie, apkbuild-tamper-exit).

### apk-Repo gurucoyote/akmesh-apk angelegt (07.12.2026)

    $ gh repo create gurucoyote/akmesh-apk --public   -> public, default main
    $ git push origin main gh-pages                    -> main 060cc35, gh-pages 4fa3ad8
    $ gh api repos/gurucoyote/akmesh-apk/pages --jq .status
    built
    $ curl -s -o /dev/null -w '%{http_code}' https://gurucoyote.github.io/akmesh-apk/
    200
    $ curl -s -o /dev/null -w '%{http_code}' https://gurucoyote.github.io/akmesh-apk/keys/README.md
    200

Befund dabei: mit .nojekyll rendert Pages kein README.md als Startseite; die Wurzel
antwortete 404, bis ein index.html im gh-pages-Branch lag. Der Schluessel selbst
fehlt noch (acmesh-5cad), keys/ enthaelt nur die Erklaerung.

### apk-Schluessel und erster echter Bezug ueber Pages (acmesh-5cad, 07.12.2026)

    $ ./akmesh apkbuild keygen -o /root/keys/akmesh-apk.rsa     -> 2048 Bit, .pub daneben
    $ gh secret set AKMESH_APK_KEY -R gurucoyote/akmesh-apk < /root/keys/akmesh-apk.rsa
    $ gh secret list -R gurucoyote/akmesh-apk
    AKMESH_APK_KEY  2026-12-07T21:40:48Z

Oeffentlicher Teil liegt in drei Stellen: akmesh-apk/keys (main und gh-pages),
akmesh/packaging/keys und spaeter im Buendel. Geprueft, dass oeffentlich und
privat zusammenpassen, nicht nur dass die Dateien da sind:

    $ ./akmesh apkbuild build  --manifest ... --key /root/keys/akmesh-apk.rsa
    linux/x86_64/akmesh-0.2.0-r0.apk (11985170 bytes, 28045436 installed)
    $ ./akmesh apkbuild index  -o .../APKINDEX.tar.gz ... --key /root/keys/akmesh-apk.rsa
    (944 bytes, 1 packages)
    $ curl -o /dev/null -w '%{http_code}' .../linux/x86_64/APKINDEX.tar.gz   -> 200
    $ curl -o /dev/null -w '%{http_code}' .../linux/x86_64/akmesh-0.2.0-r0.apk -> 200
    $ apk -p root -X https://gurucoyote.github.io/akmesh-apk/linux add akmesh
    (1/1) Installing akmesh (0.2.0-r0)
    OK: 53.5 MiB in 1 package
    $ root/usr/bin/akmesh --version
    akmesh v0.2.0

Damit ist der ganze Weg belegt: Pages, https, Signaturpruefung gegen den
mitgelieferten oeffentlichen Schluessel, Installation, lauffaehiges Binary. Der
Index ist signiert (sonst haette der Client UNTRUSTED gemeldet), es kam kein
--allow-untrusted zum Einsatz.

### akmesh und narwal im Index, beide Plattformen (07.12.2026)

Quelle sind die veroeffentlichten Releases (akmesh v0.2.0, narwal v0.1.0), nicht
der Arbeitsbaum. Gebaut mit dem neuen scripts/make-apk.sh, das aus einem Binary
ein Manifest und ein Paket macht.

    akmesh 0.2.0 x86_64   linux/x86_64  11985147 bytes (28045436 installiert)
    akmesh 0.2.0 aarch64  linux/arm64   10834968 bytes (25821308)
    akmesh 0.2.0 x86_64   windows/x86_64 10745649 bytes (24932352)
    narwal 0.1.0 x86_64   linux/x86_64    3680038 bytes (8519842)
    narwal 0.1.0 aarch64  linux/arm64     3305534 bytes (7864482)
    narwal 0.1.0 x86_64   windows/x86_64  5648075 bytes (6998528)

Index je Ordner signiert, 2 Pakete: linux/x86_64 1015 Bytes, linux/arm64 1014,
windows/x86_64 1011. Alle drei ueber Pages 200.

Bezug und Lauf, ohne --allow-untrusted:

    $ apk -p root -X https://gurucoyote.github.io/akmesh-apk/linux add akmesh narwal
    (1/2) Installing akmesh (0.2.0-r0)
    (2/2) Installing narwal (0.1.0-r0)
    OK: 69.7 MiB in 2 packages
    $ root/usr/bin/akmesh --version   -> akmesh v0.2.0
    $ root/usr/bin/narwal             -> Usage: narwal COMMAND

Windows-Ordner aus Linux bezogen (der Client meldet dort x86_64, deshalb greift
er), die .exe laeuft ueber WSL-Interop:

    $ apk -p win -X https://gurucoyote.github.io/akmesh-apk/windows add akmesh narwal
    (1/2) Installing akmesh (0.2.0-r0) ... OK: 60.9 MiB in 2 packages
    $ win/usr/bin/narwal.exe          -> Usage: narwal COMMAND (Hinweis auf WSL)

narwal kennt kein --version (Ticket acmesh-fcx7); die Paketversion kommt aus dem
Tag, nicht aus dem Binary.

### Aggregator-Workflow im apk-Repo (acmesh-5tp2, 07.12.2026)

Lauf 47931308133 in gurucoyote/akmesh-apk: success. Der Workflow checkt dies Repo
(projects.txt, site/index.html) und akmesh main als Bauwerkzeug aus, holt das
Werkzeug selbst aus dem Release v0.2.0, laedt je Projekt das neueste Release samt
SHA256SUMS (alle 15 Summen "OK"), baut Pakete, signiert die Indexe und schiebt
den Baum in einem Commit nach gh-pages.

Bezogen nach dem Lauf, beide Plattformen, ohne --allow-untrusted:

    $ apk -p root -X https://gurucoyote.github.io/akmesh-apk/linux add akmesh narwal
    (1/2) Installing akmesh (0.2.0-r0)
    (2/2) Installing narwal (0.1.0-r0)          -> OK: 69.7 MiB
    $ apk -p win -X https://gurucoyote.github.io/akmesh-apk/windows add akmesh narwal
    (1/2) Installing akmesh (0.2.0-r0) ...      -> OK: 60.9 MiB
    $ win/usr/bin/akmesh.exe --version          -> akmesh v0.2.0

Drei Fehlschlaege vorher, alle echt und behoben:
1. projects.txt nicht gefunden - das eigene Repo wurde nicht ausgecheckt.
2. "make-apk.sh: No such file" - der Commit mit dem Skript lag nur lokal.
3. "./akmesh: Permission denied" (rc 126) - im Arbeitsverzeichnis heisst der
   ausgecheckte Quellordner akmesh, also zeigte ./akmesh auf ein Verzeichnis.
   Der Checkout heisst jetzt builder, und make-apk.sh nimmt das Werkzeug ueber
   AKMESH_TOOL, prueft -f und -x.

Befund beim ersten Bezug direkt nach dem Push: apk meldete
"narwal-0.1.0-r0: checksum mismatch: index says Q1jd7BVMJxxNidmr1hvCNr6TFYNp4=,
control segment is Q1shr2EyMIX6KHCryIdVcvQ3ZEUTc=" - der Index war neu, das Paket
kam noch aus dem Edge-Cache. Minuten spaeter ging derselbe Befehl in beiden
Reihenfolgen durch. Als Ticket festgehalten, weil es Clients ohne Wiederholung
trifft.

### Alte Pakete bleiben, Index nach dem Zusammenlegen (07.12.2026)

Der Publish-Schritt leerte die Seite und schrieb nur den frischen Baum; aeltere
Fassungen waren damit nach jedem Lauf weg. Neu: scripts/merge-site.sh im
akmesh-apk-Repo legt den neuen Baum ueber den alten, raeumt je Version einen
pkgrel auf und baut den Index zuletzt. Probe mit nachgestelltem Altbestand:

    site: akmesh-0.2.0-r0, narwal-0.1.0-r0     (der veroeffentlichte Stand)
    tree: akmesh-0.3.0-r0, narwal-0.1.0-r1     (neu gebaut)
    $ scripts/merge-site.sh site tree ./akmesh KEY
    dropping site/linux/x86_64/narwal-0.1.0-r0.apk (same version as narwal-0.1.0-r1.apk)
    APKINDEX.tar.gz (1065 bytes, 3 packages)
    -> akmesh-0.2.0-r0, akmesh-0.3.0-r0, narwal-0.1.0-r1

    danach akmesh-0.4.0-r0 dazu, Grenze 2:
    pruning akmesh-0.2.0-r0.apk (kept the newest 2)
    APKINDEX.tar.gz (1102 bytes, 4 packages)

Workflow-Lauf 47936900832 danach: success, Baum unveraendert (gleiche Fassungen,
kein Commit noetig).

### Buendel: unsere apk-Zeile und der Schluessel (acmesh-l15o, 07.12.2026)

scripts/make-windows-bundle.sh legt jetzt zwei Zeilen in
root/etc/apk/repositories (winget, dann https://gurucoyote.github.io/akmesh-apk/windows)
und kopiert packaging/keys/akmesh-apk.rsa.pub nach root/etc/apk/keys/.

    $ ./akmesh-portable/bin/akmesh apk -p akmesh-portable/root add narwal
    (1/1) Installing narwal (0.1.0-r0)
    OK: 13.3 MiB in 1 package

Befund: die aus Page bezogenen Dateien landen mit 0644, wenn die .exe unter
WSL schreibt (Windows-Seite schreibt durch \\wsl$). Unter Windows zaehlt die
Endung .exe, unter WSL scheitert der Start dann mit "Permission denied". Mit
chmod +x nachgeprueft, dass Inhalt und Rechte im Paket 755 sind:
akmesh.exe --version -> akmesh v0.2.0.

### Ein Tag wird ein Release: geteilter Workflow fuer die Schwestern (acmesh-dwit, 08.12.2026)

.github/workflows/sibling-release.yaml in akmesh: workflow_call, Matrix aus
inputs.targets (JSON), baut jede Command unter cmd/<name>, paketiert als
<name>-<tag>-<os>-<arch>.tar.gz|.zip mit SHA256SUMS, legt den Release erst an,
wenn alle Ziele gebaut sind, und laedt bei einem zweiten Lauf mit --clobber
darueber. Aufrufer: je eine kurze release.yaml in kuhl, suntoad, remu
(push: tags v*, workflow_dispatch mit version).

kuhl v0.2.0, Lauf 48024256848: success.

    build (linux/amd64) success, build (linux/arm64) success, publish success
    gh release view v0.2.0 -> kuhl-v0.2.0-linux-amd64.tar.gz 11.282.844
                               kuhl-v0.2.0-linux-arm64.tar.gz 10.120.312
                               SHA256SUMS                     198

Befund: kuhl baut nicht fuer Windows - internal/nodejs/childprocess.go:715
"c.SysProcAttr.Setpgid undefined", process_signals.go "undefined: signalFor",
"undefined: syscall.Kill". Lokal mit GOOS=windows nachgestellt. Der Aufrufer
nennt deshalb nur die zwei Linux-Ziele; kuhls eigener ci-Lauf ist aus demselben
Grund rot.

Aggregator-Lauf 48024467547 danach: success, projects.txt hat jetzt drei Zeilen.

    tree/linux/x86_64/kuhl-0.2.0-r0.apk (6866910 bytes, 17158304 installed)
    site-out/linux/x86_64/APKINDEX.tar.gz (1183 bytes, 4 packages)
    -> akmesh-0.2.0-r0, kuhl-0.2.0-r0, narwal-0.1.0-r0, narwal-0.1.3-r0

Die alte narwal-Fassung 0.1.0 blieb neben der neuen 0.1.3 stehen - die
Aufbewahrung greift also im Echtbetrieb.

    $ apk -p root -X https://gurucoyote.github.io/akmesh-apk/linux add kuhl
    (1/1) Installing kuhl (0.2.0-r0)
    OK: 32.7 MiB in 1 package
    $ kuhl -V -> kuhl v0.2.0

Zwei Befunde dabei:
- Der erste Bezug direkt nach dem Push scheiterte mit "apk: kuhl (no such
  package)", Minuten spaeter ging es. Das ist dieselbe CDN-Schere wie beim Paket,
  nur auf dem Index: fetchVerified deckt Pakete ab, loadIndexes noch nicht.
- kpm fehlt im Paket: make-apk.sh installiert nur die Binary mit dem Paketnamen,
  also kuhl. Das Archiv enthaelt beide (kuhl, kpm).

### kuhl liefert jetzt auch Windows (08.12.2026)

Der Windows-Bau scheiterte an vier Stellen, die Unix voraussetzen:
childprocess.go fragte SysProcAttr.Setpgid (zweimal) und las syscall.WaitStatus,
process_signals.go rief syscall.Kill. Neu: signalFor, sendSignal, inOwnGroup und
signalOf liegen in signal_unix.go bzw. in einem neuen signal_windows.go, das fuer
SIGINT/SIGTERM os.Interrupt antwortet, fuer alles andere "unbekannt", und wo es
Prozessgruppen nicht gibt, sagt es das.

    $ GOOS=windows GOARCH=amd64 go build ./...      -> rc 0
    $ go build ./...                                -> rc 0
    $ go vet ./... -> 0, go test ./internal/nodejs/ -> ok (29.6s)
    $ ./kuhl-win.exe -V                             -> kuhl v0.2.1 (unter WSL gestartet)

Tag v0.2.1, Lauf 48031353870: success, alle drei Ziele gebaut.

    build (linux/amd64) success, (linux/arm64) success, (windows/amd64) success, publish success
    assets: kuhl-v0.2.1-linux-amd64.tar.gz, -linux-arm64.tar.gz,
            kuhl-v0.2.1-windows-amd64.zip, SHA256SUMS

Aggregator-Lauf 48031588373: success.

    $ apk -p root -X https://gurucoyote.github.io/akmesh-apk/windows add kuhl
    (1/1) Installing kuhl (0.2.1-r0)
    OK: 33.7 MiB in 1 package
    $ root/usr/bin/kuhl.exe -V -> kuhl v0.2.1

Nebenbei bestaetigt: narwal hat inzwischen 0.1.0, 0.1.3 und 0.1.4 im Index, alle
drei Fassungen liegen nebeneinander.

### suntoad: drei Programme, kein Multicall (08.12.2026)

    $ wc -l cmd/*/main.go
    101 cmd/_probe/main.go, 90 cmd/html2pdf/main.go, 1670 cmd/st/main.go, 213 cmd/stocr/main.go

Je Befehl ein eigenes main, keins liest os.Args[0] und verteilt. st ist also ein
eigener Browser, html2pdf und stocr sind eigene Werkzeuge, keine Unterbefehle
voneinander. Fuer den apk-Index heisst das: ein Paket mit drei Binary (siehe
Ticket make-apk.sh), und im Archiv liegt keine Datei namens "suntoad", die der
Aggregator sucht.

### Pakete mit mehreren Binaries, Doku und .so (09.12.2026)

Der Baukasten konnte Baeume schon immer: internal/apkbuild/build.go packt Ordner,
Symlinks, Modi und die PAX-Pruefsumme je Datei. Es fehlte die Schnittstelle.

Neu in scripts/make-apk.sh: BINARY wie bisher, dazu --tree DIR (fertiger
Wurzelbaum), --install SRC:DEST, --bin/--doc/--lib als Kurzformen; Modi kommen aus
der Quelle, nur die einzelne BINARY wird weiter auf 755 gesetzt. PKGDEPENDS und
PKGPROVIDES landen im Manifest.

Neu scripts/tree-from-release.sh NAME SRC OUT: erkennt beide Formen.

    flach:   akmesh, kpm, kuhl, README.md, LICENSE, libfoo.so.1, libfoo.so (Symlink)
    $ tree-from-release.sh demo flat tree -> usr/bin/akmesh, usr/bin/kpm,
             usr/lib/demo/libfoo.so.1, usr/lib/demo/libfoo.so (Symlink),
             usr/share/doc/demo/{LICENSE,README.md}; SHA256SUMS uebersprungen
    Konvention: SRC/usr vorhanden -> unveraendert uebernommen ("already follows
             the convention")

Ein Paket daraus, installiert und entfernt:

    $ make-apk.sh demo 1.0.0 x86_64 - out --tree tree --key KEY
    demo-1.0.0-r0.apk (11991790 bytes, 28058869 installed)
    $ apk -p root -X repo add demo     -> (1/1) Installing demo (1.0.0-r0), 53.5 MiB
    $ root/usr/bin/akmesh --version    -> akmesh v0.2.0
    $ ls root/usr/lib/demo             -> libfoo.so -> libfoo.so.1, libfoo.so.1
    $ ls root/usr/share/doc/demo       -> LICENSE, README.md
    $ apk -p root del demo             -> OK: 53.5 MiB freed, keine Datei bleibt

Echter Fall, kuhl v0.2.1 (Archiv flach, zwei Programme):

    $ tree-from-release.sh kuhl kuhl-v0.2.1-linux-amd64 tree
    kuhl sorted from a flat archive -> usr/bin/kpm, usr/bin/kuhl,
      usr/share/doc/kuhl/{LICENSE,NOTICE,README.md,THIRD_PARTY_NOTICES.md}
    $ ... add kuhl -> OK: 54.9 MiB; root/usr/bin/kpm -h -> Usage: kpm <command>
    Unterpaket kuhl-0.2.1-r0.apk: 11883110 Bytes, 28760401 installiert.

Der Aggregator im apk-Repo nimmt jetzt jeden entpackten Ordner durch
tree-from-release.sh und baut mit --tree, statt eine Datei namens <name> zu
suchen. Damit sind kpm und suntoads drei Programme kein Sonderfall mehr.

Offen und bewusst nicht behauptet: wie eine .so zur Laufzeit gefunden wird. Im
Test lag sie unter usr/lib/<paket>; ob akmesh dort sucht oder LD_LIBRARY_PATH
braucht, ist nicht gemessen.

Nachtrag zum Windows-Beleg (09.12.2026): kuhl-0.2.1-r0.apk fuer Windows enthaelt
usr/bin/kuhl.exe (17651712 Bytes) und usr/bin/kpm.exe (11829760 Bytes), beide als
PE32+ x86-64 bestaetigt (file). Starten liess sich in dieser Sitzung keins davon:
die WSL-Interop ist ausgefallen, auch /mnt/c/Windows/System32/cmd.exe antwortet
"cannot execute binary file: Exec format error", und /proc/sys/fs/binfmt_misc ist
leer. Der fruehere Lauf von kuhl.exe -V (v0.2.1) geschah vor diesem Ausfall; ein
Startnachweis fuer kpm.exe unter Windows fehlt daher noch.

## sqlite3 als eigener Schnitt, akmesh-db (08.12.2026, acmesh-usxd)

Wunsch Martin: sqlite3 wie die anderen Addons als eigener Download. Profil
scripts/profiles/db.txt, eine Zeile `keep-cap db`. Am gebauten Binary:

    $ GOCACHE=/root/akmesh/.cache GOTOOLCHAIN=auto ./scripts/build-bb.sh linux db
    report: akmesh-profile-db is 7.4 MiB (7807100 bytes), statically linked, stripped
    $ ./scripts/build-bb.sh windows db
    report: akmesh-profile-db.exe is 6.9 MiB (7283712 bytes), Windows PE, stripped
    $ ./scripts/test-tiers.sh --profile db ./akmesh-profile-db
    14 checks, 0 failures (db)
    $ ./akmesh-profile-db sqlite3 --version
    3.54.1 2026-10-16 14:45:20 555e07ef33f69a0957d24d8e555b702464a131d6f1607f4c3c1e4551e8e6ca76 (64-bit)
    $ ./akmesh-profile-db sqlite3 :memory: "select 6*7;"
    42
    $ ./akmesh-profile-db ls
    Failed to run command: command is not present in akmesh: ls

Zum Vergleich (Abschnitt "Download-Schnitte nach Faehigkeit"): core 15.3 MiB
(15966332 Bytes), docs 9.9 MiB (10420348), voll 26.8 MiB (28065916). Ein
Zwischenschritt mit `keep-cap "db files shell"` kostet 20.1 MiB (21110908) -
files und shell zusammen also mehr als das Doppelte der Engine. Deshalb bleibt
das Profil bei db allein.

Die Engine ist modernc.org/sqlite 1.64.0 (SQLite 3.54.1, CGO_ENABLED=0). Sie
laesst sich nicht unter das Kommando schneiden, 7.4 MiB ist damit die
Untergrenze fuer ein eigenstaendiges Datenbank-Werkzeug.

Windows ist lokal nicht belegt: die WSL-Interop ist in dieser Sitzung
ausgefallen (auch akmesh.exe endet mit "Exec format error", kein wine
installiert), also laeuft die Windows-Pruefung in der Release-Matrix, die
`test-tiers.sh --profile db` je Job aufruft. Das PE ist gestrippt und statisch,
mehr ist hier nicht behauptet.

## Verteiler nannte akmesh-kuhl (08.12.2026, acmesh-8rhw)

Beim Bau des db-Schnitts fiel auf: jedes Binary sagte "command is not present in
akmesh-kuhl", auch das volle. Ursache: rewrite_in_dispatcher in
scripts/build-bb.sh prueft mit `grep -q "not present in akmesh"`, ob der Name
schon dasteht; das ist ein Teilstring von "not present in akmesh-kuhl", also
wurde die Umbenennung uebersprungen und makebb nicht neu gebaut (die gleiche
Pruefung schuetzte den Neubau). Fix: `name_carried` mit Lookahead
`([^A-Za-z0-9_.-]|$)`, an beiden Stellen.

    $ ./akmesh __nope__
    Failed to run command: command is not present in akmesh: __nope__

Und in die andere Richtung, damit ein umbenannter Bau weiter geht:

    $ AKMESH_NAME=bssdsh ./scripts/build-bb.sh linux db
    report: bssdsh-profile-db is 7.4 MiB (7807100 bytes), statically linked, stripped
    $ ./bssdsh-profile-db __nope__
    Failed to run command: command is not present in bssdsh: __nope__
    $ ./scripts/build-bb.sh linux db
    $ ./akmesh-profile-db __nope__
    Failed to run command: command is not present in akmesh: __nope__

## tes als apk-Paket im Windows-Zweig (08.12.2026, acmesh-v31n)

tes ist windows/386, akmesh (der apk-Client) windows/amd64. Weil eine 32-Bit-Exe
auf 64-Bit-Windows laeuft und das arch-Feld den Zielrechner beschreibt, landet
tes im Ordner windows/x86_64. Im apk-Repo: eine Zeile in projects.txt, ein
Muster `*-windows-386` im Asset-Filter (gurucoyote/akmesh-apk).

Lokal mit einem Wegwerfschluessel durchgebaut, dieselben Schritte wie der
Workflow:

    $ tree-from-release.sh tes unz/tes-v0.0.10-windows-386 staged
    tree-from-release: tes sorted from a flat archive
    staged: usr/bin/tes32.exe, usr/share/doc/tes/{LICENSE,NOTICE,README.md}
    $ make-apk.sh tes 0.0.10 x86_64 - tree/windows/x86_64 --tree staged --key testkey.rsa
    tes-0.0.10-r0.apk (7701582 bytes, 19235776 installed)
    $ ./akmesh apk -p root -X .../tree/windows add tes
    (1/1) Installing tes (0.0.10-r0)
    OK: 36.7 MiB in 1 package
    $ file root/usr/bin/tes32.exe
    PE32 executable for MS Windows 10.00 (console), Intel i386, 7 sections

Paket-Metadaten aus dem Index: P:tes, V:0.0.10-r0, A:x86_64, S:7701582,
I:19235776, T "A Windows reader for the UI Automation tree, 32-bit on purpose".

Nicht behauptet: ein Startnachweis auf Windows (WSL-Interop ausgefallen) und die
Veroeffentlichung selbst - die laeuft im Workflow mit dem Secretschluessel. Auf
einem echten 32-Bit-Windows ist das Paket nicht installierbar, weil dort kein
akmesh.exe laeuft; dort bleibt das Zip der Weg.

### Veroeffentlicht und live geprueft (08.12.2026, 23:18)

Der Index (https://gurucoyote.github.io/akmesh-apk) traegt nach dem Lauf
48174234185: linux/x86_64 und linux/arm64 je akmesh 0.2.2, kuhl 0.2.2,
narwal 0.3.0; windows/x86_64 zusaetzlich tes 0.0.10-r0. Installation aus dem
echten Repo mit dem oeffentlichen Schluessel von Pages:

    $ ./akmesh apk -p liveroot -X https://gurucoyote.github.io/akmesh-apk/windows add tes
    (1/1) Installing tes (0.0.10-r0)
    OK: 36.7 MiB in 1 package
    $ file liveroot/usr/bin/tes32.exe
    PE32 executable for MS Windows 10.00 (console), Intel i386, 7 sections

Und der db-Schnitt als Download, aus dem Release v0.2.2:

    $ gh release download v0.2.2 -R gurucoyote/akmesh --pattern '*linux-amd64-db.tar.gz' --dir .
    $ sha256sum akmesh-v0.2.2-linux-amd64-db.tar.gz
    8956c2084ee9c5feba26602f38bf398da0e94b9538c7ff005ed804fdb7d7ef86
    verglichen mit SHA256SUMS: gleich
    Archiv 3419495 Bytes (3.4 MB), Binary darin 7807100 Bytes (7.4 MiB),
    statisch gelinkt, gestrippt
    $ ./akmesh-v0.2.2-linux-amd64-db/akmesh --version -> akmesh v0.2.2
    $ ./akmesh ... sqlite3 :memory: "select 42;" -> 42
    $ ./akmesh ... ls -> command is not present in akmesh: ls

Der Windows-db-Schnitt wurde im Release-Lauf auf einem Windows-Runner geprueft
(Job "the Windows cuts hold on Windows", `test-tiers.sh --profile db`); lokal
ist er hier nicht startbar.

## kuhl-Profil mit kpm (08.12.2026, acmesh-l8lf)

Das Profil kuhl bringt seit acmesh-l8lf den Paketmanager kpm mit, damit ein
einziges Binary in einem fast leeren Container Laufzeit und Paketinstallation
abdeckt (Playwright-Install im Debian-13-Container).

    $ GOTOOLCHAIN=auto ./scripts/build-bb.sh linux kuhl
    own commands in this build: ... touch tracedeps kuhl kpm
    report: akmesh-profile-kuhl is 27.8 MiB (29098108 bytes), statically linked, stripped
    size: akmesh-profile-kuhl grew by 5087232 bytes since the last build of this target (24010876 -> 29098108)
    size: akmesh-profile-kuhl is 29098108 bytes, over the warning line of 25000000

Die 5087232 Bytes sind der Unterschied gegen den letzten Bau DIESES Ziels, also
kpm plus alles, was seit jenem Bau dazukam; kpm ist der grosse Posten (esbuild).
Der Rest bis zur harten Grenze von 30000000 Bytes sind 901892 Bytes.

    $ ./akmesh-profile-kuhl kuhl -e 'console.log(2+2)'
    4
    $ ./akmesh-profile-kuhl kpm
    Usage: kpm <command> [options]      (exit 0)

    $ ./scripts/test-akmesh.sh ./akmesh-profile-kuhl -c "<44 Namen, die das Binary selbst druckt>"
    209 checks, 0 failures
    364 skipped (group list)

Die uebersprungenen Pruefungen gehoeren zu Befehlen, die dieses Profil
absichtlich nicht enthaelt; die stderr-Zeilen aus fehlenden Fixtures (apk,
guard, rep) sind dieselbe Ursache und keine Fehler.


## Fuenf fehlende Werkzeuge nachgeliefert (09.12.2026, acmesh-dd6t, -7dm9, -bwx1, -a5yw, -3kr2)

tree, envsubst, zstd, yq und ss liegen jetzt im Binary. Groesse des vollen
Linux-Baus vorher/nachher: 28229756 -> 28536956 Bytes, also **+307200 Bytes
(300,0 KB)** fuer alle fuenf zusammen, statisch verlinkt, gestrippt.

Entscheidung zu yq (die Frage war, ob es eine Go-Fassung gibt): mikefarah/yq ist
zwar in Go geschrieben, seine Abfrage-Maschine liegt aber in internen Paketen
und ist nicht importierbar. Deshalb ist yq hier kein nachgebauter Dialekt,
sondern gojq (schon im Modul, weil jq darauf laeuft) plus gopkg.in/yaml.v3:
YAML rein, jq-Filter, YAML oder JSON raus. Ein Agent, der jq kennt, muss nichts
lernen; die Filter sind jq, nicht mikefarah-Dialekt.

Proben am gebauten Binary:

    $ ./akmesh tree -L 1 scripts/profiles
    profiles
    |-- core.txt
    |-- db.txt
    ...
    $ printf 'a=$HOST b=${PORT} c=$NOPE\n' | HOST=db PORT=5432 ./akmesh envsubst
    a=db b=5432 c=
    $ ./akmesh yq '.services.web.image' /tmp/c.yaml
    nginx:1.27
    $ ./akmesh yq -o json '.' /tmp/c.yaml
    {"services":{"web":{"image":"nginx:1.27"}}}
    $ ./akmesh zstd /tmp/z.txt && ./akmesh zstd -d -c /tmp/z.txt.zst
    /tmp/z.txt -> /tmp/z.txt.zst
    hallo
    $ ./akmesh ss -tln | head -2
    Netid State  Recv-Q Send-Q Local Address:Port   Peer Address:Port   Process
    tcp   LISTEN      0      0 0.0.0.0:22             0.0.0.0:0

Tests: `go test ./internal/tools/ ./internal/cmdlist/` gruen (elf neue Faelle:
Substitution mit und ohne Namensauswahl, Variablenliste, yq-Pfad, -o json,
schlechter Filter mit Exit 2, -e mit leerem Ergebnis, tree-Ausgabe und -L,
zstd-Rundlauf, zstd -k, ss-Adresszerlegung). `scripts/help-audit.sh --check
./akmesh` gruen: jede der fuenf neuen Antworten auf --help ist eine Usage-Zeile
mit Exit 0.

Eigenheiten, die absichtlich so sind: tree druckt ASCII statt Kastenzeichnung
(--charset utf-8 fuer die Originalglyphen, weil die Ausgabe oft durch einen
Screenreader oder in ein Log geht); zstd loescht die Quelle wie das Original,
ausser bei -k oder -c; ss liest /proc/net (kein netlink), ohne -l zeigt es
verbundene Sockets wie iproute2.

netcat liegt seit dem 09.12.2026 unter fetch, nicht mehr unter remote: "nc -z host
port" ist Diagnose, und ein Harness braucht das. Die Grenze remote traegt jetzt
nur noch ssh, scp, httpd und sendmail. Nach dem Umbau gemessen:

| Profil | Bytes | Groesse | Namen | apk | ssh/httpd |
|---|---|---|---|---|---|
| harness | 20303996 | 20,3 MB (19,4 MiB) | 102 | nein | nein |
| net (gleiche Capabilities) | 20303996 | 20,3 MB (19,4 MiB) | 102 | nein | nein |
| distro | 19591292 | 19,6 MB (18,7 MiB) | 125 | ja | sshd ja, httpd nein |

Am harness-Binary geprueft: `netcat --help` antwortet, `ssh`, `httpd`, `scp`,
`sendmail`, `apk`, `init` und `crond` sagen alle "command is not present".

distro ist der busybox+apk-Ersatz: `keep-cap files shell inspect install
accounts privileged daemons`. Am gebauten Binary geprueft: apk, init, crond,
syslogd, passwd, adduser, mount, sh, ls und ps antworten; curl, ssh, httpd,
sqlite3 und kuhl fehlen. Ohne fetch, weil apk seinen eigenen HTTP-Transport
mitbringt - fuer eine benutzbare Distro waere curl oder wget trotzdem zu
erwaegen, das ist nicht gemessen.

scripts/test-tiers.sh prueft die neue Zuordnung: net_checks verlangt netcat im
net-Schnitt, core_checks verbietet es dort weiter (core hat kein fetch).

Zwei Befunde aus der Namensliste der gebauten Binaries, die eine Entscheidung
brauchen:

- sshd liegt unter privileged, nicht unter remote. distro zieht privileged mit
  und traegt damit ein lauschendes sshd, obwohl ssh und scp fehlen.
- gosh liegt unter shell. harness und distro tragen es also mit, obwohl die
  JavaScript-Laufzeit kuhl unter scripts liegt.

Die Zahlen in der Spalte Namen sind das, was der Bau selbst meldet ("keeping
capabilities ... (N names)"): 102 bei harness und net, 125 bei distro. Die Liste,
die das Binary bei einem unbekannten Aufruf druckt, hat eine Zeile mehr (103 und
126); welche Zeile der Bau nicht mitzaehlt, ist nicht geklaert.

## Der arm64-Beweis auf dem Pi 400 (09.12.2026, acmesh-3j48)

Ziel erreicht, echte Hardware statt qemu: raspi400, 192.168.178.137, aarch64,
Debian 13 (trixie), Kernel 6.18.34+rpt-rpi-v8, 4 Kerne.

    $ ssh root@raspi400 "uname -m"
    aarch64

    $ /root/td-arm64 /root/tdk2.sh        # nur cmd/tracedeps, statisch
    raspi400
    /etc/hostname
    /etc/ld.so.cache
    /etc/os-release
    /lib/aarch64-linux-gnu/libc.so.6
    /root/tdk2.sh
    /usr/bin/cat
    /usr/lib/locale/locale-archive

Das Skript (cat /etc/hostname, cat /etc/os-release), cat selbst, dazu libc,
ld.so.cache und locale-archive: dieselbe Schliessung, die amd64 liefert.

    $ ./akmesh-profile-harness tracedeps /root/tdk2.sh   # Mehraufruf-Binary aarch64
    (dieselben acht Zeilen)

    $ bash test-tiers.sh --profile harness ./akmesh-profile-harness
    66 checks, 0 failures (harness)

Und das base-Paket, ebenfalls aarch64, 20381820 Bytes:

    $ bash test-tiers.sh --profile base ./akmesh-profile-base
    25 checks, 0 failures (base)
    $ ./akmesh-profile-base apk --help
    Usage: apk update | add PKG... | del PKG... | upgrade | info ...

Damit ist der Beweis am Ziel erbracht: ptrace, Register (x8 als Nummer, x0-x5 als
Argumente), Syscall-Tafel und der Verteiler laufen auf arm64. Die
qemu-Einschraenkung von unten gilt nur noch fuer den Bequemlichkeitslauf hier.

## tracedeps auf arm64 (09.12.2026)

Die Arch-Trennung: tracedeps_linux.go haelt die gemeinsame Schleife (Linux und
amd64 oder arm64), die Register und die Syscall-Tafel liegen daneben.

- tracedeps_linux_amd64.go: 36 Eintraege, inklusive der Aufrufe ohne dirfd (open,
  stat, lstat, access, mkdir, unlink, rmdir, rename, link, symlink, chmod, chown,
  lchown, utimes). Syscall-Nummer aus orig_rax, Argumente aus rdi, rsi, rdx, r10,
  r8, r9.
- tracedeps_linux_arm64.go: 22 Eintraege, nur die *at-Formen, dazu openat2 und
  utimensat. Die Namen ohne dirfd gibt es dort gar nicht, geprueft gegen
  zsysnum_linux_arm64.go (SYS_OPEN, SYS_STAT, SYS_UTIMES und zwoelf weitere: 0
  Treffer). Syscall-Nummer aus x8, Argumente aus x0 bis x5.
- tracedeps_other.go sagt jetzt "linux/amd64 and linux/arm64 only".

Die arm64-Register sind unabhaengig bestaetigt: u-roots arm64-Tracer liest
dieselben Stellen (pkg/strace/syscall_linux_arm64.go:305 fuer die Nummer,
:298-303 fuer die Argumente).

Geprueft:

    $ go test ./internal/tracedeps/            -> ok  (Registertest amd64)
    $ GOOS=linux GOARCH=arm64 go build ./internal/tracedeps/ ./cmd/tracedeps/   -> baut
    $ /tmp/td-arm64.test -test.run Register    -> PASS (unter qemu-user)
    $ AKMESH_ARCH=arm64 ./scripts/build-bb.sh linux harness
      report: akmesh-profile-harness is 18.3 MiB (19202172 bytes), stripped
    $ ./akmesh-profile-harness tracedeps --help  -> usage ...

Was hier NICHT geht: der echte Lauf unter qemu-user. Bis qemu ist ptrace nicht
durchgereicht, das Kind endet mit

    tracedeps: fork/exec /tmp/tdk.sh: function not implemented

(ENOSYS). Fuer den Beweis am Ziel braucht es arm64-Hardware. Die
binfmt-Registrierung fuer arm64 kam auf dieser WSL von
docker.io/multiarch/qemu-user-static und verschwindet mit dem Neustart.

## Was strace im Binary kostet (09.12.2026)

Gegenprobe mit und ohne den einzigen u-root-Befehl, den wir zusaetzlich holen
(`UROOT_EXTRA` in scripts/build-bb.sh), gleiches Profil tools, Linux:

    mit strace:  14.450.812 Bytes
    ohne strace: 14.086.268 Bytes
    Delta:          364.544 Bytes (0,36 MB)

Ohne strace meldet das Binary "command is not present in akmesh: strace", der
Befehl ist also wirklich weg und nicht nur still. scripts/build-bb.sh ist danach
unveraendert (git diff leer).

## strace in akmesh: was es ist, was es nicht ist (09.12.2026)

Das `strace` in akmesh ist u-roots `cmds/core/strace` (67 Zeilen) ueber
`pkg/strace` (rund 3.100 Zeilen). Es startet ein Programm, traced es mit
`PTRACE_SYSCALL` und druckt Ein- und Austritt jedes Systemaufrufs, mit Thread-Kennung
und Dauer. Argumente liest es aus dem Speicher des Tracee, deshalb erscheinen
Strings und Strukturen lesbar (sockaddr als IP:Port, iovec, msghdr, uname).
Kinder folgen automatisch: `PTRACE_O_TRACEFORK|TRACEVFORK|TRACECLONE|TRACEEXEC`.

    $ ./akmesh strace cat /etc/hostname
    [pid 1263651] E open(0x7fffd244af24 /etc/hostname, O_RDONLY|0x8000, ----------)
    [pid 1263651] X open(0x7fffd244af24 /etc/hostname, O_RDONLY|0x8000, ----------) = 0x3 (330.611µs)

Flags: nur `-o DATEI`. Alles andere wird abgelehnt, nicht still ignoriert:

    $ ./akmesh strace -e trace=openat cat /etc/hostname
    flag provided but not defined: -e
    Usage of strace:
      -o string

Was gegen das bekannte strace (6.9 im Referenzcontainer, 74 Optionszeilen) fehlt:
- `-e` Filter, damit ist die Ausgabe der ganze Strom (ein Go-Programm erzeugt
  Tausende Zeilen beim Start)
- `-p PID`, `-c` Zusammenfassung, `-t`/`-tt` Zeitstempel, `-s` Strgroesse,
  `-y` Pfade neben Deskriptoren, `-k` Stacks, `-E VAR=VAL`, `-u USER`
- einzeiliges Format: akmesh druckt E und X getrennt, mit Adressen in Hex;
  strace druckt `name(args) = ret` in einer Zeile
- die Schlusszeile `+++ exited with 0 +++`
- der Exit-Code des Programms geht verloren: `./akmesh strace false` endet mit 0,
  `./akmesh strace sh -c 'exit 7'` ebenfalls mit 0

Aufruf und Erkennung stimmen also (`strace PROGRAM args`, unbekannte Flags = Exit 2),
das Format und alles Geskriptete nicht. Fuer den Blick eines Menschen brauchbar,
als Ersatz fuer strace in Werkzeugketten nicht.

## Capabilities nachgezogen (09.12.2026, acmesh-1jix, acmesh-28we)

`ip` liegt jetzt unter inspect (Lesen von Adresse und Route ist Diagnose wie `ss`),
`certinfo` und `verify` auch; `mkcert` bleibt der einzige unter keys.

Wirkung am Binary:

| Baute | vorher | nachher | Delta |
|---|---|---|---|
| harness linux | 20467836 (105 Namen) | 21061756 (106 Namen) | 593920 B (0,59 MB) |
| harness windows | 18404864 | 18404864 | 0 (ip baut nur Linux) |
| base linux | 22323324 | 22323324 | 0 (ip war ueber privileged schon drin) |

`./scripts/test-tiers.sh .` meldet danach `119 checks, 0 failures`.

Die absoluten Zahlen schwanken um wenige Kilobyte je Bau, weil Go die
VCS-Angabe einbettet und der Baum waehrend der Zwischenbauten nicht committet
war (21.061.756, 21.065.852 und 21.074.044 fuer dieselbe Quelle gemessen). Der
Unterschied durch `ip` bleibt bei gut 0,59 MB; fuer Verbraucher zaehlt die Zahl
aus dem Release-Bau.

## Befehlsnamen als Symlinks im Paket (09.12.2026, acmesh-ea6a)

`package-release.sh` schreibt `commands.txt` in das Archiv: die Liste kommt aus
dem Binary selbst (Aufruf mit einem unbekannten Namen, Liste auf stderr), damit
kein zweiter Katalog gepflegt wird. Fuer tools sind das 16 Namen (any2md, docx2md,
epub2html, epub2md, html2docx, html2epub, html2md, md2docx, md2epub, md2pdf,
md2txt-l, pdf2html, pdf2md, rtf2md, sqlite3, strace).

`tree-from-release.sh ... akmesh-tools all` legt daraus Symlinks neben das
Programm; nur das tools-Paket fragt danach an (der Workflow im apk-Repo setzt
`aliasall=all` fuer akmesh-tools), weil ein Symlink `ls` auf ein Harness-Binary
das System ueberschreiben wuerde.

Gemessen am gebauten Paket:

    $ ./scripts/make-apk.sh akmesh-tools 0.3.1 x86_64 - /tmp/apkout --tree /tmp/stage
    /tmp/apkout/akmesh-tools-0.3.1-r0.apk (6402894 bytes, 14467203 installed)
    $ tar tzvf ... | grep -c '^l'
    16

Und installiert in einen leeren Baum:

    $ ./akmesh apk -p /tmp/live2 -X /tmp/repo --allow-untrusted add akmesh-tools
    (1/1) Installing akmesh-tools (0.3.1-r0)
    OK: 27.6 MiB in 1 package
    $ /tmp/live2/usr/bin/sqlite3 :memory: "select 6*7;"
    42

## Vier Pakete im apk-Repo (09.12.2026, acmesh-c28s)

Release v0.3.0 ist veroeffentlicht und das apk-Repo darauf umgestellt. Der Index
von `https://gurucoyote.github.io/akmesh-apk/linux` traegt jetzt:

    akmesh-0.3.0-r0          (das ist base)
    akmesh-full-0.3.0-r0
    akmesh-harness-0.3.0-r0
    akmesh-tools-0.3.0-r0
    kuhl, narwal, remu, suntoad wie bisher

core, net, remote, docs und db sind aus Baum und Index verschwunden; die alten
Dateien `akmesh-0.2.0-r0` und `akmesh-0.2.2-r0` bleiben als Historie liegen.

Echte Installation gegen Pages, in einen leeren Baum:

    $ ./akmesh apk -p /tmp/live -X https://gurucoyote.github.io/akmesh-apk/linux add akmesh-tools akmesh-harness
    (1/2) Installing akmesh-tools (0.3.0-r0)
    (2/2) Installing akmesh-harness (0.3.0-r0)
    OK: 66.7 MiB in 2 packages
    $ /tmp/live/usr/bin/akmesh-tools sqlite3 :memory: "select 6*7;"
    42
    $ /tmp/live/usr/bin/akmesh-harness rg -c "root" /etc/passwd
    2
    $ /tmp/live/usr/bin/akmesh-harness apk --help
    Failed to run command: command is not present in akmesh: apk

    $ ./akmesh apk -p /tmp/live ... add akmesh
    OK: 42.6 MiB in 1 package
    $ /tmp/live/usr/bin/akmesh apk --help
    Usage: apk update | add PKG... | del PKG... | upgrade | info [PKG...] | ...
    $ /tmp/live/usr/bin/akmesh ssh --help
    usage: ssh [options] [user@]host[:port] [command...]
    $ /tmp/live/usr/bin/akmesh init --help
    usage: init [-c INITTAB] [command...]

Damit sind die Groessen im Paket: akmesh 22323324 (base), akmesh-harness
20467836, akmesh-tools 14450812, alle 0.3.0-r0.

Eine Falle beim Aufraeumen: `apkbuild index` liest einen vorhandenen Index neben
dem Ziel und erweitert ihn, statt ihn neu zu bauen (internal/apkbuild/cli.go,
"extend a repository instead of wiping it"). Ein geloeschtes Paket bleibt damit
im Index stehen und zeigt auf eine Datei, die es nicht mehr gibt. Behoben in
scripts/merge-site.sh des apk-Repos: der alte Index wird vor dem Bau geloescht.
Der Zustand nach dem Fix ist der oben gepruefte.

## Paketplan veroeffentlicht als v0.3.0 (09.12.2026, acmesh-c28s)

Der Schnitt ist umgesetzt: release.yaml baut harness, base, tools und full je
Plattform; der Download ohne Zusatz ist base (scripts/package-release.sh).
core, net, remote, docs und db sind als Profile geloescht, ihre Messungen bleiben
hier als Geschichte stehen.

Windows-Groessen derselben Profile (PE, gestrippt):

| Profil | Bytes | Anzeige |
|---|---|---|
| base | 19493376 | 18,6 MiB |
| harness | 18404864 | 17,6 MiB |
| tools | 14189568 | 13,5 MiB |

scripts/test-tiers.sh prueft jetzt die vier Grenzen und laeuft gruen:
`118 checks, 0 failures` auf linux/amd64 gegen die gebauten Binaries
(harness 65, base 25, tools 17 je einzeln geprueft auf Windows).

Zwei Eigenheiten der Plattform, die der Test kennt: netstat und strace baut nur
Linux, sshd, mount, umount und netstat fehlen im Windows-Bau; init, crond und
syslogd entstehen auf beiden Zielen.

Wenn ein Verzeichnis beide Bauten haelt, nimmt test-tiers.sh die Linux-Binaries
(sonst haette ein lokaler Lauf die .exe durch WSL-Interop gestartet und waere an
der Laufzeit gescheitert).

## Paketplan: vier Schnitte (09.12.2026, acmesh-c28s)

Der Plan steht in `docs/design/pakete.md`. Drei Kandidaten neu gebaut, dazu sshd
aus privileged nach remote verschoben und keys in harness aufgenommen:

| Profil | Capabilities | Namen laut Bau | Bytes | Groesse |
|---|---|---|---|---|
| harness | files shell inspect fetch keys | 105 | 20467836 | 20,5 MB |
| base | files shell inspect fetch keys install accounts privileged remote daemons | 137 | 22323324 | 22,3 MB |
| tools | docs db | 15 | 14450812 | 14,5 MB |
| full | alles | - | 28536956 | 28,5 MB |

tools traegt 15 Namen: die 14 Konverter und sqlite3. Das ist die Gegenprobe, dass
docs und db vollstaendig in einem Binary aufgehen.

Alte Pakete: core 15966332, net 18923644, remote 21205116, docs 10420348,
db 7807100. Summe heute 102859496 Bytes in sechs Dateien, nach dem Schnitt
85778928 Bytes in vier, also 17080568 Bytes weniger Material.

Am gebauten Binary geprueft:

    base:    apk ja, ssh ja, sshd ja, init ja, crond ja, mount ja, certinfo ja,
             mkcert ja; sqlite3 nein, kuhl nein, md2pdf nein
    harness: certinfo ja, mkcert ja, verify ja; ip nein, apk nein, ssh nein,
             sshd nein, init nein
    tools:   sqlite3 ja, md2pdf ja, docx2md ja; ls nein, sh nein, cat nein

base plus tools waeren 36774136 Bytes und damit teurer als full mit 28536956
Bytes - der Grund, full zu behalten.

Gegenprobe fuer den Sandkasten mit Konvertern: `harness-tools` (keep-cap files
shell inspect fetch keys docs db) misst 26685564 Bytes (26,7 MB) mit 120 Namen.
Das ist kleiner als full (28,5 MB) und kleiner als harness plus tools als zwei
Binaries (34918648 Bytes, 34,9 MB), und es enthaelt kein apk, kein ssh, kein
sshd, kein init. full selbst traegt apk, ssh, sshd, init, crond, passwd, mount
und narwal - am gebauten Binary geprueft - und ist deshalb fuer einen Sandkasten
die falsche Wahl.

## Die Crypto-Gruppe (09.12.2026, acmesh-c28s)

`keys` traegt genau drei Namen: `certinfo`, `mkcert`, `verify`
(`internal/cmdlist/caps.go`, Abschnitt "keys (3)").

Stand vorher: sidecar hatte **nur certinfo** (ausdruecklich in seiner keep-Liste),
harness und distro keinen der drei. Der Grund war die Beschreibung der Gruppe -
"create certificates and keys" - und mkcert schreibt tatsaechlich: es legt eine
lokale CA an und traegt sie in den Trust Store ein. Das ist eine Systemaenderung,
also fiel die ganze Gruppe aus den Schnitten, die nichts ins System schreiben.

distro mit keys nachgemessen: **22126716 Bytes (22,1 MB), 133 Namen**.
keys kostet damit **122880 Bytes (123 KB)** gegenueber 22003836 Bytes ohne.
Am gebauten Binary antworten alle drei: `certinfo --help`, `mkcert --help` und
`verify --help`.

## Wie nah sind sich distro und sidecar (09.12.2026, acmesh-c28s)

Verglichen ueber die Namenslisten, die die gebauten Binaries bei einem
unbekannten Aufruf selbst drucken:

| | Namen | davon gemeinsam | Bytes |
|---|---|---|---|
| sidecar-base | 72 | 71 | 20795516 (20,8 MB) |
| distro (mit fetch) | 131 | 71 | 22003836 (22,0 MB) |

sidecar enthaelt also 71 der 131 Namen von distro; der einzige Name, den nur
sidecar hat, ist **certinfo** (Capability keys). Die 60 Namen, die nur distro
hat, sind: accounts (passwd, adduser, addgroup, del*), privileged (mount,
umount, mknod, losetup, blkid, setsid, dhclient, sshd), Daemons (init, crond,
syslogd, logger, logread, getty, login), die apk-Werkzeuge selbst (apkbuild,
apkguard, apkreport), gosh, und kleinere Dateiwerkzeuge (chown, cpio, dd,
readlink, realpath, truncate, split, seq, yes, tac, time, clear, more,
basename, dirname, md5sum, sha1sum, sha512sum, shasum, sum, uniq ...).

distro ohne fetch war 19591292 Bytes; mit fetch sind es 22003836, also
**2412544 Bytes (2,4 MB) teurer** - das ist der TLS-Anteil von curl und wget.

## Drei Grundpakete: harness, sidecar, full (09.12.2026, acmesh-c28s)

Gebaut mit `./scripts/build-bb.sh linux <profil>`, alle statisch verlinkt und
gestrippt:

| Profil | Bytes | Groesse | apk | ssh/scp |
|---|---|---|---|---|
| harness | 19804284 | 19,8 MB (18,9 MiB) | nein | nein |
| sidecar-base | 20795516 | 20,8 MB (19,8 MiB) | ja | nein |
| sidecar-kuhl (nur Messung) | 36175996 | 36,2 MB (34,5 MiB) | ja | nein |
| full | 28536956 | 28,5 MB (27,2 MiB) | ja | ja |

harness ist ein Capability-Schnitt, keine Handliste: `keep-cap files shell
inspect fetch`, vom Bau bestaetigt mit 101 Namen. Es fehlen apk (install), ssh,
scp, sshd, sendmail (remote), passwd, adduser (accounts), mount, mknod
(privileged), die Konverter (docs), narwal (containers), kuhl, gosh (scripts) und
die Daemons. Enthalten sind die neuen Werkzeuge, weil sie in den Capabilities
stehen: `yq --help` und `ss --help` und `tree --help` und `rg --help` antworten
alle, `apk --help` sagt "command is not present in akmesh: apk".

sidecar mit kuhl gerechnet: **36175996 Bytes, 15380480 Bytes (15,4 MB, 14,7 MiB) mehr als
sidecar-base** und damit ueber dem Hardlimit von 30000000. kuhl und kpm zusammen
kosten also fast eine zweite Sidecar-Basis.

harness-remote = harness + Capability remote, gemessen: **20562044 Bytes (20,6 MB),
757760 Bytes (0,76 MB) mehr** als harness, 106 Namen statt 101. Enthalten dann
ssh, scp, sshd, httpd, netcat und sendmail; belegt mit `--help` auf allen sechs
im gebauten Binary.

Welche Capability welches Netzwerk-Werkzeug traegt (aus `internal/cmdlist/caps.go`):

| Capability | Namen | im harness? |
|---|---|---|
| fetch | curl, wget, ping | ja |
| remote | ssh, scp, sshd, httpd, netcat, sendmail | nein |

## Sidecar-base mit und ohne rg (09.12.2026, acmesh-c28s)

Zwei neue Profile, gebaut mit `./scripts/build-bb.sh linux <profil>`:
`sidecar-base` (Diagnose plus apk, mit rg) und `sidecar-base-norg` (dasselbe
ohne rg). Beide enthalten kein kuhl, kpm, sqlite3 und keinen Konverter - die
kommen per `apk add` aus unserem Repo.

| Profil | Bytes | Anzeige |
|---|---|---|
| sidecar-base (mit rg) | 20795516 | 19,8 MiB statisch, gestrippt |
| sidecar-base-norg | 19660924 | 18,8 MiB statisch, gestrippt |

rg kostet **1134592 Bytes (1,1 MB)**, das sind 5,46 Prozent des groesseren
Baus. Beide bleiben weit unter dem Hardlimit von 30000000 Bytes. rg arbeitet,
belegt mit `./akmesh-profile-sidecar-base rg -n "root" /etc/passwd` (Treffer in
Zeile 1 und 12).

Inhalt in beiden: sh, echo, pwd, true, false, env, printenv, which, cat, ls, rm,
mkdir, mv, cp, chmod, touch, tee, cmp, stat, file, df, du, free, uname,
hostname, date, sleep, ps, kill, killall, pgrep, pkill, timeout, tracedeps,
grep, head, tail, wc, sort, tr, cut, sed, awk, diff, patch, sha256sum, base64,
find, xargs, nl, jq, yq, envsubst, tar, gzip, zstd, unzip, od, hexdump,
strings, tree, curl, wget, netcat, ping, certinfo, ip, ss, netstat, apk.
Dazu kommt strace, das der Verteiler ohne eigenes Zutun mitbringt.

Proben am gebauten Binary:

    $ printf 'a: 1\n' | ./akmesh-profile-sidecar-base yq '.a'
    1
    $ printf 'x=$HOME\n' | ./akmesh-profile-sidecar-base envsubst
    x=/root
    $ ./akmesh-profile-sidecar-base apk --help
    Usage: apk update | add PKG... | del PKG... | upgrade | info [PKG...] | ...
    $ ./akmesh-profile-sidecar-base rg --version
    rg: unrecognized flag --version          (der u-root-Wrapper kennt das Flag nicht)
    $ ./akmesh-profile-sidecar-base-norg rg --version
    Failed to run command: command is not present in akmesh: rg

Gegen sidecar-2 (35663996 Bytes) ist die Basis **14868480 Bytes (14,9 MB)
kleiner** und bringt apk mit.

## Sidecar-Profile gebaut und gemessen (09.12.2026, acmesh-c28s)

Drei Profile in `scripts/profiles/`, gebaut mit `./scripts/build-bb.sh linux <name>`,
Groessen aus der report-Zeile:

    kuhl            29098108 Bytes  (27,8 MiB)
    sidecar-1       32157820 Bytes  (30,7 MiB)
    sidecar-2       35663996 Bytes  (34,0 MiB)
    sidecar-all     43769980 Bytes  (41,7 MiB)   <- alles inklusive Runtime

Inhalt von sidecar-1 (Basis scripts/profiles/kuhl.txt plus): rg, jq, tee, cmp,
printenv, which, date, sleep, killall, pgrep, pkill, tar, gzip, unzip, od,
hexdump, strings. sidecar-2 zusaetzlich: curl, wget, netcat, ping, certinfo, ip,
netstat.

Probe an sidecar-2 (jedes Kommando einmal mit einem unbekannten Schalter
aufgerufen, "not present" gilt als fehlend):

    vorhanden: rg jq kuhl kpm sh sed awk tracedeps curl netcat ping certinfo
               netstat ip od strings tar unzip pgrep
    verweigert (richtig): apk sshd md2pdf pdf2md mount passwd docx2md
    $ ./akmesh-profile-sidecar-2 jq -n '{a:1}'      -> { "a": 1 }
    $ ./akmesh-profile-sidecar-2 kuhl -e 'console.log(1+1)'  -> 2
    $ ./akmesh-profile-sidecar-2 netstat -tln       -> LISTEN-Zeilen, u.a.
                                                       10.255.255.254:53

Abstand zur All-inclusive-Zeile: sidecar-1 26,5 Prozent, sidecar-2 18,5
Prozent, kuhl 33,5 Prozent. Der frueher notierte All-Wert 34472163 ist
veraltet (06.12.), heute sind es 43769980 Bytes.

Bauhinweis: alle drei Profile liegen ueber der harten Grenze von 30000000
Bytes, der Bau meldet das als Zeile `size: ... over the hard limit
(acmesh-94e.15)`, bricht aber nicht ab. Fuer sidecar ist die Grenze bewusst
nicht massgeblich (Entscheidung Martin, 09.12.2026).

## tes32.exe läuft auf Windows (09.12.2026, acmesh-eqng)

Der Startnachweis, der gestern fehlte. Die WSL-Interop war ausgefallen - die
binfmt-Registrierung `WSLInterop` fehlte in `/proc/sys/fs/binfmt_misc`, jede
.exe brach mit `Exec format error` ab, auch `cmd.exe`. Nach dem Eintragen von
`:WSLInterop:M::MZ::/init:PF` (Prüfschrift `/root/bin/wsl-interop.sh`):

    $ ./liveroot/usr/bin/tes32.exe --help | head -2
    tes reads the accessibility (UIA) tree of Windows windows and prints it as
    text. It reads dialogs, toasts, Excel and Word without a keyboard, ...
    exit 0

    $ ./liveroot/usr/bin/tes32.exe            # offene Fenster auflisten
    11 Zeilen, exit 0, darunter Taskbar und zwei Terminal-Fenster mit pid
    (WindowsTerminal.exe, pid=17028)

Damit ist belegt: das 32-Bit-Binary aus dem apk-Paket (`tes-0.0.10-r0`,
tes32.exe, 19216384 Bytes) startet unter dieser WSL-Interop und liest den
Fensterbaum. Der Befund zur Interop selbst steht im Skill `wsl2-alpine-host`.

## Die Schnitte als eigene Pakete (08.12.2026, acmesh-9io0)

Die offene Frage war der Zielpfad. Entschieden und gebaut: jedes Paket heisst
wie sein Programm, also akmesh-core, akmesh-docs, akmesh-net, akmesh-remote,
akmesh-db, und legt genau dieses Programm nach usr/bin. Damit liegen sie neben
/usr/bin/akmesh statt darauf; kein Paket ueberschreibt ein anderes, und
`apk add akmesh-db` neben dem vollen akmesh ist erlaubt.

Dafuer hat tree-from-release.sh einen vierten Parameter (AS): ein Cut-Archiv
enthaelt ein Programm namens "akmesh", und AS benennt es beim Einsortieren um
(genau ein Programm im Archiv, sonst bricht das Skript ab). Der Sammel-Workflow
erkennt die Cut-Assets an ihrem Suffix (-linux-amd64-db und so) und setzt
Paket- und Programmnamen daraus.

Im Index (linux/x86_64 und windows/x86_64), Groessen aus dem Index:

    akmesh          0.2.2-r0   S 12072617  I 28245998
    akmesh-core     0.2.2-r0   S  7335198  I 17309678
    akmesh-docs     0.2.2-r0   S  4503109  I 10444782
    akmesh-net      0.2.2-r0   S  8216706  I 19513326
    akmesh-remote   0.2.2-r0   S  8981782  I 21401582
    akmesh-db       0.2.2-r0   S  3547008  I  7823342

Lauf im apk-Repo 48182050261. Live aus Pages installiert:

    $ ./akmesh apk -p live3 -X https://gurucoyote.github.io/akmesh-apk/linux add akmesh akmesh-db akmesh-docs akmesh-core
    (1/4) Installing akmesh (0.2.2-r0)
    (2/4) Installing akmesh-db (0.2.2-r0)
    (3/4) Installing akmesh-docs (0.2.2-r0)
    (4/4) Installing akmesh-core (0.2.2-r0)
    OK: 121.7 MiB in 4 packages
    $ ls live3/usr/bin -> akmesh akmesh-core akmesh-db akmesh-docs
    $ ./live3/usr/bin/akmesh-db sqlite3 :memory: "select 7*6;" -> 42
    $ ./live3/usr/bin/akmesh-docs --version -> akmesh v0.2.2
    $ ./live3/usr/bin/akmesh-core ls / -> app, bin

Ein umbenanntes Binary bedient seine Befehle unveraendert; der Verteilertext
nennt weiter den Buildnamen (akmesh), nicht den Dateinamen.

## suntoad und remu im apk-Repo (08.12.2026, acmesh-5i75)

Beide in projects.txt aufgenommen, Lauf 48177194771 gruen. Lokal vorher mit einem
Wegwerfschluessel gebaut, dann live aus Pages installiert:

    $ ./akmesh apk -p liveroot2 -X https://gurucoyote.github.io/akmesh-apk/linux add suntoad remu
    (1/2) Installing suntoad (0.1.0-r0)
    (2/2) Installing remu (0.1.0-r0)
    OK: 210.2 MiB in 2 packages

Inhalt der Pakete:

    suntoad-0.1.0-r0.apk  46513453 Bytes, installiert 105517419
      usr/bin/st (50266272 Bytes), usr/bin/stocr (17182880), usr/bin/html2pdf (37937312)
    remu-0.1.0-r0.apk      2015978 Bytes, installiert 4710107
      usr/bin/remu (4681912 Bytes)

Das Paket heisst suntoad, die Befehle darin heissen st, stocr und html2pdf -
tree-from-release.sh hat das flache Archiv einsortiert. remu hat kein
Windows-Asset, deshalb steht es nur unter linux/x86_64 und linux/arm64;
suntoad steht auf beiden Plattformen. Probe: ./remu --help antwortet, st
startet (es kennt kein --version, ein unbekanntes Flag gibt die Usage).
