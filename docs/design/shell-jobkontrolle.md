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

### Messung der Vorbedingung (03.12.2026, abends)

- Aus der Agent-Shell ohne Terminal (Pipe): `pid=1589545 ppid=1589544 pgrp=sess=1589544
  tty=0`. Die Shell ist kein Sitzungsfuehrer und hat kein steuerndes Terminal.
- Unter einem PTY, in dem das Kind `setsid` macht (so wie pty.fork, tmux oder
  expect es tun): `pid=pgrp=sess=1589648 tty=34820`. akmesh-sh ist dann
  Sitzungsfuehrer mit steuerndem Terminal - bash unter demselben PTY genauso.
- `internal/login` ruft nirgends `Setsid` oder `TIOCSCTTY`, und ein getty gibt es
  in der Befehlsliste nicht. Ein Login-Shell im Image erbt heute also die Sitzung
  des Aufrufers.

Folge fuer den Bau:

- Der Terminal-Teil (tcsetpgrp) setzt voraus, dass der TTY unser kontrollierendes
  Terminal und die Shell Sitzungsfuehrer ist. Das ist keine Eigenschaft von sh,
  sondern des Startpfads: entweder der Aufrufer macht es (PTY mit setsid, wie
  gemessen), oder login muss es tun, bevor es die Shell startet.
- sh selbst darf nicht blind `setsid` rufen: von einem interaktiven bash aus
  gestartet wuerde es dem bash das Terminal entziehen.

Kollision, die beim Bauen von Baustein 1 auffaellt:

- Prozessgruppe je Job braucht `SysProcAttr{Setpgid: true}`, also einen eigenen
  ExecHandler - der Default-Handler von mvdan setzt das nicht.
- Mit eigenem ExecHandler ist `r.execHandlerIsDefault` falsch, und damit
  berichtet niemand mehr die PID fuer `$!`; der Patch sh-bg-pid haelt nur die
  CallHandler-Bedingung offen. `$!` faellt dann auf "g1" zurueck.
- Deshalb entweder: mvdan-Patch, der eine Option `JobControl` in den Default-
  Handler traegt (SysProcAttr setzen, reportBgStart weiter bedienen), oder: die
  Berichterstattung selbst uebernehmen. Das ist eine Entscheidung vor dem
  ersten Code.

## Entscheidung zur Bauform (03.12.2026, nach der Messung)

Route: ein mvdan-Patch, kein eigener ExecHandler.

- Grund: nur der Default-ExecHandler weiss, dass eine Anweisung im Hintergrund
  laeuft, und nur er meldet die PID fuer `$!` (reportBgStart). Ein eigener Handler
  muesste beides nachbauen und wuerde `$!` wieder zu "g1" machen.
- Der Patch traegt eine RunnerOption `JobControl(true)` in den Runner und liest
  sie im Default-ExecHandler (`HandlerCtx(ctx).runner`), um
  `SysProcAttr{Setpgid: true}` zu setzen - plattformgetrennt, auf Windows bleibt
  das Feld leer. Dazu wird der Start der Gruppe an den Aufrufer gemeldet
  (Pgid + Vordergrund/Hintergrund), weil tcsetpgrp dazugehoert.
- Setpgid allein waere ein Rueckschritt: ein Vordergrundprogramm in eigener
  Gruppe bekaeme Strg-C nicht mehr, weil das Terminal die Signale an die
  Vordergrundgruppe der Sitzung schickt - also an die Shell. Prozessgruppe und
  Terminal-Uebergabe muessen zusammen landen, in einem Schritt.
- In der Shell (`internal/sh`): JobControl nur einschalten, wenn `-i`, stdin ein
  TTY ist und wir Sitzungsfuehrer sind (pid == sess aus /proc/self/stat). Sonst
  bleibt alles wie heute, und `jobs`/`kill %n` funktionieren weiter, weil sie
  nicht vom Terminal abhaengen.

Schritte in dieser Reihenfolge, jeder mit Beleg:

1. Test (rot) unter einem PTY: `akmesh sh -i`, darin `sleep 30` im Vordergrund;
   waehrend es laeuft, ist seine Pgid eine eigene Gruppe (aus /proc/<pid>/stat),
   und die Vordergrundgruppe des TTYs ist diese Pgid (tcgetpgrp).
2. Patch sh-jobcontrol.patch: Option, SysProcAttr, Meldung der Gruppe.
3. In internal/sh: Einschalten nach der Regel oben, tcsetpgrp vor dem Warten und
   zurueck danach, SIGTTOU/SIGTTIN waehrend der Uebergabe ignorieren.
4. Strg-Z: SIGTSTP anhalten, Job als Stopped in die Liste, fg/bg darauf.
5. Abnahme wie im Memo (sleep 30, Strg-Z, fg, bg, kill %1, $?, Shell haelt nicht
   an); Gegenprobe `sh -c` unveraendert.

Abbruchkriterium unveraendert: bekommt ein Vordergrundprogramm das Terminal nicht
zuverlaessig, wird nicht weitergebaut, sondern die Grenze in
docs/design/akmesh.md festgehalten.

## Stand nach dem ersten Bauschritt (04.12.2026)

Erledigt: Schritt 1 und 2 der Schrittfolge oben.

- Patch `sh-jobcontrol.patch`: RunnerOption `JobControl` und `JobHooks`, im
  Default-ExecHandler `SysProcAttr{Setpgid}`, Meldung von Start und Ende samt
  Gruppe. Die Helfer sitzen in `os_unix.go`, `os_windows.go`, `os_other.go`,
  nicht in neuen Dateien (siehe Falle unten). Der Hintergrund-Fall ist markiert
  (`r2.background`), damit ein Hintergrundjob das Terminal nicht bekommt.
- `internal/sh/jobcontrol_unix.go`: uebergibt das Terminal nur, wenn stdin ein
  TTY ist und der Prozess die Sitzung fuehrt; `SIGTTOU` wird per Go-Handler
  abgefangen (nicht `SIG_IGN`, das wuerde an Kinder vererbt).
- Test `TestJobControlForegroundOwnsTheTerminal` unter einem echten PTY:
  vorher "the terminal's foreground group is the shell's own group 1590718",
  jetzt gruen. Ein zweiter Test `TestJobControlStaysOffByDefault` haelt fest,
  dass die Uebergabe ohne `AKMESH_JOB_CONTROL=1` aus bleibt.
- Absichtlich noch nicht Standard: ein mit Strg-Z angehaltenes Programm endet
  nie, und Go's os/exec kann nicht melden, dass es angehalten wurde - die Shell
  wartete also auf ein Ende, das nicht kommt. Erst mit der Anhalte-Behandlung
  (Schritt 4) wird die Uebergabe zum Standard.

Fallen, die Zeit gekostet haben:

- Neue Dateien im Modulcache (`/root/go/pkg/mod/...`) sieht `go list` nicht,
  auch wenn `ls` sie zeigt; bestehende Aenderungen wirken. Also keine neuen
  Dateien in den Patch, sondern Funktionen in vorhandene Dateien mit passendem
  Build-Tag.
- `unix.IoctlSetInt(fd, TIOCSPGRP, pgid)` antwortet mit ENOTTY ("inappropriate
  ioctl for device"), derselbe Aufruf als roher `syscall.Syscall(SYS_IOCTL, ...)`
  mit `int32` funktioniert. `golang.org/x/sys` hat fuer Linux kein `Tcsetpgrp`.
- Die Runner-Kopien (subshell) muessen die neuen Felder mitkopieren, sonst
  kommt der Hook im Kind nie an.

Offen: Strg-Z mit Anhalten, Stopped-Zustand in der Jobliste, fg/bg darauf.

## Die Rueckgabe: erst ENOTTY, dann geloest (04.12.2026)

Symptom: Die Uebergabe an das Vordergrundprogramm wirkte, die Rueckgabe an die
Shell scheiterte mit ENOTTY - auch fuer den rohen ioctl, auch ueber ein frisch
geoeffnetes /dev/tty, obwohl `/proc/self/stat` ein steuerndes Terminal zeigte
(tty_nr 34820) und der Prozess die Sitzung fuehrte (sess == pid). TIOCGPGRP auf
demselben Deskriptor antwortete fehlerfrei.

Ursache: der Go-Signalhandler. Solange `signal.Notify(SIGTTOU)` installiert war,
antwortete der Kernel auf TIOCSPGRP aus der Hintergrundgruppe mit ENOTTY. Mit
`signal.Ignore(SIGTTOU)` unmittelbar um den Aufruf - so macht es bash - gelingt
dieselbe Uebergabe. SIG_IGN wird vererbt, deshalb steht es nur fuer die Dauer
des Aufrufs; in diesem Fenster startet kein Kind.

Belege: `TestJobControlForegroundOwnsTheTerminal` (Uebergabe),
`TestJobControlTakesTheTerminalBack` (Rueckgabe nach Programmende),
`TestJobControlStaysOffByDefault` (sicherer Standard).

Weiterhin offen und der Grund, warum die Uebergabe opt-in bleibt: Strg-Z. Ein
angehaltenes Programm endet nie, und `os/exec` kann einen Stop nicht melden; die
Shell wartete also auf ein Ende, das nicht kommt. Das braucht einen eigenen
Wartezyklus (wait4 mit WUNTRACED) - naechster Schritt.

## Naechster Schritt: Strg-Z, Voraussetzung gemessen (04.12.2026)

Probelauf ausserhalb des Repos (eigenes kleines Modul, mvdan 3.15 als Nachbar):

    sleep 30 mit SysProcAttr{Setpgid: true} starten,
    syscall.Kill(pid, SIGTSTP),
    syscall.Wait4(pid, &st, WUNTRACED|WNOHANG, nil)
    -> pid zurueck, err nil, st.Stopped() == true

Ein angehaltener Prozess ist also sichtbar. Folge fuer den Bau:

- `os/exec.Cmd.Wait` blockiert bis zum Ende und kann einen Stop nicht melden.
  Im jobControl-Zweig des Patches muss der Handler selbst warten
  (Wait4 mit WUNTRACED), den Stop ueber einen weiteren Hook an die Shell melden
  und den Exit-Status aus dem rohen WaitStatus bilden (die Umrechnung sitzt
  ohnehin im Interpreter).
- Nach dem Reap darf `cmd.Wait()` nicht mehr laufen (ECHILD). Fuer den
  Vordergrundfall ohne Pipes ist das unkritisch; Pipelines und Umleitungen
  brauchen einen eigenen Weg, sonst bleiben Roehren offen.
- Die Shell bekommt damit: Prompt zurueck, Job als Stopped in der Liste,
  `fg` setzt SIGCONT und uebergibt das Terminal erneut, `bg` setzt SIGCONT und
  laesst den Job im Hintergrund.

Erst wenn das steht, wird `AKMESH_JOB_CONTROL=1` zum Standard.

## Strg-Z, erster Teil (04.12.2026)

Gebaut: Im jobControl-Zweig wartet der Handler nicht mehr mit `cmd.Wait`,
sondern mit `Wait4(WUNTRACED)` (neues `waitJob` im Patch, mit `jobExitStatus`).
Ein Stop wird gemeldet, ohne den Prozess zu ernten - er bleibt also spaeter
fortsetzbar. Vorher geht das Terminal zurueck an die Shell (`jobDone`), dann
kommt der Stop-Hook (`JobStopHook`), dann 148 als Status.

Gemessen im PTY-Test: `sleep 30`, Strg-Z, danach ist der Prompt zurueck und die
Shell antwortet wieder (`echo` liefert seine Ausgabe). Vorher fror die Shell ein,
weil `cmd.Wait` auf ein Ende wartete, das nie kommt.

Der Status war zunaechst 0 statt 148. Ursache war nicht der Patch, sondern das
Prompt: `promptString` baut PS1, indem es `printf` und `pwd` im selben Runner
ausfuehrt, und deren Status blieb als `$?` stehen. Das traf jede interaktive
Statusabfrage - `false`, dann `echo $?` auf der naechsten Zeile, ergab 0.
Behoben mit `holdStatus`: Status vorher merken, nach dem Prompt per
`(exit N)` zuruecksetzen. Test `TestStatusSurvivesThePrompt` haelt es fest,
`TestJobControlCtrlZReturnsThePrompt` verlangt jetzt 148.

Noch nicht gebaut: Jobliste mit Stopped-Zustand, `fg` (SIGCONT plus erneute
Uebergabe), `bg` (SIGCONT ohne Terminal). Die Uebergabe bleibt opt-in.

## fg und bg stehen (04.12.2026)

Gebaut:

- Der Patch reicht den Befehl durch (Jobzeilen nennen "sleep 30", nicht "sleep").
- `JobResumeHook`: bei gesetztem jobControl laufen die mvdan-Builtins fg und bg
  ueber die Shell. Ohne den Hook bleibt es beim alten "no job control".
- Die Shell fuehrt eine Jobtabelle (Nummer, pid, pgid, Name). fg gibt dem Job
  das Terminal, schickt SIGCONT und wartet mit Wait4(-pgid, WUNTRACED); endet er,
  kommt das Terminal zurueck und `$?` ist sein Status. bg schickt nur SIGCONT.
- Job-Specs: ohne Argument, `%%` und `%+` bedeuten den neuesten Job, `%N` den Job
  mit Nummer N.

Falle, gemessen: `exec.CommandContext` haengt ein Wachende am Kontext
(`cmd.Cancel` = SIGINT an das Kind). Beim Stop endet die Anweisung und der
Kontext wird abgebrochen - das angehaltene Kind bekam SIGINT und starb beim
ersten SIGCONT (gemessen: `sleep 1` nach fg mit Status 130 statt 0). Im
jobControl-Zweig setzt der Patch deshalb `cmd.Cancel = nil` und
`cmd.WaitDelay = 0`; ab da entscheidet die Shell, wann der Job laeuft.

Tests: `TestJobControlFgResumes` (Stop, fg, Ende, Status 0) und
`TestJobControlBgThenFg` (Stop, bg, fg, Strg-C trifft den Job, Status 130).

## jobs (04.12.2026)

`jobs` laeuft bei gesetztem jobControl ueber die Shell (`JobListHook`), weil nur
sie die angehaltenen Programme kennt. Ausgabe wie bash:

    [1]+  Stopped                 sleep 30
    [1]+  Running                 sleep 30 &

Marker `+` fuer den neuesten Job, `-` fuer den davor. Ein beendeter Job
verschwindet aus der Liste; die Handler-Meldung bekommt dafuer mit, ob der
Prozess angehalten wurde (`jobDone(pid, stopped)`), statt nur die Gruppe.

Alle acht Tests der Jobkontrolle sind gruen, die ganze Suite ebenfalls.

## Die Uebergabe ist jetzt der Standard (04.12.2026)

Martin hat entschieden, dass die Jobkontrolle ohne Umweg gilt. `jobControlOptions`
fragt keine Variable mehr ab, sondern prueft nur noch die Vorbedingung: stdin ist
ein Terminal und die Shell fuehrt die Sitzung. Ein Aufruf ueber eine Pipe, ein
Skript oder eine Shell unter einer anderen Shell bleibt damit unveraendert.
`AKMESH_JOB_CONTROL=0` schaltet die Jobkontrolle aus, fuer einen Aufrufer, der
das alte Verhalten will: ein Prozess, keine Jobliste.

Tests: `TestJobControlForegroundOwnsTheTerminal` laeuft ohne Variable (Standard
an), `TestJobControlOffWhenDisabled` mit `AKMESH_JOB_CONTROL=0` und erwartet,
dass die Shell das Terminal behaelt. Die uebrigen sechs laufen ohne Variable.

Was ein getty oder ein Login-Weg noch tun muesste: die Sitzung fuehren
(setsid plus CTTY). Heute tut das in akmesh niemand selbst; wer interaktiv
arbeitet, kommt aus einem Programm, das die Sitzung schon fuehrt.
