import { defineConfig } from "vitest/config";

export default defineConfig({
    define: {
        MAPSHOT_BASE_URL: JSON.stringify("https://dl.regulars.win/mapshots/")
    },
    test: {
        environment: "happy-dom",
        globals: true,
        include: ["tests/**/*.spec.ts"]
    }
});
