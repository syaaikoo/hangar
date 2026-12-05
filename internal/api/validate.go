package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

var (
	reUsername = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)
	reServer   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9 _.-]{0,40}[a-zA-Z0-9]$`)
)

func validUsername(s string) bool { return reUsername.MatchString(s) }

func validPassword(s string) bool {
	return len(s) >= 8 && len(s) <= 128
}

func validServerName(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 2 || len(s) > 40 {
		return false
	}
	if !reServer.MatchString(s) {
		// single-char allowed
		return len(s) == 1 && regexp.MustCompile(`^[a-zA-Z0-9]$`).MatchString(s)
	}
	return true
}

func normalizeRole(r string) (string, bool) {
	switch r {
	case "", "user":
		return "user", true
	case "admin":
		return "admin", true
	}
	return "", false
}

func randomID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func newServerID() string { return "srv_" + randomID(8) }

func clampInt(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
