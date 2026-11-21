package connector

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"go.mau.fi/whatsmeow/types/events"
)

func TestLogUndecryptableEnvelope(t *testing.T) {
	var output bytes.Buffer
	logger := zerolog.New(&output)
	id := uint32(1234)
	evt := &events.UndecryptableMessage{FailureEnvelope: &events.DecryptFailureEnvelope{
		CipherType: "pkmsg", RegistrationID: 19, SignedPreKeyID: 39, PreKeyID: &id,
		IdentityKeySHA256: strings.Repeat("a", 64), BaseKeySHA256: strings.Repeat("b", 64),
	}}
	logUndecryptableEnvelope(logger, evt)
	got := output.String()
	for _, word := range []string{`"cipher_type":"pkmsg"`, `"registration_id":19`, `"signed_prekey_id":39`, `"prekey_id":1234`, `"identity_key_sha256":"`, `"base_key_sha256":"`} {
		if !strings.Contains(got, word) {
			t.Errorf("missing log key %s", word)
		}
	}
	if strings.Contains(got, "plaintext") || strings.Contains(got, "ciphertext") || strings.Contains(got, "private_key") {
		t.Errorf("unexpected key material in output")
	}
	output.Reset()
	logUndecryptableEnvelope(logger, &events.UndecryptableMessage{})
	if output.Len() != 0 {
		t.Fatal("unknown events must not emit envelope diagnostics")
	}
	output.Reset()
	logUndecryptableEnvelope(logger, &events.UndecryptableMessage{FailureEnvelope: &events.DecryptFailureEnvelope{CipherType: "msg"}})
	if strings.Contains(output.String(), "registration_id") {
		t.Fatal("missing registration id misrepresented as zero")
	}
}
