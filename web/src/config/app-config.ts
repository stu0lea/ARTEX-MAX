import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "ARTEX MAX",
  version: packageJson.version,
  copyright: `© ${currentYear}, ARTEX MAX.`,
  meta: {
    title: "ARTEX MAX — 自主渗透测试控制台",
    description: "LLM 驱动的自主渗透测试系统控制台",
  },
};
