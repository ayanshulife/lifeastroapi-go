// This file is bundled against lifeastroapi-node with build-pdf.mjs.
import * as html from "lifeastro-pdf/html.ts";
import { printOptionsCss } from "lifeastro-pdf/render.ts";
import { own, PART_PREFIX_RE, TOC_HEADING } from "lifeastro-pdf/locales.ts";
import { safeLocale } from "lifeastro-pdf/shared.ts";
import {
  brihadFooterTemplate,
  brihadHeaderTemplate,
  BRIHAD_PDF_MARGIN,
  buildBrihadToc,
  tagBrihadSectionsForToc,
} from "lifeastro-pdf/templates/kundliBrihadSections.ts";

const renderers = {
  kundliLite: html.renderKundliLiteHtml,
  kundliDetailed: html.renderKundliDetailedHtml,
  kundliBrihad: html.renderKundliBrihadHtml,
  matchMaking: html.renderMatchMakingHtml,
  mangalDosha: html.renderMangalDoshaHtml,
  dashaAnalysis: html.renderDashaAnalysisHtml,
  numerology: html.renderNumerologyHtml,
  sadeSati: html.renderSadeSatiHtml,
  varshaphal: html.renderVarshaphalHtml,
  horoscope: html.renderHoroscopeHtml,
};

function parseReport(report: string) {
  const data = JSON.parse(report);
  // Goja lacks these legacy Object.prototype methods. Match Node's locale fallback.
  if (["__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__"].includes(data.Locale)) {
    data.Locale = "en";
  }
  return data;
}

export function render(kind: string, report: string, branding: string): string {
  const fn = Object.prototype.hasOwnProperty.call(renderers, kind) && renderers[kind];
  if (!fn) throw new Error("Unknown report kind");
  return fn(parseReport(report), JSON.parse(branding));
}

export function printCSS(options: string): string {
  return printOptionsCss(JSON.parse(options));
}

const MARKER = "https://toc.lifeastroapi.invalid/T";

function addToc(document: string, contents: string): string {
  const end = document.indexOf("</section>");
  if (end < 0) return contents + document;
  const at = end + "</section>".length;
  return document.slice(0, at) + "\n" + contents + "\n" + document.slice(at);
}

export function brihadPrepare(report: string, brand: string): string {
  const data = parseReport(report);
  const branding = JSON.parse(brand);
  const { html: tagged, titles } = tagBrihadSectionsForToc(html.renderKundliBrihadHtml(data, branding));
  const levels = titles.map((title) => PART_PREFIX_RE.test(title.trim()) ? 1 : 2);
  const heading = own(TOC_HEADING, safeLocale(data.Locale) ?? "en") ?? TOC_HEADING.en;
  const header = brihadHeaderTemplate(data.Branding, branding);
  const footer = brihadFooterTemplate(data.Branding, branding);
  if (!titles.length) {
    return JSON.stringify({ tagged, titles, levels, heading, header, footer, margin: BRIHAD_PDF_MARGIN });
  }
  const linked = tagged.replace(
    /<span style="color:#fff;font-size:1px;">⟦T([0-9]+)⟧<\/span>/g,
    (_match, index) =>
      '<span style="color:#fff;font-size:1px;"><a href="' + MARKER + index +
      '" style="color:#fff;text-decoration:none;">⟦T' + index + '⟧</a></span>',
  );
  const placeholder = buildBrihadToc(titles.map((title, i) => ({ title, page: i + 1 })), heading);
  return JSON.stringify({
    tagged, titles, levels, heading, header, footer,
    margin: BRIHAD_PDF_MARGIN,
    first: addToc(linked, placeholder),
  });
}

export function brihadFinal(tagged: string, heading: string, outline: string): string {
  return addToc(tagged.replace(/⟦T\d+⟧/g, "&nbsp;"), buildBrihadToc(JSON.parse(outline), heading));
}
