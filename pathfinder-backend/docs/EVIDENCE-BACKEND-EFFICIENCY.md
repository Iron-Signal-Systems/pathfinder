# Evidence backend efficiency

Measure source coverage and final slot release, not raw insert rows or worker allocation. B/C use eligible native slot discovery; separate bounded reclaim workers, no wave barrier. Soft shared CPU controller and worker limits in [architecture](EVIDENCE-BACKEND-ARCHITECTURE.md). Target 50k sustained completed workflow (100k stretch); Dec 13 final window 42,022/s average, 54,142/s best aligned 5m, 49,929/s best aligned 10m; peak sampled CPU 79.2%. Bulk release bursts are not sustained capacity. See [acceptance](SENSOR-SOR-ACCEPTANCE.md) for methods and open gates.
