import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import mermaid from "astro-mermaid";
import starlightOpenAPI, { openAPISidebarGroups } from "starlight-openapi";
import site from "./src/data/site-meta.json" with { type: "json" };

const [overview, ...groups] = site.sidebar;
const product = groups.filter(group => group.label === "产品规格");
const reference = groups.filter(group => group.label !== "产品规格");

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
