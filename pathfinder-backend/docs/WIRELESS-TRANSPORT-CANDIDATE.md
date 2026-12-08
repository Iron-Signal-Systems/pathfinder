# Wireless transport candidate

Development only. The shared bulk descriptor recognizes wifi/1, bluetooth_classic/1 and bluetooth_le/1 for offline framing and validation. No new transfer envelope, HTTP route or receipt format.

ValidateWirelessCandidateMember uses the existing streaming raw/encoded digest and length proof, gzip checks and LF/count validation. It applies exact canonical typed decoding against the registered sensor, counts represented reports separately from source lines, and reports actual earliest/latest nanosecond extrema. It never creates custody. A failed member returns no summary. Memory is bounded by one wireless line plus the shared streaming buffers.

The shared sender rejects wireless delivery; the receiver rejects any manifest containing a wireless member before calling READY, and direct READY bulk calls reject the same roster before processing. Single-batch admission and READY key/receipt roster remain unchanged. Mixed envelopes cannot partially enter READY through this candidate. No sensor producer or transport configuration is enabled.

Remaining: independent sender lane/spool integration, version and role admission gates, READY receipt/replay/retirement roster, whole-original A/B dispatch and proof, retention floors/maintenance, mixed-stream acceptance. Only after all gates are proven may admission be enabled explicitly. Existing wired operation remains unchanged.
