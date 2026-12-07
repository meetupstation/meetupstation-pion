package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
)

const (
	IVLength        = 12
	AudioHeaderSize = 1
	GCMTagSize      = 16
)

type Codec int

const (
	CodecH264 Codec = iota
	CodecOpus
)

const KeyLength = 16 // AES-128

func GenerateKey() ([]byte, error) {
	key := make([]byte, KeyLength)

	if _, err := rand.Read(key); err != nil {
		return nil, err
	}

	return key, nil
}

func KeyFromString(encoded string) ([]byte, error) {
	key, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return nil, err
	}

	if len(key) != KeyLength {
		return nil, errors.New("invalid AES-128 key length")
	}

	// Validate that Go can import this as an AES key.
	if _, err := aes.NewCipher(key); err != nil {
		return nil, err
	}

	return key, nil
}

func KeyToString(key []byte) (string, error) {
	if len(key) != KeyLength {
		return "", errors.New("invalid AES-128 key length")
	}

	return base64.RawURLEncoding.EncodeToString(key), nil
}

func findNALUIndices(data []byte) []int {
	var indices []int

	for i := 0; i+3 <= len(data); {
		startCodeLength := 0

		if i+4 <= len(data) &&
			data[i] == 0 &&
			data[i+1] == 0 &&
			data[i+2] == 0 &&
			data[i+3] == 1 {
			startCodeLength = 4
		} else if data[i] == 0 &&
			data[i+1] == 0 &&
			data[i+2] == 1 {
			startCodeLength = 3
		}

		if startCodeLength > 0 {
			naluHeaderIndex := i + startCodeLength
			if naluHeaderIndex < len(data) {
				indices = append(indices, naluHeaderIndex)
			}
			i = naluHeaderIndex + 1
		} else {
			i++
		}
	}

	return indices
}

func getH264HeaderLength(data []byte) int {
	for _, index := range findNALUIndices(data) {
		naluType := data[index] & 0x1f

		if naluType == 5 || naluType == 1 {
			return index + 2
		}
	}

	return 0
}

func writeRBSP(input []byte) []byte {
	output := make([]byte, 0, len(input)+16)
	zeroCount := 0

	for _, b := range input {
		if zeroCount >= 2 && b <= 3 {
			output = append(output, 3)
			zeroCount = 0
		}

		output = append(output, b)

		if b == 0 {
			zeroCount++
		} else {
			zeroCount = 0
		}
	}

	return output
}

func parseRBSP(input []byte) []byte {
	output := make([]byte, 0, len(input))
	zeroCount := 0

	for i := range input {
		b := input[i]

		if zeroCount >= 2 &&
			b == 3 &&
			i+1 < len(input) &&
			input[i+1] <= 3 {
			zeroCount = 0
			continue
		}

		output = append(output, b)

		if b == 0 {
			zeroCount++
		} else {
			zeroCount = 0
		}
	}

	return output
}

func getHeaderLength(data []byte, codec Codec) int {
	switch codec {
	case CodecH264:
		return getH264HeaderLength(data)
	case CodecOpus:
		if len(data) < AudioHeaderSize {
			return 0
		}
		return AudioHeaderSize
	default:
		return 0
	}
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	return cipher.NewGCM(block)
}

func EncryptFrame(data []byte, key []byte, codec Codec) ([]byte, error) {
	headerLength := getHeaderLength(data, codec)

	if headerLength == 0 {
		return data, nil
	}

	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	header := data[:headerLength]
	payload := data[headerLength:]

	iv := make([]byte, IVLength)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}

	// AES-GCM: header is authenticated but not encrypted.
	ciphertext := gcm.Seal(nil, iv, payload, header)

	// ciphertext + IV + IV length + KID.
	tail := make([]byte, 0, len(ciphertext)+IVLength+2)
	tail = append(tail, ciphertext...)
	tail = append(tail, iv...)
	tail = append(tail, IVLength)
	tail = append(tail, 0) // Fixed KID.

	if codec == CodecH264 {
		tail = writeRBSP(tail)
	}

	output := make([]byte, 0, headerLength+len(tail))
	output = append(output, header...)
	output = append(output, tail...)

	return output, nil
}

func DecryptFrame(data []byte, key []byte, codec Codec) ([]byte, error) {
	headerLength := getHeaderLength(data, codec)

	if headerLength == 0 {
		return data, nil
	}

	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	header := data[:headerLength]
	tail := data[headerLength:]

	if codec == CodecH264 {
		tail = parseRBSP(tail)
	}

	if len(tail) < IVLength+2+GCMTagSize {
		return nil, errors.New("encrypted frame is too short")
	}

	trailerOffset := len(tail) - 2

	ivLength := int(tail[trailerOffset])
	kid := tail[trailerOffset+1]

	if ivLength != IVLength {
		return nil, errors.New("unexpected IV length")
	}

	if kid != 0 {
		return nil, errors.New("unsupported key ID")
	}

	ivOffset := trailerOffset - ivLength

	if ivOffset < 0 {
		return nil, errors.New("invalid encrypted frame trailer")
	}

	iv := tail[ivOffset:trailerOffset]
	ciphertext := tail[:ivOffset]

	plaintext, err := gcm.Open(nil, iv, ciphertext, header)
	if err != nil {
		return nil, err
	}

	output := make([]byte, 0, headerLength+len(plaintext))
	output = append(output, header...)
	output = append(output, plaintext...)

	return output, nil
}

// Optional helper: parse a big-endian RTP timestamp.
func RTPTimestamp(b []byte) uint32 {
	if len(b) < 4 {
		return 0
	}
	return binary.BigEndian.Uint32(b[:4])
}
