# AGENTS.md

Convenciones de este repositorio. Aplican igual a personas y a agentes.

Para qué es el servicio y cómo levantarlo, ver [README.md](README.md). Las
decisiones de diseño están en [docs/adr/](docs/adr/).

## Qué es esto

Dos servicios Echo, `carts` (provider) y `orders` (consumer), y las capas de
tests que protegen su contrato HTTP: provider contra OpenAPI, consumer contra
cada respuesta documentada, integración con ambos servicios reales y una
colección Postman con newman. Los datos son sintéticos.

De ahí salen las reglas que más cuestan caro cuando se olvidan:

- **`api/carts.openapi.yaml` es la fuente de verdad.** Un cambio de
  comportamiento del provider cambia el spec en el mismo PR
  ([ADR 0001](docs/adr/0001-contract-tests-with-openapi.md)).
- **Cada respuesta documentada tiene un test que la dispara.** Un status sin
  documentar falla, y documentar una respuesta sin test rompe el CI
  (`documented responses never exercised`).
- **`orders` mapea respuestas inesperadas de `carts` a
  `502 carts_contract_violation`** y revalida `subtotal` y `total` en vez de
  confiar en el provider.
- **El checkout de un carrito ocurre una sola vez.** Es la guarda que evita dos
  órdenes por carrito.
- **`orders` soporta `Idempotency-Key`.** El retry devuelve la orden original
  con `200`, no `409 cart_closed`.
- **Si cambia el flujo, se actualiza `postman/`.** El CI lo corre con newman
  contra los contenedores.

## Antes de pushear

```bash
make test
make lint
```

El CI corre `go vet`, `go test -race`, `golangci-lint` (v2.11) y newman. Con lo
primero tiene que pasar localmente.

- La cobertura que importa es la del código nuevo del pull request. Un total
  alto esconde una función nueva sin cubrir. La cobertura usa
  `-coverpkg=./internal/...`.
- Table-driven cuando hay varios casos del mismo comportamiento.
- El nombre del test dice el comportamiento esperado, no el nombre de la
  función.
- Nada de `time.Sleep` para esperar goroutines: usar canales o
  `require.Eventually`.
- Los tests de concurrencia corren con `-race`. Un cambio que los rompe no se
  arregla bajando las goroutines.
- `make test-contract` corre solo contract e integración.
- `make newman` necesita `make docker-up` en otra terminal.
- Una respuesta nueva en el spec se cubre en tres lados: test del provider,
  test del consumer y, si es parte del flujo, la colección Postman.

## Código

- Comentarios mínimos o ninguno. El porqué va en el ADR o en el PR. Un
  comentario se justifica cuando el código parece un error y no lo es.
- Escribir en el estilo del código que rodea al cambio.
- Nada de relleno. Si una línea no aporta algo que el lector no saca del código,
  sobra. Vale para comentarios, README, descripciones de PR y commits.
- Errores envueltos con `%w` y contexto de qué se estaba haciendo.
- Los datos son sintéticos. Nunca commitear secretos ni datos reales. La
  configuración se lee del entorno y se documenta en `.env.example`.
- Sin emojis en el código ni en la documentación.

## Commits

- En inglés, nivel B1, simple y directo.
- La primera palabra es un verbo en imperativo.
- Máximo 15 palabras.
- Sin prefijo de ticket.

Ejemplo: `Document the 409 response for closed carts`

## Ramas

`feature/descripcion-corta` o `bugfix/descripcion-corta`, hasta cuatro palabras.

## Pull requests

- Descripción en inglés, lenguaje simple, sin relleno.
- Explicar el porqué, no solo el qué.
- Si el cambio toca el contrato, actualizar el spec, `postman/`, el README y
  los ADR en el mismo PR.

Las correcciones sobre un PR abierto se hacen reescribiendo el commit, no
sumando commits de arreglo:

```bash
git commit --amend --no-edit
git push --force-with-lease
```
