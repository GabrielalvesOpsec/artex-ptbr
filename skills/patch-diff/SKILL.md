# patch-diff

## Objetivo
Recuperar uma vulnerabilidade a partir de um patch/correção de fornecedor para reprodução em laboratório.

## Quando usar
- Quando um fornecedor publica uma correção de segurança e você quer entender a vulnerabilidade subjacente.
- Para criar casos de teste de reprodução em ambiente isolado.

## Procedimento
1. Obter o patch (diff) fornecido pelo operador ou baixado de fonte oficial.
2. Identificar as funções alteradas e os parâmetros afetados.
3. Reconstruir o código vulnerável (pré-patch) em ambiente de lab.
4. Criar um caso de teste que gatilhe a vulnerabilidade.
5. Documentar o vetor de ataque e a correção aplicada.

## Limites
- Somente para reprodução em laboratório próprio.
- Não aplicar contra alvos reais sem autorização.
- Não distribuir exploits funcionais.

## Referências
- CVE details do fornecedor
- Repositório oficial do projeto afetado
