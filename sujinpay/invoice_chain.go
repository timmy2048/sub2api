package sujinpay

import "strings"

// ChainFromInvoice maps a Telegram invoice onto ethereum, bsc, or polygon.
// chainField and network are display copy ("Ethereum", "BNB Chain", "Polygon",
// "BEP-20"). A bare "ERC-20" is not mapped, because Ethereum and Polygon both
// use it. Tron and any non-USDT asset are refused.
func ChainFromInvoice(chainField, network, assetID, assetLabel string) (string, bool) {
	if !invoiceAssetIsUSDT(assetID, assetLabel) {
		return "", false
	}
	if id, ok := canonicalChain(chainField); ok {
		return id, true
	}
	if id, ok := canonicalChain(network); ok {
		return id, true
	}
	return canonicalChain(assetChainSuffix(assetID))
}

func invoiceAssetIsUSDT(assetID, assetLabel string) bool {
	blob := strings.ToLower(strings.TrimSpace(assetID + " " + assetLabel))
	if blob == "" {
		return true
	}
	return strings.Contains(blob, "usdt") || strings.Contains(blob, "tether")
}

func assetChainSuffix(assetID string) string {
	id := strings.ToLower(strings.TrimSpace(assetID))
	for _, prefix := range []string{"usdt", "tether"} {
		if strings.HasPrefix(id, prefix) {
			id = strings.TrimPrefix(id, prefix)
			break
		}
	}
	return strings.Trim(id, "-_ ")
}

func canonicalChain(raw string) (string, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" || looksLikeTron(raw) {
		return "", false
	}
	if info, ok := Chains[raw]; ok {
		return info.ID, true
	}
	if strings.HasPrefix(raw, "eip155:") {
		return canonicalChain(strings.TrimPrefix(raw, "eip155:"))
	}
	switch raw {
	case "1":
		return ChainEthereum, true
	case "56":
		return ChainBSC, true
	case "137":
		return ChainPolygon, true
	}
	words := chainWords(raw)
	if len(words) == 0 || wordsMention(words, "tron", "trx", "trc20") {
		return "", false
	}
	if wordsMention(words, "polygon", "matic") {
		return ChainPolygon, true
	}
	if wordsMention(words, "bnb", "bsc", "binance", "bep20") {
		return ChainBSC, true
	}
	if wordsMention(words, "ethereum", "eth") {
		return ChainEthereum, true
	}
	return "", false
}

func looksLikeTron(raw string) bool {
	folded := strings.NewReplacer("-", "", "_", "", " ", "").Replace(raw)
	return strings.Contains(folded, "tron") || strings.Contains(folded, "trc20")
}

func chainWords(raw string) []string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '(', ')', '[', ']', '/', ',', '+':
			return ' '
		default:
			return r
		}
	}, strings.ToLower(raw))
	parts := strings.Fields(cleaned)
	out := make([]string, 0, len(parts)*2)
	for _, part := range parts {
		out = append(out, part)
		flat := strings.NewReplacer("-", "", "_", "").Replace(part)
		if flat != part {
			out = append(out, flat)
		}
	}
	return out
}

func wordsMention(words []string, needles ...string) bool {
	for _, word := range words {
		for _, needle := range needles {
			if word == needle {
				return true
			}
		}
	}
	return false
}
