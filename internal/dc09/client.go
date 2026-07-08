package dc09

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// Result is the outcome of sending one frame to a receiver.
type Result struct {
	Sent      string  `json:"sent"`      // raw frame as sent (escaped by caller)
	Response  string  `json:"response"`  // raw response, "" on timeout/error
	Kind      string  `json:"kind"`      // ACK | NAK | DUH | TIMEOUT | ERROR | UNKNOWN
	LatencyMS float64 `json:"latencyMs"` // round-trip time; 0 when nothing came back
	Error     string  `json:"error,omitempty"`
}

// Classify maps a raw receiver response to ACK/NAK/DUH/UNKNOWN.
func Classify(resp string) string {
	switch {
	case strings.Contains(resp, `"ACK"`), strings.Contains(resp, `"*ACK"`):
		return "ACK"
	case strings.Contains(resp, `"NAK"`), strings.Contains(resp, `"*NAK"`):
		return "NAK"
	case strings.Contains(resp, `"DUH"`), strings.Contains(resp, `"*DUH"`):
		return "DUH"
	default:
		return "UNKNOWN"
	}
}

// Send delivers one frame over "tcp" or "udp" and waits for the receiver's
// response. Every call is a fresh connection — the same worst-case path a
// panel takes, and the simplest thing that can't leak sockets.
func Send(transport, host string, port int, frame []byte, timeout time.Duration) Result {
	res := Result{Sent: string(frame)}
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))

	conn, err := net.DialTimeout(transport, addr, timeout)
	if err != nil {
		res.Kind, res.Error = "ERROR", err.Error()
		return res
	}
	defer conn.Close()

	start := time.Now()
	conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(frame); err != nil {
		res.Kind, res.Error = "ERROR", err.Error()
		return res
	}

	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			res.Kind = "TIMEOUT"
		} else {
			res.Kind, res.Error = "ERROR", err.Error()
		}
		return res
	}
	res.LatencyMS = float64(time.Since(start).Microseconds()) / 1000.0
	res.Response = string(buf[:n])
	res.Kind = Classify(res.Response)
	return res
}
