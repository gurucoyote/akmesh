# Shell-Kern: mvdan/sh gegen qiangli/sh

Stand 17.11.2026. Beide Kandidaten sind derselbe Code: qiangli/sh ist eine Gabel
von mvdan.cc/sh/v3 und behaelt den Modulpfad `mvdan.cc/sh/v3`. Damit ist die
Wahl keine Richtungsentscheidung, sondern eine Zeile `replace` im go.mod.

## Kompatibilitaet, gemessen

34 eigene Skripte (Wortsplitting, Globs, Parameter, Arrays, Arithmetik,
C-For, case, Heredoc, Here-String, Prozess-Substitution, Pipes mit pipefail,
set -e, Funktionen, printf, read-Schleife, IFS, trap, Subshell-cd, indirekte
Expansion, ANSI-Quoting, Brace-Expansion, readonly, until, Exit 127, case
mit Muster, source, mapfile, getopts, select mit nullglob). Verglichen wurde
stdout plus stderr gegen bash 5.x, ohne die EXIT-Zeilen unseres Laeufers.

    python3 /root/.hermes/cache/scratch/shellsrc/conform/cmp34.py

- mvdan/sh 3.11.0 (unser heutiges akmesh): 30 von 34.
- mvdan/sh 3.14.1 upstream: 30 von 34.
- qiangli/sh (Klon HEAD a4141771): 31 von 34.

Die drei gemeinsamen Abweichungen sind keine Verhaltensunterschiede:
- 17_set_e: unser Laeufer druckt "FEHLER: exit status 1" dazu, bash nicht.
- 27_readonly_unset: bash stellt "datei: line 1:" voran, die Interpreter nicht.
- 29_exit127: Wortlaut der Meldung ("command not found" gegen
  "executable file not found in $PATH"), der Exit-Code 127 stimmt.

Der eine echte Unterschied: printf mit Praezision (%.2f, %.3s) und %q. 3.11 und
3.14.1 weichen hier ab, die Gabel trifft bash.

Nicht nachgemessen: die Behauptung der bashy-README, "86/86 on GNU Bash's own
test suite" (B).

## Code und Policy, gemessen

Beide halten dieselben fuenf Haken, an denen eine Dateiregel haengen kann:

    OpenHandler, StatHandler, ReadDirHandler2, ExecHandler, CallHandler

- `ExecHandlers` als Middleware-Schicht gibt es auch upstream, nicht erst in der
  Gabel (interp/api.go:533 in 3.14.1). Wer mehrere Regeln schichten will, kann
  das mit beiden.
- Keine der beiden bringt eine Sandbox mit. Suche nach landlock, sandbox,
  DenyPath in der Gabel: nur Treffer in Doku und Tests. Die Durchsetzung bleibt
  unsere Arbeit, in beiden Faellen gleich.
- Die Gabel aendert sehr viel: 3272 Dateien, +447.243 Zeilen gegen v3.14.1 -
  Arithmetik, Brace-Expansion, bashpp, typedjson, dazu der Ordner `winmode`.
- winmode ist der Punkt, der fuer uns zaehlt: POSIX-Rechtebits in der
  Windows-DACL, nach dem Cygwin-Schema. Verdrahtet im Interpreter
  (interp/handler.go:1121 fuer chmod, interp/os_windows.go:314 beim Lesen des
  Modus). Heisst: unter Windows werden `chmod`, `[ -w datei ]` und `[ -x datei ]`
  erst dadurch sinnvoll. Upstream hat das nicht, dort gibt es unter Windows
  keine Rechtebits.
- Preis der Gabel: unser Testlaeufer ist 25,2 MB statt 5,1 MB (mehr
  Abhaengigkeiten: x/mod, typedjson, bashpp).

## Was folgt

1. Kompatibilitaet: die Gabel ist einen echten Fall besser (printf) und im
   Wortlaut bash-naeher. Kein Grund, sie zu meiden.
2. Policy-Bau: identisch. Beide geben uns die Haken, keiner gibt uns die
   Durchsetzung. Unsere Huelle passt auf beide.
3. Windows: nur die Gabel macht Rechtebits und damit `-r/-w/-x` und chmod
   ueberhaupt deutbar. Fuer akmesh, das unter Windows Regeln pruefen soll, ist
   das ein gewichtiges Argument.
4. Wechselkosten: null. Modulpfad ist gleich, ein `replace` entscheidet.
   Vorschlag: mit upstream 3.14.1 anfangen und die Gabel erst dann einziehen,
   wenn Windows-Rechtebits oder bash-Treue gebraucht werden - dann eine Zeile.

## Nachtrag: winmode im Lauf geprueft (17.11.2026)

winmode ist qianglis Paket in der Gabel: es legt die POSIX-Rechtebits in die
Windows-DACL, nach dem Cygwin-Schema (deny/allow in einer festen Reihenfolge,
damit die erste passende Klasse gewinnt - sonst wuerde chmod 0607 den Eigentuemer
aussperren). Verdrahtet ist es im Interpreter: chmod in interp/handler.go, das
Lesen des Modus in interp/os_windows.go.

Eigenes Testprogramm mit winmode.Set und winmode.Get, windows/amd64:

- Auf NTFS (Windows-Temp): 755 -> gelesen 755, 600 -> 600, 444 -> 444. Stimmt.
  os.Stat meldet dabei weiter 666, weil Gos stat die ACL nicht liest.
- Auf unserem WSL-Pfad (\\wsl.localhost\...): "Unzulaessige Funktion" - der
  9p-Share traegt keine Windows-ACLs.

Folge fuer akmesh: Rechtebits und damit `[ -r ]`, `[ -w ]`, `[ -x ]` und chmod
sind unter Windows nur auf echten Windows-Pfaden deutbar, nicht auf Dateien,
die ueber den WSL-Share erreicht werden. Upstream mvdan/sh hat winmode nicht;
wer diese Bits braucht, nimmt die Gabel per replace.

## Entscheidung (18.11.2026, Martin)

Upstream mvdan/sh 3.14.1, nicht die Gabel. Gruende: 5,1 MB gegen 25,2 MB und
kein Eigenanteil von 447k Zeilen; der einzige Kompatibilitaetsunterschied ist
printf. go.mod steht jetzt auf v3.14.1 (vorher v3.11.0 als indirekte Abhaengigkeit
ueber u-root), der Bau beider Ziele laeuft damit durch.

Offen und ausgelagert: winmode. Die Rechtebits in Windows-DACLs waeren der
einzige Grund fuer die Gabel. Ticket: "winmode aus qiangli/sh einzeln pruefen
(ohne den Fork zu erben)" - dort stehen drei Wege, vom Kopieren der
winmode-Dateien bis zu einer eigenen Schicht um os.Chmod.

## Nachtrag 03.12.2026: v3.15.0 und was gosh wirklich ist

Zwei Befunde, die die Ersatzfrage beantworten.

**gosh ist keine zweite Shell.** u-root's gosh (cmds/core/gosh/gosh.go, 132 Zeilen,
Kopf: "Derived work from Daniel Marti") importiert mvdan.cc/sh/v3/interp und
syntax und ist eine schlanke Huelle um denselben Interpreter; u-root pinnt dafuer
v3.11.0. Was gosh nicht hat, hat akmesh selbst gebaut (Profile, Zeileneditor mit
Vervollstaendigung, Abbruch, xtrace, Windows-Umgebung und Prompt, drei Patches).
Ein Wechsel auf gosh waere ein Rueckbau unserer Huelle, kein Wechsel der Engine.

**v3.15.0 (01.12.2026) bringt die fehlenden Builtins.** Gemessen im Quelltext der
Version (interp/jobs.go, interp/builtin.go ab Zeile 205):

- jobs mit bash-Format "[1]+  Running", -n und -p, fertige Jobs werden einmal
  gemeldet und dann ausgeblendet
- kill mit -s, -n, -SIG, -l/-L und Job-Specs %1, %%, %+, %-
- disown, umask, times, enable, help
- fg und bg melden bewusst "no job control": ein Job ist eine Goroutine, nichts
  wird angehalten; Prozessgruppen, tcsetpgrp und SIGTSTP kommen in 3.15 nicht vor
- $! bleibt eine Schein-Kennung ("g1"), nicht die PID - unser Patch bleibt noetig

Folgen fuer die Tickets: acmesh-21i6 (Upgrade) traegt die Patch-Arbeit, acmesh-1255
(Jobkontrolle) schrumpft auf den Terminal-Teil.

go.mod steht seit dem 03.12.2026 auf v3.15.0; die drei Patches sind gegen diese
Fassung neu aufgelegt (acmesh-21i6), sh-bg-pid schrumpfte dabei von 132 auf rund
zehn Zeilen.

Kompiliert ohne Codeaenderung: in einer Kopie go.mod auf v3.15.0, "go build ./..."
fuer linux und windows, beide Exit 0. Gegen die unveraenderte 3.15 scheitern genau
die drei Tests unserer Patches ($!, cd-Meldung, $0), sonst nichts; internal/net
und internal/tools sind gruen.
