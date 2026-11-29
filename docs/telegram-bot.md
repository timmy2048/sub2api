# 素槿 (SuJin AI) Telegram bot

The bot is `@sujinai_bot`. It serves Russian users in the same Sub2API backend as the website. The first private message creates a backend user, records the Telegram user ID, and assigns the Russian exclusive group, unless that message redeems a website link code. A returning Telegram user keeps that same account.

The interface defaults to Russian. A user can switch the interface to English or Traditional Chinese (`zh-Hant`). That switch does not change billing. Billing follows the account's tariff. Simplified Chinese is not offered.

When the bot starts, it registers the slash-command menu with Telegram `setMyCommands` for private chats. The default menu is Russian. English and Traditional Chinese (`zh`) are registered as well. The chat still uses the existing inline keyboard. There is no reply keyboard.

A bot-created account does not have a website password and cannot sign in on the website until it is linked. Website registration still uses the public group (production name 全模型, id 3) and is unchanged.

## Linking a website account

A signed-in website user and a Telegram user can share one `users` row, including balance, orders, and API keys.

The signed-in profile page is where a website user starts this. It calls `GET /api/v1/user/telegram/binding` and, when Telegram is not linked, `POST /api/v1/user/telegram/bind-code`. That request returns a one-time code, an expiry, and `https://t.me/<bot>?start=<code>`. The code is 32 hex characters, expires after 10 minutes, and is stored only as a SHA-256 hash. Issuing another code invalidates the previous unused code. The profile page does not offer an unlink action. Opening `https://t.me/sujinai_bot` without the code still creates a separate bot account.

The user opens that link or sends `/bind <code>` to the bot. The bot attaches that Telegram user to the website user and does not create a second `users` row. If the Telegram user already had a bot-created account, that account's balance, payment orders, and API keys move onto the website user, and the bot-created `users` row is deleted. The website user also receives the bot's exclusive group so keys created in the bot keep working.

A code is rejected when it is expired, already used, or when either side is already linked to a different account. A Telegram account that is already linked to another website user is not moved. A bot-created account cannot start this flow, because it cannot sign in on the website.

In the bot a user can view balance and usage, and can view or create API keys. A key created here uses the account's exclusive group. The user does not choose a group. A confirmed top-up credits the same account and does not create an API key.

Top-up is crypto only. Asset labels, networks, receive addresses, and how much account balance one unit credits are supplied at deploy time. This repository does not include live addresses or a chain listener. After a transfer is verified, the operator's watcher calls the confirmation endpoint below. Until that call succeeds, the balance is unchanged.

The production group default is the exclusive group named 俄罗斯组. Its production id is 5. Set `TELEGRAM_GROUP_ID` or `TELEGRAM_GROUP_NAME` when the deployment uses a different group. Id 5 is used only when the operator did not choose a group and the row with id 5 is still named 俄罗斯组.

## Environment variables

Set these in the process environment. Do not commit their values.

| Name | Purpose |
| --- | --- |
| `TELEGRAM_BOT_TOKEN` | Bot token for `@sujinai_bot`. The bot stays off when this is empty. |
| `TELEGRAM_BOT_USERNAME` | Optional bot username used in link URLs. Default is `sujinai_bot`. Not a secret. |
| `TELEGRAM_WEBHOOK_URL` | Optional HTTPS URL that receives Telegram updates. When empty, the process uses long polling. Run one polling process. |
| `TELEGRAM_WEBHOOK_SECRET` | Secret Telegram sends in `X-Telegram-Bot-Api-Secret-Token`. Required when `TELEGRAM_WEBHOOK_URL` is set. |
| `TELEGRAM_GROUP_ID` | Exclusive group id for new bot accounts. Optional. Production default is 5 for 俄罗斯组. |
| `TELEGRAM_GROUP_NAME` | Exclusive group name for new bot accounts. Optional. Default is 俄罗斯组. |
| `TELEGRAM_CRYPTO_ASSETS` | JSON array of assets the operator enables. Each object has `id`, `label`, `network`, `address`, `balance_per_unit`, and `decimals`. `balance_per_unit` is the account balance credited for one unit of that asset. Leave empty to keep top-up unavailable. |
| `TELEGRAM_CRYPTO_CONFIRM_SECRET` | Secret required to credit a top-up. Required when `TELEGRAM_CRYPTO_ASSETS` is non-empty. Sent in `X-Sujin-Crypto-Confirm`. |
| `TELEGRAM_CRYPTO_ORDER_TTL_MINUTES` | How long a top-up invoice can still be confirmed. Optional. Default is 60. Allowed range is 5 to 1440. |

## Confirmation request

`POST /api/v1/telegram/crypto/confirm`

Header: `X-Sujin-Crypto-Confirm`

JSON body fields: `order_id` (number) and `transaction_ref` (string chosen by the watcher).

A successful call credits that invoice's account once. Repeating it does not credit again and does not create an API key.

Admin users see the Telegram user ID on the user list, and the top-up on the existing payment orders for that account.
