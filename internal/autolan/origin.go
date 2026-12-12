package autolan

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
)

// Origin binds a per-job signing key to the source's persistent identity.
// A relay can carry this proof across hops but cannot assert another device's
// ID for a job it creates. It never needs the source's private key.
type Origin struct {
	Mode        string
	Certificate []byte
	Signature   []byte
}

func originDigest(mode string, job ed25519.PublicKey) []byte {
	h := sha256.New()
	h.Write([]byte("GoSync LAN origin v1\x00" + mode + "\x00"))
	h.Write(job)
	return h.Sum(nil)
}

func (n *Network) SignOrigin(job ed25519.PublicKey) (*Origin, error) {
	sig, err := ecdsa.SignASN1(rand.Reader, n.pair.PrivateKey.(*ecdsa.PrivateKey), originDigest(n.Mode(), job))
	if err != nil {
		return nil, err
	}
	return &Origin{Mode: n.Mode(), Certificate: n.pair.Leaf.Raw, Signature: sig}, nil
}

func (n *Network) VerifyOrigin(origin *Origin, id string, job ed25519.PublicKey) bool {
	if n == nil {
		return origin == nil
	}
	if origin == nil || origin.Mode != n.Mode() || len(job) != ed25519.PublicKeySize || deviceID(origin.Certificate) != id {
		return false
	}
	cert, err := parseCertificate(origin.Certificate)
	return err == nil && ecdsa.VerifyASN1(cert.PublicKey.(*ecdsa.PublicKey), originDigest(origin.Mode, job), origin.Signature)
}
