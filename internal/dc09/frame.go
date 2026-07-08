// Package dc09 builds and sends SIA DC-09 (ANSI/SIA DC-09) frames the way
// an intrusion panel reports to an alarm receiving centre.
//
// Frame layout (as accepted by pysiaalarm — the reference DC-09 receiver
// implementation this package is tested against):
//
//	\n <crc:4 hex> <len:4 hex> BODY \r
//	SIA-DCS: "SIA-DCS"<seq:4>R<rcvr>L<line>#<acct>[#<acct>|N<ri>/<code><msg>]<ts>
//	ADM-CID: "ADM-CID"<seq:4>R<rcvr>L<line>#<acct>[#<acct>|<q><cid> <part> <zone>]<ts>
//	NULL:    "NULL"<seq:4>R<rcvr>L<line>#<acct>[]<ts>      (supervision heartbeat)
//
// Encrypted variants carry a "*" before the message type and an AES-CBC
// (zero IV, key = the ASCII key string as bytes, content left-padded with
// '0' to a block boundary) encrypted hex blob after "[", with the closing
// "]" and the timestamp inside the ciphertext.
//
// CRC is CRC-16/ARC (poly 0xA001, init 0) over BODY; the length field counts
// the same span. The timestamp is GMT — receivers reject frames >40 s old or
// >20 s in the future.
package dc09

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Message types on the wire.
const (
	TypeSIA = "SIA-DCS" // SIA data (level 3) payload
	TypeADM = "ADM-CID" // Ademco Contact ID payload
)

// CRC16ARC returns the CRC-16/ARC of body as an uppercase, zero-filled
// 4-char hex string, matching pysiaalarm's SIAEvent._crc_calc.
func CRC16ARC(body string) string {
	var crc uint16
	for _, b := range []byte(body) {
		tmp := uint16(b)
		for i := 0; i < 8; i++ {
			tmp ^= crc & 1
			crc >>= 1
			if tmp&1 != 0 {
				crc ^= 0xA001
			}
			tmp >>= 1
		}
	}
	return fmt.Sprintf("%04X", crc)
}

// Timestamp renders t (converted to GMT) in DC-09 wire format,
// e.g. "_12:00:00,01-01-2026".
func Timestamp(t time.Time) string {
	return t.UTC().Format("_15:04:05,01-02-2006")
}

// Wrap frames a BODY with the \n CRC LEN ... \r envelope.
func Wrap(body string) []byte {
	return []byte(fmt.Sprintf("\n%s%04X%s\r", CRC16ARC(body), len(body), body))
}

// EncryptContent AES-CBC-encrypts a content string exactly the way
// pysiaalarm expects: zero IV, the ASCII key string as key bytes, content
// left-padded with '0' to the next block boundary (always at least one pad
// char), uppercase hex output.
func EncryptContent(plain, key string) (string, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	mode := cipher.NewCBCEncrypter(block, make([]byte, aes.BlockSize))
	fill := len(plain) + aes.BlockSize - len(plain)%aes.BlockSize
	padded := strings.Repeat("0", fill-len(plain)) + plain
	out := make([]byte, len(padded))
	mode.CryptBlocks(out, []byte(padded))
	return strings.ToUpper(hex.EncodeToString(out)), nil
}

// ValidateKey checks an AES key string: 16, 24 or 32 characters
// (AES-128/192/256), same convention as pysiaalarm and ioBroker.sia —
// the receiver must be configured with the identical string.
func ValidateKey(key string) error {
	switch len(key) {
	case 16, 24, 32:
		return nil
	default:
		return fmt.Errorf("encryption key must be 16, 24 or 32 characters (AES-128/192/256), got %d", len(key))
	}
}

// cidMap translates SIA event codes to Contact ID (qualifier, event code)
// for ADM-CID frames. Qualifier 1 = new event/opening, 3 = restore/closing.
var cidMap = map[string]struct{ q, cid string }{
	// Alarms
	"BA": {"1", "130"}, "FA": {"1", "110"}, "TA": {"1", "137"},
	"PA": {"1", "120"}, "HA": {"1", "121"}, "MA": {"1", "100"},
	"QA": {"1", "101"}, "GA": {"1", "151"}, "WA": {"1", "113"},
	"ZA": {"1", "159"}, "KA": {"1", "114"},
	// Restores
	"BR": {"3", "130"}, "FR": {"3", "110"}, "TR": {"3", "137"},
	"PR": {"3", "120"}, "HR": {"3", "121"}, "MR": {"3", "100"},
	"GR": {"3", "151"}, "WR": {"3", "113"}, "ZR": {"3", "159"},
	// Open/close
	"OP": {"1", "401"}, "CL": {"3", "401"},
	"OA": {"1", "403"}, "CA": {"3", "403"},
	"OG": {"1", "456"}, "CG": {"3", "456"},
	// Faults / troubles
	"YT": {"1", "302"}, "YR": {"3", "302"}, "YM": {"1", "311"},
	"AT": {"1", "301"}, "AR": {"3", "301"}, "YP": {"1", "312"},
	"YC": {"1", "354"}, "LT": {"1", "351"}, "BT": {"1", "380"},
	"FT": {"1", "373"},
	// Other
	"BB": {"1", "570"}, "BU": {"3", "570"}, "RP": {"1", "602"},
}

// Event describes one panel signal.
type Event struct {
	Account  string // SIA account id configured on the receiver
	Code     string // SIA event code: BA, FA, YT, OP, ...
	Zone     string // zone/user number; empty reports as the panel itself (ri0)
	Message  string // optional free text appended after the code (SIA-DCS only)
	Receiver string // R field, "" -> "0"
	Line     string // L field, "" -> "0"
	Type     string // TypeSIA (default) or TypeADM
	Key      string // AES key; "" sends plaintext
}

func orZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

func header(msgType string, encrypted bool, seq int, receiver, line, account string) string {
	star := ""
	if encrypted {
		star = "*"
	}
	return fmt.Sprintf(`"%s%s"%04dR%sL%s#%s`,
		star, msgType, seq, orZero(receiver), orZero(line), account)
}

// content returns the message-type specific payload: everything that goes
// between "[" and "]" in a plaintext frame.
func (ev Event) content() (string, error) {
	if ev.Type == TypeADM {
		m, ok := cidMap[ev.Code]
		if !ok {
			return "", fmt.Errorf("SIA code %q has no Contact ID equivalent — send it as SIA-DCS instead", ev.Code)
		}
		zone := ev.Zone
		if zone == "" {
			zone = "0"
		}
		if len(zone) > 3 {
			return "", fmt.Errorf("ADM-CID zone must be 0-999, got %q", zone)
		}
		return fmt.Sprintf("#%s|%s%s 01 %03s", ev.Account, m.q, m.cid, zone), nil
	}
	ri := "ri0"
	if ev.Zone != "" {
		ri = "ri" + ev.Zone
	}
	return fmt.Sprintf("#%s|N%s/%s%s", ev.Account, ri, ev.Code, ev.Message), nil
}

// BuildBody returns the unframed BODY for an event frame (exported so tests
// and callers can inspect what gets CRC'd).
func BuildBody(seq int, ev Event, ts time.Time) (string, error) {
	if ev.Type == "" {
		ev.Type = TypeSIA
	}
	content, err := ev.content()
	if err != nil {
		return "", err
	}
	head := header(ev.Type, ev.Key != "", seq, ev.Receiver, ev.Line, ev.Account)
	if ev.Key == "" {
		return fmt.Sprintf("%s[%s]%s", head, content, Timestamp(ts)), nil
	}
	// Encrypted: "|<content-after-#acct>]<ts>" goes inside the ciphertext.
	_, after, _ := strings.Cut(content, "|")
	blob, err := EncryptContent(fmt.Sprintf("|%s]%s", after, Timestamp(ts)), ev.Key)
	if err != nil {
		return "", err
	}
	return head + "[" + blob, nil
}

// BuildFrame returns one complete event frame.
func BuildFrame(seq int, ev Event, ts time.Time) ([]byte, error) {
	body, err := BuildBody(seq, ev, ts)
	if err != nil {
		return nil, err
	}
	return Wrap(body), nil
}

// BuildNullBody returns the unframed BODY for a NULL supervision heartbeat.
func BuildNullBody(seq int, account, receiver, line, key string, ts time.Time) (string, error) {
	head := header("NULL", key != "", seq, receiver, line, account)
	if key == "" {
		return fmt.Sprintf("%s[]%s", head, Timestamp(ts)), nil
	}
	blob, err := EncryptContent("]"+Timestamp(ts), key)
	if err != nil {
		return "", err
	}
	return head + "[" + blob, nil
}

// BuildNull returns one complete NULL heartbeat frame.
func BuildNull(seq int, account, receiver, line, key string, ts time.Time) ([]byte, error) {
	body, err := BuildNullBody(seq, account, receiver, line, key, ts)
	if err != nil {
		return nil, err
	}
	return Wrap(body), nil
}
