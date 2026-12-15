# Pi Zero 2 W native wireless discovery checkpoint

2026-12-08 09:32–09:34 UTC, operator-provided diagnostics. Sanitized aggregate results only; no SSIDs, device identifiers, advertising bytes or credentials retained in this document.

## Native capability results

- Bluetooth unblocked and final controller powered, non-discoverable, non-pairable, discovery stopped. Initial power/discoverability commands returned Busy/Failed; final controller state independently confirmed.
- Associated passive Wi-Fi scan returned exit 0, eight BSS entries on channels 3, 6 and 11; association remained present afterward. Current driver does not advertise monitor mode.
- BLE discovery returned exit 0, 22 newly reported addresses, 240 RSSI property updates, 10 manufacturer-data key updates. These are BlueZ observations, not a raw advertisement count or distinct physical-device count.
- Classic inquiry returned exit 0, one newly reported address. BlueZ removed cached device objects during the test; deletion is not proof of device departure. Separate CLI stop-discovery calls returned Failed, but final controller Discovering=no.
- Both existing sensor and sender services active before and after. Sender at end had 2,218,185 settled network observations, 2,348 health records, zero pending and zero reported delivery/transfer failures; health records advanced during test period. Available memory unchanged at 259 MiB in before/after snapshots.
- Sender local TCP port changed between earlier and later snapshots: never hardcode an ephemeral source port.

## Gate disposition

Native discovery capability demonstrated for Wi-Fi, BLE and Classic independently. Not an acceptance claim for concurrent sustained acquisition, production collectors, packet-loss continuity, passive-only BLE scanning, complete RF coverage, wire contracts, backend admission, verification or storage lifecycle. No operational service changes or raw user evidence committed.

Next: bounded concurrent radio/transport test and native acquisition development under the wireless observation contract. Keep Wi-Fi associated; do not stop existing Pathfinder services. Preserve individual fresh observed events, not just final device-cache inventory. Monitor capture loss, memory, queue depth, scan errors and receipt deltas across at least one full configured publication interval.
