package service

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
)

func personaTestAccount(id int64, extra map[string]any) *Account {
	if extra == nil {
		extra = map[string]any{}
	}
	if _, ok := extra["enable_tls_fingerprint"]; !ok {
		extra["enable_tls_fingerprint"] = true
	}
	return &Account{
		ID:       id,
		Platform: PlatformAnthropic,
		Type:     AccountTypeOAuth,
		Extra:    extra,
	}
}

func TestTLSPersonaLibraryIsSelfConsistent(t *testing.T) {
	personas := TLSPersonas()
	require.Len(t, personas, 8)

	seen := map[string]bool{}
	templateKeys := map[string]bool{}
	for _, p := range personas {
		require.False(t, seen[p.Name], "duplicate persona %s", p.Name)
		seen[p.Name] = true
		require.Contains(t, []string{"MacOS", "Windows", "Linux"}, p.StainlessOS)
		require.Contains(t, []string{"arm64", "x64"}, p.StainlessArch)
		// Runtime version in the name must match the seeded header, e.g.
		// linux-x64-node22.19 -> v22.19.0.
		require.True(t, strings.HasPrefix(p.StainlessRuntimeVersion, "v"))
		majorMinor := strings.TrimSuffix(p.StainlessRuntimeVersion, ".0")
		majorMinor = strings.TrimSuffix(majorMinor, ".1")
		majorMinor = strings.TrimSuffix(majorMinor, ".5")
		require.Contains(t, p.Name, "node"+strings.TrimPrefix(majorMinor, "v"))
		profile := p.TLSProfile()
		require.NotNil(t, profile)
		require.Equal(t, "persona:"+p.Name, profile.Name)
		require.NotEmpty(t, profile.CipherSuites)
		require.NotEmpty(t, profile.Extensions)
		require.Equal(t, []string{"http/1.1"}, profile.ALPNProtocols)
		templateKeys[strings.SplitN(profile.CacheKey(), "#", 2)[1]] = true
	}
	// Three distinct captured ClientHello templates underlie the 8 personas:
	// Node/OpenSSL 3.0, Node/OpenSSL 3.5 (MLKEM), macOS arm64 native.
	require.Len(t, templateKeys, 3)
}

func TestTLSPersonaSeedStableAndSpread(t *testing.T) {
	counts := map[string]int{}
	for id := int64(1); id <= 800; id++ {
		p := TLSPersonaForAccountID(id)
		require.NotNil(t, p)
		// Stable: same ID always derives the same persona.
		require.Equal(t, p.Name, TLSPersonaForAccountID(id).Name)
		// SQL-reproducible formula (migration 265) must agree.
		idx := int(((id * 2654435761) % 4294967296) / 536870912)
		require.Equal(t, TLSPersonas()[idx].Name, p.Name, "id %d", id)
		counts[p.Name]++
	}
	require.Len(t, counts, 8)
	for name, n := range counts {
		require.GreaterOrEqual(t, n, 50, "persona %s underrepresented: %d/800", name, n)
	}
}

func TestEffectiveTLSPersonaAndAssign(t *testing.T) {
	// Stored valid assignment wins over the seed.
	acct := personaTestAccount(42, map[string]any{TLSPersonaExtraKey: "windows-x64-node20.19"})
	require.Equal(t, "windows-x64-node20.19", acct.EffectiveTLSPersona().Name)
	require.False(t, acct.AssignTLSPersonaIfMissing())

	// Missing assignment: seed-derived at runtime, stamped by Assign.
	acct = personaTestAccount(42, nil)
	require.Equal(t, TLSPersonaForAccountID(42).Name, acct.EffectiveTLSPersona().Name)
	require.True(t, acct.AssignTLSPersonaIfMissing())
	require.Equal(t, TLSPersonaForAccountID(42).Name, acct.GetTLSPersonaName())
	require.False(t, acct.AssignTLSPersonaIfMissing())

	// Invalid stored name is replaced by the seed assignment.
	acct = personaTestAccount(7, map[string]any{TLSPersonaExtraKey: "invented-persona"})
	require.True(t, acct.AssignTLSPersonaIfMissing())
	require.Equal(t, TLSPersonaForAccountID(7).Name, acct.GetTLSPersonaName())

	// TLS disabled + no stored assignment: no persona, no stamping needed
	// for runtime (Assign still stamps so enabling later is ready).
	acct = personaTestAccount(7, map[string]any{"enable_tls_fingerprint": false})
	require.Nil(t, acct.EffectiveTLSPersona())

	// Non-Anthropic accounts never get a persona.
	other := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Extra: map[string]any{}}
	require.Nil(t, other.EffectiveTLSPersona())
	require.False(t, other.AssignTLSPersonaIfMissing())
}

func TestResolveTLSProfilePersonaPrecedence(t *testing.T) {
	profileSvc := &TLSFingerprintProfileService{}

	// Persona beats an explicit profile_id and the -1 random mode: the
	// persona TLS must stay paired with its identity headers.
	acct := personaTestAccount(3, map[string]any{
		TLSPersonaExtraKey:           "linux-x64-node24.22",
		"tls_fingerprint_profile_id": float64(-1),
	})
	profile := profileSvc.ResolveTLSProfile(acct)
	require.NotNil(t, profile)
	require.Equal(t, "persona:linux-x64-node24.22", profile.Name)
	require.Contains(t, profile.Curves, uint16(4588)) // X25519MLKEM768

	// Unassigned account resolves to its seed persona, not the shared default.
	acct = personaTestAccount(3, nil)
	profile = profileSvc.ResolveTLSProfile(acct)
	require.Equal(t, "persona:"+TLSPersonaForAccountID(3).Name, profile.Name)

	// TLS disabled: no disguise at all.
	acct = personaTestAccount(3, map[string]any{"enable_tls_fingerprint": false})
	require.Nil(t, profileSvc.ResolveTLSProfile(acct))
	require.Nil(t, profileSvc.ResolveTLSProfile(nil))
}

func TestIdentitySeedsPersonaHeadersOnCreate(t *testing.T) {
	cache := &stubIdentityCache{}
	svc := NewIdentityService(cache)
	acct := personaTestAccount(11, map[string]any{TLSPersonaExtraKey: "macos-arm64-node24.3"})

	headers := http.Header{}
	headers.Set("User-Agent", "claude-cli/2.1.220 (external, cli)")
	// Client-reported environment contradicts the persona; persona wins.
	headers.Set("X-Stainless-OS", "Linux")
	headers.Set("X-Stainless-Arch", "x64")
	headers.Set("X-Stainless-Runtime-Version", "v20.19.5")

	fp, err := svc.GetOrCreateFingerprintForAccount(context.Background(), acct, headers)
	require.NoError(t, err)
	require.Equal(t, "MacOS", fp.StainlessOS)
	require.Equal(t, "arm64", fp.StainlessArch)
	require.Equal(t, "node", fp.StainlessRuntime)
	require.Equal(t, "v24.3.0", fp.StainlessRuntimeVersion)
}

func TestIdentityAlignsCachedHeadersToPersona(t *testing.T) {
	// Stock account whose cached fingerprint still carries the pool-wide
	// default set: reading it must align + persist, no Redis clear needed.
	cache := &stubIdentityCache{fingerprint: &Fingerprint{
		ClientID:                "abc",
		UserAgent:               "claude-cli/2.1.321 (external, cli)",
		StainlessLang:           "js",
		StainlessPackageVersion: "0.94.0",
		StainlessOS:             "Linux",
		StainlessArch:           "arm64",
		StainlessRuntime:        "node",
		StainlessRuntimeVersion: "v24.3.0",
		UpdatedAt:               time.Now().Unix(),
	}}
	svc := NewIdentityService(cache)
	acct := personaTestAccount(11, map[string]any{TLSPersonaExtraKey: "windows-x64-node22.19"})

	fp, err := svc.GetOrCreateFingerprintForAccount(context.Background(), acct, http.Header{})
	require.NoError(t, err)
	require.Equal(t, "Windows", fp.StainlessOS)
	require.Equal(t, "x64", fp.StainlessArch)
	require.Equal(t, "v22.19.0", fp.StainlessRuntimeVersion)
	require.Equal(t, 1, cache.setCalls)
	require.Equal(t, "Windows", cache.lastSet.StainlessOS)

	// Second read is already aligned: no extra write.
	_, err = svc.GetOrCreateFingerprintForAccount(context.Background(), acct, http.Header{})
	require.NoError(t, err)
	require.Equal(t, 1, cache.setCalls)
}

func TestApplyTLSPersonaHeadersAfterMimicDefaults(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://api.anthropic.com/v1/messages", nil)
	applyClaudeCodeMimicHeaders(req, false, "claude-cli/2.1.321 (external, cli)")
	require.Equal(t, "Linux", getHeaderRaw(req.Header, "X-Stainless-OS"))

	acct := personaTestAccount(5, map[string]any{TLSPersonaExtraKey: "macos-x64-node20.19"})
	applyTLSPersonaHeaders(req, acct)
	require.Equal(t, "MacOS", getHeaderRaw(req.Header, "X-Stainless-OS"))
	require.Equal(t, "x64", getHeaderRaw(req.Header, "X-Stainless-Arch"))
	require.Equal(t, "v20.19.5", getHeaderRaw(req.Header, "X-Stainless-Runtime-Version"))

	// TLS disabled: headers untouched.
	req2 := httptest.NewRequest(http.MethodPost, "https://api.anthropic.com/v1/messages", nil)
	disabled := personaTestAccount(5, map[string]any{
		"enable_tls_fingerprint": false,
		TLSPersonaExtraKey:       "macos-x64-node20.19",
	})
	applyTLSPersonaHeaders(req2, disabled)
	require.Equal(t, "", getHeaderRaw(req2.Header, "X-Stainless-OS"))
}

func TestPersonaTLSProfilesHandshake(t *testing.T) {
	// Capture the ClientHello each distinct template puts on the wire. The
	// handshake itself cannot complete against a self-signed test server
	// (the production dialer verifies certificates), but reaching cert
	// verification proves the server accepted the ClientHello, and the
	// captured parameters must match the persona template verbatim.
	for _, name := range []string{"macos-arm64-node24.3", "linux-x64-node22.19", "linux-x64-node24.22"} {
		persona := LookupTLSPersona(name)
		require.NotNil(t, persona)
		profile := persona.TLSProfile()

		helloCh := make(chan *tls.ClientHelloInfo, 1)
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			server := tls.Server(conn, &tls.Config{
				GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
					helloCh <- hello
					return &tls.Config{Certificates: []tls.Certificate{testSelfSignedCert(t)}}, nil
				},
			})
			_ = server.Handshake()
		}()

		dialer := tlsfingerprint.NewDialer(profile, (&net.Dialer{Timeout: 5 * time.Second}).DialContext)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		conn, err := dialer.DialTLSContext(ctx, "tcp", listener.Addr().String())
		cancel()
		if conn != nil {
			_ = conn.Close()
		}
		if err != nil {
			require.Contains(t, err.Error(), "certificate", "persona %s should reach cert verification", name)
		}
		_ = listener.Close()

		select {
		case hello := <-helloCh:
			require.Equal(t, profile.CipherSuites, hello.CipherSuites, "persona %s ciphers", name)
			curves := make([]uint16, len(hello.SupportedCurves))
			for i, c := range hello.SupportedCurves {
				curves[i] = uint16(c)
			}
			require.Equal(t, profile.Curves, curves, "persona %s curves", name)
			require.Equal(t, []string{"http/1.1"}, hello.SupportedProtos, "persona %s alpn", name)
		case <-time.After(5 * time.Second):
			t.Fatalf("persona %s: server never saw ClientHello", name)
		}
	}
}

func testSelfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
