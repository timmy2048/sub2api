# Shared language preference

This is the contract between this app and the public marketing pages maintained in
[sujinai-site](https://github.com/timmy2048/sujinai-site). Both sides must implement
it the same way. The homepage copy, hreflang tags, and the marketing page's own
language switcher live in that repo. This app owns the Vue UI, email language,
and the routes that serve the homepage.

## Values

| Preference | Public URL | Document language | Meaning |
| --- | --- | --- | --- |
| `zh` | `/` (canonical). `/zh` and `/zh/` are the same Simplified page | `zh-Hans` | Simplified Chinese |
| `zh-Hant` | `/zh-hant` and `/zh-hant/` | `zh-Hant` | One Traditional set for Taiwan, Hong Kong, and Macau |
| `en` | `/en` and `/en/` | `en` | English |

There is no Russian locale. Do not add one here.

`/zh/` is an alternate Simplified URL, not a separate translation. Canonical Simplified is `/`.
Traditional and English canonical URLs use the trailing slash above. The app accepts the
form with or without the slash and does not redirect between them.

Login, register, and the logged-in console never grow a language prefix. `/login` stays
`/login` when the language changes. The language still follows this preference.

## Where the preference is stored

Both the marketing HTML and this app read and write the same cookie:

- Name: `sub2api_locale`
- Values: `zh`, `zh-Hant`, `en` (this exact spelling; `zh-hant` is accepted and treated as `zh-Hant`)
- `Path=/`
- `Max-Age=31536000` (365 days)
- `SameSite=Lax`
- Not `HttpOnly` (the marketing page and the Vue app both read it from `document.cookie`)
- `Secure` only when the page is HTTPS
- `Domain=sujinai.com` when the host is `sujinai.com` or `www.sujinai.com`, so the same preference is sent to both. Omit `Domain` on every other host (local development, previews, and any other domain stay host-only). Do not set `Domain` for other subdomains such as `preview.sujinai.com`.

This app also mirrors the value to `localStorage.sub2api_locale`, which is the key the UI already used for `en` and `zh`. The cookie is the shared source of truth. localStorage is a mirror and the migration source for browsers that already stored `en` or `zh` before the cookie existed.

When both are present and they differ, the cookie wins, and the app copies it back into localStorage. When the cookie is missing and localStorage has a valid value, the app uses that value and writes the cookie.

## Who redirects `/`

The server can see the cookie, not localStorage. It must not invent a cookie from `Accept-Language`, or it would overwrite a saved `localStorage` preference on the next visit.

- If the cookie is already set, a full page load of `/` redirects (302) to that language's canonical URL. `zh` stays on `/`. The query string is kept.
- If the cookie is missing, the server serves `/` as Simplified (`html lang="zh-Hans"`) and does not set a cookie. The app script then, before painting the UI:
  1. uses localStorage when it holds `zh`, `zh-Hant`, or `en`;
  2. otherwise follows the browser language list (`navigator.languages`, which is the browser's Accept-Language order);
  3. writes the cookie and localStorage;
  4. replaces `/` with `/zh-hant/` or `/en/` when the result is not Simplified.
- A direct visit to `/en/`, `/zh-hant/`, or `/zh/` stays on that URL, including on the first visit, and overwrites the saved preference. The browser language does not override an explicit public URL.
- Search-engine and link-preview crawlers are never language-redirected away from `/`, and they are not given a preference cookie. They receive Simplified (`zh-Hans`). Detection is the user-agent list in `backend/internal/pkg/locale` and `frontend/src/i18n/preference.ts` (Googlebot, Bingbot, Baiduspider, and the other named crawlers). A generic `bot` token is not enough.

The marketing HTML should use the same rules and the same cookie. If this app has already redirected, the HTML loads on the final URL and must not redirect again. A script in the HTML is the fallback for a copy of the page served outside this router; it should no-op when the path is already the canonical URL for the saved preference.

## Browser language

Walk the language list from highest quality to lowest (the browser's `navigator.languages` is already in that order). The first tag that matches wins. Equal quality keeps the earlier tag.

| Tag | Result |
| --- | --- |
| `zh-TW`, `zh-HK`, `zh-MO`, `zh-Hant`, and tags whose script is `Hant` | `zh-Hant` |
| `zh-CN`, `zh-Hans`, `zh-SG`, bare `zh`, and other `zh` tags that are not Traditional | `zh` |
| `en` and `en-*` | `en` |
| anything else, including an empty list | keep looking; if nothing matches, `en` |

`zh-Hans` wins over a region that would otherwise look Traditional (`zh-Hans-TW` stays Simplified). This is the fix for browsers that send `zh-TW` or `zh-HK`: they used to fall through to Simplified because every tag starting with `zh` was treated as `zh`.

## App UI

Login, register (the shared auth layout), and the logged-in console show one switcher at the top right: a globe icon and the labels 简体中文, 繁體中文, and English. No flags. Choosing a language reloads the app data and does not add a prefix to the URL. On a public language URL, the same control moves to that language's canonical path, because the path is the public language.

The Vue locale codes are `zh`, `zh-Hant`, and `en`. API requests send that code in `Accept-Language`.

## Email

Registration verification and password reset use the same three values. `Accept-Language: zh-TW` (and `zh-HK`, `zh-MO`, `zh-Hant`) selects the Traditional template, not the Simplified one. The address remembers that choice for a later mail that does not repeat the header.

Traditional copy was converted from the Simplified strings with OpenCC `s2twp` (`backend/scripts/generate-zh-hant.mjs`), then adjusted where OpenCC is wrong for this product (`信箱`, `天後到期`, `稽核`, `主控台`). The UI strings and the email templates can be proofread in place. Running the generator again overwrites those edits.

## hreflang for the marketing HTML

Suggested tags for the sister change, with `/` as the Simplified canonical URL:

- `zh-Hans` and `zh-CN` → `https://sujinai.com/`
- `zh-Hant`, `zh-TW`, and `zh-HK` → `https://sujinai.com/zh-hant/`
- `en` → `https://sujinai.com/en/`
- `x-default` → `https://sujinai.com/en/` (unrecognized languages land on English)

`/zh/` can be listed as an alternate Simplified URL. It should not replace `/` as the canonical Simplified URL.
