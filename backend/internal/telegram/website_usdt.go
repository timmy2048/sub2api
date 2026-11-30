package telegram

import (
	"github.com/shopspring/decimal"
	sujinpay "github.com/timmy2048/sujinai-site/payment"
)

// websiteUSDTAssets offers Ethereum, BNB Chain, and Polygon when the website
// receive address is configured. One USDT credits one USD. The address is read
// at call time and is not stored in this repository.
func websiteUSDTAssets() []CryptoAsset {
	if !sujinpay.USDTReady() {
		return nil
	}
	address := sujinpay.ConfigFromEnv().USDTReceiveAddress
	specs := []struct {
		assetID string
		chainID string
	}{
		{assetID: "usdt-ethereum", chainID: sujinpay.ChainEthereum},
		{assetID: "usdt-bsc", chainID: sujinpay.ChainBSC},
		{assetID: "usdt-polygon", chainID: sujinpay.ChainPolygon},
	}
	perUnit := decimal.NewFromInt(1)
	assets := make([]CryptoAsset, 0, len(specs))
	for _, spec := range specs {
		// Chains is keyed by ethereum, bsc, and polygon, not by the asset id.
		chain, ok := sujinpay.Chains[spec.chainID]
		if !ok || chain.Name == "" || chain.Decimals < 0 || chain.Decimals > 18 {
			continue
		}
		assets = append(assets, CryptoAsset{
			ID:             spec.assetID,
			Label:          "USDT",
			Network:        chain.Name,
			Chain:          spec.chainID,
			Address:        address,
			BalancePerUnit: perUnit,
			Decimals:       int32(chain.Decimals),
		})
	}
	return assets
}

func chainDisplayName(chain string) string {
	if info, ok := sujinpay.Chains[chain]; ok && info.Name != "" {
		return info.Name
	}
	return chain
}
