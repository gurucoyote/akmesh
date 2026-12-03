# Obscura unter Windows: das Release-Zip

Obscura ist eine Headless-Browser-Engine (V8, echtes DOM, CDP) und läuft auch
auf Windows. Es wird nicht aus diesem Repo gebaut und nicht aus der WSL-Seite
cross kompiliert: für Windows nimmt man das fertige Zip aus dem GitHub-Release.
Dieses Blatt sagt, was darin ist, warum ein eigener Cross-Build nicht in Frage
kommt und wie man es aus der akmesh-Shell startet.

## Woher

    https://github.com/h4ckf0r0day/obscura/releases

Geprüft am 03.12.2026 am Release v0.2.8 (veröffentlicht 30.11.2026):

    obscura-x86_64-windows.zip               72 738 380 Bytes  (Rendering, ohne Stealth)
    obscura-x86_64-windows-stealth.zip       77 318 230 Bytes  (Rendering + Stealth)
    obscura-x86_64-windows-no-render.zip     44 051 635 Bytes  (kein Layout/Paint)
    obscura-x86_64-windows-no-render-stealth.zip  48 611 143 Bytes

SHA256 des Default-Zips, verglichen mit der offiziellen Angabe der
GitHub-API (beide identisch):

    467bce9ce8b3c8dbc5759b0da3aa22737b6d2ceba50c819bb602093768a54417

## Was im Zip liegt

    obscura.exe             79 895 552 Bytes   der Browser
    obscura-worker.exe      73 493 504 Bytes   nur für "obscura scrape" nötig
    vcruntime140.dll           176 488 Bytes
    vcruntime140_1.dll          50 544 Bytes

Die beiden Laufzeit-DLLs liegen bei, es braucht also kein Visual-C++-Paket auf
dem Zielrechner. Auspacken ist die Installation, kein Eintrag in Registry oder
PATH. `obscura-worker.exe` muss neben `obscura.exe` bleiben: `scrape` sucht ihn
im Verzeichnis der eigenen Binary und bricht sonst mit "Worker binary not found"
ab. `fetch`, `serve` und `mcp` brauchen ihn nicht.

## Warum kein Cross-Build aus WSL

Die CI baut die Windows-Binaries nativ auf einem Windows-Runner
(`windows-latest`, Ziel `x86_64-pc-windows-msvc`, Profil `release-dist`), in
`.github/workflows/release.yml`. Von Linux aus geht das nicht:

- rusty_v8 (Crate `v8` 150.4.0, passend zu `Cargo.lock`) veröffentlicht für
  Windows ausschließlich `*-pc-windows-msvc.lib`, kein mingw/gnu-Archiv. Das
  gnu-Ziel hätte also kein fertiges V8 und müsste V8 aus Quellen bauen.
- Das msvc-Ziel braucht MSVC-Linker, Windows-SDK und MSVC-C++ - auch für
  BoringSSL im Stealth-Build. Diese Kette gibt es unter Linux nicht.

Wer wirklich selbst bauen will, baut auf Windows: rustup, VS Build Tools mit
C++-Workload, LLVM (`LIBCLANG_PATH` zeigt auf `LLVM\bin`) und cmake, dann

    cargo build --profile release-dist --target x86_64-pc-windows-msvc ^
        -p obscura-cli --bins --features render,stealth

V8 selbst wird dabei nicht kompiliert, die msvc-.lib kommt fertig aus dem
rusty_v8-Release. Auf diesem Rechner fehlen dafür alle vier Werkzeuge (kein
cargo, kein rustc, keine VS Build Tools, kein LLVM), das Zip ist der kürzere
Weg.

## Was winget liefert (und was nicht)

Geprüft am 03.12.2026 mit winget 1.29.380, aufgerufen über `cmd.exe` aus dieser
WSL-Shell, also gegen den echten Paketindex dieses Rechners:

**Obscura selbst gibt es nicht in winget.** `winget search obscura` findet nur
"Obscura Vault" aus dem msstore, ein fremdes Programm; eine Suche nach dem
Herausgeber `h4ckf0r0day` liefert nichts. Bleibt das Release-Zip (oben). Im
Repo liegt zwar ein Scoop-Manifest (`scoop/obscura.json`, Version 0.2.2), es
steht aber nicht im offiziellen Bucket `ScoopInstaller/Extras` (dort 404) -
ohne eigenen Bucket gibt es also auch kein `scoop install obscura`.

**Die Rust-Kette ist vollständig in winget vorhanden:**

    Rustlang.Rustup                          1.29.3      rustup, der Verteiler
    Rustlang.Rust.MSVC                       1.100.1     rustc + cargo direkt, ohne rustup
    LLVM.LLVM                                23.1.7      clang-cl, libclang
    Kitware.CMake                            4.4.4
    Microsoft.VisualStudio.2022.BuildTools   17.14.45    MSVC-Linker, Windows-SDK
    Microsoft.VCRedist.2015+.x64             14.52.37029 Laufzeit (nur für Eigenbauten)
    StrawberryPerl.StrawberryPerl            5.42.3.1    vermutlich für BoringSSL

Damit ist der Eigenbau auf Windows eine Frage von vier Befehlen:

    winget install --id Microsoft.VisualStudio.2022.BuildTools --override "--wait --passive --add Microsoft.VisualStudio.Workload.VCTools --includeRecommended"
    winget install --id Rustlang.Rustup
    winget install --id LLVM.LLVM
    winget install --id Kitware.CMake

Zwei Dinge dazu: die BuildTools bringen von sich aus nur den Kern mit, die
C++-Werkzeuge kommen über den `--add`-Schalter des Visual-Studio-Installers
(das ist dessen dokumentierte Schnittstelle, hier nicht selbst durchgeführt).
Und `LIBCLANG_PATH` muss danach auf `C:\Program Files\LLVM\bin` zeigen, sonst
stirbt bindgen im Stealth-Build. Ob der Stealth-Build zusätzlich Perl braucht,
ist hier nicht gemessen; auf Alpine war es nötig, deshalb steht Strawberry Perl
in der Liste.

## Selbst gemessen am 03.12.2026

Windows 11, aufgerufen als `cmd.exe` aus der WSL-Shell, die Binaries liefen
direkt vom WSL-Pfad (`\\wsl.localhost\golang\...`), also ohne Kopie auf `C:`.
Jede Zeile unten ist ein ausgeführter Befehl, die Zahlen stehen mit ihrem
Befehl in `docs/measurements.md`.

    obscura.exe --version
    obscura 0.2.8

    obscura.exe fetch https://example.com --dump text
    Page loaded: https://example.com/ - "Example Domain"
    ... der Text der Seite, danach "Learn more"

    obscura.exe fetch https://example.com --screenshot \\wsl.localhost\golang\...\shot.png
    Screenshot written: ...shot.png (63715 bytes)
    PNG-Kopf geprüft: 1280 x 720

    obscura.exe scrape https://example.com -e "document.title" -q
    JSON mit results[0].title = "Example Domain", total_time_ms 729

`scrape` ohne `obscura-worker.exe` daneben (nur `obscura.exe` und die beiden
DLLs im Ordner):

    Error: Worker binary not found at ...\obscura-worker.exe. Build with: cargo build --release

Damit ist die Zeile oben belegt: `fetch` und `serve` brauchen den Worker nicht,
`scrape` bricht ohne ihn sofort ab. `--stealth` wird von diesem Default-Build
angenommen (`--stealth fetch` lief durch); die TLS-Imitation und die
Tracker-Sperre gehören laut `--help` aber nur zum `stealth`-Build-Feature, das
im Default-Zip nicht steckt - hier ist Stealth also nur der einheitliche
Fingerabdruck.

## Private Adressen sind zu

Ein Abruf von `http://127.0.0.1:9/` wird abgewiesen:

    Error: Request blocked: Access to private/internal IP address 127.0.0.1 is not allowed
    ... start Obscura with --allow-private-network or set OBSCURA_ALLOW_PRIVATE_NETWORK=1

Das ist eine SSRF-Sperre für Loopback, RFC1918 und Link-Local. Gegen einen
eigenen Dienst auf demselben Rechner (auch gegen einen lokal gestarteten
`serve`) braucht es `--allow-private-network` oder die Umgebungsvariable.

## serve und CDP

    obscura.exe serve --port 9333 --host 127.0.0.1
    (Invoke-WebRequest http://127.0.0.1:9333/json/version).Content

    {
       "Browser": "Chrome/158.0.8127.108",
       "File-Path-Style": "windows",
       "Protocol-Version": "1.3",
       "User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) ... Chrome/158.0.0.0 ..."
    }

Ein Client, der CDP spricht, findet dort also einen Chrome 158 mit
Windows-Pfaden. Zwei Dinge, die beim Messen aufgefallen sind:

- `serve` überlebt das Schließen der Konsole, aus der es gestartet wurde. Es
  läuft dann weiter und muss über seine PID beendet werden (`Stop-Process -Id
  <pid>`); `taskkill /IM obscura.exe` meldete in diesem Zustand "Prozess nicht
  gefunden", während der Port noch lauschte.
- Port 9333 ist auf diesem Rechner schon belegt (ein Chrome mit
  `--remote-debugging-port=9333`). Der Vorgabewert von Obscura ist 9222; wer
  mehrere Browser gleichzeitig fährt, gibt den Port ausdrücklich an.

## Aus der akmesh-Shell starten

Die Shell reicht Windows-Pfade unverändert durch; der volle Pfad genügt:

    ./akmesh.exe sh -c "//wsl.localhost/golang/root/.../obscura-win/obscura.exe --version"
    obscura 0.2.8

Als installiertes Werkzeug liegt der Ordner im PATH, und der Trenner ist auf
Windows das Semikolon:

    ./akmesh.exe sh -c 'export PATH="//wsl.localhost/golang/root/.../obscura-win;/mnt/c/Windows/System32"; obscura.exe fetch https://example.com --dump markdown'
    Page loaded: https://example.com/ - "Example Domain" ...

Wer den PATH dabei ersetzt statt ihn zu erweitern, verliert die Befehle der
Shell selbst (`grep: executable file not found in $PATH`) - der PATH gehört
angehängt, nicht überschrieben.

Eine lokale Datei erreicht Obscura über den WSL-Pfad, den Windows ohnehin
kennt: `//wsl.localhost/<Distro>/...`. Ein Screenshot dorthin funktioniert
(gemessen, siehe oben) - es muss also nichts nach `C:` kopiert werden.

## Grenze dieser Notiz

Gemessen sind die Wege oben: Version, `fetch` als Text und als Screenshot,
`scrape` mit und ohne Worker, die SSRF-Sperre, `serve` samt CDP-Antwort und der
Aufruf aus der akmesh-Shell. Nicht gemessen: die Stealth-Varianten aus den
eigenen Zips (`-stealth`, `-no-render`, `-no-render-stealth`), `mcp`, ein
Eigenbau auf Windows (dafür fehlen hier cargo, rustc, MSVC und LLVM) und das
Verhalten hinter einem Proxy. Der Browser selbst lief nur als
`fetch`/`scrape`/`serve`, nicht gegen eine Seite, die JavaScript-Ausführung
verlangt.
