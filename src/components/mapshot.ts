import { css, html, LitElement } from "lit";
import { customElement, property } from "lit/decorators.js";
import { CheckWebPFeature } from "../webp_detection";

type MapshotExt = "webp" | "jpg" | "png";

@customElement("xon-mapshot")
export class MapshotComponent extends LitElement {
    public static mapshotApi: string = MAPSHOT_BASE_URL || "";
    public static missingMapshot: string = "/images/nopreview_map.png";
    private static webpDetected: boolean | undefined = undefined;
    @property ({type: Boolean}) public loaded = false;
    private imgDOM: HTMLImageElement | undefined = undefined;

    private _map: string = "";

    public static get styles() {
        return css`
        :host {
            display: block;
        }
        img {
            width: 100%;
            height: auto;
            object-fit: contain;
        }
        `;
    }

    @property({type: String, hasChanged: (newVal: string, oldVal: string) => {
        return newVal.toLowerCase() !== oldVal.toLowerCase();
    }})
    public get map(): string {
        return (!this._map) ? "" : this._map;
    }

    public set map(value: string) {
        const oldValue = this.map;
        this._map = value.toLowerCase();
        if (oldValue.toLowerCase() !== value.toLowerCase()) {
            this.loaded = false;
            // load image eagerly
            this.loadImage();
        }
        this.requestUpdate("map", oldValue);
    }

    private static detectWebp(callback: (val: boolean) => void) {
        if (MapshotComponent.webpDetected === undefined) {
            CheckWebPFeature("alpha", (_feature: string, val: boolean) => {
                MapshotComponent.webpDetected = val;
                callback(val);
            });
        } else {
            callback(MapshotComponent.webpDetected);
        }
    }

    public render() {
        if (!this.loaded) {
            return html`<div>loading...</div>`;
        } else {
            return html`${this.imgDOM}`;
        }
    }

    private mapshotURL(ext: MapshotExt = "png"): string {
        return `${MapshotComponent.mapshotApi}${this.map}.${ext}`;
    }

    private imageLoaded(map: string, img: HTMLImageElement, missing: boolean) {
        if (map !== this.map) {
            // the map was changed while this image was loading
            return;
        }
        img.alt = map;
        this.imgDOM = img;
        this.loaded = true;
        const event = new CustomEvent("load", {
            bubbles: false,
            cancelable: false,
            detail: {
                missing: missing
            }
        });
        this.requestUpdate();
        this.dispatchEvent(event);
    }

    private loadImage() {
        const map = this.map;
        MapshotComponent.detectWebp((val) => {
            if (map !== this.map) {
                return;
            }
            if (val) {
                this.loadWebpImage();
            } else {
                this.loadOldImage();
            }
        });
    }

    private loadOldImage() {
        const map = this.map;
        if (!map) {
            return;
        }
        let pngImg = new Image();
        let jpgImg = new Image();
        let missingImg = new Image();
        let pngPromise: Promise<HTMLImageElement> = new Promise((resolve, reject) => {
            pngImg.onload = (() => resolve(pngImg));
            pngImg.onerror = pngImg.onabort = (() => reject(new Error(`Failed to load ${pngImg.src}`)));
        });
        let jpgPromise: Promise<HTMLImageElement> = new Promise((resolve, reject) => {
            jpgImg.onload = (() => resolve(jpgImg));
            jpgImg.onerror = jpgImg.onabort = (() => reject(new Error(`Failed to load ${jpgImg.src}`)));
        });
        pngImg.src = this.mapshotURL("png");
        jpgImg.src = this.mapshotURL("jpg");
        missingImg.src = MapshotComponent.missingMapshot;
        pngPromise.then((img) => {
            // cancel jpg loading
            jpgImg.src = "";
            this.imageLoaded(map, img, false);
            jpgPromise.catch(() => void 0); // ignore jpg
        }).catch(() => {
            jpgPromise.then((img) => {
                this.imageLoaded(map, img, false);
            }).catch(() => {
                this.imageLoaded(map, missingImg, true);
            });
        });
    }

    private loadWebpImage() {
        const map = this.map;
        if (!map) {
            return;
        }
        let webpImg = new Image();
        let missingImg = new Image();
        webpImg.onload = () => {
            this.imageLoaded(map, webpImg, false);
        };
        webpImg.onerror = () => {
            this.imageLoaded(map, missingImg, true);
        };
        webpImg.src = this.mapshotURL("webp");
        missingImg.src = MapshotComponent.missingMapshot;
    }
}
