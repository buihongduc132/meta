package whatsmeow

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"go.mau.fi/libsignal/ecc"
	"go.mau.fi/libsignal/protocol"
	"go.mau.fi/libsignal/util/optional"
	waBinary "go.mau.fi/whatsmeow/binary"
)

func TestDecryptFailureEnvelopeValidPreKey(t *testing.T) {
	var baseRaw, identityRaw [32]byte
	for i := range baseRaw {
		baseRaw[i] = byte(i + 1)
		identityRaw[i] = byte(i + 10)
	}
	base := ecc.NewDjbECPublicKey(baseRaw).Serialize()
	identity := ecc.NewDjbECPublicKey(identityRaw).Serialize()
	signal := protocol.SignalMessageStructure{Version: protocol.CurrentVersion, RatchetKey: base, CipherText: []byte{5}, Mac: []byte{0, 1, 2, 3, 4, 5, 6, 7}}
	envelope := protocol.PreKeySignalMessageStructure{
		Version: protocol.CurrentVersion, RegistrationID: 45678,
		PreKeyID: optional.NewOptionalUint32(1234), SignedPreKeyID: 9876,
		BaseKey: base, IdentityKey: identity,
		Message: pbSerializer.SignalMessage.Serialize(&signal),
	}
	node := &waBinary.Node{Content: pbSerializer.PreKeySignalMessage.Serialize(&envelope)}
	got := decryptFailureEnvelope("pkmsg", node)
	if got.RegistrationID != 45678 || got.SignedPreKeyID != 9876 || got.PreKeyID == nil || *got.PreKeyID != 1234 {
		t.Fatalf("incorrect IDs: %+v", got)
	}
	h1, h2 := sha256.Sum256(identity), sha256.Sum256(base)
	if got.IdentityKeySHA256 != hex.EncodeToString(h1[:]) || got.BaseKeySHA256 != hex.EncodeToString(h2[:]) {
		t.Fatalf("key fingerprints incorrect: %+v", got)
	}
	if strings.Contains(got.BaseKeySHA256, hex.EncodeToString(base)) {
		t.Fatal("public key bytes must not be logged directly")
	}
}

func TestDecryptFailureEnvelopeMalformedOrOtherCipher(t *testing.T) {
	for _, tc := range []struct {
		typ     string
		content any
	}{{"pkmsg", []byte{1, 2, 3}}, {"msg", []byte("not a prekey")}, {"skmsg", nil}, {"pkmsg", "not bytes"}} {
		got := decryptFailureEnvelope(tc.typ, &waBinary.Node{Content: tc.content})
		if got == nil || got.CipherType != tc.typ || got.IdentityKeySHA256 != "" || got.BaseKeySHA256 != "" || got.PreKeyID != nil {
			t.Fatalf("unverified metadata for %s: %+v", tc.typ, got)
		}
	}
	if got := decryptFailureEnvelope("pkmsg", nil); got == nil || got.PreKeyID != nil {
		t.Fatalf("nil content panic or unexpected IDs: %+v", got)
	}
}
