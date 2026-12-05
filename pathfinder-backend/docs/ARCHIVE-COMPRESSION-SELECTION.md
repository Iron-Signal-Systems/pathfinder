# Zstandard compression selection

The codec supports positive Zstandard compression levels 1–22. Levels 20–22 enable --ultra explicitly; high levels require separate memory and CPU acceptance before use in live archival workers. Negative --fast modes are not part of this prototype. The operator selected level 8 after the real C220 observation benchmark (see ../archive/docs/COLD-WRITER.md). The cold writer config defaults to 8; other levels are selectable for future originals. Service configuration and deployment are not wired yet.

The C220 benchmark is read-only to READY and uses a private temporary directory on a separate work pool. It captures one naturally arriving observation original through an open descriptor and validates length, count and SHA-256 against the receiver receipt. It tests levels sequentially, removes temporary copies and verifies every restored byte stream. It does not acknowledge, modify, retire or artificially backlog evidence. Run on FreeBSD C220 with Python 3.9+ and zstd already installed, using a checkout of this branch and an existing separate scratch directory:
    
    python3 pathfinder-backend/dev/tools/benchmark_archive_zstd.py \\
      --ready /fast/jails/roots/pathfinder-receiver/var/db/pathfinder-v6-ready \\
      --scratch /work --levels 3 5 8

If no original is captured within the bounded discovery period, retry. Do not disable receiver retirement to get a sample. FreeBSD time -l reports peak process RSS (KiB), converted to MiB; wall time includes local disk I/O. Results are a sample-based estimate, not a long-run retention guarantee. Repeat with other representative originals and streams before selecting default.
