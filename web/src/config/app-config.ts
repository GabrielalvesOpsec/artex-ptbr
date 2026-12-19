import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "ARTEX",
  version: packageJson.version,
  copyright: `© ${currentYear}, ARTEX.`,
  meta: {
    title: "ARTEX — Console de Teste de Intrusão Autônomo",
    description: "Console de teste de intrusão autônomo baseado em LLM",
  },
};
