package crypt

import (
	"crypto/rand"
	"errors"
	"fmt"
)

// Shamir secret sharing over GF(256) with the AES reduction polynomial.
// Each key byte is the constant term of a random polynomial of degree
// threshold-1. Any threshold distinct shares reconstruct the key.
//
// A share is base64url(1 byte x || 32 bytes y). x is 1..255 and y is the
// evaluated polynomial for each of the 32 key bytes.

const shareBytes = keyBytes + 1

func gfMul(a, b byte) byte {
	var p byte
	for i := 0; i < 8; i++ {
		if b&1 != 0 {
			p ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1b
		}
		b >>= 1
	}
	return p
}

func gfInv(a byte) (byte, error) {
	if a == 0 {
		return 0, errors.New("crypt: inverse of zero")
	}
	result := byte(1)
	base := a
	for e := 254; e > 0; e >>= 1 {
		if e&1 != 0 {
			result = gfMul(result, base)
		}
		base = gfMul(base, base)
	}
	return result, nil
}

func gfEval(coeff []byte, x byte) byte {
	// Horner, coeff[0] is the constant term.
	y := coeff[len(coeff)-1]
	for i := len(coeff) - 2; i >= 0; i-- {
		y = gfMul(y, x) ^ coeff[i]
	}
	return y
}

// SplitKey returns total share strings. threshold of them reconstruct key.
func SplitKey(key []byte, threshold, total int) ([]string, error) {
	if len(key) != keyBytes {
		return nil, errors.New("crypt: key must be 32 bytes")
	}
	if threshold < 2 || threshold > 10 || total < threshold || total > 255 {
		return nil, fmt.Errorf("crypt: invalid shamir parameters %d/%d", threshold, total)
	}
	shares := make([]string, 0, total)
	// Coefficients are chosen once per key byte, not once per share.
	coeffs := make([][]byte, keyBytes)
	for j, k := range key {
		coeff := make([]byte, threshold)
		coeff[0] = k
		if _, err := rand.Read(coeff[1:]); err != nil {
			return nil, err
		}
		coeffs[j] = coeff
	}
	for x := 1; x <= total; x++ {
		raw := make([]byte, shareBytes)
		raw[0] = byte(x)
		for j := 0; j < keyBytes; j++ {
			raw[j+1] = gfEval(coeffs[j], byte(x))
		}
		shares = append(shares, b64uEncode(raw))
	}
	return shares, nil
}

// CombineShares reconstructs the 32-byte key from at least threshold shares.
func CombineShares(shares []string, threshold int) ([]byte, error) {
	if threshold < 2 || len(shares) < threshold {
		return nil, fmt.Errorf("crypt: need at least %d shares", threshold)
	}
	xs := make([]byte, 0, len(shares))
	ys := make([][]byte, 0, len(shares))
	seen := make(map[byte]bool)
	for _, s := range shares {
		raw, err := b64uDecode(s)
		if err != nil || len(raw) != shareBytes || raw[0] == 0 {
			return nil, errors.New("crypt: invalid share")
		}
		if seen[raw[0]] {
			return nil, errors.New("crypt: duplicate share x")
		}
		seen[raw[0]] = true
		xs = append(xs, raw[0])
		ys = append(ys, append([]byte(nil), raw[1:]...))
	}
	key := make([]byte, keyBytes)
	for j := 0; j < keyBytes; j++ {
		var value byte
		for i, xi := range xs {
			var num, den byte = 1, 1
			for k, xk := range xs {
				if k == i {
					continue
				}
				num = gfMul(num, xk) // target x is 0, so (0 - xk) = xk
				den = gfMul(den, xi^xk)
			}
			inv, err := gfInv(den)
			if err != nil {
				return nil, err
			}
			value ^= gfMul(ys[i][j], gfMul(num, inv))
		}
		key[j] = value
	}
	return key, nil
}
