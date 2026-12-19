package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"testing"
)

func encryptBackupFixture(t *testing.T, plain []byte, passphrase string, chunkSize int) []byte {
	t.Helper()
	prevChunk := backupEncChunkSize
	backupEncChunkSize = chunkSize
	t.Cleanup(func() { backupEncChunkSize = prevChunk })

	var out bytes.Buffer
	w, err := newBackupEncryptWriter(&out, passphrase)
	if err != nil {
		t.Fatalf("newBackupEncryptWriter: %v", err)
	}
	// Write in odd-sized pieces to exercise buffering across chunk boundaries.
	for offset := 0; offset < len(plain); {
		n := min(37, len(plain)-offset)
		if _, err := w.Write(plain[offset : offset+n]); err != nil {
			t.Fatalf("write: %v", err)
		}
		offset += n
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return out.Bytes()
}

func decryptBackupFixture(t *testing.T, ciphertext []byte, passphrase string) ([]byte, error) {
	t.Helper()
	r, encrypted, err := backupUploadReader(bytes.NewReader(ciphertext), passphrase)
	if err != nil {
		return nil, err
	}
	if !encrypted {
		t.Fatalf("encrypted container was not detected")
	}
	return io.ReadAll(r)
}

func TestBackupEncryptionRoundTrip(t *testing.T) {
	passphrase := "correct horse battery staple"
	for name, plain := range map[string][]byte{
		"empty":  nil,
		"small":  []byte("short backup payload"),
		"multi":  bytes.Repeat([]byte("0123456789abcdef"), 300), // spans several 1024-byte chunks
		"exact":  bytes.Repeat([]byte("x"), 2048),               // exact multiple of chunk size
		"binary": {0x00, 0xff, 0x10, 0x00, 0x7f},
	} {
		t.Run(name, func(t *testing.T) {
			ciphertext := encryptBackupFixture(t, plain, passphrase, 1024)
			if !bytes.HasPrefix(ciphertext, []byte(backupEncMagic)) {
				t.Fatalf("missing magic prefix")
			}
			if bytes.Contains(ciphertext, []byte("short backup payload")) {
				t.Fatalf("plaintext leaked into encrypted container")
			}
			// Random salt/prefix/IVs make two encryptions differ.
			second := encryptBackupFixture(t, plain, passphrase, 1024)
			if bytes.Equal(ciphertext, second) {
				t.Fatalf("encryption is deterministic")
			}
			got, err := decryptBackupFixture(t, ciphertext, passphrase)
			if err != nil {
				t.Fatalf("decrypt: %v", err)
			}
			if !bytes.Equal(got, plain) {
				t.Fatalf("round trip mismatch: got %d bytes, want %d", len(got), len(plain))
			}
		})
	}
}

func TestBackupEncryptionDetectsTampering(t *testing.T) {
	passphrase := "correct horse battery staple"
	plain := bytes.Repeat([]byte("sensitive-record-"), 400)
	ciphertext := encryptBackupFixture(t, plain, passphrase, 1024)

	if _, err := decryptBackupFixture(t, ciphertext, "wrong passphrase 123"); !errors.Is(err, errBackupDecrypt) {
		t.Fatalf("wrong passphrase error = %v, want errBackupDecrypt", err)
	}

	for name, mutate := range map[string]func([]byte) []byte{
		"flip-ciphertext": func(in []byte) []byte {
			out := append([]byte(nil), in...)
			out[len(out)-5] ^= 0x01
			return out
		},
		"flip-header-salt": func(in []byte) []byte {
			out := append([]byte(nil), in...)
			out[backupEncMagicSize+2] ^= 0x01
			return out
		},
		"flip-frame-flag": func(in []byte) []byte {
			out := append([]byte(nil), in...)
			out[backupEncHeaderSize] = 1
			return out
		},
		"truncated": func(in []byte) []byte {
			return append([]byte(nil), in[:len(in)-7]...)
		},
		"truncated-header": func(in []byte) []byte {
			return append([]byte(nil), in[:backupEncHeaderSize-3]...)
		},
		"trailing-data": func(in []byte) []byte {
			return append(append([]byte(nil), in...), 0x00)
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := decryptBackupFixture(t, mutate(ciphertext), passphrase); !errors.Is(err, errBackupDecrypt) {
				t.Fatalf("tampered container error = %v, want errBackupDecrypt", err)
			}
		})
	}
}

func TestBackupUploadKeepsPlaintextCompatibility(t *testing.T) {
	body := []byte("plain tar.zst bytes")
	for _, passphrase := range []string{"", "configured passphrase"} {
		r, encrypted, err := backupUploadReader(bytes.NewReader(body), passphrase)
		if err != nil {
			t.Fatalf("plaintext reader with passphrase %q: %v", passphrase, err)
		}
		if encrypted {
			t.Fatal("plaintext stream was mistaken for an encrypted container")
		}
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, body) {
			t.Fatalf("plaintext passthrough changed data: got=%q err=%v", got, err)
		}
	}
}

func TestBackupUploadRequiresPassphraseForEncryptedContainer(t *testing.T) {
	ciphertext := encryptBackupFixture(t, []byte("payload"), "correct horse battery staple", 1024)
	if _, err := decryptBackupFixture(t, ciphertext, ""); !errors.Is(err, errBackupPassphraseRequired) {
		t.Fatalf("missing passphrase error = %v, want errBackupPassphraseRequired", err)
	}
}

func TestBackupPassphraseConfigurationFailsClosed(t *testing.T) {
	t.Setenv(backupPassphraseEnv, "")
	if pass, err := backupEncryptionPassphrase(); err != nil || pass != "" {
		t.Fatalf("unset passphrase: pass=%q err=%v", pass, err)
	}
	for _, weak := range []string{"short", "           ", "12345678901"} {
		t.Setenv(backupPassphraseEnv, weak)
		if _, err := backupEncryptionPassphrase(); !errors.Is(err, errBackupPassphraseInvalid) {
			t.Fatalf("weak passphrase %q error = %v, want errBackupPassphraseInvalid", weak, err)
		}
	}
	t.Setenv(backupPassphraseEnv, "correct horse battery staple")
	if pass, err := backupEncryptionPassphrase(); err != nil || pass != "correct horse battery staple" {
		t.Fatalf("valid passphrase: pass=%q err=%v", pass, err)
	}
}

func TestBackupStatusReportsEncryptionConfig(t *testing.T) {
	s := &Server{m: &Manager{dir: t.TempDir()}}
	for _, tc := range []struct {
		name      string
		value     string
		encrypted bool
		cfgError  bool
	}{
		{name: "unset", value: "", encrypted: false, cfgError: false},
		{name: "weak", value: "short", encrypted: false, cfgError: true},
		{name: "configured", value: "correct horse battery staple", encrypted: true, cfgError: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(backupPassphraseEnv, tc.value)
			rec := httptest.NewRecorder()
			s.backupStatus(rec, httptest.NewRequest("GET", "/api/system/backup/status", nil))
			if rec.Code != 200 {
				t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
			}
			var body struct {
				Encrypted       bool `json:"encrypted"`
				EncryptionError bool `json:"encryption_error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode status: %v (%s)", err, rec.Body.String())
			}
			if body.Encrypted != tc.encrypted || body.EncryptionError != tc.cfgError {
				t.Fatalf("encrypted=%v encryption_error=%v, want %v/%v", body.Encrypted, body.EncryptionError, tc.encrypted, tc.cfgError)
			}
		})
	}
}
