[caveman: aged Write/Edit input archived (1576 bytes) — use caveman_retrieve for verbatim bytes]
<<ccr:ccr_3a90e4c5b9a73fea19d9eac8cfda4d7a>>
## Managing users from the command line

`ncclone -config config.yaml user list|add|passwd|delete|enable|disable|admin`. It reads the database directly, so it works with the server stopped or running. Lost the admin password: `ncclone -config config.yaml user passwd admin`.

`ncclone -config config.yaml mount list` shows the mounts; `mount rescan [id|all]` reads a mount's whole tree now. Without it, files added or changed directly on disk or in a bucket show up folder by folder as users open them.

## License

GNU AGPL-3.0, see `LICENSE`. If you run a modified version as a network service, you must offer its source to its users.
