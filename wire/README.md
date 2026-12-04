# Pathfinder shared wire contract

This repository-local Go module owns the single V5 observation definition and compact V6 record, encoder, strict offline decoder and archive equivalence oracle. It has no external dependencies or runtime network/SQL responsibilities. Existing sensor internal package APIs use type aliases and thin forwarding functions, so there is no copied wire implementation. The backend can now import the same types. V6 live admission remains disabled.

Build from the full source-pinned repository checkout: the sensor module resolves ../../../wire and the backend module resolves ../wire via explicit local module replacements. No workspace, remote module fetch or unpinned version is necessary for this contract. Build only the binaries for deployment; do not copy a single module directory and expect an independent build. CI tests the shared module with GOWORK=off and tests the two consumers. RP1 source and binaries are unchanged.
