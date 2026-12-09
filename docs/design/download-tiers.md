# Downloads nach Fähigkeit, nicht nach Größe

Stand 09.12.2026: Der Paketschnitt ist entschieden, vier Pakete, siehe
`docs/design/pakete.md` (acmesh-c28s). Dieses Dokument bleibt die Begründung des
Mechanismus - Capabilities, `keep-cap`, ein Befehl mit genau einer Klasse - und
die alten sechs Profile sind darin nur noch Geschichte.

Stand 06.12.2026, Plan. Bisher gibt es einen Download: das volle Binary mit
152 Befehlen. Die Messung (docs/measurements.md, Abschnitt "Download-Profile")
zeigt, dass die Größe die Staffelung nicht begründet: voll liegt 4 MB über
"Kern plus Netz". Die Staffelung muss also aus Fähigkeiten kommen - was ein
Agent damit tun kann, nicht wie viele Bytes es kostet.

## Der Grundsatz

Ein Download ist eine Aussage darüber, was ein Harness seinem Agenten gibt.
Also gilt: je Download genau eine Risikoklasse mehr, und nichts, was still
dazukommt. apk ist der klarste Fall: wer apk hat, kann sich alles nachinstallieren
und die Auswahl ist wertlos. Es gibt aber keinen anderen Weg ins System - es wird
kein Image verteilt, also ist der tar.gz-Download der einzige Verteilerweg.
Deshalb steht apk genau einmal: in akmesh-full, und nur dort.

## Die Fähigkeitsklassen

Aus der Tabelle in internal/cmdlist, eine Klasse je Befehl:

    files        lesen, schreiben, Text (die heutige Gruppe files, 65 Namen)
    db           sqlite3 - Datenbanken oeffnen und schreiben (1 Name)
    shell        sh, gosh
    inspect      Prozesse und System ansehen: ps, pkill, free, df, du, uname
    install      apk, apkbuild, apkguard, apkreport - installiert fremden Code
    accounts     passwd, su, mkpasswd, adduser, addgroup, deluser, delgroup
    privileged   mount, umount, mknod, losetup, blkid, ip, dhclient, setsid
    fetch        curl, wget, ping, netcat, netstat - holen, messen und einen Port
                 pruefen, ohne Login
    remote       ssh, scp, httpd, sendmail - Login, Dienst, Post
    docs         die 14 Konverter (fremde Eingabe parsen, fremdes Format schreiben)
    containers   narwal
    scripts      kuhl, kpm
    daemons      init, getty, login, crond, syslogd, logger, logread

Drei Regeln dazu:

- Die Klasse steht in derselben Tabelle wie die Gruppe, und ein Test verlangt für
  jeden gebauten Namen eine Klasse. Ein neuer Befehl ohne Klasse bricht den Bau -
  fail closed, wie bei der Policy.
- Ein Download ist eine Allowlist: er nennt die Klassen, die er enthält. Was
  niemand nennt, ist nicht drin. Eine Verbotsliste wäre das Gegenteil.
- Daemons sind der Teil, der akmesh zu einem kleinen System macht, und ein
  Harness braucht sie nie. Sie stehen deshalb nur im vollen Paket: dort sind sie
  erreichbar, ohne dass ein Betriebs-Download sie mitbringt.

## Die Downloads

    akmesh-core      files, shell, inspect                      92 Namen
    akmesh-net       core + fetch                               96 Namen
    akmesh-remote    net + remote + privileged                 109 Namen
    akmesh-docs      docs (nur die Konverter)                   14 Namen
    akmesh-db        db (nur sqlite3)                            1 Name
    akmesh-full      alles, inklusive apk und Daemons;
                     ohne kuhl und kpm (eigene Projekte)       150 Namen

Die Zahlen sind aus der Tabelle gezaehlt, nicht geschaetzt:
`cap:files` 64, `cap:inspect` 26, `cap:shell` 2, `cap:fetch` 4, `cap:remote` 5,
`cap:privileged` 8, `cap:docs` 14.

core enthält bewusst kein install, kein accounts, kein privileged,
kein fetch, kein remote, kein docs. Damit kann ein Agent Dateien und Text
bearbeiten, in einer Shell rechnen, Prozesse ansehen - und nichts nachladen,
sich nicht anmelden, nichts mounten, nichts am Host schalten.

akmesh-docs ist der Nachlade-Binary aus Martins Vorgabe: die 14 Konverter
(any2md, pdf2md, docx2md, epub2md, rtf2md, html2md, pdf2html, epub2html,
md2txt-l, md2pdf, md2docx, md2epub, html2docx, html2epub) als eigenes Paket,
weil sie fremde Formate parsen und weil ein Harness, das nur liest, sie nicht
braucht.

akmesh-full bleibt als vollständiges Binary für die Batterie und für Leute, die
alles wollen; es ist die Referenz, gegen die die kleineren geprüft werden.

## Das Dockerfile im vollen Paket

Das volle Paket bringt ein Dockerfile mit, das aus dem Binary ein Abbild macht -
ohne Klon, ohne Netz zur Bauzeit ausser dem Abholen der Basis:

    tar xzf akmesh-<version>-linux-amd64.tar.gz
    cd akmesh-<version>-linux-amd64
    podman build -t akmesh:<version> .
    podman run --rm akmesh:<version> ps

Gebaut wird zweistufig: eine alpine-Basis erzeugt den Baum (Symlinks aus den
Namen, die das Binary selbst nennt, die paar Dateien unter /etc, den CA-Bund),
das Ergebnis ist FROM scratch. Das geht nur, weil die Downloads statisch linken;
deshalb baut das Release mit CGO_ENABLED=0.

Gemessen (06.12.2026, podman, linux/amd64): voll statisch gestrippt 22,9 MB
(23969916 Bytes), das Abbild daraus 24,2 MB, 152 Namen in /bin, curl gegen
https liefert 200 - der CA-Bund ist also im Abbild.

## Die Daemons, und wie man sie bekommt

Die Gruppe services sind sieben Namen, die akmesh zu einem kleinen System machen:

- init: PID 1, liest /etc/inittab und betreut Prozesse (sysinit, wait, once,
  respawn, shutdown)
- getty: bedient ein Konsolengerät
- login: fragt Benutzer und Passwort und startet die Login-Shell mit /etc/profile
- crond: führt Zeitpläne aus /etc/crontabs aus
- syslogd: sammelt Meldungen auf /dev/log
- logger: schreibt eine Meldung in diesen Socket
- logread: liest den Ringpuffer

Sie wirken nur, wenn jemand sie als System startet - init als PID 1, der Rest
von init gestartet. In einem Download sind sie tote Namen, bis das passiert.

Bekommen tut man sie über akmesh-full; die Betriebs-Downloads (core, net,
remote, docs, db) kennen sie nicht. Wer ein Abbild bauen will, nimmt
scripts/make-image.sh - dieses Abbild wird aber nicht verteilt, es entsteht
lokal.

## Wo apk lebt: genau einmal, im vollen Download

Es wird kein Image verteilt. akmesh:latest wird zwar gebaut
(scripts/make-image.sh), aber niemand kann es ziehen - der tar.gz-Download ist
der einzige Weg, das Werkzeug auf ein System zu bekommen. Ohne apk in einem
Download gäbe es keinen Bootstrap.

Deshalb: apk, apkbuild, apkguard und apkreport liegen ausschliesslich in
akmesh-full. core, net, remote und docs kennen sie nicht, und ein Test am
gebauten Binary haelt das fest. Der Bootstrap-Weg ist damit:

    tar xzf akmesh-<version>-linux-amd64.tar.gz
    ./akmesh apk add --root ./rootfs busybox   (als root)

akmesh-full ist damit nicht nur die Referenz fuer die Batterie, sondern der
Einsteiger-Download. Die kleineren Pakete sind fuer den Betrieb: sie koennen
nichts nachladen, und das ist ihr Punkt.

Dasselbe gilt fuer das Image: es behaelt alles inklusive apk und services, weil
dort die Auswahl eine Frage des Abbilds ist und nicht des Downloads.

## Umsetzung (Stand 06.12.2026, gebaut)

1. Fähigkeitsklasse je Befehl: internal/cmdlist/caps.go, 152 Einträge.
   TestEveryCommandHasCapability prüft beide Richtungen (jeder Befehl hat eine
   Klasse, und keine Klasse nennt einen Befehl, den die Gruppentabelle nicht
   kennt). TestTheDownloadCutHolds hält die Grenze von core und net fest.
2. Profile lesen `keep-cap` und `exclude-cap`; cmdlisttool nimmt `cap:<id>` und
   vereinigt Gruppen und Klassen. Ein Schreibfehler bricht den Bau (Exit 2),
   keep-cap zusammen mit exclude oder keep auch - eine Allowlist und eine
   Verbotsliste nebeneinander wären zweideutig.
3. Profile: scripts/profiles/harness.txt, base.txt, tools.txt, full.txt. Jedes ist
   eine Allowlist, ein neuer Befehl kommt also nur mit ausdrücklicher Klasse
   hinein.
4. Release: .github/workflows/release.yaml baut vier Profile mal drei
   Plattformen (harness, base, tools, full auf linux/amd64, linux/arm64,
   windows/amd64), dazu einen Lauf, der die Schnitte baut und die Grenzen
   am Binary prüft. Gepackt wird von scripts/package-release.sh, damit Workflow
   und lokaler Lauf dieselben Schritte gehen; die Pakete heißen
   akmesh-<version>-<os>-<arch>[-profil], wobei der Download ohne Zusatz base
   ist, und das Binary darin immer akmesh.
5. Messung: siehe docs/measurements.md, Abschnitt "Download-Profile".
   Lokal heissen die Profil-Binaries akmesh-profile-<profil>, damit sie nicht
   mit den Split-Binaries akmesh-docs/-net/-shell/-write kollidieren; im Paket
   heisst das Binary immer akmesh (scripts/package-release.sh).
6. sqlite3 liegt in der eigenen Klasse db. Am 06.12.2026 stand es nur in full
   (die Engine war in den kleinen Downloads der groesste Einzelposten); seit dem
   08.12.2026 hat es ein eigenes Profil (scripts/profiles/db.txt, acmesh-usxd,
   Wunsch Martin). Es kostet 7,4 MiB (7807100 Bytes) statisch und gestrippt auf
   linux/amd64, gemessen mit `keep-cap db`. Kein anderes Profil nennt keep-cap
   db, deshalb faellt das Kommando aus core, net, remote und docs heraus, ohne
   dass dort eine Zeile geaendert werden muss.
7. Grenztest am gebauten Binary: scripts/test-tiers.sh - core darf apk, ssh,
   mount, passwd, curl und die Konverter nicht kennen, net darf curl aber nicht
   ssh oder apk, remote darf ssh und mount aber nicht apk, docs nur die
   Konverter, db nur sqlite3 (kein ls, cat, sh, curl, apk), und full trägt apk
   und die Daemons.
