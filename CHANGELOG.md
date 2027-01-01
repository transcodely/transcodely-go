# Changelog

All notable changes to the Transcodely Go SDK will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Breaking changes are allowed on minor bumps until v1.0.0.

## [0.3.33](https://github.com/transcodely/transcodely-go/compare/v0.3.32...v0.3.33) (2027-01-01)


### Features

* add GetMultipartUpload to resume multipart uploads ([#110](https://github.com/transcodely/transcodely-go/issues/110)) ([9c93ca9](https://github.com/transcodely/transcodely-go/commit/9c93ca99b71510e4707599933e69d6a1ca1ba85b))

## [0.3.32](https://github.com/transcodely/transcodely-go/compare/v0.3.31...v0.3.32) (2026-12-25)


### Bug Fixes

* reconnect watch streams and reuse one idempotency key across retries ([#108](https://github.com/transcodely/transcodely-go/issues/108)) ([01d11f9](https://github.com/transcodely/transcodely-go/commit/01d11f9f97894b3b5a63ce036b1e2c546e71e479))

## [0.3.31](https://github.com/transcodely/transcodely-go/compare/v0.3.30...v0.3.31) (2026-12-23)


### Features

* source fetch progress on jobs ([#106](https://github.com/transcodely/transcodely-go/issues/106)) ([47def50](https://github.com/transcodely/transcodely-go/commit/47def506658c56543ffe374cd343e677de2db3f3))


### Documentation

* clarify source fetch progress comments ([#107](https://github.com/transcodely/transcodely-go/issues/107)) ([48e82a2](https://github.com/transcodely/transcodely-go/commit/48e82a2fa04773ad8e644c4d83f72669f1a0caec))
* sync proto comments for multipart upload size limit ([#105](https://github.com/transcodely/transcodely-go/issues/105)) ([2ee915b](https://github.com/transcodely/transcodely-go/commit/2ee915bbad3887c407484934b64ea5f6d2edf54c))
* sync proto comments for output download url and webhook api_version ([#103](https://github.com/transcodely/transcodely-go/issues/103)) ([0cc1fe7](https://github.com/transcodely/transcodely-go/commit/0cc1fe72fe9195737a618dfcaf67d836e0922369))

## [0.3.30](https://github.com/transcodely/transcodely-go/compare/v0.3.29...v0.3.30) (2026-12-10)


### Features

* upload without processing, output download urls and video expiry ([#100](https://github.com/transcodely/transcodely-go/issues/100)) ([f936453](https://github.com/transcodely/transcodely-go/commit/f9364532f9547f9e21cff1ecd0a14164de4928a3))

## [0.3.29](https://github.com/transcodely/transcodely-go/compare/v0.3.28...v0.3.29) (2026-12-08)


### Features

* sync api 5.55 (viewer ticket on private videos) ([#98](https://github.com/transcodely/transcodely-go/issues/98)) ([e52aec2](https://github.com/transcodely/transcodely-go/commit/e52aec280869d3a42c39b29bde9483eb1aaacd50))

## [0.3.28](https://github.com/transcodely/transcodely-go/compare/v0.3.27...v0.3.28) (2026-12-04)


### Features

* sync api 5.54 (source download, playback series, list filters) ([#96](https://github.com/transcodely/transcodely-go/issues/96)) ([f4adec7](https://github.com/transcodely/transcodely-go/commit/f4adec766e18f61a1cb6c527511257a0ade2c2ec))

## [0.3.27](https://github.com/transcodely/transcodely-go/compare/v0.3.26...v0.3.27) (2026-12-03)


### Features

* add Uploads.PutFile and Videos.WaitUntilReady, honour list cursors ([#94](https://github.com/transcodely/transcodely-go/issues/94)) ([620a2dd](https://github.com/transcodely/transcodely-go/commit/620a2dd8f5abb142abbb94f9cd199c92e9ae6b96))

## [0.3.26](https://github.com/transcodely/transcodely-go/compare/v0.3.25...v0.3.26) (2026-11-29)


### Features

* playback signing keys, viewer progress and api 5.52 additions ([#90](https://github.com/transcodely/transcodely-go/issues/90)) ([dcadf49](https://github.com/transcodely/transcodely-go/commit/dcadf49396725c9fb30fb5b9077e7370d19de618))

## [0.3.25](https://github.com/transcodely/transcodely-go/compare/v0.3.24...v0.3.25) (2026-11-28)


### Features

* imports, caption file upload and correct handling of limit refusals ([#88](https://github.com/transcodely/transcodely-go/issues/88)) ([521fd42](https://github.com/transcodely/transcodely-go/commit/521fd4294e186b4043283e731bb6059ffaa3c1a9))

## [0.3.24](https://github.com/transcodely/transcodely-go/compare/v0.3.23...v0.3.24) (2026-11-23)


### Features

* delivery regions on hosting config and per-region delivery usage ([#86](https://github.com/transcodely/transcodely-go/issues/86)) ([ff09386](https://github.com/transcodely/transcodely-go/commit/ff09386f43c4fd11ce2645415ba7ebb6e462d935))

## [0.3.23](https://github.com/transcodely/transcodely-go/compare/v0.3.22...v0.3.23) (2026-11-15)


### Features

* sync protos for api 5.47.0 (translation minimum, AI pricing docs) ([586386d](https://github.com/transcodely/transcodely-go/commit/586386d7ef8ccaad02e1394a531b0805f628824d))
* sync protos for api 5.47.0 (translation minimum, AI pricing docs) ([537a5b6](https://github.com/transcodely/transcodely-go/commit/537a5b6f0252d037361bd39a41f489420cbf9f67))

## [0.3.22](https://github.com/transcodely/transcodely-go/compare/v0.3.21...v0.3.22) (2026-11-09)


### Features

* free captions trial (GetFreeTrial) ([644b2a5](https://github.com/transcodely/transcodely-go/commit/644b2a591f88ca2a86b7f7b9d13b745d748ee47b))
* free captions trial and Videos.GetFreeTrial ([36f245a](https://github.com/transcodely/transcodely-go/commit/36f245aceadba72f0525fa73aad0ad8fedd85ad4))

## [0.3.21](https://github.com/transcodely/transcodely-go/compare/v0.3.20...v0.3.21) (2026-11-08)


### Features

* caption style variants (SetDefaultCaptionStyle, DeleteCaptionStyle) ([f4a5726](https://github.com/transcodely/transcodely-go/commit/f4a572666313db23935d5397c79f4556df3dd17d))
* caption style variants and Videos.SetDefaultCaptionStyle / DeleteCaptionStyle ([c4cde5d](https://github.com/transcodely/transcodely-go/commit/c4cde5d35d148020edc10ab010a7d04399426778))

## [0.3.20](https://github.com/transcodely/transcodely-go/compare/v0.3.19...v0.3.20) (2026-11-08)


### Features

* caption cue styles and RestyleCaptions ([6af765f](https://github.com/transcodely/transcodely-go/commit/6af765febbea9364d4ea3aacf89ef37ae15422c9))
* caption cue styles and Videos.RestyleCaptions ([d56b0e2](https://github.com/transcodely/transcodely-go/commit/d56b0e25e53d3d70122e4a99ff0e4b695711e30f))

## [0.3.19](https://github.com/transcodely/transcodely-go/compare/v0.3.18...v0.3.19) (2026-11-07)


### Features

* protos for api 5.38.0 (guide page, caption glossary, caption translation contract) ([7944890](https://github.com/transcodely/transcodely-go/commit/79448908f4f454410370106e5f92149860dad769))
* resync protos for api 5.38.0 — guide page, caption translation, glossary ([44359e3](https://github.com/transcodely/transcodely-go/commit/44359e34fd9cc953bf384419dc0e9038d0d5f8b7))


### Bug Fixes

* **errors:** classify failed_precondition as PreconditionError ([f65417a](https://github.com/transcodely/transcodely-go/commit/f65417a0c5ea977edd669d87560994d2c5861954))
* **errors:** classify failed_precondition as PreconditionError ([af3fa51](https://github.com/transcodely/transcodely-go/commit/af3fa51a2a80357171c801d74245748a7cb401c8)), closes [#49](https://github.com/transcodely/transcodely-go/issues/49)
* **proto:** sync protos from api 3137f067 (label pattern, insights correction docs, highlights billing) ([a8099b9](https://github.com/transcodely/transcodely-go/commit/a8099b9e07bca5dc6dca13f5458845442eae4c19))
* **proto:** sync protos from api 3137f067 (label pattern, insights correction docs, highlights billing) ([2315737](https://github.com/transcodely/transcodely-go/commit/23157379baf3289197b80a726763f9c51b474d17))

## [0.3.18](https://github.com/transcodely/transcodely-go/compare/v0.3.17...v0.3.18) (2026-11-02)


### Features

* resync protos for source retention (api v5.33.0) ([0aaa4ed](https://github.com/transcodely/transcodely-go/commit/0aaa4ed00ee5ce92c15e5066687acdb1f2c44335))
* source retention — source_pinned at creation, Video.source_expires_at, retained-source usage ([de9c902](https://github.com/transcodely/transcodely-go/commit/de9c902f36fb4b6305be0cc0f3d3a4dd6a1813ce))

## [0.3.17](https://github.com/transcodely/transcodely-go/compare/v0.3.16...v0.3.17) (2026-10-31)


### Features

* highlight clips — Videos.GenerateHighlights, VideoHighlight, two webhook events ([ab277cf](https://github.com/transcodely/transcodely-go/commit/ab277cf22aac18d83ead7183bb3d3b4627349937))
* resync protos for highlights (api v5.31.0) ([e269cf8](https://github.com/transcodely/transcodely-go/commit/e269cf813913510711b1c2c3c997784d852186f7))

## [0.3.16](https://github.com/transcodely/transcodely-go/compare/v0.3.15...v0.3.16) (2026-10-31)


### Features

* resync protos — auto_abr accepted, tone-mapping refusal rule, validation error envelope ([f0f669a](https://github.com/transcodely/transcodely-go/commit/f0f669a021082c8ebb40a3d9c5439fa0b97ba130))
* resync protos — auto_abr accepted, tone-mapping refusal rule, validation error envelope ([636c0f2](https://github.com/transcodely/transcodely-go/commit/636c0f2735a03fdeebd1ab558d64ae83d61c7873))


### Bug Fixes

* read field violations from the ErrorDetails detail ([0ee43c0](https://github.com/transcodely/transcodely-go/commit/0ee43c0a73a0f3ad8448765b572f96f721f34127))
* report the Connect code as Type(), matching the JS and Python SDKs ([1e3e091](https://github.com/transcodely/transcodely-go/commit/1e3e091c31854ca6edd662374cbc5358c61ff7b6))

## [0.3.15](https://github.com/transcodely/transcodely-go/compare/v0.3.14...v0.3.15) (2026-10-30)


### Features

* resync protos to api master — usage hosting_estimated_from, encoding_mode echo ([270f811](https://github.com/transcodely/transcodely-go/commit/270f811b27f21f54cf48c30ae5c9372cf6813955))

## [0.3.14](https://github.com/transcodely/transcodely-go/compare/v0.3.13...v0.3.14) (2026-10-27)


### Features

* rate cards — GetPricing (your effective prices) and resynced protos ([cfea27b](https://github.com/transcodely/transcodely-go/commit/cfea27b1a8f38e4197eb67dd97d5841fc0061c4c))
* sync protos for rate cards; add getPricing ([788f320](https://github.com/transcodely/transcodely-go/commit/788f320dc41e3042d0a8ab0c5fc0a28abf12a8d3))

## [0.3.13](https://github.com/transcodely/transcodely-go/compare/v0.3.12...v0.3.13) (2026-10-26)


### Features

* generate_insights from existing captions (api 5.26.0) ([#62](https://github.com/transcodely/transcodely-go/issues/62)) ([e92d8b8](https://github.com/transcodely/transcodely-go/commit/e92d8b869e0dff4378d3debbc3e730d2050327a2))

## [0.3.12](https://github.com/transcodely/transcodely-go/compare/v0.3.11...v0.3.12) (2026-10-25)


### Features

* auto_insights upload option (api 5.25.0) ([#60](https://github.com/transcodely/transcodely-go/issues/60)) ([174eace](https://github.com/transcodely/transcodely-go/commit/174eace4d3847779bb47d0bf77eb55b02cdb3f8d))

## [0.3.11](https://github.com/transcodely/transcodely-go/compare/v0.3.10...v0.3.11) (2026-10-25)


### Features

* transcripts & insights surface (proto sync) ([#58](https://github.com/transcodely/transcodely-go/issues/58)) ([2140c31](https://github.com/transcodely/transcodely-go/commit/2140c31495556b79443da116ee3ca79986a6b733))

## [0.3.10](https://github.com/transcodely/transcodely-go/compare/v0.3.9...v0.3.10) (2026-09-22)


### Features

* **proto:** per-title search curve — seed_crf, met_target, probes (api 5.23.0) ([#56](https://github.com/transcodely/transcodely-go/issues/56)) ([7bb82e4](https://github.com/transcodely/transcodely-go/commit/7bb82e4d77277c0b744deab70bd939c23a1b0817))

## [0.3.9](https://github.com/transcodely/transcodely-go/compare/v0.3.8...v0.3.9) (2026-09-15)


### Features

* **proto:** sync content-analysis report (per-title) ([#54](https://github.com/transcodely/transcodely-go/issues/54)) ([b277482](https://github.com/transcodely/transcodely-go/commit/b277482a0a1010ef29ebecb31401b04e64370297))
* **proto:** sync IngestRuleService (ingest rules) ([#53](https://github.com/transcodely/transcodely-go/issues/53)) ([d8a37a4](https://github.com/transcodely/transcodely-go/commit/d8a37a48274613490a9da899940ec86f4d64655b))
* **proto:** sync OutputReport (job output facts + verdict) ([#51](https://github.com/transcodely/transcodely-go/issues/51)) ([80b7537](https://github.com/transcodely/transcodely-go/commit/80b75375ab71fcb4527692694498209dfe21089d))
* **proto:** sync protos to api 5.21.0 — optional app_id, per-title accepted, ingest-rule clear flags ([#55](https://github.com/transcodely/transcodely-go/issues/55)) ([c9cd19f](https://github.com/transcodely/transcodely-go/commit/c9cd19f80789cfc31b86fca7ffaae531a532a902))

## [0.3.8](https://github.com/transcodely/transcodely-go/compare/v0.3.7...v0.3.8) (2026-08-16)


### Features

* **billing:** budgets, outstanding balance and mid-cycle settlement ([#46](https://github.com/transcodely/transcodely-go/issues/46)) ([c65d839](https://github.com/transcodely/transcodely-go/commit/c65d83902d7ed59857ef22432fdcccf2aff5af53))
* sync protos from api 5.5.0 — player config + caption styling ([#43](https://github.com/transcodely/transcodely-go/issues/43)) ([3501637](https://github.com/transcodely/transcodely-go/commit/35016375cc29799ab2477c58a8fd97e1c14886c8))

## [0.3.7](https://github.com/transcodely/transcodely-go/compare/v0.3.6...v0.3.7) (2026-08-11)


### Features

* billing profile + portal sessions from api 4.13.0 ([#39](https://github.com/transcodely/transcodely-go/issues/39)) ([ef3a511](https://github.com/transcodely/transcodely-go/commit/ef3a511f00566dbd7a9a41cba29c0def6f540ccb))
* billing standing from api 4.15.0 ([#41](https://github.com/transcodely/transcodely-go/issues/41)) ([27f5b7f](https://github.com/transcodely/transcodely-go/commit/27f5b7f4ae5bb297f84f8ca22dd5893cf626c4a5))

## [0.3.6](https://github.com/transcodely/transcodely-go/compare/v0.3.5...v0.3.6) (2026-08-08)


### Features

* job cost breakdown + video_id from api 4.9.0 ([#36](https://github.com/transcodely/transcodely-go/issues/36)) ([97ea8e9](https://github.com/transcodely/transcodely-go/commit/97ea8e99fc310b27c760529fdccd5c512f0d9d72))

## [0.3.5](https://github.com/transcodely/transcodely-go/compare/v0.3.4...v0.3.5) (2026-08-02)


### Features

* **client:** auto_captions on video uploads + captions_cost on Video ([bd26b5d](https://github.com/transcodely/transcodely-go/commit/bd26b5d855c1eb137246d72a0e3c7cb76e19014f))

## [0.3.4](https://github.com/transcodely/transcodely-go/compare/v0.3.3...v0.3.4) (2026-08-02)


### Features

* **client:** animated preview fps up to 30 + mp4-only format ([517e71a](https://github.com/transcodely/transcodely-go/commit/517e71a713250ab55c872ef2b60221e96a752633))

## [0.3.3](https://github.com/transcodely/transcodely-go/compare/v0.3.2...v0.3.3) (2026-08-02)


### Features

* **client:** surface signed CDN asset URLs on job reads ([bab1277](https://github.com/transcodely/transcodely-go/commit/bab1277b30fb8faac6e6290943ffc13204d0e1c4))

## [0.3.2](https://github.com/transcodely/transcodely-go/compare/v0.3.1...v0.3.2) (2026-07-29)


### Features

* expose daily usage buckets and webhook endpoint health + event object-id filtering ([#21](https://github.com/transcodely/transcodely-go/issues/21)) ([921ec3e](https://github.com/transcodely/transcodely-go/commit/921ec3e2eb4c72451d9a5cd650429d4d9785a1f2))
* post-launch feature program integration (transcodely-go) ([#29](https://github.com/transcodely/transcodely-go/issues/29)) ([18d1ca4](https://github.com/transcodely/transcodely-go/commit/18d1ca4b922f929afb6513017f0fd15c19d4ebd4))
* sync protos with api 3.10 — billing, captions text tracks, app suspension ([#30](https://github.com/transcodely/transcodely-go/issues/30)) ([430bcdc](https://github.com/transcodely/transcodely-go/commit/430bcdcfc7f46274f0204bf7fa581be9e4faf76a))


### Bug Fixes

* **examples:** set managed on the create-job example ([#19](https://github.com/transcodely/transcodely-go/issues/19)) ([b1d680d](https://github.com/transcodely/transcodely-go/commit/b1d680d385198a82fd3583623e166dff3235c9c7))


### Documentation

* note content-aware encoding is rejected at create ([#25](https://github.com/transcodely/transcodely-go/issues/25)) ([29b3e36](https://github.com/transcodely/transcodely-go/commit/29b3e3636e0bd4f9950e651f1982dec6ec44226c))
* set managed on the README quickstart create-job ([#27](https://github.com/transcodely/transcodely-go/issues/27)) ([eff2650](https://github.com/transcodely/transcodely-go/commit/eff2650785226db0330fe7b6d63b174097fd360b))

## [0.3.1](https://github.com/transcodely/transcodely-go/compare/v0.3.0...v0.3.1) (2026-07-15)


### Features

* **webhooks:** wire WebhookService into the public client ([#17](https://github.com/transcodely/transcodely-go/issues/17)) ([0d20c68](https://github.com/transcodely/transcodely-go/commit/0d20c68f3dae77db96bee5fae0ad85c60979a87b))

## [0.3.0](https://github.com/transcodely/transcodely-go/compare/v0.2.0...v0.3.0) (2026-07-15)


### ⚠ BREAKING CHANGES

* App.webhook, CreateAppRequest.webhook, and UpdateAppRequest.webhook (WebhookConfig / CreateWebhookConfig / UpdateWebhookConfig) are removed. App-level webhook configuration is superseded by the WebhookService endpoints API (WebhookEndpoint).

### Features

* sync protos — explicit app scoping; remove legacy app webhook config ([#15](https://github.com/transcodely/transcodely-go/issues/15)) ([0e5527f](https://github.com/transcodely/transcodely-go/commit/0e5527f9b2fc042a27ee3c76dda3634b955f0c6b))

## [0.2.0](https://github.com/transcodely/transcodely-go/compare/v0.1.3...v0.2.0) (2026-07-12)


### ⚠ BREAKING CHANGES

* removed the API-key environment field and the APIKeyEnvironment enum from the generated types, and removed livemode from the webhook Event.

### Features

* proto resync — rotation metadata + measured output metrics ([#12](https://github.com/transcodely/transcodely-go/issues/12)) ([6d88c70](https://github.com/transcodely/transcodely-go/commit/6d88c7026d91b776bd7703e7785093f5516a9815))
* resync protos — API-key environment and webhook livemode removed ([#14](https://github.com/transcodely/transcodely-go/issues/14)) ([22e061e](https://github.com/transcodely/transcodely-go/commit/22e061e4153bc9a2cbbec91d22a6c92c72e49bba))


### Documentation

* add CLAUDE.md ([#10](https://github.com/transcodely/transcodely-go/issues/10)) ([7aafc5e](https://github.com/transcodely/transcodely-go/commit/7aafc5ec2e15fa64443c0f7fcd9b4d3c3b607ed2))

## [0.1.3](https://github.com/transcodely/transcodely-go/compare/v0.1.2...v0.1.3) (2026-07-07)


### Documentation

* **examples:** add S3-compatible (custom-endpoint) origin example ([#7](https://github.com/transcodely/transcodely-go/issues/7)) ([e5e23f2](https://github.com/transcodely/transcodely-go/commit/e5e23f2cf2157b845341a083ab1b23de3efe9485))

## [0.1.2](https://github.com/transcodely/transcodely-go/compare/v0.1.1...v0.1.2) (2026-07-02)


### Features

* **origins:** add Cloudflare R2 as a first-class provider ([#4](https://github.com/transcodely/transcodely-go/issues/4)) ([73eed4e](https://github.com/transcodely/transcodely-go/commit/73eed4e5047ebe4c0ca9e0620a5c7094e302c181))
* sync proto — thumbnail path_template + accumulated drift ([#5](https://github.com/transcodely/transcodely-go/issues/5)) ([80594d2](https://github.com/transcodely/transcodely-go/commit/80594d26f29fc341bd8266270e86cbc3771da2dc))

## [0.1.1](https://github.com/transcodely/transcodely-go/compare/v0.1.0...v0.1.1) (2026-05-05)


### Features

* initial v0.1.0 alpha release ([39454e1](https://github.com/transcodely/transcodely-go/commit/39454e160ad9e5cbd55d61c82d05e45ea09a3eb1))

## [v0.1.0] — Alpha

Initial public alpha. Covers 100% of the public RPC surface (56 RPCs across 10 services). Stripe-style facade: lazy resource namespaces, auto-pagination via `*Iter[T]`, auto-idempotency on `Create` mutations, typed error hierarchy (1 base + 8 concrete) usable with `errors.As`, Watch streams with auto-reconnect, calendar-versioned API.
