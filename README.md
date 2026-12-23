# Replay Processor

A small Go service that takes replay data over HTTP, compresses it with gzip and uploads it to S3-compatible storage.

Handling compression and storage uploads off-server keeps that workload off the game server.
