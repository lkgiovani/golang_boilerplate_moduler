# golang-boilerplate-api

> **Boilerplate** de API REST em Go para backends SaaS com autenticacao, planos/assinatura, pagamento e observabilidade completa.

---

## Stack

| Camada | Tecnologia |
|---|---|
| HTTP | [Fiber v2](https://github.com/gofiber/fiber) |
| DI / Lifecycle | [Uber fx](https://github.com/uber-go/fx) |
| ORM | [GORM](https://gorm.io) + PostgreSQL |
| Auth | [golang-jwt/v5](https://github.com/golang-jwt/jwt) + bcrypt |
| Cache | [go-redis/v9](https://github.com/redis/go-redis) |
| Migrations | [Flyway](https://flywaydb.org) |
| Logging | [Uber zap](https://github.com/uber-go/zap) |
| Tracing | OpenTelemetry → Tempo |
| Metricas | OpenTelemetry → Prometheus |
| Logs aggregation | OpenTelemetry → Loki |
| Dashboards | Grafana |
| Testes de integracao | [testcontainers-go](https://testcontainers.com/guides/getting-started-with-testcontainers-for-go/) |
| Git hooks | [Lefthook](https://github.com/evilmartians/lefthook) |

---

## Arquitetura

Monolito modular com **Clean Architecture** dentro de cada modulo. As regras abaixo sao verificadas por teste (`internal/archtest`), entao quebrar uma delas quebra o build.

```
internal/
├── bootstrap/            # Composition root: Fiber + wiring fx
├── config/               # Configuracao via variaveis de ambiente
├── archtest/             # Teste das regras de dependencia
├── shared/
│   ├── application/usecase/   # Porta UseCase[In, Out] (input port de todo caso de uso)
│   ├── domain/
│   │   ├── errs/              # Erro unico com codigo (sem nada de HTTP)
│   │   └── providers/         # Portas tecnicas: Logger, Cache, Email, TxManager
│   └── infra/
│       ├── http/              # httpauth (principal autenticado), httperr (codigo -> status), middleware
│       ├── observability/     # Decorator de use case: span, erro, log
│       ├── persistence/       # GORM, TxManager (transacao no context), Redis
│       ├── providers/         # Zap, Redis, SMTP
│       └── wiring/            # Helper fx que registra um use case ja decorado
├── modules/
│   ├── users/            # Contas: perfil e credenciais
│   ├── auth/             # Sessoes: tokens, refresh com rotacao, verificacao de email
│   ├── security/         # Atividades suspeitas e bloqueio de conta
│   ├── plans/            # Planos, assinaturas, webhooks de pagamento
│   ├── payments/         # Adaptadores de gateway (Stripe, mock) das portas de plans
│   └── health/           # Liveness e readiness (pacote unico, sem camadas)
└── test/integration/     # Testes ponta a ponta com PostgreSQL + Redis (testcontainers)
```

### Dentro de um modulo

```
modules/<m>/
├── <m>contract/               # API publica do modulo para os outros (interfaces + DTOs)
├── <m>domain/                 # Agregados com comportamento, erros, portas
│   ├── <m>repo/               #   interfaces de repositorio
│   └── <m>provider/           #   portas para servicos externos
├── application/<m>usecases/   # Casos de uso: orquestram dominio e portas
├── infra/
│   ├── <m>http/               # Controllers, DTOs de request/response, rotas
│   ├── <m>persistence/        # Modelos GORM, mappers, repositorios
│   └── <m>providers/          # Adaptadores das portas (JWT, bcrypt, ...)
└── module.go                  # Wiring fx do modulo
```

### Regras de dependencia

| Camada | Pode importar |
|---|---|
| `<m>domain` | stdlib, `shared/domain` e o proprio dominio |
| `application` | dominio, portas, contratos de outros modulos. Nunca `infra`, `config`, GORM, Fiber, OTel |
| `infra` | tudo acima + frameworks |
| Entre modulos | somente `<outro>contract` |

Grafo de modulos (sem ciclos): `auth → users, security` · `plans → users` · `payments → plans`.
`payments` e a unica excecao a regra do contrato: ele implementa as portas declaradas em `plans/plansdomain/plansprovider`.

### Padroes usados

- **Agregado encapsulado**: campos privados, construtor que valida, metodos de comportamento, `Snapshot()`/`Restore*()` para o repositorio. Entidade de dominio nao tem tag `gorm` nem `json`.
- **Repositorio**: `Add`/`Save` + buscas. "Nao achou" e sempre erro `ENOTFOUND`, nunca `(nil, nil)`.
- **Use case**: implementa `usecase.UseCase[In, Out]` com um tipo de entrada proprio. Span, registro de erro e log vem do decorator (`observability.Instrument`), aplicado em `module.go` por `wiring.UseCase(...)`.
- **Transacao**: `TxManager.WithinTx(ctx, fn)` no use case; os repositorios pegam a transacao do `context`. Chamadas a sistemas externos (gateway, SMTP) ficam fora da transacao.
- **Autenticacao HTTP**: os modulos dependem de `httpauth.Authenticator` e leem `httpauth.PrincipalFrom(c)`; quem implementa e o modulo `auth`.

### Fluxo de uma requisicao

```
HTTP Request
  └── Fiber (CORS → OTel Span → HTTP Metrics → Request ID)
        └── httpauth.Authenticator   (token → use case Authenticate → Principal)
              └── Controller         (DTO de request → input do use case)
                    └── [decorator]  (span + log do use case)
                          └── UseCase      (regras de aplicacao, transacao)
                                └── Dominio / Repository / Portas
```

---

## Modulos implementados

### Auth (`/auth`)

| Metodo | Path | Descricao |
|---|---|---|
| `POST` | `/auth/register` | Registro com bcrypt hash. Com `REQUIRE_EMAIL_VERIFICATION=true` responde 201 sem tokens ate o email ser confirmado |
| `POST` | `/auth/login` | Login retorna JWT access + refresh token |
| `POST` | `/auth/refresh` | Rotacao de refresh token com theft detection (replay revoga todas as sessoes) |
| `POST` | `/auth/logout` | Revoga o token atual, os refresh tokens e os access tokens de todos os dispositivos |
| `GET` | `/auth/confirm-email?token=` | Pagina com um botao de confirmacao; nao altera nada |
| `POST` | `/auth/confirm-email` | Confirma o email (`token` em JSON ou form) |
| `POST` | `/auth/resend-verification` | Reenvia o link; sempre 202 |
| `POST` | `/auth/forgot-password` | Sempre a mesma resposta, exista a conta ou nao |
| `POST` | `/auth/change-password` | Troca a senha e encerra todas as sessoes |

**Rate limit**: rotas de auth limitadas por IP e por conta (Redis). Respostas 429 trazem `Retry-After`.

**Tokens de uso unico** (confirmacao de email, reset de senha) sao gravados como SHA-256; o valor bruto so existe no email.

**Direitos** (admin, ativo, email verificado) sao lidos do banco a cada requisicao, nao do JWT.

**Refresh tokens** armazenados no PostgreSQL com:
- `family_id` para deteccao de roubo (family-based rotation)
- `device_id`, `user_agent`, `ip_address` para rastreamento
- `token_hash` (SHA-256) — JWT raw nunca e armazenado

**Auth middleware** dual-mode:
- `Authorization: Bearer <token>` (mobile/API)
- Cookie `access_token` httpOnly (web). Requisicoes que alteram estado via cookie precisam de `Origin`/`Referer` em `CORS_ALLOWED_ORIGINS`, `APP_BASE_URL` ou `FRONTEND_URL` (protecao CSRF).

### Health (`/healthz`, `/readyz`)

| Metodo | Path | Descricao |
|---|---|---|
| `GET` | `/healthz` | Liveness — sempre 200 |
| `GET` | `/readyz` | Readiness — verifica PostgreSQL + Redis |

### Users (`/api/users`)

| Metodo | Path | Descricao |
|---|---|---|
| `GET` | `/api/users/me` | Perfil do usuario autenticado |
| `PUT` | `/api/users/me` | Atualiza o proprio perfil |
| `POST` | `/api/users` | Cria usuario (admin) |
| `GET` | `/api/users/:id` | Busca usuario por ID (admin) |

---

## Database Schema

10 migrations Flyway:

| Migration | Tabela | Descricao |
|---|---|---|
| V1 | `users` | Usuarios (bigserial, password, img_url, admin, active, source, metadata) |
| V2 | `refresh_tokens` | Refresh tokens com family rotation e device tracking |
| V3 | `suspicious_activities`, `user_security_blocks` | Monitoramento de seguranca |
| V4 | `email_verification_tokens` | Tokens de confirmacao de email |
| V5 | `password_reset_tokens` | Tokens de recuperacao de senha |
| V6 | `plans`, `subscriptions`, `payment_events` | Planos, assinaturas e eventos de pagamento |
| V7 | — | Colunas de data de `security` passam a `TIMESTAMPTZ` |
| V8 | — | Colunas `stripe_*` renomeadas para `gateway_*` + `gateway_name` |
| V9 | `billing_customers` | Customer de cada usuario em cada gateway (sai de `users`) |
| V10 | — | `subscriptions.gateway_checkout_session_id`: liga a assinatura a sessao de checkout |

---

## Pre-requisitos

- **Go 1.21+**
- **Docker** e **Docker Compose**
- _(opcional)_ [Lefthook](https://github.com/evilmartians/lefthook) para git hooks

---

## Configuracao

```bash
cp .env.example .env
```

| Variavel | Padrao | Descricao |
|---|---|---|
| `SERVICE_NAME` | `boilerplate-api` | Nome do servico nos traces/logs |
| `PORT` | `3000` | Porta HTTP |
| `APP_ENV` | `production` | `development` ou `production`. Em producao TLS e obrigatorio para banco, Redis e SMTP |
| `APP_BASE_URL` | `http://localhost:3000` | URL publica da API |
| `FRONTEND_URL` | `APP_BASE_URL` | Destino dos links enviados por email |
| `DATABASE_URL` | — | Connection string PostgreSQL (obrigatoria) |
| `DATABASE_SSLMODE` | — | Sobrescreve o `sslmode`; vazio em producao = `require` |
| `REDIS_URL` | `redis://localhost:6379/0` | Connection string Redis |
| `REDIS_REQUIRE_TLS` | `true` em producao | Exige `rediss://` |
| `JWT_ACCESS_SECRET` | — | Obrigatoria. >= 32 bytes, aleatoria, diferente da refresh |
| `JWT_REFRESH_SECRET` | — | Obrigatoria. Mesmas regras |
| `REQUIRE_EMAIL_VERIFICATION` | `true` | Sem sessao ate confirmar o email |
| `SMTP_HOST` | `localhost` | Host SMTP para emails |
| `SMTP_PORT` | `1025` | Porta SMTP (465 = TLS implicito) |
| `SMTP_REQUIRE_TLS` | `true` em producao | Recusa enviar sem TLS |
| `SMTP_TIMEOUT_SEC` | `10` | Tempo maximo de um envio |
| `EMAIL_FROM` | `noreply@example.com` | Remetente padrao |
| `CORS_ALLOWED_ORIGINS` | vazio (CORS desligado) | Origens exatas, separadas por virgula. `*` e recusado |
| `TRUSTED_PROXIES` | vazio | IPs/CIDRs dos proxies cujo `X-Forwarded-For` e aceito |
| `HTTP_BODY_LIMIT_BYTES` | `1048576` | Tamanho maximo do corpo (tambem apos gzip) |
| `HTTP_READ_TIMEOUT_SEC` / `HTTP_WRITE_TIMEOUT_SEC` / `HTTP_IDLE_TIMEOUT_SEC` | `15` / `30` / `60` | Timeouts do servidor |
| `RATE_LIMIT_ENABLED` | `true` | Liga os limites |
| `RATE_LIMIT_GLOBAL_MAX` | `300` | Requisicoes por minuto por IP |
| `RATE_LIMIT_AUTH_MAX` | `10` | Requisicoes por minuto por IP nas rotas de auth |
| `RATE_LIMIT_ACCOUNT_MAX` | `10` | Tentativas por conta a cada 15 min |
| `PAYMENT_GATEWAY` | `stripe` | Gateway de pagamento |
| `STRIPE_SECRET_KEY` / `STRIPE_WEBHOOK_SECRET` | — | Obrigatorias com `PAYMENT_GATEWAY=stripe` |
| `ALLOWED_RETURN_ORIGINS` | origens de `APP_BASE_URL` e `FRONTEND_URL` | Destinos permitidos para `success_url`, `cancel_url` e `return_url` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | vazio (desligado) | Coletor OTLP |
| `OTEL_EXPORTER_OTLP_INSECURE` | `false` | Permite endpoint `http://` |
| `OTEL_TRACES_SAMPLER_ARG` | `1` | Fracao de traces amostrados (0..1) |

O `docker-compose.yaml` tambem le `POSTGRES_PASSWORD`, `APP_DB_USER`, `APP_DB_PASSWORD`, `REDIS_PASSWORD` e `GRAFANA_ADMIN_PASSWORD` do ambiente ou do `.env`; sem elas o compose nao sobe.

---

## Rodando localmente

### Stack completa (recomendado)

```bash
cp .env.example .env   # preencha os segredos (openssl rand -hex 32)
docker compose up
```

As portas escutam apenas em `127.0.0.1`. A API conecta com o role `APP_DB_USER` (sem permissao de DDL); o Flyway usa o dono do banco. O Grafana pede login (`admin` / `GRAFANA_ADMIN_PASSWORD`).

| Servico | URL |
|---|---|
| API | http://localhost:3000 |
| Grafana | http://localhost:3001 |
| MailHog | http://localhost:8025 |
| PostgreSQL | localhost:5432 |
| Redis | localhost:6379 |

### Apenas a aplicacao

```bash
cp .env.example .env
DB_PASSWORD=<senha do dono do banco> make migrate
make run
```

---

## Comandos Make

```bash
make run              # Inicia a API
make build            # Compila para bin/api
make tidy             # go mod tidy

make test/unit        # Testes unitarios + regras de arquitetura (sem Docker)
make test/integration # Testes de integracao (testcontainers)
make test             # Ambos

make migrate          # Aplica migrations via Flyway
make migrate-info     # Status das migrations
```

---

## Testes

### Unitarios

```bash
make test/unit
```

Testam logica de negocio isolada com mocks manuais. Sem Docker.

### Integracao

```bash
make test/integration
```

Sobem containers reais (PostgreSQL 17 + Redis 7 + MailHog) via testcontainers. Exercitam endpoints HTTP com `fiber.Test`.

---

## Git Hooks (Lefthook)

```bash
go install github.com/evilmartians/lefthook@latest
lefthook install
```

| Hook | Acao |
|---|---|
| `commit-msg` | Valida Conventional Commits + emoji |
| `pre-commit` | `gofmt`, `go vet`, `golangci-lint --fix` |
| `pre-push` | Valida nome do branch |

---

## CI/CD (GitHub Actions)

Workflow `.github/workflows/combined-analysis.yml` em PRs para `develop` e `main`:

- CodeQL (seguranca)
- golangci-lint
- Testes unitarios + integracao
- govulncheck

---

## Roadmap

Progresso atual do boilerplate:

| # | Phase | Status |
|---|-------|--------|
| 1 | Redis + Cache | ✓ |
| 2 | Email Service (adapter pattern) | ✓ |
| 3 | User Entity + Migrations | ✓ |
| 4 | Auth Foundation (JWT + family rotation) | ✓ |
| 5 | Account Lifecycle (confirm email, reset password, profile) | ○ |
| 6 | Security Monitoring | ○ |
| 7 | Plans + Subscriptions + Payments (Stripe) | ○ |
| 8 | Social Login (Google + Apple) | ○ |
