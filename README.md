# docker-essentials

Projeto para manter os Docker Compose dos serviços de desenvolvimento que você usa com frequência e um CLI em Go para subir, parar e inspecionar esses stacks.

## Estrutura

```text
.
|-- cli/
|   |-- app.go
|   `-- main.go
`-- dockers/
    |-- cache/
    |   `-- redis/
    |       `-- docker-compose.yml
    |-- databases/
    |   |-- mongodb/
    |   |   `-- docker-compose.yml
    |   |-- mysql/
    |   |   `-- docker-compose.yml
    |   `-- postgresql/
    |       `-- docker-compose.yml
    `-- messaging/
        |-- kafka/
        |   `-- docker-compose.yml
        `-- rabbitmq/
            `-- docker-compose.yml
```

## Serviços suportados

- `mongodb`
- `postgresql`
- `mysql`
- `rabbitmq`
- `redis`
- `kafka`

## Requisitos

- Docker com `docker compose`
- Go 1.23+ para compilar o CLI

## Build

```bash
go build -o bin/dockers ./cli
```

No Windows:

```powershell
go build -o bin/dockers.exe .\cli
```

## Uso rápido

Subir alguns serviços:

```bash
dockers up mongodb postgresql --mongodb-username admin --mongodb-password secret --postgresql-password postgres
```

Usar lista de serviços por flag:

```bash
dockers up --services mysql,rabbitmq --mysql-root-password root --rabbitmq-password guest
```

Parar serviços:

```bash
dockers down redis kafka
```

Parar e remover volumes:

```bash
dockers down rabbitmq --volumes
```

Ver configuração final do compose:

```bash
dockers config mongodb
```

## Helpers do CLI

Listar serviços:

```bash
dockers services
```

Ajuda geral:

```bash
dockers help
```

Ajuda de um serviço específico:

```bash
dockers help kafka
```

Exemplos de uso:

```bash
dockers examples
```

## Convenções de argumentos

As flags seguem o padrão `--<serviço>-<config>`.

Exemplos:

- `--mongodb-username`
- `--postgresql-password`
- `--mysql-root-password`
- `--rabbitmq-management-port`
- `--redis-password`
- `--kafka-advertised-host`

## Observações

- Cada serviço usa um `docker-compose.yml` isolado dentro de `dockers/` na sua categoria.
- Todos os stacks usam volumes nomeados para persistência local.
- O Kafka está configurado como single-node em modo KRaft, pensado para ambiente de desenvolvimento.
