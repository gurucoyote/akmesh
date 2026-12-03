# Jobkontrolle in akmesh's sh

Memo, Stand 2026-12-03, geschrieben aus der suntoad-Session. Umgesetzt wird es
hier, in akmesh. Dieses Dokument ist Uebergabe, kein Versprechen: es sagt, was
gemessen ist, was fehlt, was der Weg waere und woran man ihn abbricht.

## Befund, am 03.12. gemessen

- akmesh's `sh` ist der Interpreter auf `mvdan.cc/sh/v3 v3.14.1` (go.mod, Stand
  des ersten Befunds; seit dem Abend des 03.12.2026 steht go.mod auf v3.15.0,
  siehe Nachtrag unten).
- `set -m` kennt er nicht: `set: invalid option: "-m"`, Rueckgabewert 2.
- `jobs`, `fg` und `bg` stehen in der Builtin-Liste von mvdan, sind aber nicht
  gebaut: `jobs: unsupported builtin`, ebenso `fg` und `bg`.
- mvdan's `interp.Interactive(true)` setzt genau einen Schalter,
  `optExpandAliases` (api.go, Kommentar: "Currently, this only enables the
  expansion of aliases"). Es gibt dort kein Prozessgruppen- und kein
  Terminal-Handling: kein `Setpgid`, kein `Setsid`, kein `tcsetpgrp`.
- Folge: externe Befehle laufen in derselben Prozessgruppe wie die Shell.
  Strg-Z trifft damit Shell und Programm zugleich - im suntoad-Shell-Puffer ist
  das der Grund, warum wir es dort abschalten (suntoad-5si).
- Arbeitsweise fuer Aenderungen an mvdan ist vorhanden: `scripts/apply-sh-fork.sh`
  traegt drei Patches (`$0`, `$!` als echte Prozess-ID, `cd`-Meldung). Ein
  weiterer Patch waere kein neues Muster.

### Nachtrag 03.12.2026 (abends): v3.15.0 aendert den Befund

- `jobs` ist jetzt gebaut und listet im bash-Format (`[1]+  Running`), mit -n und
  -p; fertige Jobs werden once gemeldet. `kill` kennt Job-Specs (%1, %%, %+, %-)
  und bricht die Goroutine ab. Dazu kommen disown, umask, times, enable, help.
- `fg` und `bg` melden im Quelltext bewusst `no job control` - ein Job ist eine
  Goroutine, nichts wird angehalten. Prozessgruppen, tcsetpgrp und SIGTSTP
  kommen in 3.15 nicht vor.
- Damit bleiben fuer dieses Ticket: Prozessgruppe je Job, Terminal-Uebergabe,
  Strg-Z und fg/bg am echten Terminal. Baustein 3 und 4 des Bauplans entfallen.
- Upstreams kill nimmt keine PIDs (findJob: "no such job", TODO #171); die PID-
  Haelfte bleibt in akmesh (internal/sh/kill_unix.go).

## Was fehlt, in vier Bausteinen

1. Prozessgruppe je Job. Externe Befehle mit `Setpgid(0, 0)` starten, damit das
   Kind eine eigene Gruppe fuehrt. Im Vordergrund zusaetzlich die eigene Gruppe
   des Jobs als Vordergrundgruppe setzen, im Hintergrund nicht.
2. Terminal-Uebergabe. Die Shell muss Sitzungsfuehrer mit eigenem
   steuerndem Terminal sein (`Setsid` plus `TIOCSCTTY`, oder von getty/login so
   gestartet werden). Vor dem Warten auf einen Vordergrundjob:
   `tcsetpgrp(tty, jobPgid)`; danach `tcsetpgrp(tty, shellPgid)`.
   Wichtig: die Shell muss `SIGTTOU` und `SIGTTIN` ignorieren, sonst stoppt sie
   sich beim Zurueckholen des Terminals selbst.
3. Warten und Jobtabelle. `waitpid(-1, WUNTRACED|WCONTINUED)` statt eines
   einfachen Wartens, damit "angehalten" von "beendet" unterscheidbar ist.
   Tabelle: Nummer, Pgid, Kommandozeile, Zustand (laeuft, angehalten), zuletzt
   gemeldeter Zustand. Ausgabe wie ash: `[1]+ Stopped  sleep 30`.
4. Die Builtins `jobs`, `fg [%n]`, `bg [%n]` und `kill %n`. `fg` nimmt das
   Terminal, schickt `SIGCONT`, wartet, gibt es zurueck. `bg` schickt nur
   `SIGCONT`.

Wichtig und billig: ist Schritt 1 und 2 richtig gebaut, kommt Strg-Z vom Kernel.
Das Terminal schickt `SIGTSTP` an die Vordergrundgruppe - dafuer braucht es
keinen Code ausser `ISIG` im Termios, das ohnehin an ist.

## Was aus suntoad uebertragbar ist - und was nicht

Nicht uebertragbar:
- Der suntoad-Shell-Puffer hat keine Jobkontrolle gebaut. Er startet eine echte
  `/bin/sh` auf einem PTY und laesst sie die Arbeit machen (`set -m`, `fg`,
  `jobs` sind dort Shell-Builtins). In akmesh IST die Shell der Prozess; es gibt
  nichts zu delegieren.
- Unser Code liegt ausserdem in `package main` von `cmd/st` und waere nicht
  importierbar.

Uebertragbar als Vorlage (lesen, nicht kopieren, ohne Abhaengigkeit):
- `cmd/st/pty_linux.go` in suntoad: `openPTY`, `quietSlave` (Echo aus),
  `shellSysProcAttr` (`Setsid`, `Setctty`, `Ctty` zaehlt in den fds des Kindes),
  `setWindow`, und `signalGroup` als `kill(-pid, SIGTSTP/SIGCONT)`.
- `cmd/st/term.go`: ein kleines VT-Modell (Cursor, Loeschen, Zeilen einfuegen
  und loeschen). akmesh hat so etwas nicht; es wird gebraucht, sobald ein
  Vollbildprogramm (vim, less) aus akmesh's sh laufen soll. Das ist ein eigenes
  Thema, nicht Teil der Jobkontrolle.
- `cmd/st/shellsess.go`: das Muster "ein Programm besitzt die Zeile": Zustand
  `busy`, Tasten roh weiterreichen, nach dem Ende den Block schliessen.
- Die Frage "kann die Shell das ueberhaupt?" wird dort gestellt, nicht
  angenommen: `jobControlProbe` ("set -m 2>/dev/null; echo __ST_JOBCTL__=$?",
  nur Status 0 gilt als ja). Fuer akmesh ist das der Weg, den eigenen Zustand
  ehrlich zu melden, solange es noch keine Jobs gibt.

## Grenzen, die im Entwurf stehen muessen

- Nur externe Befehle koennen ein Job sein. Ein angehaltener Builtin (eine
  Schleife im Interpreter) hat keinen Prozess; das ist wie in ash, aber es muss
  dastehen.
- Ein Skript- und Nicht-Terminal-Betrieb darf sich nicht aendern: keine
  Prozessgruppen, kein `tcsetpgrp`, keine Ausgabe von `jobs`, wenn kein
  Terminal da ist. Sonst brechen apkbuild und alles, was `sh -c` benutzt.
- Windows bekommt das nicht: cmd.exe/ConPTY hat keine Jobkontrolle dieser Art.
  Der Windows-Bundle bleibt ohne fg, bg, jobs; das ist bereits so dokumentiert
  (make-windows-bundle.sh) und soll so bleiben.

## Vorgehen: Spike mit Zeitlimit, dann entscheiden

1. Vorbedingung messen (etwa eine Stunde): ist die interaktive Shell im Image
   Sitzungsfuehrer mit steuerndem Terminal? `ps -o pid,pgid,sess,tty` in einem
   akmesh-Image beziehungsweise nach login. Ist sie es nicht, muss das zuerst
   geloest werden (getty/login), sonst hat `tcsetpgrp` kein Ziel.
2. Patch 3 an mvdan: externe Befehle mit `Setpgid` starten, Terminal umhaengen,
   `WUNTRACED` auswerten. Kleinster moeglicher Eingriff, hinter einem Schalter
   (nur interaktiv und nur mit Terminal), damit Skripte unberuehrt bleiben.
3. Jobtabelle und die vier Builtins.
4. Abnahme unten als Skript, das im Image laeuft.

Abbruchkriterium: wenn nach Schritt 2 ein Vordergrundprogramm das Terminal
nicht zuverlaessig bekommt (mvdan's Runner-Struktur arbeitet dagegen), dann
nicht weiterbauen, sondern die Grenze in docs/design/akmesh.md festhalten:
"sh hat keine Jobkontrolle, weil der Interpreter keine Prozessgruppen fuehrt".
Ein halb funktionierendes fg ist schlimmer als keines.

## Abnahme

Alle Punkte in einer interaktiven Sitzung im akmesh-Image:

- `sleep 30 &` danach `jobs` zeigt `[1]+ Running` mit der Kommandozeile.
- `sleep 30`, Strg-Z: `[1]+ Stopped`, die Shell lebt und nimmt Befehle an.
- `fg` holt denselben Job zurueck, ein zweites Strg-Z haelt ihn wieder an.
- `bg` laesst ihn weiterlaufen, `jobs` zeigt Running, `kill %1` beendet ihn.
- Der Rueckgabewert eines per `fg` zu Ende gefuehrten Jobs steht in `$?`.
- Die Shell selbst bleibt bei Strg-Z stehen (nicht anhalten).
- Gegenprobe Skript: `sh -c 'sleep 1 & jobs'` verhaelt sich wie vorher
  (kein Terminal, keine Prozessgruppen, keine Ueberraschung).

## Verweise

- suntoad, PTY und Bildschirm: `/root/suntoad/cmd/st/pty_linux.go`,
  `/root/suntoad/cmd/st/term.go`, `/root/suntoad/cmd/st/shellsess.go`.
- suntoad, Befund und Vorsichtsmaßnahme: Ticket `suntoad-5si`, Abschnitt
  "Jobkontrolle wird erfragt" in `/root/suntoad/HANDOFF.md`.
- akmesh, Patches an mvdan: `scripts/apply-sh-fork.sh`,
  `docs/design/patches/sh-*.patch`.
- mvdan, Grundlage: `interp/api.go` (`Interactive`), `interp/builtin.go`
  (Liste mit bg/fg/jobs).
