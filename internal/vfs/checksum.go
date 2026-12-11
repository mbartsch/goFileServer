package vfs

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"hash/adler32"
	"strings"
)

// ErrChecksum means the uploaded bytes do not match the client's OC-Checksum.
var ErrChecksum = errors.New("the computed checksum does not match the one sent")

// newChecksum parses an "ALGO:hex" value into a hash to feed while copying and the hex it must end at.
// An empty value or an unknown algorithm gives a nil hash (accepted unchecked, as Nextcloud does).
func newChecksum(sum string) (hash.Hash, string) {
	algo, want, ok := strings.Cut(sum, ":")
	if !ok {
		return nil, ""
	}
	switch strings.ToUpper(algo) {
	case "SHA1":
		return sha1.New(), want
	case "MD5":
		return md5.New(), want
	case "SHA256":
		return sha256.New(), want
	case "ADLER32":
		return adler32.New(), want
	}
	return nil, ""
}

func checkSum(h hash.Hash, want string) error {
	if h == nil {
		return nil
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, strings.TrimSpace(want)) {
		return fmt.Errorf("%w: got %s", ErrChecksum, got)
	}
	return nil
}
