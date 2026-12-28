# Policy: was die Shell im Harness anfassen darf

Das ist der Grund, warum akmesh existiert. Ein Harness soll dem Agenten nicht
die echte Shell geben, sondern eine, in der die Regeln an einer Stelle gesetzt
und ohne Raten durchgesetzt werden.

## Wo die Regel sitzt

Die Regel sitzt nicht in den Befehlen, sondern im Kernel. Beim Start liest
akmesh die Datei aus `AKMESH_POLICY`, baut daraus eine Landlock-Regel und
wendet sie auf sich selbst an. Landlock ist eine Linux-Eigenschaft: ab diesem
Moment gilt die Regel fuer diesen Prozess und fuer jedes Kind, das er startet.

Das heisst:

- Ein Befehl, der eine Datei ausserhalb der Liste oeffnet, bekommt
  "permission denied" - vom Kernel, nicht von uns.
- Ein Kindprozess, den die Shell startet, erbt die Regel.
- Es gibt keinen Befehl, der die Regel umgehen kann, weil er sie nicht kennt.
- Wir muessen in keinem Werkzeug raten, welche Argumente wohl Pfade sind.

## Wie die Regel gesetzt wird: der Starter

Landlock beschränkt den Thread, der die Regeln anwendet, und alles, was danach
entsteht - nicht den ganzen Prozess. Die Go-Laufzeit hat beim Start von `main`
aber schon mehrere Threads. Regeln, die dort gesetzt werden, lassen diese
Threads unbeschränkt, und Arbeit, die auf ihnen landet, entkommt der Regel:
gemessen wurde `cat /root/x | head -1` 50 von 50 Malen erlaubt, derselbe Aufruf
ohne Pipe 30 von 30 Malen abgewiesen (acmesh-ztjc).

Deshalb setzt akmesh die Regeln in einem Starter, der sich selbst per `exec`
ersetzt:

- Stufe 0: `AKMESH_POLICY` ist gesetzt, nichts ist angewendet. Der Prozess
  startet sich selbst mit `AKMESH_CONFINING=1` neu.
- Stufe 1: Die Policy-Datei wird gelesen, die Regeln werden auf dem Thread
  angewendet, den `LockOSThread` festhält, dann ersetzt sich der Prozess wieder
  selbst, mit `AKMESH_CONFINED=<Policy-Pfad>` und dem Policy-Text in
  `AKMESH_POLICY_JSON`. `execve` verwirft alle anderen Threads.
- Stufe 2: der eigentliche Befehl. Er startet einthreadig und bereits
  eingesperrt; seine Laufzeit-Threads erben die Regeln. Die Variable allein
  genuegt nicht: ist der Prozess nicht wirklich eingesperrt, endet er mit
  Exit 1. Eine andere Policy innerhalb einer Policy geht wieder durch den Starter
  und gilt zusaetzlich zur ersten.

Der Start hängt in einem `init()` des Policy-Pakets, also vor `main` und vor
jedem Verteiler. Deshalb gilt er für das volle Binary, die geteilten Binaries
und jeden Einzel-Main zugleich, und es kommt kein Argument dazu: `argv` bleibt
der eigene Aufruf.

Was der Starter kostet: zwei zusätzliche `exec` je Aufruf (gemessen rund 11 ms
pro Befehl, siehe docs/measurements.md). Das ist der Preis dafür, dass die
Grenze nicht von der Thread-Laune der Laufzeit abhängt.

Wird das Policy-Paket in ein fremdes Programm eingebunden (etwa remu als
Bibliothek), startet es dieses Programm selbst neu; die Policy muss dann wie
beim Binary als Datei unter `AKMESH_POLICY` liegen. Dieser Fall ist nicht
geprüft: remu war auf dem Messrechner nicht installiert.

## Die Datei

```json
{
  "version": 1,
  "read": ["/work/readonly"],
  "write": ["/work/out"],
  "exec": ["/work/bin"],
  "network": ["example.com", "*.testbild.tv:443"],
  "system_access": true
}
```

- `read`: Pfade, die gelesen und aufgelistet werden duerfen. Ein Ordner gilt
  fuer alles darunter.
- `write`: Pfade, die geaendert werden duerfen. Schreiben schliesst Lesen ein.
- `exec`: Pfade, deren Programme gestartet werden duerfen.
- `network`: Hosts, die curl und wget erreichen duerfen, als `host` oder
  `host:port`; ein fuehrendes `*.` erlaubt eine Domain mit allen Unterdomains.
  Eine leere Liste sperrt das Netz ganz.
- `system_access`: erlaubt Lesen und Ausfuehren von /usr, /bin, /sbin, /lib,
  /etc/ld.so.cache und den wenigen Geraeten, die ein Programm zum Starten
  braucht, dazu Schreiben nach /dev/null und /dev/tty. Standard ist true. Ohne das kann kein Programm starten.
- `version`: muss 1 sein.

Unbekannte Felder werden abgelehnt, relative Pfade werden abgelehnt, und eine
Datei ohne read und write wird abgelehnt. Ein Tippfehler soll nicht still mehr
oeffnen als gedacht.

## Fehlverhalten ist geschlossen

Wenn `AKMESH_POLICY` gesetzt ist und die Datei nicht lesbar, nicht gueltig oder
nicht durchsetzbar ist, beendet sich akmesh mit Exit 1 und einer Meldung. Es
laeuft nicht ungeschuetzt weiter. Das ist die einzige vertretbare Richtung.

Ohne `AKMESH_POLICY` ist akmesh ein normaler Busybox-Ersatz ohne Regeln.

## Nachsehen und pruefen

    akmesh policy                    # was gilt, Exit 0 wenn durchgesetzt
    akmesh policy --check /etc/shadow # versucht wirklich zu lesen

`policy` zeigt die Datei, die Aufzaehlung der Pfade und die Kernel-Version
(Landlock ABI). `--check` macht einen echten Leseversuch in diesem Prozess: Exit
0 heisst erlaubt, Exit 1 heisst verweigert.

## Die Shell

`akmesh sh` (auch als `gosh` erreichbar) ist mvdan/sh als Bibliothek, also eine
POSIX-nahe Shell mit den gewohnten Dingern: Variablen, Arithmetik, Pipes,
Umleitungen, `&&`, `||`, Funktionen, `case`, `for`. Sie ersetzt die u-root-gosh
und ist dabei kleiner, weil die Zeilenbearbeitung nicht mitkommt.

Die Shell prueft selbst nichts. Sie braucht es auch nicht: die Regel gilt schon,
bevor sie den ersten Befehl liest. Ein `cat /etc/shadow` scheitert also nicht,
weil wir `cat` besonders behandeln, sondern weil der Kernel das Oeffnen
verweigert.

## Windows

Landlock gibt es nur unter Linux. Auf Windows laesst sich dieselbe Regel heute
nicht durchsetzen. Deshalb gilt: ist `AKMESH_POLICY` gesetzt, verweigert das
Windows-Binary den Dienst mit Exit 1 und der Meldung, dass eine Dateisystem-Policy
dort nicht durchgesetzt werden kann. Eine Attrappe, die so tut als ob, waere
schlimmer als eine ehrliche Absage. Ticket `acmesh-94e.3` haelt den Weg ueber
Job Objects und eingeschraenkte Token fest.

## Grenzen, die man kennen muss

- Die Regel gilt fuer den Prozessbaum, nicht fuer das ganze System. Ein Prozess
  ausserhalb der Shell sieht die Regel nicht. Der Harness muss den Agenten also
  durch akmesh laufen lassen, nicht daneben.
- Netz wird auf Host-Ebene geprueft, in curl und wget, nicht im Kernel. Landlock
  kann nur Ports, keine Namen. Ein Programm, das selbst Sockets oeffnet, ist
  damit nicht gebunden; das waere eine eigene Stufe (Landlock-Netz oder
  Namespaces).
- `kill` und `ps` sind nicht eingeschraenkt. Wer Signale schicken darf, ist eine
  andere Frage als wer Dateien lesen darf.
- Ein Pfad, der beim Start nicht existiert, wird uebersprungen und gemeldet. Ein
  spaeter angelegter Ordner ist damit nicht erlaubt, bis der Prozess neu startet.

## Nachweis

Getestet mit der Testbatterie (scripts/test-akmesh.sh), Linux:

- policy meldet Exit 0 und nennt die Datei.
- Lesen in /work: erlaubt und liefert den Inhalt.
- Lesen von /etc/hostname: verweigert.
- Schreiben ausserhalb: verweigert, die Datei entsteht nicht.
- Schreiben innerhalb: erlaubt.
- curl auf example.com bei leerer Netzliste: Exit 1 und
  "does not allow network access".
- Kaputte Policy: Exit 1, kein ungeschuetzter Lauf.
- Auf Windows: Policy gesetzt ergibt Exit 1 mit Begruendung.

Nach dem Starter (07.12.2026, volles Binary, dieselbe Policy-Datei):

- `sh -c 'cat <verboten> | head -1'`: 50 von 50 Malen verweigert, ohne den Fix
  50 von 50 Malen erlaubt.
- Derselbe Aufruf ohne Pipe: 30 von 30 Malen verweigert.
- Verschachtelt (`sh -c 'sh -c "cat <verboten>"'`): verweigert, Exit 1.
- Der Verteiler selbst (`akmesh ls /root`): "permission denied", Exit 2.
- `policy --check`: erlaubter Pfad Exit 0, verbotener Exit 1.
- Der Go-Test internal/policy/landlock_enforcement_test.go fährt 20 Pipelines
  am Kind und ist ohne den Fix rot.

Dazu Go-Tests: Policy-Parsing samt Ablehnung von Tippfehlern, relative Pfade,
falsche Version; Host-Abgleich mit Ports und Wildcard; fehlende Policy sperrt
nichts; kaputte Datei setzt nichts.
