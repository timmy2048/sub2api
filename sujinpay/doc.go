// Package sujinpay is a stand-in for github.com/timmy2048/sujinai-site/payment.
//
// The combined image copies that module over this directory before it builds.
// This copy exists so the bot can compile and be tested in this repository.
// It reads SUJIN_USDT_RECEIVE_ADDRESS at runtime and does not contain a receive
// address, a bot token, or a webhook secret. Chain names and decimals match
// the website USDT set: Ethereum 6, BNB Chain 18, Polygon 6.
//
// ReserveUSDTAmount, USDTHoldOpen, OrderPayableCents, and USDTPayWindow follow
// the payment package on sujinai-site main. Production uses that package.
// This stand-in keeps the same names so the bot compiles here.
package sujinpay
