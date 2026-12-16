package service

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
)

// TLSPersonaExtraKey is the account Extra key holding the assigned persona name.
const TLSPersonaExtraKey = "tls_persona"

// TLSPersona is one self-consistent client identity set: a TLS ClientHello
// template plus the X-Stainless OS/Arch/Runtime headers and the Claude Code
// User-Agent shape that belong to the same real client environment.
//
// Differentiation must be set-wise: swapping only the TLS template (or only
// the headers) produces a combination that never existed on a real client,
// which is easier to cluster than a uniform fingerprint. Every persona below
// pairs a captured ClientHello with header values from an environment where
// that Node.js version actually ships (Node bundles OpenSSL, so the same Node
// version produces the same ClientHello on Linux/Windows/macOS x64/arm64;
// the OS/Arch headers are self-reported fields of that same install).
//
// Capture sources (2026-12-16, local capture against a raw TCP listener,
// ALPN http/1.1 + SNI as sent by undici fetch / https with ALPNProtocols):
//
//   - nodeOpenSSL30Profile: official Node.js linux-x64 binaries
//     v18.20.8 / v20.19.5 / v22.19.0 / v24.3.0 (bundled OpenSSL 3.0.16/3.0.17).
//     All four produce a byte-identical ClientHello parameter set
//     (JA3 1a28e69016765d92e3b381168d68922c); only the self-reported
//     X-Stainless-Runtime-Version differs between them. The same parameter
//     set was already recorded in dialer_capture_test.go as
//     linux_x64_node_v22171.
//   - nodeOpenSSL35Profile: local Node.js v24.22.1 (bundled OpenSSL 3.5.9),
//     which adds the X25519MLKEM768 group/key-share and drops the legacy
//     DHE/3DES ciphers (JA3 d67b094811e5145139d7cea5f014309f).
//   - macOSARM64Profile: the MacOS_arm64_node_v2430 capture already recorded
//     in dialer_capture_test.go (BoringSSL-style ClientHello sent by the
//     native Claude Code build on Apple Silicon).
//
// No cipher/extension order here is invented; each template is a captured
// order verbatim.
type TLSPersona struct {
	Name string
	// StainlessOS / StainlessArch / StainlessRuntimeVersion are the
	// X-Stainless-* header values seeded into the account identity.
	StainlessOS             string
	StainlessArch           string
	StainlessRuntimeVersion string
	// tlsProfile builds a fresh copy of the persona's TLS template.
	tlsProfile func(name string) *tlsfingerprint.Profile
}

// TLSProfile returns a fresh copy of the persona's TLS template. The profile
// Name carries the persona name so client cache keys and logs can tell
// personas apart.
func (p *TLSPersona) TLSProfile() *tlsfingerprint.Profile {
	if p == nil || p.tlsProfile == nil {
		return nil
	}
	return p.tlsProfile("persona:" + p.Name)
}

// UserAgentShape documents the User-Agent form shared by every persona.
// Claude Code's UA (claude-cli/<version> (external, cli)) does not encode
// OS/arch, so the same shape is self-consistent for all personas; the
// concrete version continues to come from the identity fingerprint
// (client-reported or the runtime default, floored as before).
func (p *TLSPersona) UserAgentShape() string {
	return "claude-cli/<version> (external, cli)"
}

func nodeOpenSSL30Profile(name string) *tlsfingerprint.Profile {
	return &tlsfingerprint.Profile{
		Name: name,
		CipherSuites: []uint16{
			4866, 4867, 4865, 49199, 49195, 49200, 49196, 158, 49191, 103,
			49192, 107, 163, 159, 52393, 52392, 52394, 49327, 49325, 49315,
			49311, 49245, 49249, 49239, 49235, 162, 49326, 49324, 49314,
			49310, 49244, 49248, 49238, 49234, 49188, 106, 49187, 64, 49162,
			49172, 57, 56, 49161, 49171, 51, 50, 157, 49313, 49309, 49233,
			156, 49312, 49308, 49232, 61, 60, 53, 47, 255,
		},
		Curves:              []uint16{29, 23, 30, 25, 24, 256, 257, 258, 259, 260},
		PointFormats:        []uint16{0, 1, 2},
		SignatureAlgorithms: []uint16{1027, 1283, 1539, 2055, 2056, 2057, 2058, 2059, 2052, 2053, 2054, 1025, 1281, 1537, 771, 769, 770, 1026, 1282, 1538},
		ALPNProtocols:       []string{"http/1.1"},
		SupportedVersions:   []uint16{0x0304, 0x0303},
		KeyShareGroups:      []uint16{29},
		PSKModes:            []uint16{1},
		Extensions:          []uint16{0, 11, 10, 35, 16, 22, 23, 13, 43, 45, 51},
	}
}

func nodeOpenSSL35Profile(name string) *tlsfingerprint.Profile {
	return &tlsfingerprint.Profile{
		Name: name,
		CipherSuites: []uint16{
			4866, 4867, 4865, 49199, 49195, 49200, 49196, 158, 49191, 103,
			49192, 107, 163, 159, 52393, 52392, 52394, 49325, 49311, 49245,
			49249, 49239, 49235, 162, 49324, 49310, 49244, 49248, 49238,
			49234, 49188, 106, 49187, 64, 49162, 49172, 57, 56, 49161,
			49171, 51, 50, 157, 49309, 49233, 156, 49308, 49232, 61, 60,
			53, 47,
		},
		Curves:              []uint16{4588, 29, 23, 30, 24, 25, 256, 257},
		PointFormats:        []uint16{0, 1, 2},
		SignatureAlgorithms: []uint16{2309, 2310, 2308, 1027, 1283, 1539, 2055, 2056, 2074, 2075, 2076, 2057, 2058, 2059, 2052, 2053, 2054, 1025, 1281, 1537, 771, 769, 770, 1026, 1282, 1538},
		ALPNProtocols:       []string{"http/1.1"},
		SupportedVersions:   []uint16{0x0304, 0x0303},
		KeyShareGroups:      []uint16{4588, 29},
		PSKModes:            []uint16{1},
		Extensions:          []uint16{65281, 0, 11, 10, 35, 16, 22, 23, 13, 43, 45, 51},
	}
}

func macOSARM64Profile(name string) *tlsfingerprint.Profile {
	return &tlsfingerprint.Profile{
		Name:                name,
		CipherSuites:        []uint16{4865, 4866, 4867, 49195, 49199, 49196, 49200, 52393, 52392, 49161, 49171, 49162, 49172, 156, 157, 47, 53},
		Curves:              []uint16{29, 23, 24},
		PointFormats:        []uint16{0},
		SignatureAlgorithms: []uint16{0x0403, 0x0804, 0x0401, 0x0503, 0x0805, 0x0501, 0x0806, 0x0601, 0x0201},
		ALPNProtocols:       []string{"http/1.1"},
		SupportedVersions:   []uint16{0x0304, 0x0303},
		KeyShareGroups:      []uint16{29},
		PSKModes:            []uint16{1},
		Extensions:          []uint16{0, 65037, 23, 65281, 10, 11, 35, 16, 5, 13, 18, 51, 45, 43},
	}
}

// tlsPersonas is the ordered persona library. The order is load-bearing:
// TLSPersonaForAccountID and migration 265 both index into this list, so
// entries must only ever be appended, never reordered or removed (accounts
// store the persona name, but un-backfilled accounts derive it from the ID).
var tlsPersonas = []TLSPersona{
	{Name: "macos-arm64-node24.3", StainlessOS: "MacOS", StainlessArch: "arm64", StainlessRuntimeVersion: "v24.3.0", tlsProfile: macOSARM64Profile},
	{Name: "linux-x64-node22.19", StainlessOS: "Linux", StainlessArch: "x64", StainlessRuntimeVersion: "v22.19.0", tlsProfile: nodeOpenSSL30Profile},
	{Name: "windows-x64-node20.19", StainlessOS: "Windows", StainlessArch: "x64", StainlessRuntimeVersion: "v20.19.5", tlsProfile: nodeOpenSSL30Profile},
	{Name: "linux-arm64-node24.3", StainlessOS: "Linux", StainlessArch: "arm64", StainlessRuntimeVersion: "v24.3.0", tlsProfile: nodeOpenSSL30Profile},
	{Name: "macos-x64-node20.19", StainlessOS: "MacOS", StainlessArch: "x64", StainlessRuntimeVersion: "v20.19.5", tlsProfile: nodeOpenSSL30Profile},
	{Name: "linux-x64-node24.22", StainlessOS: "Linux", StainlessArch: "x64", StainlessRuntimeVersion: "v24.22.1", tlsProfile: nodeOpenSSL35Profile},
	{Name: "windows-x64-node22.19", StainlessOS: "Windows", StainlessArch: "x64", StainlessRuntimeVersion: "v22.19.0", tlsProfile: nodeOpenSSL30Profile},
	{Name: "linux-arm64-node20.19", StainlessOS: "Linux", StainlessArch: "arm64", StainlessRuntimeVersion: "v20.19.5", tlsProfile: nodeOpenSSL30Profile},
}

// TLSPersonas returns the persona library in assignment order.
func TLSPersonas() []TLSPersona {
	out := make([]TLSPersona, len(tlsPersonas))
	copy(out, tlsPersonas)
	return out
}

// LookupTLSPersona returns the persona with the given name, or nil.
func LookupTLSPersona(name string) *TLSPersona {
	name = strings.TrimSpace(name)
	for i := range tlsPersonas {
		if tlsPersonas[i].Name == name {
			return &tlsPersonas[i]
		}
	}
	return nil
}

// IsValidTLSPersonaName reports whether name is a known persona.
func IsValidTLSPersonaName(name string) bool {
	return LookupTLSPersona(name) != nil
}

// TLSPersonaForAccountID deterministically assigns a persona from the
// account ID seed. A real device does not change its handshake per request,
// so assignment is stable for the life of the account and spreads the pool
// over the persona library instead of one shared fingerprint.
//
// The formula is intentionally SQL-reproducible so migration 265 backfills
// exactly the persona this function derives:
//
//	idx = ((id * 2654435761) mod 2^32) / 2^29   (top 3 bits, 8 personas)
func TLSPersonaForAccountID(accountID int64) *TLSPersona {
	id := accountID
	if id < 0 {
		id = -id
	}
	idx := int(((uint64(id) * 2654435761) & 0xffffffff) >> 29)
	if idx >= len(tlsPersonas) {
		idx = idx % len(tlsPersonas)
	}
	return &tlsPersonas[idx]
}

// GetTLSPersonaName returns the stored persona name (extra.tls_persona),
// or "" when unset/invalid type.
func (a *Account) GetTLSPersonaName() string {
	if a == nil || a.Extra == nil {
		return ""
	}
	if v, ok := a.Extra[TLSPersonaExtraKey].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// EffectiveTLSPersona resolves the persona that runtime paths must use:
// the stored assignment when valid, otherwise the account-ID seed when TLS
// fingerprinting is enabled (covers accounts created before backfill ran).
// Returns nil for non-Anthropic-OAuth/SetupToken accounts and for accounts
// with TLS fingerprinting disabled and no stored assignment.
func (a *Account) EffectiveTLSPersona() *TLSPersona {
	if a == nil || !a.IsAnthropicOAuthOrSetupToken() {
		return nil
	}
	if p := LookupTLSPersona(a.GetTLSPersonaName()); p != nil {
		return p
	}
	if a.IsTLSFingerprintEnabled() {
		return TLSPersonaForAccountID(a.ID)
	}
	return nil
}

// AssignTLSPersonaIfMissing stamps the seed-derived persona into Extra when
// the account is an Anthropic OAuth/SetupToken account without a valid
// stored assignment. Returns true when Extra was changed. Callers persist
// Extra themselves (creation path / backfill).
func (a *Account) AssignTLSPersonaIfMissing() bool {
	if a == nil || !a.IsAnthropicOAuthOrSetupToken() {
		return false
	}
	if LookupTLSPersona(a.GetTLSPersonaName()) != nil {
		return false
	}
	if a.Extra == nil {
		a.Extra = make(map[string]any)
	}
	a.Extra[TLSPersonaExtraKey] = TLSPersonaForAccountID(a.ID).Name
	return true
}

// applyTLSPersonaHeaders forces the persona's X-Stainless environment headers
// onto an outbound request. It must run after applyClaudeCodeMimicHeaders,
// which otherwise overwrites identity headers with the single built-in
// default set (Linux/arm64/node v24.3.0) for the whole pool. No-op when the
// account has TLS fingerprinting disabled or no persona.
func applyTLSPersonaHeaders(req *http.Request, account *Account) {
	if req == nil || account == nil || !account.IsTLSFingerprintEnabled() {
		return
	}
	persona := account.EffectiveTLSPersona()
	if persona == nil {
		return
	}
	setHeaderRaw(req.Header, "X-Stainless-OS", persona.StainlessOS)
	setHeaderRaw(req.Header, "X-Stainless-Arch", persona.StainlessArch)
	setHeaderRaw(req.Header, "X-Stainless-Runtime", "node")
	setHeaderRaw(req.Header, "X-Stainless-Runtime-Version", persona.StainlessRuntimeVersion)
}
