package dc09

import (
	"strings"
	"testing"
	"time"
)

func mustBody(t *testing.T, seq int, ev Event, ts time.Time) string {
	t.Helper()
	body, err := BuildBody(seq, ev, ts)
	if err != nil {
		t.Fatalf("BuildBody: %v", err)
	}
	return body
}

// Expected values computed with the field-proven Python frame builder that
// was verified end-to-end against a real pysiaalarm receiver (and are
// re-verified against pysiaalarm itself in oracle/test_oracle.py).
func TestCRC16ARCVectors(t *testing.T) {
	vectors := []struct{ body, crc string }{
		{`"SIA-DCS"0001R0L0#AAA[#AAA|Nri3/BA]_12:00:00,01-01-2026`, "DA58"},
		{`"NULL"0005R0L0#AAA[]_23:59:59,12-31-2025`, "9180"},
		{`"SIA-DCS"0042R0L0#1111[#1111|Nri0/YT]_00:00:01,07-08-2026`, "E297"},
	}
	for _, v := range vectors {
		if got := CRC16ARC(v.body); got != v.crc {
			t.Errorf("CRC16ARC(%q) = %s, want %s", v.body, got, v.crc)
		}
	}
}

func TestBuildBody(t *testing.T) {
	ts := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	got := mustBody(t, 1, Event{Account: "AAA", Code: "BA", Zone: "3"}, ts)
	want := `"SIA-DCS"0001R0L0#AAA[#AAA|Nri3/BA]_12:00:00,01-01-2026`
	if got != want {
		t.Errorf("BuildBody = %q, want %q", got, want)
	}
}

func TestBuildBodyPanelLevel(t *testing.T) {
	ts := time.Date(2026, 7, 8, 0, 0, 1, 0, time.UTC)
	got := mustBody(t, 42, Event{Account: "1111", Code: "YT"}, ts)
	want := `"SIA-DCS"0042R0L0#1111[#1111|Nri0/YT]_00:00:01,07-08-2026`
	if got != want {
		t.Errorf("BuildBody = %q, want %q", got, want)
	}
}

func TestBuildBodyADM(t *testing.T) {
	ts := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	got := mustBody(t, 7, Event{Account: "AAA", Code: "BA", Zone: "3", Type: TypeADM}, ts)
	want := `"ADM-CID"0007R0L0#AAA[#AAA|1130 01 003]_12:00:00,01-01-2026`
	if got != want {
		t.Errorf("BuildBody = %q, want %q", got, want)
	}
	if _, err := BuildBody(8, Event{Account: "AAA", Code: "FV", Type: TypeADM}, ts); err == nil {
		t.Error("expected error for SIA code without Contact ID equivalent")
	}
}

func TestBuildFrameEnvelope(t *testing.T) {
	ts := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	raw, err := BuildFrame(1, Event{Account: "AAA", Code: "BA", Zone: "3"}, ts)
	if err != nil {
		t.Fatal(err)
	}
	frame := string(raw)
	if !strings.HasPrefix(frame, "\n") || !strings.HasSuffix(frame, "\r") {
		t.Fatalf("frame not \\n...\\r wrapped: %q", frame)
	}
	body := frame[9 : len(frame)-1] // \n + 4 crc + 4 len
	if frame[1:5] != CRC16ARC(body) {
		t.Errorf("crc field %q != crc of body %q", frame[1:5], CRC16ARC(body))
	}
	if want := "0037"; frame[5:9] != want {
		t.Errorf("len field %q, want %q", frame[5:9], want)
	}
}

func TestBuildNull(t *testing.T) {
	ts := time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC)
	raw, err := BuildNull(5, "AAA", "", "", "", ts)
	if err != nil {
		t.Fatal(err)
	}
	want := "\n91800028\"NULL\"0005R0L0#AAA[]_23:59:59,12-31-2025\r"
	if string(raw) != want {
		t.Errorf("BuildNull = %q, want %q", raw, want)
	}
}

func TestEncryptedBodyShape(t *testing.T) {
	ts := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	key := "0123456789ABCDEF" // 16 chars -> AES-128
	got := mustBody(t, 3, Event{Account: "AAA", Code: "BA", Zone: "3", Key: key}, ts)
	if !strings.HasPrefix(got, `"*SIA-DCS"0003R0L0#AAA[`) {
		t.Fatalf("unexpected encrypted header: %q", got)
	}
	blob := got[len(`"*SIA-DCS"0003R0L0#AAA[`):]
	if len(blob)%32 != 0 || strings.ToUpper(blob) != blob {
		t.Errorf("ciphertext not uppercase hex blocks: %q", blob)
	}
	if strings.Contains(got, "]") {
		t.Error("closing ] must live inside the ciphertext")
	}
	// Deterministic: zero IV + fixed input -> fixed output.
	again := mustBody(t, 3, Event{Account: "AAA", Code: "BA", Zone: "3", Key: key}, ts)
	if got != again {
		t.Error("encryption not deterministic with fixed IV")
	}
}

func TestValidateKey(t *testing.T) {
	if err := ValidateKey("0123456789ABCDEF"); err != nil {
		t.Error(err)
	}
	if err := ValidateKey("short"); err == nil {
		t.Error("expected error for 5-char key")
	}
}

func TestTimestampIsGMT(t *testing.T) {
	loc := time.FixedZone("CEST", 2*3600)
	local := time.Date(2026, 7, 8, 14, 0, 0, 0, loc)
	if got, want := Timestamp(local), "_12:00:00,07-08-2026"; got != want {
		t.Errorf("Timestamp = %q, want %q", got, want)
	}
}
