package wallet

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"
)

const testOrigin = "https://wallet.test"

var b64 = base64.RawURLEncoding

// softKey is a minimal software authenticator: ES256 key, "none" attestation.
type softKey struct {
	key *ecdsa.PrivateKey
	id  []byte
}

func newSoftKey(t *testing.T) *softKey {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &softKey{key, random(16)}
}

func cborBytes(major byte, b []byte) []byte {
	if len(b) < 24 {
		return append([]byte{major | byte(len(b))}, b...)
	}
	if len(b) < 256 {
		return append([]byte{major | 24, byte(len(b))}, b...)
	}
	return append([]byte{major | 25, byte(len(b) >> 8), byte(len(b))}, b...)
}

func clientData(t *testing.T, kind string, options object) []byte {
	data, err := json.Marshal(object{"type": kind, "challenge": options["challenge"], "origin": testOrigin, "crossOrigin": false})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (k *softKey) attest(t *testing.T, options object) object {
	rp := sha256.Sum256([]byte(options["rp"].(object)["id"].(string)))
	pub, err := k.key.PublicKey.Bytes() // 0x04 || X || Y
	if err != nil {
		t.Fatal(err)
	}
	cose := append([]byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01}, append([]byte{0x21}, cborBytes(0x40, pub[1:33])...)...)
	cose = append(cose, append([]byte{0x22}, cborBytes(0x40, pub[33:])...)...)
	auth := append(rp[:], 0x45, 0, 0, 0, 0) // UP | UV | AT, counter 0
	auth = append(auth, make([]byte, 16)...)
	auth = binary.BigEndian.AppendUint16(auth, uint16(len(k.id)))
	auth = append(append(auth, k.id...), cose...)
	attestation := append([]byte{0xa3}, cborBytes(0x60, []byte("fmt"))...)
	attestation = append(attestation, cborBytes(0x60, []byte("none"))...)
	attestation = append(attestation, cborBytes(0x60, []byte("attStmt"))...)
	attestation = append(attestation, 0xa0)
	attestation = append(attestation, cborBytes(0x60, []byte("authData"))...)
	attestation = append(attestation, cborBytes(0x40, auth)...)
	return object{"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": object{"clientDataJSON": b64.EncodeToString(clientData(t, "webauthn.create", options)), "attestationObject": b64.EncodeToString(attestation)}}
}

func (k *softKey) assert(t *testing.T, options object, handle []byte, counter uint32) object {
	rp := sha256.Sum256([]byte(options["rpId"].(string)))
	auth := binary.BigEndian.AppendUint32(append(rp[:], 0x05), counter) // UP | UV
	data := clientData(t, "webauthn.get", options)
	hashed := sha256.Sum256(data)
	signed := sha256.Sum256(append(auth, hashed[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, k.key, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	return object{"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key",
		"response": object{"clientDataJSON": b64.EncodeToString(data), "authenticatorData": b64.EncodeToString(auth),
			"signature": b64.EncodeToString(signature), "userHandle": b64.EncodeToString(handle)}}
}
