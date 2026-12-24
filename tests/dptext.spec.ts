import { dpcolorStyle, dptextDOM } from "../src/dptext";

describe("dptext", () => {
    it("dpcolorStyle 012 to be #001122", () => {
        expect(dpcolorStyle(0x012)).to.be.equal('#001122');
    });
    it("dptextDOM", () => {
        expect(dptextDOM("test").outerHTML.toString()).to.be.equal("<span>test</span>");
    });
});

