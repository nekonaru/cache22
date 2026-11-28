package crypt

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestShamirRoundTrip(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ threshold, total int }{{2, 2}, {2, 5}, {3, 5}, {5, 10}} {
		shares, err := SplitKey(key, tc.threshold, tc.total)
		if err != nil {
			t.Fatal(err)
		}
		if len(shares) != tc.total {
			t.Fatalf("got %d shares, want %d", len(shares), tc.total)
		}
		got, err := CombineShares(shares[:tc.threshold], tc.threshold)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, key) {
			t.Fatalf("threshold %d/%d: reconstructed key differs", tc.threshold, tc.total)
		}
	}
}

func TestShamirAnySubset(t *testing.T) {
	key, _ := GenerateKey()
	shares, err := SplitKey(key, 3, 6)
	if err != nil {
		t.Fatal(err)
	}
	for _, subset := range [][]int{{0, 1, 2}, {3, 4, 5}, {0, 3, 5}, {1, 2, 4}} {
		in := []string{shares[subset[0]], shares[subset[1]], shares[subset[2]]}
		got, err := CombineShares(in, 3)
		if err != nil || !bytes.Equal(got, key) {
			t.Fatalf("subset %v: err=%v match=%v", subset, err, bytes.Equal(got, key))
		}
	}
}

func TestShamirInsufficientAndInvalid(t *testing.T) {
	key, _ := GenerateKey()
	shares, _ := SplitKey(key, 3, 5)
	if _, err := CombineShares(shares[:2], 3); err == nil {
		t.Fatal("two shares must not reconstruct a 3-of-5 key")
	}
	if _, err := CombineShares([]string{shares[0], shares[0], shares[1]}, 3); err == nil {
		t.Fatal("duplicate share must fail")
	}
	if _, err := CombineShares([]string{"bad", shares[1]}, 2); err == nil {
		t.Fatal("invalid share must fail")
	}
	if _, err := SplitKey(key, 1, 2); err == nil {
		t.Fatal("threshold 1 must fail")
	}
	if _, err := SplitKey(key, 3, 2); err == nil {
		t.Fatal("total below threshold must fail")
	}
}

func TestShamirGF(t *testing.T) {
	if gfMul(0x57, 0x83) != 0xc1 {
		t.Fatalf("gfMul mismatch: %x", gfMul(0x57, 0x83))
	}
	inv, err := gfInv(0x53)
	if err != nil || gfMul(0x53, inv) != 1 {
		t.Fatalf("gfInv mismatch: %x %v", inv, err)
	}
	got, _ := gfInv(3)
	if gfMul(3, got) != 1 {
		t.Fatalf("gfInv(3)=%x product=%x", got, gfMul(3, got))
	}
}

// Tokens below were produced by the browser implementation in web/index.html
// with a fixed PRNG. They prove the Go and JS Shamir formats agree.
func TestShamirCrossVector(t *testing.T) {
	want, err := hex.DecodeString("0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20")
	if err != nil {
		t.Fatal(err)
	}
	tokens := []string{
		"AQsyE4Tkx0uGxnzNO1SeWDeK0-Gjko4B2MQMymcRszEW",
		"AsSBQfShF0GwMFFZL_INCDlkhDtb3NNBZGifC_HInK1O",
		"A86xUXRA1g0-_yefGKudXx7_RcnsW0tXpLWJ2orEMYN4",
		"BPm-FH65Mt6pvVaWZcfok8WAGTJiwRJIUZaZqbG1IPX0",
		"BfOOBP5Y85InciBQUp54xOIb2MDVRopekUuPeMq5jdvC",
	}
	got, err := CombineShares([]string{tokens[0], tokens[2], tokens[4]}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("cross vector mismatch: got %x want %x", got, want)
	}
}
