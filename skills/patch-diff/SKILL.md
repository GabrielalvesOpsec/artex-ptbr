---
name: patch-diff
description: Análise comparativa de patches, commits de segurança e diffs de fornecedor para identificar causa raiz, alcançabilidade, correções incompletas e variantes.
---

# patch-diff — Análise de Patches e Engenharia Reversa de Correções

## Objetivo

Analisar diffs de correção de segurança publicados por fornecedores ou projetos open-source para identificar a causa raiz da vulnerabilidade corrigida, avaliar se o patch é completo, verificar se a mesma falha existe em outras partes do código (*variant analysis*) e, quando autorizado, construir testes de regressão ou verificação controlada em ambiente isolado.

## Quando Usar

- Quando um fornecedor ou mantenedor publica um commit de correção, *security advisory* ou nova versão e é necessário compreender o bug subjacente.
- Para verificar se uma instância autorizada (ou biblioteca interna) está vulnerável ou se o patch aplicado pode ser contornado (correção incompleta).
- Para procurar variantes do mesmo padrão vulnerável em outros endpoints, parsers ou módulos do mesmo projeto.

## Procedimento

### 1. Obter e isolar o diff oficial

Colete exclusivamente os arquivos ou commits oficiais fornecidos pelo operador ou publicados em fonte confiável:

```bash
# Comparar duas tags/versões ou inspecionar um commit específico em repositório local
git show --stat <COMMIT_PATCH>
git diff <TAG_VULNERAVEL>..<TAG_CORRIGIDA> --stat

# Filtrar apenas arquivos de código (ignorando testes, docs e lockfiles num primeiro momento)
git diff <TAG_VULNERAVEL>..<TAG_CORRIGIDA> -- ':(exclude)*_test.*' ':(exclude)*.md' ':(exclude)go.sum' ':(exclude)package-lock.json'
```

Quando houver apenas dois pacotes/tarballs extraídos:

```bash
diff -ruN /workspace/versao_antiga /workspace/versao_corrigida > /workspace/patch.diff
diffstat /workspace/patch.diff
```

### 2. Separar hunks de segurança de ruído de refatoração

Foque em alterações com sinais típicos de correção de segurança:
- Novas checagens de autenticação, permissão, ownership ou CSRF.
- Inclusão de validação de entrada, normalização de caminho (`filepath.Clean`, `realpath`, checagem de prefixo), limites de tamanho/índice ou escape de saída.
- Troca de concatenação por consultas parametrizadas, substituição de parser inseguro ou bloqueio de redirecionamentos/IPs privados (SSRF).
- Novos testes unitários de regressão adicionados no mesmo commit — eles frequentemente revelam exatamente a entrada de gatilho esperada.

### 3. Análise de causa raiz e alcançabilidade

Para cada hunk relevante:
1. Leia o contexto completo da função **antes** e **depois** do patch (não apenas as 3 linhas do diff).
2. Mapeie a cadeia de chamadas (*call graph*) a partir dos pontos de entrada externos (rotas HTTP, parsers de arquivo, RPC, mensageria) até a função alterada:
   ```bash
   rg -n "<nome_da_funcao_alterada>" /workspace/repo
   ```
3. Identifique as pré-condições exatas para atingir o trecho vulnerável (autenticação exigida, flags de configuração, versão de dependência, sistema operacional).

### 4. Verificação de completude do patch e caça a variantes

Avalie criticamente:
- **Contorno de validação**: o patch usa *denylist* frágil (regex parcial, verificação antes de decodificação URL/Unicode, falha com separadores `/` vs `\`, *case sensitivity* ou TOCTOU)?
- **Variantes irmãs**: procure em todo o repositório outras ocorrências do mesmo padrão inseguro que ficaram sem correção:
  ```bash
  rg -n "<padrao_pre_patch>" /workspace/repo
  ```

### 5. Validação controlada em laboratório (somente ambiente isolado)

Quando a tarefa incluir reprodução em laboratório próprio ou validação de teste de regressão:
1. Reproduza o comportamento em ambiente isolado (container descartável ou teste unitário local) comparando o estado pré-patch vs. pós-patch.
2. Documente o caso de teste mínimo que comprova a existência do bug na versão antiga e a efetividade da correção na versão nova.

## Formato de Saída Estruturado

- **Referência**: projeto, versões/commits comparados e CVE/advisory (se existir).
- **Resumo da causa raiz**: o que falhava no código pré-patch (`arquivo:linha`).
- **O que o patch alterou**: explicação objetiva da mitigação aplicada.
- **Alcançabilidade e pré-condições**: quem consegue atingir a função e sob quais condições.
- **Avaliação do patch e variantes**: se a correção é completa, eventuais lacunas de bypass e outros pontos similares encontrados.
- **Verificação recomendada**: teste de regressão ou verificação defensiva de versão/configuração.

## Limites e Regras de Segurança

- Utilize reprodução prática **exclusivamente em ambiente de laboratório isolado** ou sistemas com autorização explícita por escrito.
- **Nunca** execute validação ativa contra sistemas de terceiros fora do escopo autorizado.
- **Não** produza nem distribua exploits weaponizados ou payloads destrutivos; limite-se à prova de conceito mínima/teste de regressão para fins defensivos e de validação.

## Referências

- Advisories oficiais de segurança (GHSA, CVE/NVD, boletins de fornecedores)
- Histórico de commits e notas de versão do projeto afetado
- OWASP Testing Guide e guia de análise de variantes (CWE)
