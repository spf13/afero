<p align="center">
  <a href="https://afero.spf13.com">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset=".github/afero-logo-dark.svg">
      <source media="(prefers-color-scheme: light)" srcset=".github/afero-logo-light.svg">
      <img src=".github/afero-logo-light.svg" alt="Afero" height="56">
    </picture>
  </a>
</p>

# Afero: Composable Writable Filesystems for Go

**Write against `afero.Fs` once, then run over local disk, memory, or archives and stack copy-on-write sandboxes, caches, and read-only views on top.**

<p align="center">
  <a href="https://afero.spf13.com"><strong>Website</strong></a> ·
  <a href="https://afero.spf13.com/docs/">Docs</a> ·
  <a href="https://pkg.go.dev/github.com/spf13/afero">Go Reference</a> ·
  <a href="https://github.com/spf13/afero/network/dependents">Used by 214k+ repos</a> ·
  <a href="https://github.com/sponsors/spf13">Sponsor</a>
</p>

<p align="center">
  <a href="https://github.com/spf13/afero/actions?query=workflow%3ACI"><img src="https://img.shields.io/github/actions/workflow/status/spf13/afero/ci.yaml?branch=master&amp;style=flat-square" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/spf13/afero"><img src="https://img.shields.io/badge/Go%20Reference-pkg.go.dev-007D9C?style=flat-square" alt="Go Reference"></a>
  <img src="https://img.shields.io/badge/Go-%3E%3D1.25-00ADD8?style=flat-square" alt="Go Version">
  <img src="https://img.shields.io/badge/License-Apache%202.0-3B82F6?style=flat-square" alt="License">
</p>

## Quickstart

```bash
go get github.com/spf13/afero
```

```go
package main

import "github.com/spf13/afero"

func main() {
	base := afero.NewReadOnlyFs(afero.NewOsFs())  // real disk, held immutable
	overlay := afero.NewMemMapFs()                // writes land in memory
	fs := afero.NewCopyOnWriteFs(base, overlay)   // reads fall through, writes never touch disk

	_ = afero.WriteFile(fs, "config.yaml", []byte("debug: true"), 0o644)
}
```

<p align="center">
  <strong>6.7k</strong> GitHub stars ·
  <strong>3.9k+</strong> Go modules import it on <a href="https://pkg.go.dev/github.com/spf13/afero?tab=importedby">pkg.go.dev</a> ·
  <strong>214k+</strong> repositories <a href="https://github.com/spf13/afero/network/dependents">depend on it</a>
</p>

## Why Afero?

Go's standard library gives you `io/fs` for read-only trees and `os.Root` (Go 1.24+) for kernel-enforced directory confinement on local disk. Afero provides the **composable, writable filesystem layer** alongside both:

**Key Features:**

*   **Composable Writable Layers:** Combine filesystems to create rich behaviors without touching application code:
    *   **Copy-on-Write Overlays:** Use `CopyOnWriteFs` to isolate writes in a scratch overlay while reading from an immutable base.
    *   **Caching:** Use `CacheOnReadFs` to layer a fast cache (like memory) over a slow backend.
    *   **Read-Only & Filtered Views:** Use `ReadOnlyFs` and `RegexpFs` to restrict mutations or filter visible entries.
    *   **Path Scoping & Confinement:** Use `BasePathFs` for lexical path prefixing over any `afero.Fs`; for kernel-enforced directory confinement on local disk, use Go's standard `*os.Root` (an `OsRootFs` adapter is planned).
*   **Standard Library Interop:** Bridge seamlessly with `io/fs` (`afero.NewIOFS` / `afero.FromIOFS`) and pair with Go 1.24+'s `*os.Root` when kernel-enforced local-disk confinement is required.
*   **`os` Package Compatibility:** Mirrors the standard `os` package operations, keeping adoption and refactoring straightforward.
*   **Fast In-Memory Testing:** Swap `OsFs` for `MemMapFs`, a concurrent-safe in-memory filesystem, to test complex read/write, rename, and layering logic with zero disk I/O.
*   **Multiple Backends:** Run the same code against local OS, in-memory storage, ZIP/TAR archives, or third-party cloud backends.

## Choosing Between `io/fs`, `os.Root`, and Afero

| Capability | `io/fs` (stdlib) | `os.Root` (Go 1.24+) | `afero.Fs` |
| :--- | :--- | :--- | :--- |
| **Read operations** | ✅ Standard interface | ✅ Local disk only | ✅ Any backend |
| **Create / write / rename / remove** | ❌ Read-only | ✅ Local disk only | ✅ Full read/write API |
| **Kernel-enforced confinement (blocks symlinks & TOCTOU)** | ⚠️ Backend-dependent | ✅ Yes (`openat2` / kernel handle) | ❌ `BasePathFs` is lexical only (use `*os.Root`; `OsRootFs` planned) |
| **Composable layers (CoW, cache, read-only, regex)** | ❌ Manual | ❌ Concrete OS type | ✅ Built-in wrappers |
| **Swappable backends (memory, ZIP/TAR, disk, 3rd-party)** | ✅ Read-only | ❌ Local OS only | ✅ Read/write & read-only |
| **When to pick it** | Read-only consumers, `embed.FS`, `fstest` | Direct local disk I/O with strict symlink/TOCTOU confinement | Writable filesystem abstraction, layered composition, or in-memory read/write testing |

Afero complements both standard library primitives—wrap any `afero.Fs` as a standard `io/fs.FS` with `afero.NewIOFS`, or adapt an `io/fs.FS` (such as `embed.FS`) into Afero with `afero.FromIOFS`:

```go
import "io/fs"

// Create a writable Afero filesystem
var myAferoFs afero.Fs = afero.NewMemMapFs()

// Expose it as a standard library fs.FS (read-only view)
var myIoFs fs.FS = afero.NewIOFS(myAferoFs)
```

## Installation

```bash
go get github.com/spf13/afero
```

```go
import "github.com/spf13/afero"
```

## Backend Reference

Every backend implements the same `afero.Fs` interface, chosen at construction time — nothing else in your code changes. Full per-backend guides and runnable examples live in the [docs](https://afero.spf13.com/docs/backends/).

| Type | Backend | Constructor | Description | Status |
| :--- | :--- | :--- | :--- | :--- |
| **Core** | **OsFs** | `afero.NewOsFs()` | Interacts with the real operating system filesystem. Use in production. | ✅ Official |
| | **MemMapFs** | `afero.NewMemMapFs()` | A fast, atomic, concurrent-safe, in-memory filesystem. Ideal for testing. | ✅ Official |
| **Composition** | **CopyOnWriteFs**| `afero.NewCopyOnWriteFs(base, overlay)` | A read-only base with a writable overlay. Ideal for sandboxing. | ✅ Official |
| | **CacheOnReadFs**| `afero.NewCacheOnReadFs(base, cache, ttl)` | Lazily caches files from a slow base into a fast layer on first read. | ✅ Official |
| | **BasePathFs** | `afero.NewBasePathFs(source, path)` | Lexical path prefixing to a subdirectory (not a symlink/TOCTOU sandbox; use Go's `*os.Root` for kernel confinement; `OsRootFs` planned). | ✅ Official |
| | **ReadOnlyFs** | `afero.NewReadOnlyFs(source)` | Provides a read-only view, preventing any modifications. | ✅ Official |
| | **RegexpFs** | `afero.NewRegexpFs(source, regexp)` | Filters a filesystem, only showing files that match a regex. | ✅ Official |
| **Utility** | **HttpFs** | `afero.NewHttpFs(source)` | Wraps any Afero filesystem to be served via `http.FileServer`. | ✅ Official |
| **Archives** | **ZipFs** | `zipfs.New(zipReader)` | Read-only access to files within a ZIP archive. | ✅ Official |
| | **TarFs** | `tarfs.New(tarReader)` | Read-only access to files within a TAR archive. | ✅ Official |
| **Network** | **GcsFs** | `gcsfs.NewGcsFs(...)` | Google Cloud Storage backend. For new projects, prefer [`gocloud.dev/blob`](https://gocloud.dev/blob) or community drivers like [`fclairamb/afero-s3`](https://github.com/fclairamb/afero-s3). | ⚠️ Maintenance-only / Deprecated |
| | **SftpFs** | `sftpfs.New(...)` | SFTP backend. For new projects, prefer [`github.com/pkg/sftp`](https://github.com/pkg/sftp) directly. | ⚠️ Maintenance-only / Deprecated |
| **3rd Party Cloud** | **S3Fs** | [`fclairamb/afero-s3`](https://github.com/fclairamb/afero-s3) | Production-ready S3 backend built on official AWS SDK. | 🔹 3rd Party |
| | **MinioFs** | [`cpyun/afero-minio`](https://github.com/cpyun/afero-minio) | MinIO object storage backend with S3 compatibility. | 🔹 3rd Party |
| | **DriveFs** | [`fclairamb/afero-gdrive`](https://github.com/fclairamb/afero-gdrive) | Google Drive backend with streaming support. | 🔹 3rd Party |
| | **DropboxFs** | [`fclairamb/afero-dropbox`](https://github.com/fclairamb/afero-dropbox) | Dropbox backend with streaming support. | 🔹 3rd Party |
| **3rd Party Specialized** | **GitFs** | [`tobiash/go-gitfs`](https://github.com/tobiash/go-gitfs) | Git repository filesystem (read-only, Afero compatible). | 🔹 3rd Party |
| | **DockerFs** | [`unmango/aferox`](https://github.com/unmango/aferox) | Docker container filesystem access. | 🔹 3rd Party |
| | **GitHubFs** | [`unmango/aferox`](https://github.com/unmango/aferox) | GitHub repository and releases filesystem. | 🔹 3rd Party |
| | **FilterFs** | [`unmango/aferox`](https://github.com/unmango/aferox) | Filesystem filtering with predicates. | 🔹 3rd Party |
| | **IgnoreFs** | [`unmango/aferox`](https://github.com/unmango/aferox) | .gitignore-aware filtering filesystem. | 🔹 3rd Party |
| | **FUSEFs** | [`JakWai01/sile-fystem`](https://github.com/JakWai01/sile-fystem) | Generic FUSE implementation using any Afero backend. | 🔹 3rd Party |

## Quick Start: The Power of Abstraction

The core of Afero is the `afero.Fs` interface. By designing your functions to accept this interface rather than calling `os.*` functions directly, your code instantly becomes more flexible and testable.

### 1. Refactor Your Code

Change functions that rely on the `os` package to accept `afero.Fs`.

```go
// Before: Coupled to the OS and difficult to test
// func ProcessConfiguration(path string) error {
//     data, err := os.ReadFile(path)
//     ...
// }

import "github.com/spf13/afero"

// After: Decoupled, flexible, and testable
func ProcessConfiguration(fs afero.Fs, path string) error {
    // Use Afero utility functions which mirror os/ioutil
    data, err := afero.ReadFile(fs, path)
    // ... process the data
    return err
}
```

### 2. Usage in Production

In your production environment, inject the `OsFs` backend, which wraps the standard operating system calls.

```go
func main() {
    // Use the real OS filesystem
    AppFs := afero.NewOsFs()
    ProcessConfiguration(AppFs, "/etc/myapp.conf")
}
```

### 3. Usage in Testing

Steps 1 and 2 represent the entire production footprint: accept `afero.Fs` instead of calling `os` directly, then inject `OsFs` at the call site. That's it. Swap `OsFs` for `MemMapFs` and the whole thing runs in memory, with no disk access and nothing to clean up:

```go
func TestProcessConfiguration(t *testing.T) {
    // Use the in-memory filesystem
    AppFs := afero.NewMemMapFs()
    
    // Pre-populate the memory filesystem for the test
    configPath := "/test/config.json"
    afero.WriteFile(AppFs, configPath, []byte(`{"feature": true}`), 0644)

    // Run the test entirely in memory
    err := ProcessConfiguration(AppFs, configPath)
    if err != nil {
        t.Fatal(err)
    }
}
```

## Afero's Superpower: Composition

Afero's most unique feature is its ability to combine filesystems. This allows you to build complex behaviors out of simple components, keeping your application logic clean. See [Composition](https://afero.spf13.com/docs/composition/) in the docs for the full pattern catalog.

### Example 1: Sandboxing with Copy-on-Write

**Problem:** You want integration tests that exercise code against real configuration files without any risk of accidentally modifying them. Or you need to let untrusted code "modify" system files in a fully contained environment.

All writes are captured in the in-memory overlay; the base is never touched:

```go
// 1. The base layer is the real OS, made read-only for safety.
baseFs := afero.NewReadOnlyFs(afero.NewOsFs())

// 2. The overlay layer is a temporary in-memory filesystem for changes.
overlayFs := afero.NewMemMapFs()

// 3. Combine them. Reads fall through to the base; writes only hit the overlay.
sandboxFs := afero.NewCopyOnWriteFs(baseFs, overlayFs)

// The application can now "modify" /etc/hosts, but the changes are isolated in memory.
afero.WriteFile(sandboxFs, "/etc/hosts", []byte("127.0.0.1 sandboxed-app"), 0644)

// The real /etc/hosts on disk is untouched.
```

### Example 2: Caching a Slow Filesystem

**Problem:** Your application reads the same files repeatedly from a slow backend network storage, cloud, SFTP. You want instant repeated reads without rewriting a single line of file-access code.

Layer a fast in-memory cache in front; the first read fetches and caches, every subsequent read is instant:

```go
import "time"

// Assume 'remoteFs' is a slow backend (e.g., SFTP or GCS)
var remoteFs afero.Fs 

// 'cacheFs' is a fast in-memory backend
cacheFs := afero.NewMemMapFs()

// Create the caching layer. Cache items for 5 minutes upon first read.
cachedFs := afero.NewCacheOnReadFs(remoteFs, cacheFs, 5*time.Minute)

// The first read is slow (fetches from remote, then caches)
data1, _ := afero.ReadFile(cachedFs, "data.json")

// The second read is instant (serves from memory cache)
data2, _ := afero.ReadFile(cachedFs, "data.json")
```

### Example 3: Subdirectory Path Prefixing (`BasePathFs`) vs. Kernel Confinement (`os.Root`)

**Problem:** You want a component to operate relative to a subdirectory root on any `afero.Fs` (in-memory, archive, or composed layer).

```go
memFs := afero.NewMemMapFs()

// Scope operations to /workspace/public via lexical path prefixing
scopedFs := afero.NewBasePathFs(memFs, "/workspace/public")

// To the caller, "/" maps to "/workspace/public"
dirInfo, err := afero.ReadDir(scopedFs, "/")

// Lexical parent traversal ("../") is rejected
_, err = scopedFs.Open("../secrets.txt") // Returns an error
```

> **Security note:** `BasePathFs` performs **lexical path prefixing only**. It does **not** prevent symlink escapes or TOCTOU races on an OS filesystem and is **not** a chroot or security jail. When you need kernel-enforced directory confinement against untrusted paths or symlinks on local disk, use Go's standard `*os.Root` (an `OsRootFs` adapter is planned).

## Real-World Use Cases

### Build Cloud-Agnostic Applications

Write applications that seamlessly work with different storage backends:

```go
type DocumentProcessor struct {
    fs afero.Fs
}

func NewDocumentProcessor(fs afero.Fs) *DocumentProcessor {
    return &DocumentProcessor{fs: fs}
}

func (p *DocumentProcessor) Process(inputPath, outputPath string) error {
    // This code works whether fs is local disk, cloud storage, or memory
    content, err := afero.ReadFile(p.fs, inputPath)
    if err != nil {
        return err
    }
    
    processed := processContent(content)
    return afero.WriteFile(p.fs, outputPath, processed, 0644)
}

// Use with local filesystem
processor := NewDocumentProcessor(afero.NewOsFs())

// Use with a community cloud storage backend (e.g., fclairamb/afero-s3)
processor := NewDocumentProcessor(s3Fs)

// Use with in-memory filesystem for testing
processor := NewDocumentProcessor(afero.NewMemMapFs())
```

### Treating Archives as Filesystems

ZIP and TAR archives are directories in disguise. Afero exposes them as a standard `afero.Fs`—which means **any code that already accepts `afero.Fs` works unchanged against an archive**, with no extraction, no temp directory, and no cleanup required.

This is particularly useful when:
- Processing uploaded ZIP files in a web handler without writing decompressed content to disk
- Reading fixture data bundled into a binary without `//go:embed`
- Writing archive inspection or transformation tools that reuse the same traversal logic as your real filesystem code
- Running tests against a canned, read-only snapshot of a directory tree shipped as a `.zip`
- ZIP entries are streamed without retaining their decompressed prefix. Backward seeks and positional reads
  may decompress the preceding bytes again, trading random-access speed for bounded memory use.

```go
import (
    "archive/zip"
    "github.com/spf13/afero/zipfs"
)

// Open any .zip — from disk, an HTTP response body, or memory
zipFile, _ := zip.OpenReader("bundle.zip")
defer zipFile.Close()

// Treat the archive as a filesystem — no extraction needed
archiveFS := zipfs.New(&zipFile.Reader)

// The same code that works with OsFs or MemMapFs works here unchanged
content, err := afero.ReadFile(archiveFS, "docs/readme.md")
entries, err := afero.ReadDir(archiveFS, "configs/")
```

### Serving Any Filesystem over HTTP

Use `HttpFs` to expose any Afero filesystem—even one created dynamically in memory—through a standard Go web server.

```go
import (
    "net/http"
    "github.com/spf13/afero"
)

func main() {
    memFS := afero.NewMemMapFs()
    afero.WriteFile(memFS, "index.html", []byte("<h1>Hello from Memory!</h1>"), 0644)

    // Wrap the memory filesystem to make it compatible with http.FileServer.
    httpFS := afero.NewHttpFs(memFS)

    http.Handle("/", http.FileServer(httpFS.Dir("/")))
    http.ListenAndServe(":8080", nil)
}
```

### Testing Made Simple

One of Afero's greatest strengths is making filesystem-dependent code easily testable:

```go
func SaveUserData(fs afero.Fs, userID string, data []byte) error {
    filename := fmt.Sprintf("users/%s.json", userID)
    return afero.WriteFile(fs, filename, data, 0644)
}

func TestSaveUserData(t *testing.T) {
    // Create a clean, fast, in-memory filesystem for testing
    testFS := afero.NewMemMapFs()
    
    userData := []byte(`{"name": "John", "email": "john@example.com"}`)
    err := SaveUserData(testFS, "123", userData)
    
    if err != nil {
        t.Fatalf("SaveUserData failed: %v", err)
    }
    
    // Verify the file was saved correctly
    saved, err := afero.ReadFile(testFS, "users/123.json")
    if err != nil {
        t.Fatalf("Failed to read saved file: %v", err)
    }
    
    if string(saved) != string(userData) {
        t.Errorf("Data mismatch: got %s, want %s", saved, userData)
    }
}
```

**Benefits of testing with Afero:**
- ⚡ **Fast** - No disk I/O, tests run in memory
- 🔄 **Reliable** - Each test starts with a clean slate
- 🧹 **No cleanup** - Memory is automatically freed
- 🔒 **Safe** - Can't accidentally modify real files
- 🏃 **Parallel** - Tests can run concurrently without conflicts

## Third-Party Backends & Ecosystem

> **Note on `gcsfs` and `sftpfs`:** The in-repo `github.com/spf13/afero/gcsfs` and `github.com/spf13/afero/sftpfs` submodules are **maintenance-only / deprecated** (security and compatibility fixes only; no new features). For cloud object storage (GCS, S3, Azure Blob), we recommend [`gocloud.dev/blob`](https://gocloud.dev/blob) or mature community Afero drivers such as [`fclairamb/afero-s3`](https://github.com/fclairamb/afero-s3). For SFTP, prefer [`github.com/pkg/sftp`](https://github.com/pkg/sftp) directly.

The Afero community has developed numerous backends and tools that extend the library's capabilities. Below are curated, well-maintained options organized by maturity and reliability.

### Featured Community Backends

These are mature, reliable backends that we can confidently recommend for production use:

#### **Amazon S3** - [`fclairamb/afero-s3`](https://github.com/fclairamb/afero-s3)
Production-ready S3 backend built on the official AWS SDK for Go.

```go
import "github.com/fclairamb/afero-s3"

s3fs := s3.NewFs(bucket, session)
```

#### **MinIO** - [`cpyun/afero-minio`](https://github.com/cpyun/afero-minio)
MinIO object storage backend providing S3-compatible object storage with deduplication and optimization features.

```go
import "github.com/cpyun/afero-minio"

minioFs := miniofs.NewMinioFs(ctx, "minio://endpoint/bucket")
```

### Community & Specialized Backends

#### Cloud Storage

- **Google Drive** - [`fclairamb/afero-gdrive`](https://github.com/fclairamb/afero-gdrive)  
  Streaming support; no write-seeking or POSIX permissions; no files listing cache

- **Dropbox** - [`fclairamb/afero-dropbox`](https://github.com/fclairamb/afero-dropbox)  
  Streaming support; no write-seeking or POSIX permissions

#### Version Control Systems

- **Git Repositories** - [`tobiash/go-gitfs`](https://github.com/tobiash/go-gitfs)  
  Read-only filesystem abstraction for Git repositories. Works with bare repositories and provides filesystem view of any git reference. Uses go-git for repository access.

#### Container and Remote Systems

- **Docker Containers** - [`unmango/aferox`](https://github.com/unmango/aferox)  
  Access Docker container filesystems as if they were local filesystems

- **GitHub API** - [`unmango/aferox`](https://github.com/unmango/aferox)  
  Turn GitHub repositories, releases, and assets into browsable filesystems

#### FUSE Integration

- **Generic FUSE** - [`JakWai01/sile-fystem`](https://github.com/JakWai01/sile-fystem)  
  Mount any Afero filesystem as a FUSE filesystem, allowing any Afero backend to be used as a real mounted filesystem

#### Specialized Filesystems

- **FAT32 Support** - [`aligator/GoFAT`](https://github.com/aligator/GoFAT)  
  Pure Go FAT filesystem implementation (currently read-only)

### Interface Adapters & Utilities

**Cross-Interface Compatibility:**
- [`jfontan/go-billy-desfacer`](https://github.com/jfontan/go-billy-desfacer) - Adapter between Afero and go-billy interfaces (for go-git compatibility)
- [`Maldris/go-billy-afero`](https://github.com/Maldris/go-billy-afero) - Alternative wrapper for using Afero with go-billy
- [`c4milo/afero2billy`](https://github.com/c4milo/afero2billy) - Another Afero to billy filesystem adapter

**Working Directory Management:**
- [`carolynvs/aferox`](https://github.com/carolynvs/aferox) - Working directory-aware filesystem wrapper

**Advanced Filtering:**
- [`unmango/aferox`](https://github.com/unmango/aferox) includes multiple specialized filesystems:
  - **FilterFs** - Predicate-based file filtering
  - **IgnoreFs** - .gitignore-aware filtering
  - **WriterFs** - Dump writes to io.Writer for debugging

#### Developer Tools & Utilities

**nhatthm Utility Suite** - Essential tools for Afero development:
- [`nhatthm/aferocopy`](https://github.com/nhatthm/aferocopy) - Copy files between any Afero filesystems
- [`nhatthm/aferomock`](https://github.com/nhatthm/aferomock) - Mocking toolkit for testing
- [`nhatthm/aferoassert`](https://github.com/nhatthm/aferoassert) - Assertion helpers for filesystem testing

### Ecosystem Showcase

**Windows Virtual Drives** - [`balazsgrill/potatodrive`](https://github.com/balazsgrill/potatodrive)  
Mount any Afero filesystem as a Windows drive letter. Brilliant demonstration of Afero's power!

### Modern Asset Embedding (Go 1.16+)

Instead of third-party tools, use Go's native `//go:embed` with Afero:

```go
import (
    "embed"
    "github.com/spf13/afero"
)

//go:embed assets/*
var assetsFS embed.FS

func main() {
    // Convert embedded files to Afero filesystem
    fs := afero.FromIOFS(assetsFS)
    
    // Use like any other Afero filesystem
    content, _ := afero.ReadFile(fs, "assets/config.json")
}
```

## Contributing

We welcome contributions! Focus areas for the core library include standard library interoperability (`io/fs`, `os.Root`), concurrency and semantic correctness across wrappers, and ecosystem adapters. Cloud and network storage backends live best as dedicated third-party modules rather than inside this repository.

To contribute:
1. Fork the repository
2. Create your feature branch (`git checkout -b my-new-feature`)
3. Commit your changes (`git commit -am 'Add some feature'`)
4. Push to the branch (`git push origin my-new-feature`)
5. Create a new Pull Request

## Works together · spf13 Go ecosystem

| Project | Role |
| :--- | :--- |
| **[Cobra](https://cobra.dev)** | Commander for modern Go CLIs — commands, flags, completions, docs |
| **[Viper](https://viper.spf13.com)** | Configuration layer — files, env, flags, remote stores |
| **[pflag](https://pflag.spf13.com)** | POSIX/GNU-style flags behind Cobra and Viper |
| **[Afero](https://afero.spf13.com)** | Composable, writable filesystem abstraction — this repository |
| **[FileFlow](https://fileflow.spf13.com)** | Safe file moves, copies, and renames across filesystems and untrusted paths |
| **[Pathologize](https://pathologize.spf13.com)** | Turns untrusted path segments into safe filenames |
| **[Molt](https://molt.spf13.com)** | Signed self-updates for Go programs |

## License

Afero is released under the [Apache 2.0 license](https://github.com/spf13/afero/blob/master/LICENSE.txt). If it saves you time, [sponsor its development](https://github.com/sponsors/spf13).

## Additional Resources

- [Full API Documentation](https://pkg.go.dev/github.com/spf13/afero)
- [Release Notes](https://github.com/spf13/afero/releases)
- [GitHub Issues](https://github.com/spf13/afero/issues)
- [Security Policy](https://github.com/spf13/afero/blob/master/SECURITY.md)

---

*Afero comes from the Latin roots Ad-Facere, meaning "to make" or "to do" - fitting for a library that empowers you to make and do amazing things with filesystems.*
