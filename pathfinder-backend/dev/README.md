# Development and build

Development tools, shared backend acceptance, and the source-pinned C220 package. No deployed service or evidence is changed by this layout.

## Cleanup acceptance

The supported C220 package is [the retained backend package](deploy/c220/RETAINED-DEPLOYMENT.md). Build the exact reviewed source per supported target, preserve source and package hashes, and record native installation, lifecycle, data integrity, outage recovery, and resource/performance results. CI success alone is not native acceptance. Existing target acceptance covers the C220 backend (and separately Optic), UDM-Pro, and Raspberry Pi Zero 2 W. Orange Pi is a separate new hardware qualification and does not block acceptance of the existing targets. Do not activate a replacement or change protected main without operator approval.
