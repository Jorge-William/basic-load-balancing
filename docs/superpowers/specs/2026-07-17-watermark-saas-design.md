# Watermark SaaS — Design aprovado

**Data:** 2026-07-17  
**Status:** Aprovado para planejamento  
**Público inicial:** criadores de conteúdo no Brasil

## Objetivo

Oferecer um micro-SaaS que recebe imagens, aplica uma marca d'água em posição manual ou aleatória, e libera downloads dos resultados. O produto deve ter uma experiência de teste gratuita, cobrança recorrente e controle confiável de cotas.

O produto promove atribuição de autoria, mas não promete impedir cópias, remoção por IA ou identificar quem republicou uma imagem.

## Escopo do MVP

- Conta com e-mail verificado.
- Cinco imagens gratuitas por conta, sem cartão.
- Upload de JPEG, PNG e WebP de até 25 MB por arquivo.
- Marca d'água textual com nove posições predefinidas ou posição aleatória por imagem.
- Processamento assíncrono, estado de cada arquivo e download temporário.
- Plano Criador: R$ 29,90 por mês, com 50 imagens por ciclo.
- Pagamento por Pix ou cartão de crédito.
- Retenção: original por até 24 horas e resultado por 30 dias.

Fora do MVP: página pública do criador, identificação de repostagens, detecção facial, app móvel, processamento de RAW/vídeo e créditos acumulados entre ciclos.

## Arquitetura

```mermaid
flowchart LR
    user[Usuário] --> web[React com Vite\nCloudFront + S3]
    web --> api[API Go\nAPI Gateway HTTP + Lambda]
    api --> auth[Amazon Cognito]
    api --> db[DynamoDB\nusuários, cotas, jobs e pagamentos]
    api -->|valida e reserva crédito| upload[URL pré-assinada]
    upload --> source[S3 privado\nuploads]
    source --> queue[SQS + DLQ]
    queue --> worker[Worker Go em Lambda\nlibvips]
    worker --> output[S3 privado\noutputs]
    worker --> db
    web -->|status| api
    api -->|link temporário| output
    user --> gateway[Checkout Asaas\nPix e cartão]
    gateway -->|webhook assinado| api
```

### Componentes e decisões

| Componente | Decisão | Motivo |
|---|---|---|
| Interface | React + Vite | SPA estática e econômica para painel autenticado. |
| API | Go, API Gateway HTTP e Lambda | Sem servidores ociosos; Go atende bem API, validação e webhook. |
| Autenticação | Amazon Cognito | Reduz implementação própria e ajuda a limitar abuso do teste gratuito. |
| Dados operacionais | DynamoDB | Jobs, cotas e permissões precisam de acesso previsível e incremento condicional. Evita manter banco relacional no MVP. |
| Arquivos | S3 privado | Upload direto com URL pré-assinada e entrega controlada por URLs temporárias. |
| Orquestração | SQS + DLQ | Desacopla upload e processamento, absorve picos e permite retentativas. |
| Processador | Lambda containerizada em Go com libvips/bimg | Execução sob demanda; libvips é eficiente em CPU e memória. |
| Pagamento | Asaas | Cobertura local de Pix, cartão, checkout e webhooks com uma única integração. |

O processamento é uma Lambda por imagem. Se os arquivos crescerem muito, houver formatos RAW ou execução acima de limites da Lambda, somente o consumidor da SQS migra para ECS Fargate; a API e o fluxo do produto permanecem inalterados.

## Fluxos essenciais

### Upload e processamento

1. A API autentica o usuário e verifica a cota disponível.
2. A API cria o job, cria um `asset` pendente para cada URL e reserva N créditos de forma condicional.
3. O navegador recebe URLs pré-assinadas e envia arquivos diretamente ao S3.
4. Cada objeto gera uma mensagem na SQS.
5. O worker aceita somente objeto cuja chave, proprietário, tamanho e checksum correspondam a um `asset` pendente criado pela API. Ele valida magic bytes, dimensões, pixels, frames e limites de memória/tempo antes da decodificação; aplica a marca sem recompressão adicional com perdas quando o formato permitir.
6. A transição de cada asset é condicional (`pending → processing → completed`), tornando eventos duplicados de S3/SQS inofensivos. O resultado vai para prefixo de saída e os créditos reservados são consumidos uma única vez.
7. Em falha definitiva, o crédito é devolvido e a mensagem segue para a DLQ após retentativas.
8. Cada reserva possui TTL. Um reconciliador encerra jobs abandonados, uploads parciais e assets sem evento dentro do prazo, devolvendo apenas os créditos ainda reservados.

### Cobrança e permissão

1. O usuário inicia checkout criado pela API.
2. O gateway hospeda a coleta do cartão ou exibe o QR Pix; o aplicativo não manipula dados de cartão.
3. O webhook é autenticado conforme o mecanismo oficial documentado pelo gateway e tratado com chave de idempotência; a integração deve tolerar duplicação e eventos fora de ordem.
4. A API grava o evento financeiro imutável e concede ou renova a permissão.
5. O retorno do navegador após pagamento é apenas informativo; nunca libera créditos.

Cartão permite renovação automática. Para Pix, o padrão do MVP é uma nova cobrança a cada ciclo e liberação após pagamento confirmado; a adoção de Pix Automático depende de disponibilidade contratual e validação posterior do gateway. O ciclo deve definir estados explícitos para cancelamento, cobrança vencida, falha de cartão, reembolso, chargeback e período de tolerância. Créditos não usados expiram no fim do ciclo e uma renovação não duplica a permissão em eventos repetidos.

## Modelo de dados mínimo

- `users`: identidade, perfil, status e data de criação.
- `entitlements`: tipo de plano, créditos disponíveis, início e fim do ciclo.
- `jobs`: proprietário, posição/valor da marca, quantidade reservada, estado e expiração.
- `assets`: job, chaves S3, tipo, tamanho, checksum, resultado e expiração.
- `payment_events`: identificador do gateway, tipo, estado, valor, usuário e payload mínimo auditável.

`payment_events` e a atualização de `entitlements` devem ser idempotentes. A reserva e o consumo de créditos devem ocorrer por escrita condicional/transacional.

## Segurança, privacidade e operação

- Buckets privados, bloqueio de acesso público, criptografia e URLs de curta duração.
- Separar `uploads/` de `outputs/` para evitar loop de eventos.
- Validar conteúdo por assinatura binária, não apenas extensão/MIME informado pelo navegador.
- Limitar tamanho, tipo, quantidade por job, concorrência por conta e taxa de requisições.
- Adotar CAPTCHA/anti-bot no cadastro e regras de rate limit/revisão para reduzir criação abusiva de contas gratuitas.
- Executar o worker com IAM mínimo, limite de concorrência, memória/timeout definidos e atualizações regulares de `libvips`. Rejeitar imagens com número excessivo de pixels ou frames para mitigar decompression bombs.
- SQS DLQ, alarmes para erros, fila crescente e falha de webhook.
- Lifecycle do S3 para apagar originais em até 24h e resultados em 30 dias.
- Política de privacidade e termos LGPD: finalidade, prazo de retenção, eliminação e canal de solicitação do titular.
- Logs devem evitar URLs assinadas, conteúdo de imagens e dados de pagamento.
- Medir downloads por asset, limitar regeneração de links e criar orçamento/alertas de transferência; a projeção financeira considera apenas um download completo.

## Economia do plano

Premissas de referência: 50 imagens de 5 MB, 250 MB de resultado, um download completo e retenção de 30 dias.

| Item | Estimativa por assinante |
|---|---:|
| Processamento, fila, requests e armazenamento | R$ 0,10–0,35 |
| Download | R$ 0,00–0,60 |
| Parcela de API, autenticação, banco e logs com 100 assinantes | R$ 0,50–1,10 |
| Total de infraestrutura | R$ 0,60–2,05 |

As taxas públicas de referência do Asaas para o ticket de R$ 29,90 são R$ 1,99 no Pix e aproximadamente R$ 1,38 no cartão à vista (R$ 0,49 + 2,99%). O preço de R$ 29,90 é sustentável nessa premissa, mas deve ser reavaliado com telemetria real de tamanho de arquivo e volume de download. Impostos, marketing, suporte e chargebacks não estão incluídos nessa margem.

## Evolução planejada

### V2: perfil público do criador

Adicionar uma página no formato Linktree, como `app.com/@criador`, com foto, bio e links sociais. A marca pode carregar `@criador` ou URL curta para esse perfil, permitindo medir cliques e recuperar tráfego de atribuição. Métricas devem ser agregadas e compatíveis com a LGPD.

### Melhorias a monitorar

- Arquivo ZIP sob demanda para lotes, sem duplicar armazenamento permanentemente.
- Suporte a logo transparente, QR code opcional e presets de marca.
- Planos maiores, cobrança anual e limites de download quando houver dados reais de uso.
- Canal de e-mail para lembrar renovação por Pix e avisar vencimento de arquivos.
- Migração do worker para Fargate caso métricas demonstrem necessidade.

## Critérios de sucesso

- Um novo usuário consegue concluir o teste de cinco imagens sem suporte humano.
- Nenhuma imagem é processada acima da cota autorizada.
- Pagamento confirmado por webhook concede a cota uma única vez.
- Falhas de processamento não consomem crédito.
- Originais e resultados expiram conforme a política configurada.