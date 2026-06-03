package users

import (
	"crypto/sha256"
	"encoding/hex"
)

// hashOTP returns the hex-encoded SHA-256 digest of an OTP string.
func hashOTP(otp string) string {
	sum := sha256.Sum256([]byte(otp))
	return hex.EncodeToString(sum[:])
}
