# Pathfinder network sensors

Two managed Linux ARM64 profiles share the same capture/sender code. See [Gateway / UDM-Pro](unifi/udm-pro/README.md) and [Pi Zero 2 W](linux/pi-zero2w/README.md). Both emit V7 observations and V2 health; only Gateway currently enables V1 conntrack and V1 identity.

[Data map](../docs/SENSOR-DATA-MAP.md) · [Protocol contract](../docs/NETWORK-CONTROL-OBSERVATION-CONTRACT.md) · [Operational acceptance](../docs/SENSOR-OPERATIONAL-ACCEPTANCE.md).

The shared sensor engine is presently in unifi/udm-pro/go; the Pi package builds those same binaries with a separate resource/interface/lane profile. A separate implementation would introduce unnecessary semantic drift. No current release is implied.
