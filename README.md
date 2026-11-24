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
| `POST` | `/auth/register` | Registro com bcrypt hash |
| `POST` | `/auth/login` | Login retorna JWT access + refresh token |
| `POST` | `/auth/refresh` | Rotacao de refresh token com theft detection |
| `POST` | `/auth/logout` | Blacklist do token + revoga refresh tokens |

**Refresh tokens** armazenados no PostgreSQL com:
- `family_id` para deteccao de roubo (family-based rotation)
- `device_id`, `user_agent`, `ip_address` para rastreamento
- `token_hash` (SHA-256) — JWT raw nunca e armazenado

**Auth middleware** dual-mode:
- `Authorization: Bearer <token>` (mobile/API)
- Cookie `access_token` httpOnly (web)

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
| `APP_ENV` | `development` | Ambiente |
| `DATABASE_URL` | — | Connection string PostgreSQL |
| `REDIS_URL` | `redis://localhost:6379/0` | Connection string Redis |
| `JWT_ACCESS_SECRET` | — | Chave HMAC para access tokens |
| `JWT_REFRESH_SECRET` | — | Chave HMAC para refresh tokens |
| `SMTP_HOST` | `localhost` | Host SMTP para emails |
| `SMTP_PORT` | `1025` | Porta SMTP |
| `EMAIL_FROM` | `noreply@example.com` | Remetente padrao |

---

## Rodando localmente

### Stack completa (recomendado)

```bash
docker compose up
```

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
make migrate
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
