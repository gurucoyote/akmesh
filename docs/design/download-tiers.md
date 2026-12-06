# Downloads nach Fähigkeit, nicht nach Größe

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
    shell        sh, gosh
    inspect      Prozesse und System ansehen: ps, pkill, free, df, du, uname
    install      apk, apkbuild, apkguard, apkreport - installiert fremden Code
    accounts     passwd, su, mkpasswd, adduser, addgroup, deluser, delgroup
    privileged   mount, umount, mknod, losetup, blkid, ip, dhclient, setsid
    host         wsl-init, wsl-delete, wsl-list, wsl-default, wslconf
    fetch        curl, wget, ping, netstat - holen und messen, ohne Login
    remote       ssh, scp, httpd, netcat, sendmail - Login, Dienst, Post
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
- Daemons stehen in keinem Download. Sie gehören in ein Image, das sie
  supervidiert.

## Die Downloads

    akmesh-core      files, shell, inspect                     94 Namen
    akmesh-net       core + fetch                              ~98 Namen
    akmesh-remote    net + remote + privileged                ~111 Namen
    akmesh-docs      docs (nur die Konverter)                   14 Namen
    akmesh-full      alles ausser daemons, inklusive apk      ~145 Namen

core enthält bewusst kein install, kein accounts, kein privileged, kein host,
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

## Umsetzung in Schritten

1. Fähigkeitsklasse je Befehl in internal/cmdlist, plus Test, der Vollständigkeit
   verlangt (RED: Test schlägt fehl, GREEN: Tabelle ergänzt).
2. `--exclude-cap`/`keep-cap` im Profil-Lesen von scripts/build-bb.sh, über
   cmdlisttool (das Werkzeug bekommt die Klassen, nicht das Skript).
3. Profile scripts/profiles/core.txt, net.txt, remote.txt, docs.txt als
   Allowlists; build-bb.sh prüft, dass ein Download ohne allowlist nicht baut.
4. Release-Matrix in .github/workflows/release.yaml: die vier Downloads mal drei
   Plattformen, jedes Paket mit SHA256SUMS.
5. Messung je Download (report-Zeile) in docs/measurements.md, dazu die
   Befehlszahl aus dem Binary selbst (`./akmesh-<profil> gibtsnicht`).
6. Ein Test, der die Grenze festhält: core darf apk, ssh, mount, passwd und die
   Konverter nicht kennen - geprüft am gebauten Binary, nicht am Profil.
