# Security Policy

## Reporting a Vulnerability

Do **not** open a public issue for genuine security vulnerabilities. Instead, report them privately via [GitHub Private Vulnerability Reporting](https://github.com/spf13/afero/security/advisories/new).

## Scope & Threat Model

Afero is a Go filesystem abstraction library, not a sandboxed runtime or network service. Callers are responsible for validating untrusted input before passing it to Afero APIs unless explicitly using a kernel-enforced confining boundary such as Go's `*os.Root`.

**Important distinction between `BasePathFs` and `os.Root`:**

- `BasePathFs` performs **lexical path prefixing only** over an arbitrary `afero.Fs`. It rejects lexical parent traversal (such as `../`), but it does **not** prevent symlink escapes or TOCTOU races on real OS filesystems and is **not** a security sandbox or chroot.
- Kernel-enforced directory confinement against symlink escapes and concurrent filesystem TOCTOU races belongs strictly to Go's `*os.Root` (and any future `*os.Root`-backed Afero wrapper such as `OsRootFs`).

### In Scope (Report Privately)

- Lexical path-prefix bypasses in `BasePathFs` (without symlinks or TOCTOU races) or write bypasses in `ReadOnlyFs`.
- Escapes from kernel-enforced confinement in any `*os.Root`-backed Afero wrapper (once introduced).
- Unintended privilege escalation or credential exposure caused by Afero internals when used as documented.

### Out of Scope (Open a Regular GitHub Issue)

The following are treated as ordinary robustness bugs or documented architectural boundaries, **not** CVE-eligible security vulnerabilities:

- Symlink escapes or TOCTOU races through `BasePathFs` over `OsFs` (`BasePathFs` is lexical path prefixing only; use Go's `*os.Root` for kernel-enforced confinement).
- Path traversal when callers pass unvalidated user input directly to unconfined filesystems (`OsFs`, `MemMapFs`, `TempFile`/`TempDir` patterns, etc.).
- Panics, `EOF`, or memory exhaustion when feeding untrusted or corrupted archives into `tarfs` or `zipfs`.
- Automated scanner findings without a realistic, exploitable trust-boundary violation.
