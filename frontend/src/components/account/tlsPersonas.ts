// TLS persona library (mirror of backend/internal/service/tls_persona.go).
//
// A persona is a self-consistent set: a captured TLS ClientHello template
// plus the matching X-Stainless OS/Arch/Runtime headers. Accounts store the
// persona name in extra.tls_persona; when unset the backend assigns one
// deterministically from the account ID seed. Keep names/order in sync with
// the backend list (append-only).
export interface TLSPersonaOption {
  name: string
  label: string
}

export const TLS_PERSONAS: TLSPersonaOption[] = [
  { name: 'macos-arm64-node24.3', label: 'macOS · arm64 · Node v24.3.0' },
  { name: 'linux-x64-node22.19', label: 'Linux · x64 · Node v22.19.0' },
  { name: 'windows-x64-node20.19', label: 'Windows · x64 · Node v20.19.5' },
  { name: 'linux-arm64-node24.3', label: 'Linux · arm64 · Node v24.3.0' },
  { name: 'macos-x64-node20.19', label: 'macOS · x64 · Node v20.19.5' },
  { name: 'linux-x64-node24.22', label: 'Linux · x64 · Node v24.22.1' },
  { name: 'windows-x64-node22.19', label: 'Windows · x64 · Node v22.19.0' },
  { name: 'linux-arm64-node20.19', label: 'Linux · arm64 · Node v20.19.5' },
]
