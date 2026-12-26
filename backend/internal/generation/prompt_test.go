package generation

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

func TestPromptVersionTracksSystemAndSchema(t *testing.T) {
	raw, err := os.ReadFile("schema.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.New()
	hash.Write([]byte(systemPrompt))
	hash.Write([]byte{'\n'})
	hash.Write(raw)
	if got, want := PromptVersion(), hex.EncodeToString(hash.Sum(nil))[:12]; got != want {
		t.Fatalf("prompt version %q, want %q", got, want)
	}
}
