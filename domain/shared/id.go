package shared

import (
	"crypto/rand"
	"encoding/binary"
	"sync"
	"time"
)

// Entity ID prefixes (SSOT: DOMAIN-MODEL.md §2.2).
const (
	PrefixUser             = "usr"
	PrefixOrganization     = "org"
	PrefixMember           = "mem"
	PrefixWorkspace        = "ws"
	PrefixProject          = "prj"
	PrefixDocument         = "doc"
	PrefixDocumentVersion  = "dvr"
	PrefixProjectRepo      = "rep"
	PrefixDeployCredential = "dk"
	PrefixArtifact         = "art"
	PrefixModelProvider    = "mpv"
	PrefixAgent            = "agt"
	PrefixAgentVersion     = "agv"
	PrefixToolPermission   = "tpm"
	PrefixTeam             = "tm"
	PrefixTeamVersion      = "tmv"
	PrefixWorkflow         = "wft"
	PrefixWorkflowVer      = "wfv"
	PrefixMission          = "msn"
	PrefixMissionRun       = "run"
	PrefixContextRef       = "mcr"
	PrefixMissionRelation  = "msr"
	PrefixContextManifest  = "rcm"
	PrefixWorkItem         = "wi"
	PrefixRunRevision      = "rvr"
	PrefixExecution        = "exe"
	PrefixApproval         = "apr"
	PrefixSecret           = "sec"
	PrefixUsageRecord      = "usg"
	PrefixQuota            = "qta"
	PrefixEvent            = "evt"
	PrefixAuditLog         = "aud"
	PrefixRunSnapshot      = "snp"
	PrefixEvidence         = "evd"
	PrefixIntegrityCheck   = "chk"
	PrefixWebhook          = "whk"
	PrefixRequest          = "req"
)

const crockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var (
	ulidMu     sync.Mutex
	lastMS     uint64
	lastRandHi uint16
	lastRandLo uint64
)

// NewID generates a lexicographically sortable prefixed ULID (<prefix>_<26-char ULID>).
func NewID(prefix string) string {
	return prefix + "_" + NewULID(time.Now().UTC())
}

// NewULID generates a 26-character Crockford Base32 ULID for the given UTC timestamp.
func NewULID(t time.Time) string {
	ms := uint64(t.UTC().UnixMilli())

	ulidMu.Lock()
	if ms == lastMS {
		lastRandLo++
		if lastRandLo == 0 {
			lastRandHi++
		}
	} else {
		var buf [10]byte
		_, _ = rand.Read(buf[:])
		lastMS = ms
		lastRandHi = binary.BigEndian.Uint16(buf[0:2])
		lastRandLo = binary.BigEndian.Uint64(buf[2:10])
	}
	rHi := lastRandHi
	rLo := lastRandLo
	ulidMu.Unlock()

	var out [26]byte
	// 48-bit timestamp -> 10 Base32 chars
	out[0] = crockfordAlphabet[(ms>>45)&0x1F]
	out[1] = crockfordAlphabet[(ms>>40)&0x1F]
	out[2] = crockfordAlphabet[(ms>>35)&0x1F]
	out[3] = crockfordAlphabet[(ms>>30)&0x1F]
	out[4] = crockfordAlphabet[(ms>>25)&0x1F]
	out[5] = crockfordAlphabet[(ms>>20)&0x1F]
	out[6] = crockfordAlphabet[(ms>>15)&0x1F]
	out[7] = crockfordAlphabet[(ms>>10)&0x1F]
	out[8] = crockfordAlphabet[(ms>>5)&0x1F]
	out[9] = crockfordAlphabet[ms&0x1F]

	// 80-bit randomness (16-bit hi + 64-bit lo) -> 16 Base32 chars
	out[10] = crockfordAlphabet[(rHi>>11)&0x1F]
	out[11] = crockfordAlphabet[(rHi>>6)&0x1F]
	out[12] = crockfordAlphabet[(rHi>>1)&0x1F]
	out[13] = crockfordAlphabet[((rHi&0x01)<<4)|uint16((rLo>>60)&0x0F)]
	out[14] = crockfordAlphabet[(rLo>>55)&0x1F]
	out[15] = crockfordAlphabet[(rLo>>50)&0x1F]
	out[16] = crockfordAlphabet[(rLo>>45)&0x1F]
	out[17] = crockfordAlphabet[(rLo>>40)&0x1F]
	out[18] = crockfordAlphabet[(rLo>>35)&0x1F]
	out[19] = crockfordAlphabet[(rLo>>30)&0x1F]
	out[20] = crockfordAlphabet[(rLo>>25)&0x1F]
	out[21] = crockfordAlphabet[(rLo>>20)&0x1F]
	out[22] = crockfordAlphabet[(rLo>>15)&0x1F]
	out[23] = crockfordAlphabet[(rLo>>10)&0x1F]
	out[24] = crockfordAlphabet[(rLo>>5)&0x1F]
	out[25] = crockfordAlphabet[rLo&0x1F]

	return string(out[:])
}
