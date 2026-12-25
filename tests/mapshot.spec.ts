import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MapshotComponent } from "../src/components/mapshot";

const webp = vi.hoisted(() => ({supported: true}));

vi.mock("../src/webp_detection", () => ({
    CheckWebPFeature: (feature: string, callback: (feature: string, val: boolean) => void) => {
        callback(feature, webp.supported);
    }
}));

describe.each([
    {supported: true, ext: "webp"},
    {supported: false, ext: "png"},
    {supported: false, ext: "jpg"}
])("MapshotComponent ($ext)", ({supported, ext}) => {
    let images: HTMLImageElement[];
    let elem: MapshotComponent;
    let onLoad: ReturnType<typeof vi.fn>;

    // happy-dom doesn't load images, so tests decide when each one finishes
    const finish = async (map: string, extension: string, event: "load" | "error") => {
        const img = images.find((i) => i.src.endsWith(`/${map}.${extension}`));
        expect(img, `${map}.${extension} was requested`).toBeDefined();
        img!.dispatchEvent(new Event(event));
        // let the promises and Lit updates run
        await new Promise((resolve) => setTimeout(resolve));
        await elem.updateComplete;
    };
    const fail = async (map: string) => {
        for (const extension of supported ? ["webp"] : ["png", "jpg"]) {
            await finish(map, extension, "error");
        }
    };
    const load = async (map: string) => {
        if (ext === "jpg") {
            await finish(map, "png", "error");
        }
        await finish(map, ext, "load");
    };
    const shown = () => {
        const img = elem.shadowRoot!.querySelector("img");
        return img && {src: img.src.replace(/^.*\//, ""), alt: img.alt};
    };

    beforeEach(() => {
        webp.supported = supported;
        (MapshotComponent as any).webpDetected = undefined;
        images = [];
        vi.stubGlobal("Image", function() {
            const img = document.createElement("img");
            images.push(img);
            return img;
        });
        onLoad = vi.fn();
        elem = new MapshotComponent();
        elem.addEventListener("load", onLoad);
        document.body.append(elem);
    });

    afterEach(() => {
        elem.remove();
        vi.unstubAllGlobals();
    });

    it("shows the image of the map", async () => {
        elem.map = "Dissocia";
        expect(elem.loaded).toBe(false);
        await load("dissocia");
        expect(shown()).toEqual({src: `dissocia.${ext}`, alt: "dissocia"});
        expect(onLoad).toHaveBeenCalledTimes(1);
    });

    it("shows a placeholder when the image is missing", async () => {
        elem.map = "dissocia";
        await fail("dissocia");
        expect(shown()).toEqual({src: "nopreview_map.png", alt: "dissocia"});
    });

    it("ignores an older image that loads after the newer one", async () => {
        elem.map = "slow";
        elem.map = "fast";
        await load("fast");
        await load("slow");
        expect(shown()).toEqual({src: `fast.${ext}`, alt: "fast"});
        expect(onLoad).toHaveBeenCalledTimes(1);
    });

    it("ignores an older image that loads before the newer one", async () => {
        elem.map = "old";
        elem.map = "new";
        await load("old");
        expect(elem.loaded).toBe(false);
        expect(shown()).toBeNull();
        await load("new");
        expect(shown()).toEqual({src: `new.${ext}`, alt: "new"});
    });

    it("ignores an older image that fails to load", async () => {
        elem.map = "missing";
        elem.map = "fast";
        await load("fast");
        await fail("missing");
        expect(shown()).toEqual({src: `fast.${ext}`, alt: "fast"});
    });

    it("ignores an image that loads after the map is cleared", async () => {
        elem.map = "slow";
        elem.map = "";
        await load("slow");
        expect(elem.loaded).toBe(false);
        expect(shown()).toBeNull();
    });
});
