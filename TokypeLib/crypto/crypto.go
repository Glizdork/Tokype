package cryptolib

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

func MD5(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func SHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func HMACSHA256(key, msg string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(msg))
	return hex.EncodeToString(h.Sum(nil))
}

func Base64Encode(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func Base64Decode(s string) string {
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return ""
	}
	return string(data)
}

func Base64URLEncode(s string) string {
	return base64.URLEncoding.EncodeToString([]byte(s))
}

func Base64URLDecode(s string) string {
	data, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		return ""
	}
	return string(data)
}

func HexEncode(s string) string {
	return hex.EncodeToString([]byte(s))
}

func HexDecode(s string) string {
	data, err := hex.DecodeString(s)
	if err != nil {
		return ""
	}
	return string(data)
}
