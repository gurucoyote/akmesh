# Ein strace-Kompatmodus: geht das, und zu welchem Preis

Stand 09.12.2026. Frage: koennen wir einem Agenten, der `strace` tippt, die
Ausgabe geben, die er erwartet (acmesh-z3xh).

## Was ein Agent mit strace wirklich tut

Gemessen wird das nicht an unserem eigenen Verhalten, sondern an dem, was die
Faehigkeiten von strace hergeben. Die Aufrufe, die in Werkzeugketten auftauchen:

    strace -f -e trace=openat,open ./prog
    strace -e trace=%file ./prog
    strace -e trace=!futex ./prog
    strace -p PID
    strace -o datei ./prog
    strace -s 200 ./prog

Und die Form, auf die er sich verlaesst, eine Zeile je Aufruf:

    openat(AT_FDCWD, "/etc/hostname", O_RDONLY|O_CLOEXEC) = 3
    openat(AT_FDCWD, "/fehlt", O_RDONLY) = -1 ENOENT (No such file or directory)
    +++ exited with 0 +++

Der Exit-Code des Programms ist dabei Teil der Antwort, nicht Schmuck.

## Was wir schon haben

internal/tracedeps bringt den ganzen Verfolger mit: `PTRACE_SYSCALL`, Kinder
ueber `PTRACE_O_TRACEFORK|VFORK|CLONE`, `LockOSThread`, Wait-Schleife, Strings
per `PTRACE_PEEKDATA`, Pfadaufloesung gegen `/proc/<pid>/cwd`, und seit
09.12.2026 getrennte Registertafeln fuer amd64 und arm64. Was fehlt, ist
Darstellung, nicht Beobachtung.

## Was fuer den Kompatmodus fehlt

1. **Syscall-Namen je Architektur.** `x/sys/unix` kennt nur `SYS_*`-Konstanten,
   keine Umkehrung. Loesung: ein Generator in `tools/gen`, der
   `zsysnum_linux_<arch>.go` liest und eine Tabelle schreibt. Kein zweiter
   Katalog von Hand, und ein x/sys-Sprung regeneriert sie.
2. **Argumente formatieren.** Ehrlicher Umfang: Pfad-Syscalls aus der
   vorhandenen `pathArgs`-Tafel (Pfad als String), bei `open`/`openat`
   zusaetzlich die Flags als `O_RDONLY|O_CLOEXEC`, `read`/`write`/`close`/
   `fstat` als Zahlen, alles andere roh in Hex. Ein vollstaendiger Dekoder fuer
   sockaddr, msghdr, ioctl und Termios ist nicht das Ziel.
3. **`-e`-Grammatik**: `trace=LIST`, Gruppen `%file %network %desc %process`,
   `all`/`none`, `!` vor dem Wert.
4. **Fehlerform**: `-1 ENOENT (No such file or directory)`. `unix.ErrnoName`
   liefert den Namen, `errno.Error()` den Text.
5. **Exit-Code** des Programms durchreichen, dazu die Schlusszeile. Das fehlt
   heute auch tracedeps: es endet immer mit 0.
6. **Optionen**: `-o DATEI`, `-s N`, `-f` (folgt ohnehin schon, wird nur
   akzeptiert), `-q`. `-p PID` braucht `PTRACE_ATTACH` und ein anderes
   Startverfahren; das ist ein eigener Schritt.

## Was es nicht wird

`-c` Zusammenfassung, `-k` Stacks, `-y` Deskriptor-Pfade, `-tt` Zeitstempel,
`-X`, Injection, `--seccomp-bpf`. Wer das braucht, ist in einem Sandkasten ohne
echte Shell ohnehin am falschen Ort.

## Bauform

Eine gemeinsame Schleife in `internal/syscalltrace` (aus tracedeps
herausgeloest), zwei Frontends:

- `tracedeps`: Pfade, sortiert, ohne Doppelte, wie heute
- `strace`: eine Zeile je Aufruf im Format oben, mit `-e` und Exit-Code

Damit faellt u-roots strace weg (`UROOT_EXTRA` in scripts/build-bb.sh) und mit
ihm 364544 Bytes je Linux-Bau. u-roots Fassung wird nicht gepatcht: abweichende
Flags eines u-root-Befehls sind laut AGENTS.md ein Fund, keine Baustelle in
unserem Baum.

## Umfang

Grob 600 bis 900 Zeilen plus generierte Tabellen, mit Tests an den Stellen, die
etwas beweisen: Format einer Zeile, `-e`-Auswahl, Exit-Code, und ein Lauf, in dem
eine bekannte Datei im Filter steht und eine andere nicht. Geschaetzt ein bis
zwei Arbeitstage, ohne `-p`.

## Reihenfolge

1. arm64 in tracedeps (erledigt am 09.12.2026)
2. Schleife herausloesen, `internal/syscalltrace`
3. Generator fuer die Namenstafel, Formatter fuer Pfad-Syscalls
4. `-e`, Exit-Code, `-o`, `-s`
5. `-p PID`, wenn es jemand braucht
