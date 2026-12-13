# Native rolling round-robin scheduling

Base e46fd2139469bc6460bc29a763676d4f7199e18d. Native B/C discovery is driven by committed native slot membership, not a full READY scan. C candidates require an exact B proof. Pending predecessors never consume a worker or the queue's growth credit. The existing stage workers repeat all proof, identity, generation and SQL checks; discovery is not authorization.

The bounded queue rotates across sealed slots first, one candidate per slot per round. Fewer remaining records and older slot age break ties. Smaller outstanding originals within a slot are considered first. A and receiver continue independently; there is no stop-and-wait wave. Reclamation remains unchanged and immediately returns fully authorized slots. The discovery connection for each of B/C is separately validated and performs only metadata reads. No schema, permissions, custody, or relational processing changes. Non-slot fixture discovery is unchanged.

The existing CPU-based adaptive limits still apply. For the next acceptance, B can be given a higher configured ceiling (up to 12, retaining its CPU guard), while A=6 C=8 R=4 are unchanged. This is demand-driven pipeline scheduling, not a newly introduced global worker-credit allocator. Measure before considering any further tuning.
