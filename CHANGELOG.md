# Changelog

## 1.2.0 (2026-11-28)

More control over the Western time-lord methods. Nothing changes for code written against 1.1.0.

- `Western.Firdaria` takes `Diurnal`. Night births follow their own Firdaria order (Moon, Saturn, Jupiter, Mars,
  Sun, Venus, Mercury, then the nodes), so pass `Diurnal: lifeastroapi.Ptr(false)` for a night birth. Without it the day order is
  used, as before. `IncludeAllMajors` lists every major period of the life.
- `Western.ZodiacalReleasing` fortune and spirit take `IncludeAllL1` to list every Level 1 period. Spirit also takes
  `FortuneSign`, so `is_angular` is counted from the Lot of Fortune.

Results from the API (server side, so every SDK version gets them):

- Zodiacal Releasing follows Valens: each sign has its own period (Capricorn 27 years, Aquarius 30), years are
  360 days, `is_lb_peak` marks a period that begins with the Loosing of the Bond and `is_angular` is counted from
  Fortune. New fields `start_utc`, `end_utc` and `fortune_sign`.
- Firdaria sub-periods run in descending Chaldean order, and night births follow Abu Ma'shar's order.
- Muhurta `warnings` is always a list, `[]` when there are none.
- `Muhurta.PanchakaRahita` returns `dosha_type` ("Panchaka" in the requested language) while Panchaka applies.

## 1.1.0 (2026-11-28)

New methods. Nothing changes for code written against 1.0.0.

- `Dasha.Ashtottari`: the full Ashtottari dasha (108-year cycle of 8 lords) with the balance at birth and whether the
  chart meets the classical conditions. Options `Depth` (1-3), `Scheme` (`28` default or `27`) and `AntarStart`
  (`maha_lord` default or `next_lord`). 10 credits.
- `Dasha.AshtottariCurrent`: the Ashtottari mahadasha and antardasha running now, or at `At`. Same options. 10 credits.
- `Chart.ArudhaPadas`: the twelve arudha padas (A1 to A12, with AL and UL) and how each was counted. Options
  `Exception` (`parashari` default or `none`), `ScorpioLord` (`mars` or `ketu`) and `AquariusLord` (`saturn` or
  `rahu`). 10 credits.
- `Chart.Upapada`: the Upapada Lagna with its lord, the planets in it and the planets that aspect it. Same options as
  `Chart.ArudhaPadas`. 10 credits.
- `Chart.Argala`: argala and its obstruction on every house, or on one `House`. Options `IncludeEighth`,
  `NodeReversal` (`ketu` default, `rahu_ketu` or `none`) and `VipareetaMinMalefics` (default 3). 10 credits.
- `Muhurta.Vahan`: score a moment for buying a vehicle or its first use. 20 credits.
- `Muhurta.BhoomiPujan`: score a moment for ground-breaking or laying a foundation. 20 credits.
- `Muhurta.Upanayan`: score a moment for the sacred thread ceremony. 20 credits.
- `Muhurta.Annaprashan`: score a moment for a child's first solid food. Optional `BirthDate` and `Sex` add a note
  on the child's age. 20 credits.
- `Muhurta.Vidyarambh`: score a moment for a child's first letters. Optional `BirthDate` adds an age note. 20 credits.
- `Muhurta.Karnavedha`: score a moment for ear piercing. Optional `BirthDate` adds an age note. 20 credits.

Changes to existing methods (all optional, nothing to change in your code):

- `Muhurta.BestTime` takes the purposes `vyapar`, `yatra`, `vahan` and `bhoomi_pujan`, next to `general`, `vivah`,
  `graha_pravesh` and `naamkaran`, and a new `Direction` field (N, NE, E, SE, S, SW, W, NW) for `yatra`.
- `Muhurta.Yatra`: when you leave `Direction` empty, the API no longer assumes travel to the East: there is then no
  direction check. The SDK sends no `direction` in that case.
- Every muhurta score now has `prohibited_by` in its `result`: the classical prohibitions that apply, as English ids
  such as `Bhadra`, `GuruShukraAsta` or `AdhikaMasa`. When the list is not empty, `grade` is `inauspicious` and
  `is_acceptable` is false. `Muhurta.BestTime` never returns a window under a prohibition, so it can return fewer
  windows than `TopN`.
- `Muhurta.Upanayan`, `Muhurta.Annaprashan`, `Muhurta.Vidyarambh` and `Muhurta.Karnavedha` also return
  `result.notes`: information such as the child's age by tradition or a festival on that day. Notes never change the
  score.

## 1.0.0 (2026-11-27)

First release: named methods for the 322 endpoints in the website catalog, typed request inputs, and branded PDF
reports in the `pdf` package.
