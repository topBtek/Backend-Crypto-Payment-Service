package wallet

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/ripemd160"
	"golang.org/x/crypto/sha3"
)

// Deriver produces deterministic per-invoice deposit addresses from a master seed.
// This is an HD-style derivation (HMAC chain) suitable for isolating invoices.
// Production deployments should back the seed with an HSM/KMS and consider
// full BIP-32/44 xpubs so private keys never live in the payment service.
type Deriver struct {
	seed []byte
}

func NewDeriver(masterSeed string) *Deriver {
	sum := sha256.Sum256([]byte(masterSeed))
	return &Deriver{seed: sum[:]}
}

func (d *Deriver) Derive(network string, index int64) (string, error) {
	mac := hmac.New(sha256.New, d.seed)
	_, _ = mac.Write([]byte(strings.ToLower(network)))
	var idx [8]byte
	binary.BigEndian.PutUint64(idx[:], uint64(index))
	_, _ = mac.Write(idx[:])
	material := mac.Sum(nil)

	switch strings.ToLower(network) {
	case "ethereum", "bsc", "polygon":
		return evmAddress(material), nil
	case "bitcoin":
		return btcBech32(material), nil
	case "tron":
		return tronAddress(material), nil
	default:
		return "", fmt.Errorf("unsupported network %q", network)
	}
}

func evmAddress(material []byte) string {
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(material)
	sum := h.Sum(nil)
	return "0x" + hex.EncodeToString(sum[12:])
}

func hash160(b []byte) []byte {
	s := sha256.Sum256(b)
	r := ripemd160.New()
	_, _ = r.Write(s[:])
	return r.Sum(nil)
}

func btcBech32(material []byte) string {
	prog := hash160(material)
	return encodeBech32("bc", 0, prog)
}

func tronAddress(material []byte) string {
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(material)
	sum := h.Sum(nil)
	payload := append([]byte{0x41}, sum[12:]...)
	chk := sha256.Sum256(payload)
	chk = sha256.Sum256(chk[:])
	return base58Encode(append(payload, chk[:4]...))
}

const charset = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func base58Encode(input []byte) string {
	zeros := 0
	for zeros < len(input) && input[zeros] == 0 {
		zeros++
	}
	size := len(input)*138/100 + 1
	buf := make([]byte, size)
	for _, b := range input {
		carry := int(b)
		for i := size - 1; i >= 0; i-- {
			carry += 256 * int(buf[i])
			buf[i] = byte(carry % 58)
			carry /= 58
		}
	}
	i := 0
	for i < size && buf[i] == 0 {
		i++
	}
	out := make([]byte, zeros+(size-i))
	for n := 0; n < zeros; n++ {
		out[n] = charset[0]
	}
	for j := 0; i < size; i, j = i+1, j+1 {
		out[zeros+j] = charset[buf[i]]
	}
	return string(out)
}

var bech32Charset = []byte("qpzry9x8gf2tvdw0s3jn54khce6mua7l")

func encodeBech32(hrp string, witver byte, witprog []byte) string {
	converted := convertBits(witprog, 8, 5, true)
	data := append([]byte{witver}, converted...)
	combined := append(bech32HrpExpand(hrp), data...)
	mod := bech32Polymod(append(combined, 0, 0, 0, 0, 0, 0)) ^ 1
	checksum := make([]byte, 6)
	for i := 0; i < 6; i++ {
		checksum[i] = byte((mod >> uint(5*(5-i))) & 31)
	}
	out := make([]byte, 0, len(hrp)+1+len(data)+6)
	out = append(out, []byte(hrp)...)
	out = append(out, '1')
	for _, d := range data {
		out = append(out, bech32Charset[d])
	}
	for _, d := range checksum {
		out = append(out, bech32Charset[d])
	}
	return string(out)
}

func convertBits(data []byte, from, to int, pad bool) []byte {
	acc := 0
	bits := 0
	maxv := (1 << to) - 1
	var ret []byte
	for _, value := range data {
		acc = (acc << from) | int(value)
		bits += from
		for bits >= to {
			bits -= to
			ret = append(ret, byte((acc>>bits)&maxv))
		}
	}
	if pad && bits > 0 {
		ret = append(ret, byte((acc<<(to-bits))&maxv))
	}
	return ret
}

func bech32HrpExpand(hrp string) []byte {
	ret := make([]byte, 0, len(hrp)*2+1)
	for i := 0; i < len(hrp); i++ {
		ret = append(ret, hrp[i]>>5)
	}
	ret = append(ret, 0)
	for i := 0; i < len(hrp); i++ {
		ret = append(ret, hrp[i]&31)
	}
	return ret
}

func bech32Polymod(values []byte) int {
	gen := []int{0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3}
	chk := 1
	for _, v := range values {
		b := chk >> 25
		chk = (chk&0x1ffffff)<<5 ^ int(v)
		for i := 0; i < 5; i++ {
			if (b>>uint(i))&1 == 1 {
				chk ^= gen[i]
			}
		}
	}
	return chk
}
