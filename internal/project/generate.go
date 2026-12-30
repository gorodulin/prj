package project

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math"
	"time"
)

// GenerateID creates a new unique project ID of the given format that
// encodes the creation time at. aYYYYMMDDb takes the calendar date of at in
// at's own location; the other formats encode the instant.
// For aYYYYMMDDb, prefix is the leading letter sequence (e.g. "prj"), and
// existing IDs are checked to avoid collisions.
func GenerateID(idFormat, prefix string, existing []string, at time.Time) (string, error) {
	switch idFormat {
	case FormatAYMDb:
		return generateAYMDb(prefix, existing, at)
	case FormatUUIDv7:
		return generateUUIDv7(at)
	case FormatULID:
		return generateULID(at)
	case FormatKSUID:
		return generateKSUID(at)
	default:
		return "", fmt.Errorf("ID generation not implemented for format %q", idFormat)
	}
}

// aYMDbMaxSuffixLen is the longest letter suffix idPatterns accepts.
const aYMDbMaxSuffixLen = 3

// generateAYMDb returns the ID after the latest existing one of the same
// prefix and date. A free suffix below the latest is never reused: it may
// belong to a project that has not reached this machine yet. Once the last
// valid suffix (zzz) is taken, it returns an error.
func generateAYMDb(prefix string, existing []string, at time.Time) (string, error) {
	head := prefix + at.Format(aYMDbDateLayout)

	latest := ""
	for _, id := range existing {
		if idHead, _ := splitAYMDbSuffix(id); idHead != head {
			continue
		}
		if latest == "" || CompareIDs(id, latest) > 0 {
			latest = id
		}
	}

	for i := 0; ; i++ {
		suffix := base26Suffix(i)
		if len(suffix) > aYMDbMaxSuffixLen {
			return "", fmt.Errorf("no %s ID left after %s: a suffix has at most %d letters",
				FormatAYMDb, latest, aYMDbMaxSuffixLen)
		}
		candidate := head + suffix
		if latest == "" || CompareIDs(candidate, latest) > 0 {
			return candidate, nil
		}
	}
}

// generateUUIDv7 creates a UUIDv7: 48-bit unix ms timestamp + 4-bit version (7)
// + 12-bit random + 2-bit variant (10) + 62-bit random.
func generateUUIDv7(at time.Time) (string, error) {
	ms, err := unixMilli48(at, FormatUUIDv7)
	if err != nil {
		return "", err
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate UUIDv7: %w", err)
	}

	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)

	b[6] = (b[6] & 0x0F) | 0x70 // version 7
	b[8] = (b[8] & 0x3F) | 0x80 // variant 10

	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		binary.BigEndian.Uint32(b[0:4]),
		binary.BigEndian.Uint16(b[4:6]),
		binary.BigEndian.Uint16(b[6:8]),
		binary.BigEndian.Uint16(b[8:10]),
		b[10:16],
	), nil
}

// generateULID creates a ULID: 48-bit unix ms timestamp (Crockford base32)
// + 80-bit random (Crockford base32). 26 chars total.
func generateULID(at time.Time) (string, error) {
	ms, err := unixMilli48(at, FormatULID)
	if err != nil {
		return "", err
	}
	var b [10]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate ULID: %w", err)
	}

	const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

	var out [26]byte
	// Timestamp: 10 chars of base32 for 48-bit value
	out[0] = crockford[(ms>>45)&0x1F]
	out[1] = crockford[(ms>>40)&0x1F]
	out[2] = crockford[(ms>>35)&0x1F]
	out[3] = crockford[(ms>>30)&0x1F]
	out[4] = crockford[(ms>>25)&0x1F]
	out[5] = crockford[(ms>>20)&0x1F]
	out[6] = crockford[(ms>>15)&0x1F]
	out[7] = crockford[(ms>>10)&0x1F]
	out[8] = crockford[(ms>>5)&0x1F]
	out[9] = crockford[ms&0x1F]

	// Randomness: 16 chars of base32 for 80 bits
	// Pack 10 random bytes into 80 bits, extract 5-bit groups
	bits := binary.BigEndian.Uint64(b[0:8])
	tail := uint64(b[8])<<8 | uint64(b[9])
	out[10] = crockford[(bits>>59)&0x1F]
	out[11] = crockford[(bits>>54)&0x1F]
	out[12] = crockford[(bits>>49)&0x1F]
	out[13] = crockford[(bits>>44)&0x1F]
	out[14] = crockford[(bits>>39)&0x1F]
	out[15] = crockford[(bits>>34)&0x1F]
	out[16] = crockford[(bits>>29)&0x1F]
	out[17] = crockford[(bits>>24)&0x1F]
	out[18] = crockford[(bits>>19)&0x1F]
	out[19] = crockford[(bits>>14)&0x1F]
	out[20] = crockford[(bits>>9)&0x1F]
	out[21] = crockford[(bits>>4)&0x1F]
	// Last 4 bits of first uint64 + first bit of tail
	out[22] = crockford[((bits&0x0F)<<1)|((tail>>15)&0x01)]
	out[23] = crockford[(tail>>10)&0x1F]
	out[24] = crockford[(tail>>5)&0x1F]
	out[25] = crockford[tail&0x1F]

	return string(out[:]), nil
}

// generateKSUID creates a KSUID: 4-byte timestamp (seconds since epoch 2014-05-13)
// + 16-byte random, encoded as 27-char base62.
func generateKSUID(at time.Time) (string, error) {
	secs := at.Unix() - ksuidEpoch
	if secs < 0 || secs > math.MaxUint32 {
		return "", fmt.Errorf("%s cannot encode %s: its earliest time is %s",
			FormatKSUID, at.UTC().Format(time.RFC3339), time.Unix(ksuidEpoch, 0).UTC().Format(time.RFC3339))
	}

	var payload [20]byte
	binary.BigEndian.PutUint32(payload[0:4], uint32(secs))
	if _, err := rand.Read(payload[4:]); err != nil {
		return "", fmt.Errorf("generate KSUID: %w", err)
	}

	// Base62 encode 20 bytes → 27 chars
	const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	var result [27]byte
	// Convert payload to big integer via repeated division
	src := make([]byte, 20)
	copy(src, payload[:])
	for i := 26; i >= 0; i-- {
		var remainder int
		for j := 0; j < len(src); j++ {
			acc := remainder*256 + int(src[j])
			src[j] = byte(acc / 62)
			remainder = acc % 62
		}
		result[i] = base62[remainder]
	}

	return string(result[:]), nil
}

// unixMilli48 returns at as the 48-bit Unix millisecond timestamp that ULID
// and UUIDv7 encode, or an error naming the format when at is out of range.
func unixMilli48(at time.Time, idFormat string) (uint64, error) {
	ms := at.UnixMilli()
	if ms < 0 || ms >= 1<<48 {
		return 0, fmt.Errorf("%s cannot encode %s: its earliest time is %s",
			idFormat, at.UTC().Format(time.RFC3339), time.Unix(0, 0).UTC().Format(time.RFC3339))
	}
	return uint64(ms), nil
}

// base26Suffix converts a zero-based index to a base-26 letter sequence:
// 0→a, 1→b, ..., 25→z, 26→aa, 27→ab, ...
func base26Suffix(n int) string {
	n++ // 1-based for proper a..z, aa..az sequence
	var result []byte
	for n > 0 {
		n--
		result = append(result, byte('a'+n%26))
		n /= 26
	}
	// Reverse
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return string(result)
}
