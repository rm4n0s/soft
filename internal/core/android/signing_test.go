package android_test

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// now is the time the test keys are made at.
var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// testKey makes a signing key.
func testKey(t *testing.T) android.SigningKey {
	t.Helper()
	key, err := android.NewSigningKey(now)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestNewSigningKey(t *testing.T) {
	key := testKey(t)
	text := key.PEM()
	block, rest := pem.Decode([]byte(text))
	if block == nil || block.Type != "PRIVATE KEY" {
		t.Fatalf("the first block is %v", block)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if rsaKey, ok := parsed.(*rsa.PrivateKey); !ok || rsaKey.N.BitLen() != android.KeyBits {
		t.Errorf("the key is %T", parsed)
	}
	certBlock, _ := pem.Decode(rest)
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if !cert.NotAfter.Equal(now.AddDate(android.CertYears, 0, 0)) || cert.NotBefore.After(now) || cert.Subject.CommonName != "Soft Android key" {
		t.Errorf("the certificate: %v to %v, %q", cert.NotBefore, cert.NotAfter, cert.Subject)
	}
	back, err := android.ParseSigningKey(text)
	if err != nil {
		t.Fatal(err)
	}
	if back.Digest() != key.Digest() || back.PEM() != text || string(back.KeyDER()) != string(key.KeyDER()) || len(key.Digest()) != 64 {
		t.Error("the key read back is not the key written")
	}
	if other := testKey(t); other.Digest() == key.Digest() {
		t.Error("two keys have one certificate")
	}
}

func TestAnECDSAKeyIsTaken(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := android.ParseSigningKey(pemOf(t, priv, certOf(t, priv, priv.Public()))); err != nil {
		t.Fatal(err)
	}
}

// certOf makes a self-signed certificate of pub, signed by signer.
func certOf(t *testing.T, signer any, pub any) []byte {
	t.Helper()
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "x"}, NotBefore: now, NotAfter: now.AddDate(1, 0, 0)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, signer)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// pemOf writes a key and a certificate as PEM.
func pemOf(t *testing.T, key any, certDER []byte) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})) + string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}))
}

func TestParseSigningKeyRefuses(t *testing.T) {
	key := testKey(t)
	good := key.PEM()
	keyPart, certPart, _ := strings.Cut(good, "-----BEGIN CERTIFICATE-----")
	certPart = "-----BEGIN CERTIFICATE-----" + certPart
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other := testKey(t)
	_, otherCert, _ := strings.Cut(other.PEM(), "-----BEGIN CERTIFICATE-----")
	garbage := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("not a key")}))
	garbageCert := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("not a certificate")}))
	tests := []struct {
		name, text, route string
	}{
		{"empty", "", "ParseSigningKey.SigningKeyTextInvalid"},
		{"a control character", good + "\x1b[2J", "ParseSigningKey.SigningKeyTextInvalid"},
		{"too large", good + strings.Repeat("#", 33<<10), "ParseSigningKey.SigningKeyTextInvalid"},
		{"another block", good + "-----BEGIN RSA PRIVATE KEY-----\nAAAA\n-----END RSA PRIVATE KEY-----\n", "ParseSigningKey.SigningKeyBlockUnknown"},
		{"two keys", keyPart + good, "ParseSigningKey.SigningKeyBlockTwice"},
		{"two certificates", good + certPart, "ParseSigningKey.SigningKeyBlockTwice"},
		{"no certificate", keyPart, "ParseSigningKey.SigningKeyBlockMissing"},
		{"no key", certPart, "ParseSigningKey.SigningKeyBlockMissing"},
		{"text after the blocks", good + "and more\n", "ParseSigningKey.SigningKeyTextLeftOver"},
		{"a key that is no key", garbage + certPart, "ParseSigningKey.SigningKeyParseFailed"},
		{"an RSA key of 1024 bits", pemOf(t, weak, certOf(t, weak, weak.Public())), "ParseSigningKey.SigningKeyTooWeak"},
		{"an Ed25519 key", pemOf(t, edKey, certOf(t, edKey, edKey.Public())), "ParseSigningKey.SigningKeyKindUnsupported"},
		{"a certificate that is no certificate", keyPart + garbageCert, "ParseSigningKey.SigningCertParseFailed"},
		{"the certificate of another key", keyPart + "-----BEGIN CERTIFICATE-----" + otherCert, "ParseSigningKey.SigningKeyMismatch"},
	}
	secret := strings.Split(keyPart, "\n")[1] // a line of the key's base64
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := android.ParseSigningKey(tt.text)
			errtest.Route(t, err, tt.route)
			if text := fmt.Sprintf("%v %+v %#v", err, err, err); strings.Contains(text, secret) {
				t.Error("the error holds the key")
			}
		})
	}
}
