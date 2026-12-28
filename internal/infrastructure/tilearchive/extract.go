package tilearchive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrUnsupportedFormat reports an input that sniffs as neither zip nor
// tar(.gz); filename and Content-Type are never trusted.
var ErrUnsupportedFormat = errors.New("unsupported archive format: must be zip or tar")

// ErrInvalidArchive reports a corrupt zip or tar archive.
var ErrInvalidArchive = errors.New("invalid archive file")

// ErrArchiveTooLarge reports an archive exceeding the extraction limits, e.g. a
// small, highly compressed upload that unpacks to fill the disk.
var ErrArchiveTooLarge = fmt.Errorf("%w: extracted contents too large", ErrInvalidArchive)

const (
	// MaxExtractedSize is the most one archive may unpack to. PNG tiles barely
	// compress, so that is roughly the archive's own size plus block overhead,
	// and no larger archive is worth accepting.
	MaxExtractedSize int64 = 16 << 30

	maxExtractedFileSize int64 = 64 << 20

	// extractBlockSize is the least an entry is charged, so millions of empty
	// files can't exhaust inodes for free.
	extractBlockSize int64 = 4 << 10
)

// extractBudget tracks how much more an archive may unpack to. It isn't safe
// for concurrent use.
type extractBudget struct {
	remaining   int64
	maxFileSize int64
}

func newExtractBudget() *extractBudget {
	return &extractBudget{remaining: MaxExtractedSize, maxFileSize: maxExtractedFileSize}
}

// charge rounds n up to whole blocks, at least one.
func (b *extractBudget) charge(n int64) error {
	blocks := max(1, (n+extractBlockSize-1)/extractBlockSize)
	if blocks > b.remaining/extractBlockSize {
		return fmt.Errorf("%w: over the %d byte total limit", ErrArchiveTooLarge, MaxExtractedSize)
	}

	b.remaining -= blocks * extractBlockSize

	return nil
}

func (b *extractBudget) fileLimit() int64 {
	return min(b.maxFileSize, b.remaining)
}

// A version may only contain numeric directories and numeric .png files.
var numericPNGRE = regexp.MustCompile(`^[0-9]+\.png$`)

// ExtractArchive extracts tmpPath into a fresh staging directory under dir,
// which the caller must remove; on failure it cleans up itself. Staging under
// dir rather than os.TempDir keeps the caller's final rename on one filesystem,
// and so atomic.
func ExtractArchive(tmpPath, dir string) (stagingDir string, err error) {
	format, err := sniffArchiveFormat(tmpPath)
	if err != nil {
		return "", fmt.Errorf("inspect archive: %w", err)
	}

	if format == archiveUnknown {
		return "", ErrUnsupportedFormat
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("prepare storage: %w", err)
	}

	stagingDir, err = os.MkdirTemp(dir, stagingPrefix+"*")
	if err != nil {
		return "", fmt.Errorf("prepare extraction: %w", err)
	}

	budget := newExtractBudget()

	switch format {
	case archiveZip:
		err = extractZip(tmpPath, stagingDir, budget)
	case archiveTarGz:
		err = extractTar(tmpPath, stagingDir, true, budget)
	case archiveTar:
		err = extractTar(tmpPath, stagingDir, false, budget)
	case archiveUnknown:
		err = errors.New("unsupported archive format")
	}

	if err != nil {
		_ = os.RemoveAll(stagingDir)

		if errors.Is(err, ErrArchiveTooLarge) {
			return "", err
		}

		return "", fmt.Errorf("%w: %v", ErrInvalidArchive, err) //nolint:errorlint // ErrInvalidArchive (the sentinel callers match via errors.Is) is the %w here; err's message is included via %v for context only
	}

	return stagingDir, nil
}

type archiveFormat int

const (
	archiveUnknown archiveFormat = iota
	archiveZip
	archiveTarGz
	archiveTar
)

var (
	zipMagic      = []byte("PK\x03\x04")
	zipEmptyMagic = []byte("PK\x05\x06")
	gzipMagic     = []byte{0x1f, 0x8b}
	tarMagic      = []byte("ustar")
)

// sniffArchiveFormat relies on magic numbers rather than a client-supplied
// filename or Content-Type. A plain tar has none at offset 0, but ustar's magic
// at offset 257 is reliable enough.
func sniffArchiveFormat(path string) (archiveFormat, error) {
	f, err := os.Open(path) //nolint:gosec // path is a server-generated temp file name, not user input
	if err != nil {
		return archiveUnknown, fmt.Errorf("open upload: %w", err)
	}
	defer func() { _ = f.Close() }()

	header := make([]byte, 262)

	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return archiveUnknown, fmt.Errorf("read upload: %w", err)
	}

	header = header[:n]

	switch {
	case bytes.HasPrefix(header, zipMagic), bytes.HasPrefix(header, zipEmptyMagic):
		return archiveZip, nil
	case bytes.HasPrefix(header, gzipMagic):
		return archiveTarGz, nil
	case len(header) >= 262 && bytes.Equal(header[257:262], tarMagic):
		return archiveTar, nil
	default:
		return archiveUnknown, nil
	}
}

// extractTar skips invalid entries like extractZip, failing only on an
// unreadable archive, a write failure or an exhausted budget.
func extractTar(tarPath, destDir string, gzipped bool, budget *extractBudget) error {
	f, err := os.Open(tarPath) //nolint:gosec // tarPath is a server-generated temp file name, not user input
	if err != nil {
		return fmt.Errorf("open tar: %w", err)
	}
	defer func() { _ = f.Close() }()

	var r io.Reader = f
	if gzipped {
		gr, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("open gzip: %w", err)
		}
		defer func() { _ = gr.Close() }()

		r = gr
	}

	cleanDest := filepath.Clean(destDir)

	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}

		if !strings.Contains(hdr.Name, "..") {
			if err := extractTarEntry(tr, hdr, cleanDest, budget); err != nil {
				return err
			}
		}
	}

	return nil
}

// extractTarEntry returns nil for a skipped entry (symlink, non-regular file or
// invalid name).
func extractTarEntry(tr *tar.Reader, hdr *tar.Header, cleanDest string, budget *extractBudget) error {
	if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
		slog.Warn("skipping symlink archive entry", "entry", hdr.Name)
		return nil
	}

	isDir := hdr.Typeflag == tar.TypeDir

	name := hdr.Name
	if strings.Contains(name, "..") {
		slog.Warn("skipping archive entry with parent traversal", "entry", name)
		return nil
	}

	if isDir && !strings.HasSuffix(name, "/") {
		name += "/"
	}

	targetPath, ok := resolveExtractTarget(cleanDest, name)
	if !ok {
		return nil
	}

	if isDir {
		return extractDir(targetPath, budget)
	}

	if hdr.Typeflag != tar.TypeReg {
		slog.Warn("skipping non-regular archive entry", "entry", hdr.Name)
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o750); err != nil {
		return fmt.Errorf("create dir for %s: %w", targetPath, err)
	}

	return writeExtractedFile(tr, targetPath, budget)
}

// extractZip skips entries that escape destDir, are symlinks or don't match the
// numeric layout, failing only on an unreadable zip, a write failure or an
// exhausted budget.
func extractZip(zipPath, destDir string, budget *extractBudget) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer func() { _ = zr.Close() }()

	cleanDest := filepath.Clean(destDir)

	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			slog.Warn("skipping symlink archive entry", "entry", f.Name)
			continue
		}

		if strings.Contains(f.Name, "..") {
			slog.Warn("skipping archive entry with parent traversal", "entry", f.Name)
			continue
		}

		targetPath, ok := resolveExtractTarget(cleanDest, f.Name)
		if !ok {
			continue
		}

		if f.FileInfo().IsDir() {
			if err := extractDir(targetPath, budget); err != nil {
				return err
			}

			continue
		}

		if err := os.MkdirAll(filepath.Dir(targetPath), 0o750); err != nil {
			return fmt.Errorf("create dir for %s: %w", targetPath, err)
		}

		if err := extractZipFile(f, targetPath, budget); err != nil {
			return err
		}
	}

	return nil
}

// resolveExtractTarget reports ok false for an entry to skip: an invalid name
// or a path escaping cleanDest.
func resolveExtractTarget(cleanDest, name string) (targetPath string, ok bool) {
	if err := validateExtractedEntryName(name); err != nil {
		slog.Warn("skipping invalid archive entry", "entry", name, "error", err)
		return "", false
	}

	targetPath = filepath.Join(cleanDest, strings.Trim(name, "/"))
	if targetPath != cleanDest && !strings.HasPrefix(targetPath, cleanDest+string(os.PathSeparator)) {
		slog.Warn("skipping archive entry with illegal path", "entry", name)
		return "", false
	}

	return targetPath, true
}

// validateExtractedEntryName accepts numeric directories ending in a numeric
// directory or ".png" file (e.g. "3/1/2.png").
func validateExtractedEntryName(name string) error {
	isDir := strings.HasSuffix(name, "/")

	segments := strings.Split(strings.Trim(name, "/"), "/")
	if len(segments) == 0 || segments[0] == "" {
		return fmt.Errorf("invalid entry name: %q", name)
	}

	dirSegments := segments
	if !isDir {
		dirSegments = segments[:len(segments)-1]
	}

	for _, seg := range dirSegments {
		if !NumericSegmentRE.MatchString(seg) {
			return fmt.Errorf("invalid directory %q in %q: directory names must contain only digits", seg, name)
		}
	}

	if !isDir {
		last := segments[len(segments)-1]
		if !numericPNGRE.MatchString(last) {
			return fmt.Errorf("invalid file %q in %q: files must be named <number>.png", last, name)
		}
	}

	return nil
}

func extractDir(targetPath string, budget *extractBudget) error {
	if err := budget.charge(0); err != nil {
		return err
	}

	if err := os.MkdirAll(targetPath, 0o750); err != nil {
		return fmt.Errorf("create dir %s: %w", targetPath, err)
	}

	return nil
}

func extractZipFile(f *zip.File, targetPath string, budget *extractBudget) error {
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("open zip entry %s: %w", f.Name, err)
	}
	defer func() { _ = rc.Close() }()

	return writeExtractedFile(rc, targetPath, budget)
}

// writeExtractedFile bounds the copy rather than trusting the entry's declared
// size, so an oversized file is caught at most one byte past the limit.
func writeExtractedFile(r io.Reader, targetPath string, budget *extractBudget) error {
	//nolint:gosec // targetPath is confined to destDir by resolveExtractTarget's zip-slip/symlink checks
	out, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create file %s: %w", targetPath, err)
	}
	defer func() { _ = out.Close() }()

	limit := budget.fileLimit()

	n, err := io.Copy(out, io.LimitReader(r, limit+1))
	if err != nil {
		return fmt.Errorf("write file %s: %w", targetPath, err)
	}

	if n > budget.maxFileSize {
		return fmt.Errorf("%w: a file exceeds the %d byte limit", ErrArchiveTooLarge, budget.maxFileSize)
	}

	if err := budget.charge(n); err != nil {
		return err
	}

	if err := out.Close(); err != nil {
		return fmt.Errorf("close file %s: %w", targetPath, err)
	}

	return nil
}
