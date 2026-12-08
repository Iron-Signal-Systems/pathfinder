# Linux HCI evidence adapter (development)

Read-only Linux HCI monitor channel, one explicitly configured controller index. No commands are sent to the controller; no discovery, pairing, scan configuration or Wi-Fi changes. Report timestamp is host receipt time, not RF time. Passive_report denotes observation of the controller report, not proof of passive radio scanning.

Supported: legacy LE advertising/scan response (multiple reports per event), extended LE advertising/scan response (exact event bits, PHY, SID, interval and available RSSI/TX power), classic extended inquiry result. HCI event lengths, report lengths and address type are checked. Addresses and advertised UUIDs use canonical display byte order. Ordered AD/EIR type/length descriptors are retained; manufacturer and service selectors are exact. Conflicting scalar fields are omitted and marked partial. Fragmented extended data is not reassembled or decoded as a fresh AD prefix. Direct advertising target and unsupported AD values are outside the current schema. Unsupported HCI events, including ordinary inquiry and connection events, are counted rather than fabricated. No unrelated ACL payload is stored.

Reference: Linux include/net/bluetooth/hci.h (HCI event layouts). Native capture requires permission to bind HCI_CHANNEL_MONITOR and actual controller reports; an idle controller may yield no discovery observations. Monitor counters distinguish ignored, malformed, unsupported and emitted reports; kernel drop accounting and periodic health integration still required.

Not yet wired into managed producer, spool or sender service. Do not install this adapter on the deployed Pi. No existing sensor or backend change.
