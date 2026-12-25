/* eslint-disable no-bitwise */

// OKLab matrices (Björn Ottosson, https://bottosson.github.io/posts/oklab/)

// linear sRGB -> cone responses (LMS)
export const linearToLMS = [
    0.4122214708, 0.5363325363, 0.0514459929,
    0.2119034982, 0.6806995451, 0.1073969566,
    0.0883024619, 0.2817188376, 0.6299787005
];

// linearToLMS**-1
export const lmsToLinear = [
    4.0767416621, -3.3077115913, 0.2309699292,
    -1.2684380046, 2.6097574011, -0.3413193965,
    -0.0041960863, -0.7034186147, 1.7076147010
];

// cube roots of the cone responses -> OKLab
export const lmsToOklab = [
    0.2104542553, 0.7936177850, -0.0040720468,
    1.9779984951, -2.4285922050, 0.4505937099,
    0.0259040371, 0.7827717662, -0.8086757660
];

// lmsToOklab**-1
export const oklabToLMS = [
    1.0, 0.3963377774, 0.2158037573,
    1.0, -0.1055613458, -0.0638541728,
    1.0, -0.0894841775, -1.2914855480
];

export interface HSLColor {
    h: number;
    s: number;
    l: number;
}

interface dRGBColor {
    r: number;
    g: number;
    b: number;
}

function rgbTodRGB(rgb: number): dRGBColor {
    return {
        r: ((rgb >> 16) & 255) / 255,
        g: ((rgb >> 8) & 255) / 255,
        b: (rgb & 255) / 255
    };
}

export function clamp(value: number, min: number, max: number): number {
    return Math.min(Math.max(value, min), max);
}

export function rgbClamp(value: number): number {
    return clamp(value, 0, 255);
}

export function rgbToHSL(rgb: number): HSLColor {
    const {r, g, b} = rgbTodRGB(rgb);
    const max = Math.max(r, g, b);
    const min = Math.min(r, g, b);

    let h: number, s: number, l: number;
    l = (max + min) / 2;
    if (max === min) {
        // achromatic
        h = s = 0;
    } else {
        const delta = (max - min);
        s = (l > 0.5) ?  delta / (2 - max - min) : delta / (max + min);
        const rc = (max - r) / delta;
        const gc = (max - g) / delta;
        const bc = (max - b) / delta;
        if (r === max) {
            h = bc - gc;
        } else if (g === max) {
            h = 2.0 + rc - bc;
        } else {
            h = 4.0 + gc - rc;
        }
        // JS `%` keeps the sign of the dividend, so for reds on the magenta side
        // (h in (-1, 0) before the division) the remainder is negative.
        h = (h / 6.0) % 1.0;
        if (h < 0) {
            h += 1.0;
        }
    }
    return {h: h,s: s, l: l};
}

export function hslToRGB(hsl: HSLColor): number {
    /* eslint-disable @typescript-eslint/no-shadow */
    const {h, s, l} = hsl;

    function pivot(m1: number, m2: number, hue: number): number {
        if (hue < 0) {
            hue += 1;
        }
        if (hue > 1) {
            hue -= 1;
        }
        if (hue < 1/6) {
            return m1 + (m2 - m1) * hue * 6;
        } else if (hue < 0.5) {
            return m2;
        } else if (hue < 2/3) {
            return m1 + (m2 - m1) * (2 / 3 - hue) * 6;
        }
        return m1;
    }

    if (s === 0.0) {
        const temp = rgbClamp(Math.round(l * 255));
        return temp << 16 | temp << 8 | temp;
    }

    const m2 = (l < 0.5) ? l * (1 + s) : l + s - l * s;
    const m1 = 2.0 * l - m2;
    const r = pivot(m1, m2, h + 1/3);
    const g = pivot(m1, m2, h);
    const b = pivot(m1, m2, h - 1/3);
    return (rgbClamp(Math.round(r * 255)) << 16) |
        (rgbClamp(Math.round(g * 255)) << 8) |
        rgbClamp(Math.round(b * 255));
}

// ---------------------------------------------------------------------------
// OKLab
//
// Used by adjustContrast because its hue lines are straighter than CIELAB's:
// lightening a blue at constant CIELAB a*/b* drifts toward violet, at constant
// OKLab a/b it stays blue.
// ---------------------------------------------------------------------------

export interface OKLabColor {
    l: number;
    a: number;
    b: number;
}

type Vec3 = [number, number, number];

// sRGB 8-bit channel -> linear light. A channel has only 256 possible values,
// so the transfer function is evaluated once here instead of once per color.
const srgbDecodeTable = new Float64Array(256);
for (let i = 0; i < 256; i++) {
    const v = i / 255;
    srgbDecodeTable[i] = (v > 0.04045) ? Math.pow((v + 0.055) / 1.055, 2.4) : v / 12.92;
}

function linearToSrgb(v: number): number {
    return (v > 0.0031308) ? 1.055 * Math.pow(v, 1 / 2.4) - 0.055 : v * 12.92;
}

function rgbToLinear(rgb: number): Vec3 {
    return [srgbDecodeTable[(rgb >> 16) & 255], srgbDecodeTable[(rgb >> 8) & 255], srgbDecodeTable[rgb & 255]];
}

// linear sRGB -> OKLab [L, a, b]
function linearToOklab(r: number, g: number, b: number): Vec3 {
    const lc = Math.cbrt(linearToLMS[0] * r + linearToLMS[1] * g + linearToLMS[2] * b);
    const mc = Math.cbrt(linearToLMS[3] * r + linearToLMS[4] * g + linearToLMS[5] * b);
    const sc = Math.cbrt(linearToLMS[6] * r + linearToLMS[7] * g + linearToLMS[8] * b);
    return [
        lmsToOklab[0] * lc + lmsToOklab[1] * mc + lmsToOklab[2] * sc,
        lmsToOklab[3] * lc + lmsToOklab[4] * mc + lmsToOklab[5] * sc,
        lmsToOklab[6] * lc + lmsToOklab[7] * mc + lmsToOklab[8] * sc
    ];
}

// OKLab works on the cube roots of the cone responses (l', m', s'). For a given
// (a, b) each of them is simply "L plus a constant":
//     l' = L + kl,   m' = L + km,   s' = L + ks
// (the first column of oklabToLMS is all ones). This returns [kl, km, ks].
function oklabConeOffsets(a: number, b: number): Vec3 {
    return [
        oklabToLMS[1] * a + oklabToLMS[2] * b,
        oklabToLMS[4] * a + oklabToLMS[5] * b,
        oklabToLMS[7] * a + oklabToLMS[8] * b
    ];
}

export function rgbToOklab(rgb: number): OKLabColor {
    const [r, g, b] = rgbToLinear(rgb);
    const lab = linearToOklab(r, g, b);
    return {l: lab[0], a: lab[1], b: lab[2]};
}

// ---------------------------------------------------------------------------
// WCAG 2.x relative luminance and contrast ratio
// ---------------------------------------------------------------------------

// WCAG's (rounded) luminance weights. They sum to exactly 1, so a linear gray
// (v, v, v) has luminance v.
const lumaR = 0.2126;
const lumaG = 0.7152;
const lumaB = 0.0722;

function linearLuminance(r: number, g: number, b: number): number {
    return lumaR * r + lumaG * g + lumaB * b;
}

// wcag20 relative luminance
// almost same as y from xyz, but have different constant, see this: https://github.com/w3c/wcag/issues/360
// (WCAG says 0.03928 where sRGB says 0.04045. No 8-bit value falls between the
// two - 10/255 = 0.0392 and 11/255 = 0.0431 - so for 8-bit input both constants
// give identical results and the decode table above can be shared.)
export function rgbRelativeLuminance(color: number): number {
    return linearLuminance(srgbDecodeTable[(color >> 16) & 255],
                           srgbDecodeTable[(color >> 8) & 255],
                           srgbDecodeTable[color & 255]);
}

// WCAG contrast ratio of two relative luminances, always >= 1.
function luminanceContrast(lumA: number, lumB: number): number {
    return (lumA > lumB) ? (lumA + 0.05) / (lumB + 0.05) : (lumB + 0.05) / (lumA + 0.05);
}

// WCAG contrast ratio of two 0xRRGGBB colors, in [1, 21].
export function rgbContrast(colorA: number, colorB: number): number {
    return luminanceContrast(rgbRelativeLuminance(colorA), rgbRelativeLuminance(colorB));
}

// ---------------------------------------------------------------------------
// Contrast adjustment:
//
//   1. WCAG contrast depends only on luminance Y, so "contrast >= ratio" means
//      "Y >= lumLight" or "Y <= lumDark" - two thresholds computed once per
//      background.
//   2. Pick the threshold that is reachable and needs the smaller lightness
//      change.
//   3. Move the color to exactly that luminance, keeping its OKLab hue and as
//      much of its chroma as sRGB allows (projectOklab).
//   4. Remove what still sticks out of the sRGB gamut WITHOUT changing the
//      luminance (clamping the channels alone would change it).
//   5. Round to 8 bits in the direction that can only add contrast, then verify
//      with the very same WCAG formula that defines the target.
// ---------------------------------------------------------------------------

// The CIE L* transfer function without its "116 * f - 16" scaling. Lightness is
// only compared, never reported, so the scaling does not matter.
const labEpsilon = 216 / 24389;
const labKappa = 24389 / 27;

function labF(t: number): number {
    return (t > labEpsilon) ? Math.cbrt(t) : (labKappa * t + 16) / 116;
}

function inGamut(p: Vec3, tolerance: number): boolean {
    return p[0] >= -tolerance && p[0] <= 1 + tolerance &&
        p[1] >= -tolerance && p[1] <= 1 + tolerance &&
        p[2] >= -tolerance && p[2] <= 1 + tolerance;
}

// Step 4. Clip into the sRGB cube, then put the luminance back to exactly `lum`
// with an operation that cannot leave the cube:
//   too bright -> scale toward black (every channel shrinks),
//   too dark   -> blend toward white (every channel moves toward 1).
// Luminance is linear in linear RGB, so both have a closed-form amount.
// Requires 0 <= lum <= 1.
function clipKeepingLuminance(p: Vec3, lum: number): Vec3 {
    const r = clamp(p[0], 0, 1);
    const g = clamp(p[1], 0, 1);
    const b = clamp(p[2], 0, 1);
    const current = linearLuminance(r, g, b);
    if (current > lum) {
        const k = lum / current;
        return [r * k, g * k, b * k];
    } else if (current < lum) {
        // current < lum <= 1, so the division is safe
        const t = (lum - current) / (1 - current);
        return [r + t * (1 - r), g + t * (1 - g), b + t * (1 - b)];
    }
    return [r, g, b];
}

// Luminance written in terms of the cubed cone responses:
//     Y = lumaL * l'^3 + lumaM * m'^3 + lumaS * s'^3
// (the WCAG weights pushed through the lmsToLinear matrix). Two of the three
// weights are negative; that is expected, the matrix is not a physical one.
const lumaL = lumaR * lmsToLinear[0] + lumaG * lmsToLinear[3] + lumaB * lmsToLinear[6];
const lumaM = lumaR * lmsToLinear[1] + lumaG * lmsToLinear[4] + lumaB * lmsToLinear[7];
const lumaS = lumaR * lmsToLinear[2] + lumaG * lmsToLinear[5] + lumaB * lmsToLinear[8];

// The color with the given OKLab (a, b) - passed as cone offsets, see
// oklabConeOffsets - whose luminance is `lum`, as linear sRGB.
//
// Unlike CIE L*, OKLab's L is not a function of luminance alone, so L has to be
// solved for. With l' = L + kl etc. the equation is a cubic in L:
//     lumaL (L + kl)^3 + lumaM (L + km)^3 + lumaS (L + ks)^3 = lum
// It is solved with Newton's method, started above any in-gamut solution
// (L = 1.5; white is L = 1). For colors in or near the gamut the cubic is
// increasing and convex from the solution upward, and Newton then walks down
// to it monotonically.
//
// Far outside the gamut that is not guaranteed (two of the weights are
// negative, so luminance can decrease with L). Those cases are detected rather
// than trusted: a non-positive slope or a failure to converge returns
// undefined, and the caller treats that like "out of gamut" and reduces chroma.
function oklabAtLuminance(kl: number, km: number, ks: number, lum: number): Vec3 | undefined {
    let lightness = 1.5;
    let converged = false;
    for (let i = 0; i < 64 && !converged; i++) {
        const lc = lightness + kl;
        const mc = lightness + km;
        const sc = lightness + ks;
        const slope = 3 * (lumaL * lc * lc + lumaM * mc * mc + lumaS * sc * sc);
        if (!(slope > 0)) {
            return undefined;
        }
        const step = (lumaL * lc * lc * lc + lumaM * mc * mc * mc + lumaS * sc * sc * sc - lum) / slope;
        lightness -= step;
        converged = Math.abs(step) < 1e-12;
    }
    if (!converged) {
        return undefined;
    }
    const l3 = Math.pow(lightness + kl, 3);
    const m3 = Math.pow(lightness + km, 3);
    const s3 = Math.pow(lightness + ks, 3);
    return [
        lmsToLinear[0] * l3 + lmsToLinear[1] * m3 + lmsToLinear[2] * s3,
        lmsToLinear[3] * l3 + lmsToLinear[4] * m3 + lmsToLinear[5] * s3,
        lmsToLinear[6] * l3 + lmsToLinear[7] * m3 + lmsToLinear[8] * s3
    ];
}

// Tolerance (in linear light) for calling an RGB triple "inside the gamut".
// The smallest 8-bit step is 1/255/12.92 = 3e-4 in linear light, so 1e-4 is
// at most a third of a step: invisible, and it keeps hair-thin excursions of
// one channel from being treated as a gamut boundary. Whatever sticks out by
// less than this is removed by clipKeepingLuminance afterwards.
const gamutTolerance = 1e-4;

// How finely the chroma range is scanned before bisecting, see projectOklab.
// Some blues only fit in a stretch that is narrower than 1/32 of the range.
const chromaScanSteps = 128;

// Keep OKLab hue; keep OKLab chroma too if the gamut allows it, otherwise use
// the largest chroma that fits. Luminance is `lum` in every case.
//
// Scaling (a, b) by t in [0, 1] scales chroma and leaves hue alone. t = 0 is
// the gray of luminance `lum`, which is always inside the gamut; the task is to
// find the largest t that still is.
//
// A plain bisection on t is not enough: for a few colors (dark blues, in every
// case seen) "fits" is true, then false, then true again as t grows, and
// bisection would settle for the lower stretch (a duller color than
// necessary). So first walk down from full chroma in coarse steps to find the
// highest stretch that fits, then bisect its upper edge.
function projectOklab(r: number, g: number, b: number, lum: number): Vec3 {
    const lab = linearToOklab(r, g, b);
    const [kl, km, ks] = oklabConeOffsets(lab[1], lab[2]);
    const fit = (t: number): Vec3 | undefined => {
        const p = oklabAtLuminance(kl * t, km * t, ks * t, lum);
        return (p !== undefined && inGamut(p, gamutTolerance)) ? p : undefined;
    };

    const full = fit(1);
    if (full !== undefined) {
        return full;
    }
    // Invariant from here on: t = lo fits (and `best` is that color), t = hi does not.
    let best: Vec3 = [lum, lum, lum];
    let lo = 0;
    let hi = 1;
    for (let i = chromaScanSteps - 1; i > 0; i--) {
        const t = i / chromaScanSteps;
        const p = fit(t);
        if (p !== undefined) {
            lo = t;
            best = p;
            break;
        }
        hi = t;
    }
    for (let i = 0; i < 20; i++) {
        const t = (lo + hi) / 2;
        const p = fit(t);
        if (p !== undefined) {
            lo = t;
            best = p;
        } else {
            hi = t;
        }
    }
    return best;
}

// Step 5a. Linear RGB -> 0xRRGGBB, rounding every channel up when the color is
// being lightened and down when it is being darkened. Luminance is monotonic in
// each channel, so rounding this way can only move further past the threshold.
// Plain Math.round would land just short of the ratio about half of the time.
function quantizeToward(p: Vec3, lighten: boolean): number {
    const q = (v: number) => {
        const scaled = linearToSrgb(clamp(v, 0, 1)) * 255;
        return rgbClamp(lighten ? Math.ceil(scaled) : Math.floor(scaled));
    };
    return q(p[0]) << 16 | q(p[1]) << 8 | q(p[2]);
}

// Step 5b. The guarantee. Check the result with the same formula that defines
// the target and, while it falls short, move every channel one more step away
// from the background. This is what makes "never misses" true by construction
// instead of by floating-point luck; in practice the loop body almost never
// runs (it only catches last-bit float noise).
//
// It stops early only at pure white / pure black, which happens when no sRGB
// color reaches the ratio on this background (possible above 4.58:1).
function ensureContrast(color: number, backgroundLum: number, contrastRatio: number, lighten: boolean): number {
    let result = color;
    while (luminanceContrast(rgbRelativeLuminance(result), backgroundLum) < contrastRatio) {
        const step = lighten ? 1 : -1;
        const next = rgbClamp(((result >> 16) & 255) + step) << 16 |
            rgbClamp(((result >> 8) & 255) + step) << 8 |
            rgbClamp((result & 255) + step);
        if (next === result) {
            break;
        }
        result = next;
    }
    return result;
}

/**
 * Returns a function that lightens or darkens a 0xRRGGBB color until its WCAG
 * contrast against `background` is at least `contrastRatio`. It goes in the
 * direction that needs the smaller change in CIE lightness, and keeps the OKLab
 * hue and as much of the chroma as sRGB allows.
 * Colors that already have enough contrast are returned unchanged.
 *
 * The result ALWAYS reaches the ratio when some sRGB color can. Ratios up to
 * 4.58 are reachable on every background; above that, mid-tone backgrounds exist
 * where even black and white fall short, and then the better of black and white
 * is returned.
 */
export function adjustContrast(background: number, contrastRatio: number = 4.5): (color: number) => number {
    const backgroundLum = rgbRelativeLuminance(background);

    // Step 1. Solve (Y + 0.05) / (bg + 0.05) = ratio and its mirror image for Y.
    const lumLight = (backgroundLum + 0.05) * contrastRatio - 0.05;
    const lumDark = (backgroundLum + 0.05) / contrastRatio - 0.05;
    // A threshold outside [0, 1] cannot be reached by any color.
    const lightReachable = lumLight <= 1;
    const darkReachable = lumDark >= 0;
    const targetLight = Math.min(lumLight, 1);
    const targetDark = Math.max(lumDark, 0);
    const fLight = labF(targetLight);
    const fDark = labF(targetDark);
    // Only used when neither threshold is reachable: which extreme is better?
    const whiteBeatsBlack = luminanceContrast(1, backgroundLum) >= luminanceContrast(0, backgroundLum);

    return (color: number) => {
        const lum = rgbRelativeLuminance(color);
        if (luminanceContrast(lum, backgroundLum) >= contrastRatio) {
            return color;
        }

        // Step 2. Direction.
        let lighten: boolean;
        if (lightReachable && darkReachable) {
            // Both work: take the smaller change in CIE lightness. (Not OKLab's,
            // because CIE L* is a function of luminance only, which is all that
            // is known about the targets.)
            const fLum = labF(lum);
            lighten = fLight - fLum <= fLum - fDark;
        } else if (lightReachable || darkReachable) {
            lighten = lightReachable;
        } else {
            lighten = whiteBeatsBlack;
        }
        const target = lighten ? targetLight : targetDark;
        // Luminance 0 is only black and luminance 1 is only white, so there is
        // nothing to search for. This is the unreachable-ratio case (or a ratio
        // that exactly the extreme meets).
        if (target <= 0) {
            return 0x000000;
        } else if (target >= 1) {
            return 0xffffff;
        }

        // Steps 3 and 4.
        const [r, g, b] = rgbToLinear(color);
        const mapped = clipKeepingLuminance(projectOklab(r, g, b, target), target);

        // Step 5.
        return ensureContrast(quantizeToward(mapped, lighten), backgroundLum, contrastRatio, lighten);
    };
}
