import {
    adjustContrast, hslToRGB, linearToLMS, lmsToLinear, lmsToOklab, oklabToLMS, rgbContrast, rgbToHSL, rgbToOklab
} from "../src/colors";

const pageBackground = 0x242526;    // body background in src/style.css
const pageRatio = 2.25;             // XonTextComponent.contrastRatio

const hex = (color: number) => "#" + color.toString(16).padStart(6, "0");

// Every color that a ^xRGB code can name
const xonColors = Array.from({length: 4096}, (_, code) =>
    ((code >> 8) * 17) << 16 | (((code >> 4) & 15) * 17) << 8 | (code & 15) * 17);

function chromaAndHue(color: number): [number, number] {
    const {a, b} = rgbToOklab(color);
    return [Math.hypot(a, b), Math.atan2(b, a) * 180 / Math.PI];
}

describe("OKLab matrices", () => {
    it.each([
        ["lmsToLinear", linearToLMS, lmsToLinear],
        ["oklabToLMS", lmsToOklab, oklabToLMS]
    ])("%s is the inverse of its counterpart", (_name, matrix, inverse) => {
        for (let row = 0; row < 3; row++) {
            for (let col = 0; col < 3; col++) {
                const sum = [0, 1, 2].reduce((acc, i) => acc + matrix[row * 3 + i] * inverse[i * 3 + col], 0);
                expect(sum).to.be.closeTo(row === col ? 1 : 0, 1e-6);
            }
        }
    });
});

describe("rgbToOklab", () => {
    it.each([
        ["white", 0xffffff, 1, 0, 0],
        ["red", 0xff0000, 0.62796, 0.22486, 0.12585],
        ["green", 0x00ff00, 0.86644, -0.23389, 0.17950],
        ["blue", 0x0000ff, 0.45201, -0.03246, -0.31153]
    ])("matches the reference value for %s", (_name, color, l, a, b) => {
        const lab = rgbToOklab(color);
        expect(lab.l).to.be.closeTo(l, 1e-4);
        expect(lab.a).to.be.closeTo(a, 1e-4);
        expect(lab.b).to.be.closeTo(b, 1e-4);
    });
});

describe("rgbContrast", () => {
    it("matches known WCAG ratios in both directions", () => {
        expect(rgbContrast(0x000000, 0xffffff)).to.be.closeTo(21, 1e-9);
        expect(rgbContrast(0xffffff, 0x777777)).to.be.closeTo(4.478, 1e-3);
        expect(rgbContrast(0x777777, 0xffffff)).to.be.closeTo(4.478, 1e-3);
        expect(rgbContrast(0x123456, 0x123456)).to.equal(1);
    });
});

describe("adjustContrast", () => {
    const onPage = adjustContrast(pageBackground, pageRatio);
    const failingOnPage = xonColors.filter((color) => rgbContrast(color, pageBackground) < pageRatio);

    // 4.5 is reachable on every background
    for (const background of [pageBackground, 0x3a3b3c, 0x000000, 0x375a7f, 0x777777, 0x808080, 0xffffff]) {
        for (const ratio of [pageRatio, 4.5]) {
            it(`reaches ${ratio} on ${hex(background)} and keeps colors that already do`, () => {
                const adjust = adjustContrast(background, ratio);
                const wrong = xonColors.filter((color) => {
                    const result = adjust(color);
                    return rgbContrast(color, background) >= ratio
                        ? result !== color
                        : rgbContrast(result, background) < ratio;
                });
                expect(wrong.map(hex)).to.deep.equal([]);
            });
        }
    }

    it("doesn't change colors more than the ratio needs", () => {
        const wrong = failingOnPage.filter((color) => rgbContrast(onPage(color), pageBackground) > pageRatio + 0.05);
        expect(wrong.map(hex)).to.deep.equal([]);
    });

    it("keeps the hue, so blue doesn't turn violet", () => {
        const wrong = failingOnPage.filter((color) => {
            const [chroma, hue] = chromaAndHue(color);
            const drift = Math.abs(chromaAndHue(onPage(color))[1] - hue);
            // the hue of a color that is almost gray means nothing
            return chroma > 0.04 && Math.min(drift, 360 - drift) > 3;
        });
        expect(failingOnPage.length).to.be.greaterThan(0);
        expect(wrong.map(hex)).to.deep.equal([]);
    });

    it("keeps grays gray", () => {
        const grays = Array.from({length: 256}, (_, value) => value * 0x010101);
        const wrong = grays.filter((gray) => onPage(gray) % 0x010101 !== 0);
        expect(wrong.map(hex)).to.deep.equal([]);
    });

    it.each([
        ["#0000ff", "#023cff"],
        ["#000077", "#2753c0"],
        ["#330000", "#864b42"],
        ["#003300", "#366633"],
        ["#000000", "#5b5b5b"]
    ])("turns %s into %s on the page background", (color, expected) => {
        expect(hex(onPage(parseInt(color.slice(1), 16)))).to.equal(expected);
    });

    it("keeps the chroma of blues that only just fit in sRGB", () => {
        // #0000f8 has enough contrast here, so the result must be as saturated
        const result = adjustContrast(0x808080, 2.25)(0x0000ff);
        expect(rgbContrast(0x0000f8, 0x808080)).to.be.at.least(2.25);
        expect(chromaAndHue(result)[0]).to.be.at.least(chromaAndHue(0x0000f8)[0] - 0.001);
    });

    it("crosses to the other side of the background when only that side can reach the ratio", () => {
        expect(hex(adjustContrast(0x808080, 4.5)(0x999999))).to.equal("#171717");
        expect(hex(adjustContrast(0x444444, 2.25)(0x222222))).to.equal("#7a7a7a");
    });

    it("returns the better of black and white when no color reaches the ratio", () => {
        expect(hex(adjustContrast(0x777777, 7)(0x3366ff))).to.equal("#000000");
        expect(hex(adjustContrast(0x707070, 7)(0x3366ff))).to.equal("#ffffff");
    });
});

describe("rgbToHSL", () => {
    it("returns a hue in [0, 1) that converts back to the same color", () => {
        const wrong = xonColors.filter((color) => {
            const hsl = rgbToHSL(color);
            return hsl.h < 0 || hsl.h >= 1 || hslToRGB(hsl) !== color;
        });
        expect(wrong.map(hex)).to.deep.equal([]);
    });
});
