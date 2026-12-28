import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import mermaid from "astro-mermaid";
import starlightOpenAPI, { openAPISidebarGroups } from "starlight-openapi";
import site from "./src/data/site-meta.json" with { type: "json" };

const [overview, ...groups] = site.sidebar;
const product = groups.filter(group => group.label === "产品规格");
const reference = groups.filter(group => group.label !== "产品规格");

const sfExpressiveCode = {
  themes: ["github-dark", "github-light"],
  removeUnusedThemes: false,
  styleOverrides: {
    borderRadius: "8px",
    borderColor: "var(--sf-border)",
    codeFontFamily: "var(--sl-font-mono)",
    codeFontSize: "0.8125rem",
    frames: {
      frameBoxShadowCssValue: "none",
      tooltipSuccessBackground: "#0284c7",
    },
  },
};

function sfExpressiveCodePlugin() {
  return {
    name: "sf-expressive-code",
    hooks: {
      "config:setup": ({ updateConfig }) => {
        updateConfig({ expressiveCode: sfExpressiveCode });
      },
    },
  };
}

export default defineConfig({
  integrations: [
    mermaid({ autoTheme: true }),
    starlight({
      title: site.name + (site.isPublic ? " API 文档" : " 开发文档"),
      favicon: "/favicon.svg",
      defaultLocale: "root",
      locales: {
        root: { label: "简体中文", lang: "zh-CN" },
      },
      customCss: ["./src/styles/custom.css"],
      expressiveCode: sfExpressiveCode,
      components: {
        Head: "./src/components/overrides/Head.astro",
        Header: "./src/components/overrides/Header.astro",
        SiteTitle: "./src/components/overrides/SiteTitle.astro",
        ThemeSelect: "./src/components/overrides/ThemeSelect.astro",
        PageTitle: "./src/components/overrides/PageTitle.astro",
        Hero: "./src/components/overrides/Hero.astro",
        Footer: "./src/components/overrides/Footer.astro",
      },
      plugins: [
        ...(site.hasOpenAPI ? [
          starlightOpenAPI([
            {
              base: "api",
              schema: "./public/openapi.yaml",
              sidebar: { label: "API 接口", collapsed: true },
            },
          ]),
        ] : []),
        // Reapply our themes after starlight-openapi replaces expressiveCode.
        sfExpressiveCodePlugin(),
      ],
      sidebar: [
        overview,
        ...product,
        ...(site.hasOpenAPI ? openAPISidebarGroups : []),
        ...reference,
      ],
    }),
  ],
});
