package android

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/keyring"
)

// The Tags of the signing key.
const (
	TagKeyGenerateFailed  = "SigningKeyGenerateFailed"
	TagKeyMarshalFailed   = "SigningKeyMarshalFailed"
	TagCertCreateFailed   = "SigningCertCreateFailed"
	TagKeyTextInvalid     = "SigningKeyTextInvalid"
	TagKeyTextLeftOver    = "SigningKeyTextLeftOver"
	TagKeyBlockUnknown    = "SigningKeyBlockUnknown"
	TagKeyBlockTwice      = "SigningKeyBlockTwice"
	TagKeyBlockMissing    = "SigningKeyBlockMissing"
	TagKeyParseFailed     = "SigningKeyParseFailed"
	TagKeyKindUnsupported = "SigningKeyKindUnsupported"
	TagKeyTooWeak         = "SigningKeyTooWeak"
	TagCertParseFailed    = "SigningCertParseFailed"
	TagKeyMismatch        = "SigningKeyMismatch"
)

// The signing key that Soft makes (docs/SPEC.md §21.3).
const (
	// KeyBits is the size of the RSA key.
	KeyBits = 3072
	// CertYears is how long its certificate is valid.
	CertYears = 30
	// minRSABits is the smallest RSA key Soft takes in an import.
	minRSABits = 2048
)

// The PEM blocks of a signing key.
const (
	blockKey  = "PRIVATE KEY"
	blockCert = "CERTIFICATE"
)

// SigningKey is the key that signs every APK Soft builds, with its self-signed certificate. Its
// texts are secret: they go to the keyring, to the files of a build and to an export the user
// asked for, and nowhere else.
type SigningKey struct {
	key     crypto.Signer
	keyDER  []byte // PKCS#8
	certDER []byte
}

// NewSigningKey makes a signing key: RSA of KeyBits bits, with a self-signed certificate valid for
// CertYears from now.
func NewSigningKey(now time.Time) (SigningKey, error) {
	key, err := rsa.GenerateKey(rand.Reader, KeyBits)
	if err != nil {
		return SigningKey{}, errors.NewErr(TagKeyGenerateFailed, err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return SigningKey{}, errors.NewErr(TagKeyMarshalFailed, err)
	}
	serial := make([]byte, 16)
	_, _ = rand.Read(serial) // crypto/rand.Read never fails: it crashes the program instead
	template := &x509.Certificate{
		SerialNumber:          new(big.Int).SetBytes(serial),
		Subject:               pkix.Name{CommonName: "Soft Android key", Organization: []string{"Soft"}},
		NotBefore:             now.Add(-time.Hour).UTC(),
		NotAfter:              now.AddDate(CertYears, 0, 0).UTC(),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return SigningKey{}, errors.NewErr(TagCertCreateFailed, err)
	}
	return SigningKey{key: key, keyDER: keyDER, certDER: certDER}, nil
}

// PEM returns the key (PKCS#8) and the certificate as PEM text: what the keyring holds and an
// export writes.
func (k SigningKey) PEM() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: blockKey, Bytes: k.keyDER})) +
		string(pem.EncodeToMemory(&pem.Block{Type: blockCert, Bytes: k.certDER}))
}

// KeyDER returns the key as PKCS#8 DER, as apksigner reads it.
func (k SigningKey) KeyDER() []byte { return k.keyDER }

// CertPEM returns the certificate as PEM.
func (k SigningKey) CertPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: blockCert, Bytes: k.certDER})
}

// Digest returns the SHA-256 digest of the certificate, in lowercase hex, as apksigner prints it.
func (k SigningKey) Digest() string {
	sum := sha256.Sum256(k.certDER)
	return hex.EncodeToString(sum[:])
}

// ParseSigningKey reads a signing key from PEM text: one PRIVATE KEY block (PKCS#8, RSA of at
// least 2048 bits or ECDSA) and one CERTIFICATE block of its public key, and nothing else. No
// error holds anything of the text.
func ParseSigningKey(text string) (SigningKey, error) {
	if !keyring.ValidPEM(text) {
		return SigningKey{}, errors.New(TagKeyTextInvalid, "a signing key is PEM text of at most 32 KiB", "bytes", len(text))
	}
	var keyDER, certDER []byte
	rest := []byte(text)
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		switch {
		case block.Type == blockKey && keyDER == nil:
			keyDER = block.Bytes
		case block.Type == blockCert && certDER == nil:
			certDER = block.Bytes
		case block.Type == blockKey || block.Type == blockCert:
			return SigningKey{}, errors.New(TagKeyBlockTwice, "the PEM text has two blocks of one kind", "block", block.Type)
		default:
			return SigningKey{}, errors.New(TagKeyBlockUnknown, "the PEM text has a block that is not a key or a certificate", "block", sanitizeBlockType(block.Type))
		}
	}
	if strings.TrimSpace(string(rest)) != "" {
		return SigningKey{}, errors.New(TagKeyTextLeftOver, "the PEM text holds more than its blocks")
	}
	if keyDER == nil || certDER == nil {
		return SigningKey{}, errors.New(TagKeyBlockMissing, "the PEM text needs a PRIVATE KEY and a CERTIFICATE block", "key", keyDER != nil, "certificate", certDER != nil)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(keyDER)
	if err != nil {
		return SigningKey{}, errors.New(TagKeyParseFailed, "the PRIVATE KEY block is not a PKCS#8 key")
	}
	var key crypto.Signer
	switch k := parsed.(type) {
	case *rsa.PrivateKey:
		if k.N.BitLen() < minRSABits {
			return SigningKey{}, errors.New(TagKeyTooWeak, "an RSA signing key needs 2048 bits at least", "bits", k.N.BitLen())
		}
		key = k
	case *ecdsa.PrivateKey:
		key = k
	default:
		return SigningKey{}, errors.New(TagKeyKindUnsupported, "a signing key is RSA or ECDSA")
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return SigningKey{}, errors.New(TagCertParseFailed, "the CERTIFICATE block is not an X.509 certificate")
	}
	pub, ok := key.Public().(interface{ Equal(crypto.PublicKey) bool })
	if !ok || !pub.Equal(cert.PublicKey) {
		return SigningKey{}, errors.New(TagKeyMismatch, "the certificate is not of the key")
	}
	return SigningKey{key: key, keyDER: keyDER, certDER: certDER}, nil
}

// sanitizeBlockType keeps a PEM block's type to the letters and spaces PEM allows, 40 at most.
func sanitizeBlockType(s string) string {
	out := strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || r == ' ' {
			return r
		}
		return -1
	}, s)
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}
