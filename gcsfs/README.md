# gcsfs

> **Status: Maintenance-only / Deprecated**
>
> `github.com/spf13/afero/gcsfs` is in maintenance-only mode and deprecated for new projects. Existing imports will continue to work, and only critical security or compatibility fixes will be accepted; no new features are planned.

## Recommended Alternatives

Object storage semantics differ fundamentally from POSIX filesystems (atomic rename, random-access writes, directory metadata). For production cloud object storage in Go, prefer:

- **[`gocloud.dev/blob`](https://gocloud.dev/blob)** — Portable Go Cloud Development Kit blob API supporting Google Cloud Storage, AWS S3, and Azure Blob Storage.
- **[`cloud.google.com/go/storage`](https://pkg.go.dev/cloud.google.com/go/storage)** — Official Google Cloud Storage Go client.
- **Community Afero drivers** such as [`fclairamb/afero-s3`](https://github.com/fclairamb/afero-s3) if you specifically require an `afero.Fs` adapter over S3-compatible object storage.
