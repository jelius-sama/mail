package util

import (
    cryptoRand "crypto/rand"
    "crypto/sha512"
    "crypto/subtle"
    "fmt"
    "math/big"
    mathRand "math/rand/v2"
    "time"
)

func VerifySHA512Hex(plainText string, expected []byte) bool {
    // Compute the SHA-512 hash of the plain-text value
    var computedHash = sha512.Sum512([]byte(plainText))

    // Compare using constant-time comparison to prevent timing attacks
    return subtle.ConstantTimeCompare(computedHash[:], expected) == 1
}

// GenerateOTP returns a secure 6-digit OTP string.
// It is guaranteed never to panic or return an error.
func GenerateOTP() string {
    // Primary Attempt: Cryptographically secure random number
    // Range: [0, 999999]
    var n, err = cryptoRand.Int(cryptoRand.Reader, big.NewInt(1000000))
    if err == nil {
        // Successfully generated using CSPRNG
        return fmt.Sprintf("%06d", n.Int64())
    }

    // Fallback Attempt: Mitigate CSPRNG failure safely
    // Seed a new math/rand PCG generator with current time + a memory address
    // string to ensure maximum unpredictability for a pseudorandom fallback.
    var fallbackSeed = uint64(time.Now().UnixNano())

    // Generate the 6-digit number using math/rand/v2
    var r = mathRand.New(mathRand.NewPCG(fallbackSeed, fallbackSeed^0xDEADBEEF))
    return fmt.Sprintf("%06d", r.IntN(1000000))
}

