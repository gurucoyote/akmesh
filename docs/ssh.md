# ssh und scp

Stand 18.11.2026, Ergänzung 03.12.2026. Beide sind eigene Werkzeuge in internal/tools, gebaut auf
golang.org/x/crypto/ssh, und auf beiden Zielen enthalten. Die alte ssh aus
u-root ist raus.

## Warum ersetzt

Die u-root-ssh konnte keinen Port aus der Konfiguration, hatte kein -p, und der
Exit-Status des entfernten Befehls kam nicht an: `ssh host 'exit 7'` endete mit
Exit 0 und schrieb stattdessen eine Zeile mit Zeitstempel. Für einen Agenten ist
das die schlimmste Sorte Fehler, weil ein `ssh host 'test -f datei'` immer wie
Erfolg aussieht.

## Non-interactive

Das ist der Punkt, auf den es bei Agenten ankommt:

- Ist stdin kein Terminal, wird kein PTY angefordert und kein Passwort gefragt.
  Fehlt ein brauchbarer Schlüssel, ist das ein Fehler mit Exit 255, keine
  Rückfrage.
- BatchMode ist dann der Standard; `-o BatchMode=yes` setzt es auch bei einem
  Terminal.
- Der Exit-Status des entfernten Befehls ist der Exit-Status von ssh.
- stdin wird durchgereicht, also `cat datei | akmesh ssh host 'cat > ziel'`.
- Auf stderr landet nur, was wirklich eine Meldung ist, ohne Zeitstempel.

Belegt:

    akmesh ssh -p 2222 -i key root@127.0.0.1 'exit 7'   -> Exit 7
    akmesh ssh -p 2222 -i key root@127.0.0.1 'test -f /etc/hostname' -> Exit 0
    echo x | akmesh ssh -p 2222 -i key root@127.0.0.1 'cat'         -> x

## Sprungrechner

`-J [user@]host[:port][,...]` und `-o ProxyJump=...` erreichen Ziele hinter einem
Bastion, auch als Kette; `-o ProxyJump=none` hebt einen Eintrag aus
~/.ssh/config auf. Der erste Hop wird direkt verbunden, jeder weitere und das Ziel
ueber die Verbindung davor (`Dial` plus `NewClientConn`). Jeder Hop bekommt seinen
eigenen Benutzer, aber dieselben Anmelde- und Host-Key-Regeln wie das Ziel, und
sein Host-Key wird unter dem Namen des Hops geprueft. Scheitert es, nennt die
Meldung den Hop (acmesh-lyd0.3). Nicht enthalten: ProxyCommand, ControlMaster.

## Abbruch

Strg-C oder SIGTERM an `akmesh ssh` beendet das laufende Kommando auf der
Gegenseite: die Shell schickt SIGTERM an das Remote-Kommando, wartet 5 Sekunden
und schneidet dann die Verbindung ab (SIGKILL plus Close). Der Status ist 130 bei
Strg-C und 255 bei jedem anderen Abbruch, wie bei OpenSSH. Ohne Abbruch bleibt der
Remote-Status der Prozessstatus (acmesh-lyd0.4).

## Schalter

    -p PORT         Port (auch host:port im Ziel)
    -l USER         Benutzer
    -i KEY          Schlüssel, mehrfach möglich
    -o Key=Value    Port, User, IdentityFile, StrictHostKeyChecking=no|accept-new,
                    UserKnownHostsFile, BatchMode, ConnectTimeout
    -J [user@]host[:port][,...]  Sprungrechner, auch als Kette
    -F FILE         Konfigurationsdatei (Standard ~/.ssh/config)
    -t / -T         Terminal erzwingen / keins
    -v              ausführlich

## Anmeldung

Reihenfolge wie bei OpenSSH: ssh-agent, dann die genannten Schlüssel (-i,
IdentityFile), dann die Standardschlüssel (~/.ssh/id_ed25519, id_ecdsa, id_rsa),
dann das Passwort, dann keyboard-interactive mit demselben Passwort. Der Agent
wird über SSH_AUTH_SOCK gefunden und nur benutzt, wenn kein Schlüssel ausdrücklich
genannt ist (IdentitiesOnly-Verhalten, acmesh-lyd0.1). Eine Passphrase für eine
verschlüsselte Schlüsseldatei wird weiterhin nicht abgefragt; ein solcher
Schlüssel wird mit Hinweis übersprungen. `-v` nennt am Ende, welche Methode
gegriffen hat.

Aus der Konfiguration gelesen werden HostName, Port, User, IdentityFile,
StrictHostKeyChecking, UserKnownHostsFile und ConnectTimeout. Unbekannte
Schlüssel werden ignoriert, nicht als Fehler behandelt.

known_hosts wird streng geprüft. Fehlt die Datei, ist das ein Fehler; für einen
ersten Kontakt gibt es `-o StrictHostKeyChecking=no` oder
`-o StrictHostKeyChecking=accept-new`.

Korrektur 03.12.2026: accept-new wird derzeit wie "no" behandelt
(InsecureIgnoreHostKey) und schreibt nichts.

`StrictHostKeyChecking=accept-new` ist seit acmesh-lyd0.2 ein eigener Modus: beim
ersten Kontakt wird der Host-Key gelernt und als eine Zeile an die erste
beschreibbare known_hosts-Datei angehängt (Datei 0600, O_APPEND, Verzeichnis wird
angelegt, bestehende Zeilen bleiben unberührt); OpenSSH-artig meldet stderr
"ssh: learned host key for ...". Beim nächsten Kontakt zählt der gespeicherte
Eintrag und es wird nichts geschrieben. Weicht der Key ab, bricht die Verbindung
mit Hinweis auf `ssh-keygen -R` ab, statt still zu überschreiben. Fehlt die
known_hosts-Datei im strengen Modus, nennt die Meldung jetzt accept-new als
Ausweg.

Zweiter Befund derselben Prüfung: ein `User` aus ~/.ssh/config kam nie an,
weil applyDestination vorher immer einen Benutzer setzte. Behoben in
acmesh-lyd0.5: sshOptions hat jetzt ein Feld `userSet`, das nur bei echter Angabe
durch -l, -o User oder user@host gesetzt wird; der Standardbenutzer kommt erst
nach dem Lesen der Konfiguration. Bei scp setzt jeder Zielhost den Benutzer neu,
damit kein Benutzer vom vorigen Host mitwandert. Belegt mit zwei Prüfungen in
scripts/test-ssh.sh (Konfiguration gewinnt gegen den Standard, die
Kommandozeile gewinnt gegen die Konfiguration) und vier Unit-Tests.

## scp

Eigene Umsetzung des scp-Protokolls über dieselbe Verbindung, also dieselben
Schalter und dieselbe Konfiguration. Auf der Gegenseite genügt das scp, das bei
OpenSSH dabei ist.

    akmesh scp -P 2222 -i key datei.txt root@host:/tmp/
    akmesh scp -r -P 2222 -i key ordner root@host:/tmp/
    akmesh scp -P 2222 -i key root@host:/tmp/datei.txt ./ziel/

- `-P` ist der Port wie bei OpenSSH scp. `-p` erhält Modus, Änderungs- und
  Zugriffszeit, in beide Richtungen und auch rekursiv.
- `-r` überträgt Bäume in beide Richtungen.
- `-i`, `-o`, `-F`, `-v` wie bei ssh.
- Ein Pfad mit Doppelpunkt vor dem ersten Schrägstrich ist entfernt:
  `host:datei`, `user@host:datei`.
- Von entfernt nach entfernt geht nicht; die Meldung sagt, dass die Kopie über
  diese Maschine laufen soll.

Nicht enthalten, mit Grund:

- `-C` (Kompression): Die Kompression von OpenSSH sitzt im SSH-Transport, nicht
  im scp-Protokoll. golang.org/x/crypto/ssh kann sie nicht aushandeln
  (supportedCompressions enthält nur "none"). Deshalb lehnt der Befehl mit
  einer Meldung ab, statt still unkomprimiert zu übertragen.
- Fortsetzen: Das ist kein scp-Schalter, auch OpenSSH scp kennt keins (-c ist
  dort die Chiffre). Wer fortsetzen will, nimmt rsync oder das reget in sftp.
  Ein eigener sftp-Client wäre ein eigenes Stück Arbeit, nicht ein Schalter.

Belegt für -p: eine Datei mit Zeitstempel 2020-01-02 wird hochgeladen und
kommt mit genau diesem Zeitstempel an, in beide Richtungen; ein Modus 600 bleibt
600; rekursiv bleiben die Zeiten der Kinder erhalten. Ohne -p bekommt die Kopie
die aktuelle Zeit, wie bei OpenSSH.

## Nachweis

scripts/test-ssh.sh startet einen echten sshd auf einem freien Port mit eigenem
Hostschlüssel und eigenem Client-Schlüssel und prüft 15 Fälle: Ausgabe,
mehrzeilige Ausgabe, Remote-Exitcode, test -f wahr und falsch, stdin-Pipe,
unbekannter Host ohne Freigabe (Exit 255), Upload, Inhalt, rekursiver Upload,
Download, Inhalt, rekursiver Download.

Ergebnis: 15 Prüfungen, 0 Fehler, mit akmesh (Linux) und mit akmesh.exe
(Windows). Der Windows-Lauf funktioniert, weil das Skript in das Arbeitsverzeichnis
wechselt und den Schlüssel relativ angibt; ein Windows-Binary kann einen
Linux-Pfad wie /tmp/... nicht öffnen, einen relativen Namen im gemeinsamen
Verzeichnis schon.

## Größe

akmesh 11.350.140 Bytes (10,82 MiB), akmesh.exe 11.378.688 Bytes (10,85 MiB).
Gegenüber der u-root-ssh sind das 20.480 Bytes weniger, obwohl scp neu
dazugekommen ist: x/crypto war durch die alte ssh schon im Binary.

## Vier Lücken und der Beschluss vom 03.12.2026

Ein Vergleich mit understudy (Ansible-Engine in Go,
github.com/giraffesyo/understudy, Apache-2.0, Commit 176cd52) hat vier Dinge
gefunden, die dort gelöst sind und hier fehlen. Sie liegen als Epic acmesh-lyd0
mit vier Aufgaben im Tracker:

- acmesh-lyd0.1 - ssh-agent und keyboard-interactive anbieten. Heute nur
  Datei-Schlüssel und Passwort; Server mit PasswordAuthentication no oder ein per
  ssh-add geladener Schlüssel sind nicht erreichbar.
- acmesh-lyd0.2 - echtes accept-new, Host-Keys lernen und known_hosts schreiben
  (dazu der User-Befund oben).
- acmesh-lyd0.3 - ProxyJump über -J und -o ProxyJump, auch als Kette.
- acmesh-lyd0.4 - laufendes Kommando abbrechen: Signal, Frist, SIGKILL; scp folgt
  in einem eigenen Schritt.

Beschluss: Alle vier werden in akmesh neu geschrieben, nicht aus understudy
kopiert. understudy dient nur als Inspiration und als Beleg dafür, dass und wie
das Verhalten geht; die zugehörigen Dateien und der Commit stehen in den Tickets.
Damit entstehen keine Pflichten aus der Apache-2.0-Lizenz von understudy (kein
Lizenztext, kein Copyright-Vermerk, kein docs/third-party), weil keine Zeile
übernommen wird. Wer später doch Code übernimmt, muss das hier ändern: dann
kommt der Apache-Text samt Copyright-Zeile und Änderungskennzeichnung dazu.

## sshd (acmesh-ws19, 07.12.2026)

Ein eigener Server in internal/sshd, gebaut auf golang.org/x/crypto/ssh, Linux-only
wie mount: er startet Prozesse unter einem Benutzerkonto, und fuer Windows gaebe
es kein PTY. Er laeuft im Vordergrund unter dem, was ihn startet; kein Daemon,
keine Spuren auf dem Host (AGENTS.md).

Kein Windows-sshd (Entscheidung Martin 07.12.2026): geprueft wurde, ob ein
Projekt das schon loest (remu) - dort ist ConPTY nur geplant
(planning/windows-port.md), nicht gebaut; gebraucht wuerde eine Bibliothek wie
github.com/aymanbagabas/go-pty, weil Go selbst kein PseudoConsole-Attribut
kennt. Das bleibt draussen: Windows bekommt weiterhin nur die Client-Seite
(ssh, scp), und ein Windows-Server waere ohne Landlock ohnehin ein offenes
Fenster.

    akmesh sshd [-d] [-p PORT] [-h HOSTKEY] [-o OPTION]...

- Anmeldung nur per Schluessel, aus ~/.ssh/authorized_keys des angemeldeten
  Benutzers (Pfad ueber AuthorizedKeysFile=%h/.ssh/authorized_keys aenderbar,
  %h und %u werden ersetzt). Passwort-Auth gibt es nur, wenn sie per
  -o PasswordAuthentication=yes ausdruecklich eingeschaltet wird; auch dann
  antwortet der Server mit einer Absage, weil er keine Passwoerter prueft.
- Die Sitzung laeuft mit uid, Gruppen, Heimatverzeichnis und Umgebung des
  angemeldeten Benutzers, nicht mit denen des Servers. Ohne root nimmt der
  Server nur Anmeldungen seines eigenen Kontos an.
- command="...", from="..." und andere einschraenkende Optionen in
  authorized_keys setzt der Server nicht um. Ein Schluessel damit wird
  abgelehnt, statt ohne die Einschraenkung zu gelten.
- Die Datei und die Verzeichnisse darueber duerfen niemand anderem gehoeren und
  fuer niemand anderen schreibbar sein, wie bei OpenSSH; -o StrictModes=no
  schaltet die Pruefung ab.
- Kein Sonderfall fuer root, kein SFTP-Subsystem (Entscheidung 07.12.2026):
  eine subsystem-Anfrage wird abgelehnt und im -d-Protokoll mit Namen genannt.
  scp von OpenSSH braucht deshalb -O (altes Protokoll); der Client von akmesh
  spricht es ohnehin.
- Hostkey: -h HOSTKEY, Vorgabe /etc/ssh/ssh_host_ed25519_key. Fehlt die Datei,
  wird einmal ein ed25519-Schluessel erzeugt, mit 0600 geschrieben und mit
  Fingerprint auf stderr gemeldet - ein neuer Fingerprint bricht known_hosts,
  das muss man sehen.
- Sitzungen: exec und shell laufen ueber die Login-Shell des Benutzers
  (/etc/passwd, Rueckfall /bin/sh); ohne pty-req sind stdin/stdout/stderr der
  Kanal (stderr getrennt), mit pty-req gibt es ein PTY samt window-change.
  Der Exit-Status des Kommandos geht als exit-status zurueck.
- Umgebung: env-Anfragen werden abgelehnt, wie OpenSSH mit leerem AcceptEnv.

Belegt mit scripts/test-ssh.sh (46 Pruefungen, 0 Fehler): Exit-Status 7 ueber
den eigenen Client und 3 ueber OpenSSH, stdin-Durchreichung, PTY (/dev/pts),
fremder Schluessel wird mit 255 abgewiesen, scp ohne -O scheitert mit 255,
mit -O kommt die Datei an.
