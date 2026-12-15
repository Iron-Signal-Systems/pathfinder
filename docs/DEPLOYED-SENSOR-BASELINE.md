# Deployed sensor source inventory

Observed December 15, 2026. Linux arm64, all four running binaries report vcs.modified=false. Inactive legacy V6 and standalone Pi V7 services are not the running profile. No deployment or service change is authorized by this integration.

| Device / executable | Exact source revision | SHA256 of running executable |
| --- | --- | --- |
| Gateway sensor | 84794d42aab1198db96a43fe9c722ceb8846678f | f8977296f9cbddeda03b9827872f1531e23766b677ee0f32b45c844ce668341e |
| Gateway sender-v7 | 84794d42aab1198db96a43fe9c722ceb8846678f | b04f00ef4ecec5015418f3bfe8e7b39ab014199673492aab438432df6fd5e48e |
| Pi wireless collector | 1a9fa0c9a2791826188ceee7ef8c99c8594462f0 | 0354021cb2a9d76eb219831b5a61de1da82f13c0bb86a18ac9584083b60a780b |
| Pi wireless sender | 49c532c8b9f543cc15ffd08d65d3837037f8bfad | d99413d2c63293e556afeb775eebd9cb2fa96484e278148841cce69dc78df655 |

Pi collector and sender were built with Go 1.27.4, CGO_ENABLED=0, GOARM64=v8.0, trimpath. Collector also links godbus/dbus/v5 v5.1.0. Reproduce each binary from its exact full source pin; this table records live executable hashes, not an independently verified sensor package manifest. Gateway executable paths: /data/pathfinder-managed/bin/pathfinder-sensor and pathfinder-sender-v7. Pi paths: /var/lib/pathfinder-pi-wireless/bin/pathfinder-sensor and pathfinder-sender. Wireless profile is active on Pi, not separate wired and wireless collector instances.

## Integrated common development baseline

Use the newest actually deployed sensor source subtree (49c532c8b9f543cc15ffd08d65d3837037f8bfad); the Pi collector pin is its ancestor, two commits earlier, with sender changes and deployment/test changes in between. The older Gateway source is preserved in ancestry for exact reproduction; do not claim a new common build is byte-identical to Gateway. Retain current main's canonical bulk and wirelessv1 framework, including the backend's explicit three-family roster; import only the missing diagnostic wire/wireless package. The deployed Pi pin's bulk.go differs from main (legacy combined bluetooth descriptor admission); do not weaken backend admission. All other framework files match the Pi sender pin after adding the diagnostic package. This is a common integration candidate, not a claim that one checkout can reproduce three distinct historical builds without checking out their pins. Combined CI and native acceptance of a new common binary remain separate. Do not reactivate old A/B compatibility SQL or legacy V6 runtime. Newer development stays in its owning branch until approved.

Source reproduction: checkout each exact revision in a clean separate worktree; use its own original package build and profile, verify executable hash before any replacement. No restart or installation is part of this repository work.
