# okf-tools

1. Testläufe und Smoke-Proben schreiben nie nach `~/Obsidian/Knowledge-Catalogue`; das Wegwerf-Layout entsteht unter einem eigenen tmpdir.
2. Vor einem Commit an einem Konzept im Knowledge-Catalogue das reale Repo des Bundles auflösen — `git -C <pfad> rev-parse --show-toplevel`, die Bundles sind Symlinks — und dort ausschließlich explizite Dateipfade stagen.
3. `just test` läuft vollständig grün durch, bevor eine Änderung an `go/` oder am Fixture-Katalog `tests/catalogue/` committet wird — keine Ausnahme, keine Allowlist. (Historie: bis OKFT-sgkn, 2026-09-04, waren drei Eval-Tests vorbestehend rot. Ursache war Platzierungs-Drift der Eval-Fixtures über die Bundle-Sortierung, NICHT die Live-Catalogue-Kopplung — OKFT-sgkn hat die Bundle-Auswahl gepinnt. Die Live-Catalogue-Kopplung der Eval-Tests wurde entfernt.)
4. Nach jedem abgeschlossenen Epos-Abschnitt nach `origin/main` pushen — stehende Freigabe von Erik, 2026-08-13. Ohne sie lag die Arbeit dieses Repos ausschließlich lokal.
