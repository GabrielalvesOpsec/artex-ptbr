package server

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Optional authenticated encryption for backup packages.
//
// When ARTEX_BACKUP_PASSPHRASE is set (at least 12 characters), the
// tar.zst stream is wrapped in a chunked AES-256-GCM container before leaving
// the server. The passphrase never leaves the process: the same environment
// variable is used to decrypt at restore time on the target instance.
//
// Container layout:
//
//	magic       8 bytes  "ARTEXBK2"
//	salt       16 bytes  random, PBKDF2-HMAC-SHA256 input
//	iterations  4 bytes  big-endian KDF iteration count
//	chunk size  4 bytes  big-endian plaintext chunk cap (1 MiB default)
//	nonce prefix 4 bytes random; per-frame nonce = prefix || frame counter
//	frames      1 byte final flag (0/1) || 4 bytes ciphertext length || GCM ciphertext
//
// Every frame authenticates the full header, its counter and the final flag
// as associated data, so reordering, truncation and trailing bytes are
// rejected. Plaintext .tar.zst backups from older versions remain restorable.

const (
	backupPassphraseEnv    = "ARTEX_BACKUP_PASSPHRASE"
	backupPassphraseMinLen = 12

	backupEncMagic           = "ARTEXBK2"
	backupEncMagicSize       = len(backupEncMagic)
	backupEncSaltSize        = 16
	backupEncNoncePrefixSize = 4
	backupEncHeaderSize      = backupEncMagicSize + backupEncSaltSize + 4 + 4 + backupEncNoncePrefixSize
	backupEncDefaultChunk    = 1 << 20
	backupEncMaxChunk        = 16 << 20
	backupEncMinIterations   = 100_000
	backupEncMaxIterations   = 5_000_000
)

var (
	backupPBKDF2Iterations = 600_000
	backupEncChunkSize     = backupEncDefaultChunk

	errBackupPassphraseRequired = errors.New("backup is encrypted but " + backupPassphraseEnv + " is not configured")
	errBackupPassphraseInvalid  = errors.New("invalid " + backupPassphraseEnv + " configuration")
	errBackupDecrypt            = errors.New("encrypted backup authentication failed")
)

// backupEncryptionPassphrase reads the operator-supplied passphrase. An unset
// variable means plaintext backups (legacy compatible); a set but weak value is
// a hard configuration error so a typo never silently downgrades to plaintext.
func backupEncryptionPassphrase() (string, error) {
	pass := os.Getenv(backupPassphraseEnv)
	if pass == "" {
		return "", nil
	}
	if strings.TrimSpace(pass) == "" || len([]byte(pass)) < backupPassphraseMinLen {
		return "", fmt.Errorf("%w: %s must be at least %d non-whitespace characters", errBackupPassphraseInvalid, backupPassphraseEnv, backupPassphraseMinLen)
	}
	return pass, nil
}

func deriveBackupKey(passphrase string, salt []byte, iterations int) ([]byte, error) {
	if iterations < backupEncMinIterations || iterations > backupEncMaxIterations {
		return nil, fmt.Errorf("backup KDF iteration count %d out of range [%d, %d]", iterations, backupEncMinIterations, backupEncMaxIterations)
	}
	return pbkdf2.Key(sha256.New, passphrase, salt, iterations, 32)
}

func backupFrameAAD(header, counter []byte, flag byte) []byte {
	aad := make([]byte, 0, len(header)+len(counter)+1)
	aad = append(aad, header...)
	aad = append(aad, counter...)
	aad = append(aad, flag)
	return aad
}

type backupEncryptWriter struct {
	dst         io.Writer
	aead        cipher.AEAD
	header      []byte
	noncePrefix [backupEncNoncePrefixSize]byte
	chunkSize   int
	counter     uint64
	buf         []byte
	closed      bool
}

func newBackupEncryptWriter(dst io.Writer, passphrase string) (*backupEncryptWriter, error) {
	if passphrase == "" {
		return nil, errBackupPassphraseRequired
	}
	iterations := backupPBKDF2Iterations
	if iterations < backupEncMinIterations || iterations > backupEncMaxIterations {
		return nil, fmt.Errorf("backup KDF iteration count %d out of range", iterations)
	}
	chunkSize := backupEncChunkSize
	if chunkSize <= 0 || chunkSize > backupEncMaxChunk {
		chunkSize = backupEncDefaultChunk
	}
	salt := make([]byte, backupEncSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	header := make([]byte, 0, backupEncHeaderSize)
	header = append(header, backupEncMagic...)
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, uint32(iterations))
	header = binary.BigEndian.AppendUint32(header, uint32(chunkSize))
	prefixOffset := len(header)
	header = append(header, 0, 0, 0, 0)
	if _, err := rand.Read(header[prefixOffset:]); err != nil {
		return nil, err
	}
	key, err := deriveBackupKey(passphrase, salt, iterations)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	w := &backupEncryptWriter{
		dst:       dst,
		aead:      aead,
		header:    header,
		chunkSize: chunkSize,
	}
	copy(w.noncePrefix[:], header[prefixOffset:prefixOffset+backupEncNoncePrefixSize])
	if _, err := dst.Write(header); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *backupEncryptWriter) Write(p []byte) (int, error) {
	if w.closed {
		return 0, errors.New("backup encryption writer is closed")
	}
	total := len(p)
	for len(p) > 0 {
		space := w.chunkSize - len(w.buf)
		n := min(space, len(p))
		w.buf = append(w.buf, p[:n]...)
		p = p[n:]
		if len(w.buf) == w.chunkSize {
			if err := w.writeFrame(w.buf, false); err != nil {
				return total - len(p), err
			}
			w.buf = w.buf[:0]
		}
	}
	return total, nil
}

func (w *backupEncryptWriter) Close() error {
	if w.closed {
		return nil
	}
	if err := w.writeFrame(w.buf, true); err != nil {
		return err
	}
	w.closed = true
	w.buf = nil
	return nil
}

func (w *backupEncryptWriter) writeFrame(plain []byte, final bool) error {
	if w.counter == ^uint64(0) {
		return errors.New("backup encryption frame counter exhausted")
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], w.counter)
	flag := byte(0)
	if final {
		flag = 1
	}
	nonce := make([]byte, 0, backupEncNoncePrefixSize+len(counter))
	nonce = append(nonce, w.noncePrefix[:]...)
	nonce = append(nonce, counter[:]...)
	sealed := w.aead.Seal(nil, nonce, plain, backupFrameAAD(w.header, counter[:], flag))
	var frameHeader [5]byte
	frameHeader[0] = flag
	binary.BigEndian.PutUint32(frameHeader[1:], uint32(len(sealed)))
	if _, err := w.dst.Write(frameHeader[:]); err != nil {
		return err
	}
	if _, err := w.dst.Write(sealed); err != nil {
		return err
	}
	w.counter++
	return nil
}

type backupDecryptReader struct {
	src         *bufio.Reader
	aead        cipher.AEAD
	header      []byte
	noncePrefix [backupEncNoncePrefixSize]byte
	chunkSize   int
	counter     uint64
	plain       []byte
	offset      int
	finalLoaded bool
	eof         bool
}

func newBackupDecryptReader(src io.Reader, passphrase string) (*backupDecryptReader, error) {
	if passphrase == "" {
		return nil, errBackupPassphraseRequired
	}
	br, ok := src.(*bufio.Reader)
	if !ok {
		br = bufio.NewReaderSize(src, 64<<10)
	}
	header := make([]byte, backupEncHeaderSize)
	if _, err := io.ReadFull(br, header); err != nil {
		return nil, fmt.Errorf("%w: truncated header", errBackupDecrypt)
	}
	if string(header[:backupEncMagicSize]) != backupEncMagic {
		return nil, fmt.Errorf("%w: unsupported container header", errBackupDecrypt)
	}
	offset := backupEncMagicSize
	salt := append([]byte(nil), header[offset:offset+backupEncSaltSize]...)
	offset += backupEncSaltSize
	iterations := int(binary.BigEndian.Uint32(header[offset:]))
	offset += 4
	chunkSize := int(binary.BigEndian.Uint32(header[offset:]))
	offset += 4
	if iterations < backupEncMinIterations || iterations > backupEncMaxIterations {
		return nil, fmt.Errorf("%w: unsupported KDF parameters", errBackupDecrypt)
	}
	if chunkSize <= 0 || chunkSize > backupEncMaxChunk {
		return nil, fmt.Errorf("%w: unsupported chunk size", errBackupDecrypt)
	}
	key, err := deriveBackupKey(passphrase, salt, iterations)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errBackupDecrypt, err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errBackupDecrypt, err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errBackupDecrypt, err)
	}
	r := &backupDecryptReader{
		src:       br,
		aead:      aead,
		header:    header,
		chunkSize: chunkSize,
	}
	copy(r.noncePrefix[:], header[offset:offset+backupEncNoncePrefixSize])
	return r, nil
}

func (r *backupDecryptReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if r.offset < len(r.plain) {
			n := copy(p, r.plain[r.offset:])
			r.offset += n
			return n, nil
		}
		if r.eof {
			return 0, io.EOF
		}
		if r.finalLoaded {
			if _, err := r.src.ReadByte(); err == io.EOF {
				r.eof = true
				return 0, io.EOF
			} else if err != nil {
				return 0, err
			}
			return 0, fmt.Errorf("%w: trailing data after final frame", errBackupDecrypt)
		}
		if err := r.loadFrame(); err != nil {
			return 0, err
		}
	}
}

func (r *backupDecryptReader) loadFrame() error {
	var frameHeader [5]byte
	if _, err := io.ReadFull(r.src, frameHeader[:]); err != nil {
		return fmt.Errorf("%w: truncated frame header", errBackupDecrypt)
	}
	flag := frameHeader[0]
	if flag != 0 && flag != 1 {
		return fmt.Errorf("%w: invalid frame flag", errBackupDecrypt)
	}
	length := int(binary.BigEndian.Uint32(frameHeader[1:]))
	if length < 16 || length > r.chunkSize+16 {
		return fmt.Errorf("%w: invalid frame length", errBackupDecrypt)
	}
	ciphertext := make([]byte, length)
	if _, err := io.ReadFull(r.src, ciphertext); err != nil {
		return fmt.Errorf("%w: truncated frame payload", errBackupDecrypt)
	}
	if r.counter == ^uint64(0) {
		return fmt.Errorf("%w: frame counter exhausted", errBackupDecrypt)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], r.counter)
	nonce := make([]byte, 0, backupEncNoncePrefixSize+len(counter))
	nonce = append(nonce, r.noncePrefix[:]...)
	nonce = append(nonce, counter[:]...)
	plain, err := r.aead.Open(nil, nonce, ciphertext, backupFrameAAD(r.header, counter[:], flag))
	if err != nil {
		return fmt.Errorf("%w: wrong passphrase or corrupted data", errBackupDecrypt)
	}
	r.counter++
	r.plain = plain
	r.offset = 0
	if flag == 1 {
		r.finalLoaded = true
	}
	return nil
}

// backupUploadReader inspects the first bytes of an uploaded package. Encrypted
// containers are wrapped in the authenticated decrypting reader; anything else
// is passed through unchanged so legacy plaintext backups still restore.
func backupUploadReader(body io.Reader, passphrase string) (io.Reader, bool, error) {
	prefix := make([]byte, backupEncMagicSize)
	n, err := io.ReadFull(body, prefix)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, false, err
	}
	combined := io.MultiReader(bytes.NewReader(prefix[:n]), body)
	if n == len(prefix) && string(prefix) == backupEncMagic {
		if passphrase == "" {
			return nil, true, errBackupPassphraseRequired
		}
		reader, err := newBackupDecryptReader(combined, passphrase)
		if err != nil {
			return nil, true, err
		}
		return reader, true, nil
	}
	return combined, false, nil
}

// errorTrackingReader remembers the first non-EOF read error so callers can
// still classify decrypt failures after the zstd/tar layers wrap them.
type errorTrackingReader struct {
	r   io.Reader
	err error
}

func (t *errorTrackingReader) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && t.err == nil {
		t.err = err
	}
	return n, err
}
