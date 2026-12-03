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

## Aus der akmesh-Shell starten

Die Shell reicht Windows-Pfade unverändert durch, also genügt der volle Pfad
oder ein Eintrag im PATH:

    obscura.exe fetch https://example.com --dump text
    obscura.exe fetch https://example.com --screenshot C:/temp/shot.png
    obscura.exe --stealth fetch https://example.com --dump markdown
    obscura.exe serve --port 9333 --host 127.0.0.1

Eine lokale Datei erreicht Obscura über den WSL-Pfad, den Windows ohnehin
kennt: `//wsl.localhost/<Distro>/...`.

## Grenze dieser Notiz

Die Windows-Binaries wurden hier nicht gestartet; es gibt auf diesem Rechner
keinen Windows-Rust-Stack, und `obscura.exe` lief auch nicht unter Wine. Belegt
sind Release-Inhalt, Dateigrößen und Hash (oben) sowie der Smoke-Test der
CI, der auf einem Windows-Runner je Variante `fetch` und für die
Rendering-Varianten einen Screenshot ausführt und das PNG auf Inhalt prüft.
