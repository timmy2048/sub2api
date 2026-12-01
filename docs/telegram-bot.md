# 素槿 (SuJin AI) Telegram bot

The bot is `@sujinai_bot`. It serves Russian users in the same Sub2API backend as the website. The first private message creates a separate backend user, records the Telegram user ID, and assigns the Russian exclusive group. A returning Telegram user keeps that same account. Website accounts and Telegram accounts stay separate.

The interface defaults to Russian. A user can switch the interface to English or Traditional Chinese (`zh-Hant`). That switch does not change billing. Billing follows the account's tariff. Simplified Chinese is not offered.

When the bot starts, it registers the slash-command menu with Telegram `setMyCommands` for private chats. The default menu is Russian. English and Traditional Chinese (`zh`) are registered as well. `/bind` is not registered. The chat still uses the existing inline keyboard. There is no reply keyboard.

A bot-created account does not have a website password and cannot sign in on the website. Website registration still uses the public group (production name 全模型, id 3) and is unchanged.

## Separate accounts

A website user and a Telegram user are different `users` rows. The website profile does not link Telegram. The bot does not offer `/bind`, and `/start` does not redeem a website code. Opening `https://t.me/sujinai_bot` creates or reopens only the Telegram account. `POST /api/v1/user/telegram/bind-code` and `GET /api/v1/user/telegram/binding` are not served.

In the bot a user can view balance and usage, and can view, create, or delete their own API keys. A key created here uses the account's exclusive group. The user does not choose a group. Deleting a key asks for confirmation. Confirming it calls the same API key deletion as the rest of the backend, so the key is revoked immediately. A user can delete only keys owned by their Telegram account. A confirmed top-up credits the same account and does not create an API key.

Top-up is USDT on the same three networks as the website: Ethereum, BNB Chain, and Polygon. One USDT credits one USD. The bot creates a `payment_type=telegram_crypto` invoice whose receive address is `SUJIN_USDT_RECEIVE_ADDRESS` from the website USDT config, read at runtime. This repository does not contain that address. `TELEGRAM_CRYPTO_ASSETS` does not enable top-up. If the website address is not configured, the bot says that top-up is not available yet.

The website USDT watcher credits the invoice after the transfer has the configured confirmations. It does not call the confirmation endpoint below, and it does not send a recharge email. After that credit, the bot sends one private message to the Telegram user. A repeat for the same order does not send a second message.

The production group default is the exclusive group named 俄罗斯组. Its production id is 5. Set `TELEGRAM_GROUP_ID` or `TELEGRAM_GROUP_NAME` when the deployment uses a different group. Id 5 is used only when the operator did not choose a group and the row with id 5 is still named 俄罗斯组.

## Environment variables

Set these in the process environment. Do not commit their values.

| Name | Purpose |
| --- | --- |
| `TELEGRAM_BOT_TOKEN` | Bot token for `@sujinai_bot`. The bot stays off when this is empty. |
| `TELEGRAM_WEBHOOK_URL` | Optional HTTPS URL that receives Telegram updates. When empty, the process uses long polling. Run one polling process. |
| `TELEGRAM_WEBHOOK_SECRET` | Secret Telegram sends in `X-Telegram-Bot-Api-Secret-Token`. Required when `TELEGRAM_WEBHOOK_URL` is set. |
| `TELEGRAM_GROUP_ID` | Exclusive group id for new bot accounts. Optional. Production default is 5 for 俄罗斯组. |
| `TELEGRAM_GROUP_NAME` | Exclusive group name for new bot accounts. Optional. Default is 俄罗斯组. |
| `SUJIN_USDT_RECEIVE_ADDRESS` | Website USDT receive address. The bot reads it at runtime. When it is empty or not a 0x address, top-up stays unavailable. Do not commit the value. |
| `TELEGRAM_CRYPTO_CONFIRM_SECRET` | Optional secret for `POST /api/v1/telegram/crypto/confirm`, sent in `X-Sujin-Crypto-Confirm`. The process starts when this is empty. The website watcher does not use this endpoint. |
| `TELEGRAM_CRYPTO_ORDER_TTL_MINUTES` | How long a top-up invoice can still be confirmed. Optional. Default is 60. Allowed range is 5 to 1440. |

## Confirmation request

`POST /api/v1/telegram/crypto/confirm`

Header: `X-Sujin-Crypto-Confirm`

JSON body fields: `order_id` (number) and `transaction_ref` (string chosen by the watcher).

A successful call credits that invoice's account once. Repeating it does not credit again and does not create an API key. The website USDT auto-scan does not need this request. It credits the order itself and then asks the bot to send the private notice.

Admin users see the Telegram user ID on the user list, and the top-up on the existing payment orders for that account.
