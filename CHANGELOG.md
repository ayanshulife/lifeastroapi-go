# Changelog

## 1.4.0

- Kundli Facts supports complete divisional charts with `include=varga_charts` and
  `vargas=D9,D10`. Set the optional `reference` to `lagna`, `moon`, `sun`, or
  `karakamsha`. Requests that omit the new option retain the existing default.

## 1.3.0 (2026-11-29)

Aspect strength in degrees, dignity in every divisional chart, and charts from the Moon, the Sun or the Karakamsha.
Nothing changes for code written against 1.2.0.

- `Chart.Divisional` and `Chart.Navamsa` take `Reference`: `lagna` (default), `moon` (Chandra kundli), `sun`
  (Surya kundli) or `karakamsha` (the Atmakaraka's navamsa sign; with D1 the Karakamsha chakra, with D9 the
  Swamsha chakra). Houses are counted from that sign.
- PDF reports: every North-Indian chart in the Brihad Kundli marks each planet with `*` retrograde, `^` combust,
  `□` vargottama, `↑` exalted and `↓` debilitated, with a one-line legend under the chart in the report language
  (all 10 languages). The flags come from the API report data (`combust`, `vargottama`, `dignity`).

Results from the API (server side, so every SDK version gets them):

- Corrected: in `/v1/chart/astro-details`, `birth_panchang.vara` (with `vara_index` and `vara_lord`) is now the Vedic
  weekday, which runs from sunrise to sunrise. A birth after midnight and before sunrise now gets the previous day's
  vara. New `civil_vara` and `civil_vara_index` keep the calendar weekday; `sunrise_local` and `ishtakaal` (ghati,
  pal, vipal and decimal `ghatikas`, time from that sunrise to birth) are added.
- Corrected: Shadbala Drik Bala and the drishti part of Bhava Bala now use the aspect strength by degrees (sphuta
  drishti, Brihat Parashara Hora Shastra 26 and 27.19, 27.29) instead of counting by house; `shadbala_version` is
  `v3_bphs`. Shadbala totals of a chart can move by up to about half a rupa.
- Corrected: `avakhada.tatva` is the element of the janma rashi (Agni, Prithvi, Vayu, Jal), as shown in the
  avakhada chakra. It came from a per-nakshatra table before.
- Corrected: sidereal positions use the true ayanamsa (mean ayanamsa plus nutation), as Swiss Ephemeris' sidereal
  mode does. Every sidereal longitude moves by up to about 17 arc-seconds; `ayanamsa_value` changes by the same
  amount, dasha dates by about a day, sankranti times by a few minutes.
- `/v1/chart/divisional/{varga}` returns the chart symbols for each planet: `is_retro` (Rahu and Ketu always),
  `is_combust` (as `/v1/chart/combustion`) and `is_vargottama` (same sign in D1 and D9). With `dignity` this is
  everything a chart needs to mark vakri, ast, vargottama, uchcha and neecha.
- `Chart.Aspects` returns `planet_aspects`: for each graha (Sun to Saturn) and every other planet, Rahu and Ketu
  included, the `angle` in degrees and the sphuta drishti strength as `virupa` (0 to 60) and `strength_pct`,
  with the special aspects of Mars, Jupiter and Saturn (Brihat Parashara Hora Shastra, chapter 26).
- `Chart.Divisional` returns `dignity` for each planet (exalted, debilitated, own_sign, friend, neutral, enemy;
  in a varga it is judged by sign alone, for D1 it matches `Chart.Dignity`), and `reference`, `reference_sign`,
  `lagna_house` for the chart. With `Reference: "karakamsha"` it also returns `atmakaraka`.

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
