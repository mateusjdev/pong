# pong

Monitor de computadores em rede / Active Directory com interface de terminal (TUI) para **Windows**.

> **Windows apenas:** o `pong` depende de utilitários e APIs nativas do Windows (`ping`, `query user`, `mstsc` e Windows Credential Manager) e foi projetado exclusivamente para execução no Windows.

![Screenshot](docs/images/screenshot.png)

## Objetivo

Facilitar o acompanhamento rápido da disponibilidade e do uso de estações de trabalho/servidores em ambientes corporativos (incluindo cenários com até **2 domínios Active Directory**), permitindo identificar rapidamente máquinas livres, em uso ou ociosas e abrir conexões RDP diretamente pelo terminal.

## Funcionalidades

- **Verificação concorrente:** checa múltiplos hosts em paralelo (pool de até 12 workers) via `ping` e consulta de sessões logadas (`query user`).
- **Modo Ping-Only:** permite monitorar hosts apenas por ping (sem consultar sessões de usuário).
- **Suporte a até 2 domínios AD:** configuração de dois domínios com resolução automática de FQDN e autenticação opcional via **Windows Credential Manager** (inclusive para domínios sem relação de confiança).
- **Ações rápidas na TUI:**
  - Conexão RDP direta (`mstsc /v:<alvo>`).
  - Cópia de IP, hostname ou usuário para a área de transferência.
  - Filtros por texto ou domínio e ordenação (hostname, domínio, status, ping ou usuário).
  - Cadastro, edição, remoção e **importação em massa** de hosts (`.txt` / `.csv`).
  - Atualização automática configurável (com pausa/retomada) e menu de ajuda integrado (tecla `?`).

### Status dos hosts

| Status | Significado |
| --- | --- |
| **Free** | Host responde ao ping e não há sessões de usuário logadas. |
| **Using** | Há sessão ativa com tempo de inatividade abaixo do limite configurado (`idle_threshold_min`). |
| **Idle** | Há sessão ativa, mas o tempo de inatividade atingiu ou superou o limite configurado. |
| **Disconnected** | Existe sessão desconectada no host (sem sessão ativa). |
| **Online** | Host marcado como `ping_only` respondeu ao ping. |
| **Offline** | Host não respondeu ao ping. |
| **Checking** | Verificação em andamento. |
| **Unknown** | Host ainda não verificado. |
| **Error** | Host respondeu ao ping, mas houve erro ao resolver credenciais ou consultar sessões (`query user`). |

## Roadmap

Lista de possíveis implementações: [ROADMAP](ROADMAP.md)

## Como executar (Windows)

### Pré-requisitos

- **Windows** (10/11 ou Server) com `ping`, `query.exe` (`quser`) e `mstsc.exe` disponíveis no sistema.
- **Go `1.27.4+`** (conforme declarado em [`go.mod`](go.mod)).
- **Task (`go-task`)** *(opcional, recomendado para usar o [`Taskfile.yml`](Taskfile.yml))*.

### 1. Instalar o Go

Via **winget** (recomendado):

```powershell
winget install GoLang.Go
```

Ou baixe o instalador oficial em [go.dev/dl](https://go.dev/dl/).

Após instalar, abra um novo terminal e confirme:

```powershell
go version
```

### 2. Instalar o Task (opcional)

Via **winget** (recomendado):

```powershell
winget install Task.Task
```

Ou siga as instruções oficiais em [taskfile.dev/installation](https://taskfile.dev/installation/).

Confirme a instalação:

```powershell
task --version
```

### 3. Executar o projeto

#### Usando o Taskfile (recomendado)

```powershell
# Compila (dist/pong.exe) e executa
task run

# Passando um arquivo de configuração específico
task run -- -config .\meu-config.json
```

#### Usando Go diretamente (sem Task)

```powershell
# Executar direto com Go
go run .

# Executar com config específico
go run . -config .\meu-config.json

# Ou compilar o binário e executar
go build -o dist\pong.exe .
.\dist\pong.exe
```

## Taskfile

O projeto já inclui um [`Taskfile.yml`](Taskfile.yml) configurado para build Windows (`GOOS=windows`, `GOARCH=amd64` por padrão, com `-ldflags="-s -w"`).

| Comando | Descrição |
| --- | --- |
| `task` ou `task build` | Compila `dist/pong.exe` para Windows. |
| `task run` | Compila e executa `dist/pong.exe` (aceita argumentos após `--`). |
| `task test` | Executa a suíte de testes (`go test ./...` no Windows). |
| `task vet` | Executa `go vet ./...` para o alvo Windows. |
| `task fmt` | Formata o código Go (`go fmt ./...`). |
| `task tidy` | Limpa e sincroniza dependências (`go mod tidy`). |
| `task clean` | Remove a pasta `dist/`. |

Para compilar para outra arquitetura Windows (ex.: `arm64`):

```powershell
task build GOARCH=arm64
```

## Configuração (`config.json`) e Importação em massa

### Localização do arquivo de configuração

O `pong` resolve o caminho do arquivo na seguinte ordem:

1. Flag CLI `-config <caminho>` (ex.: `pong.exe -config C:\configs\pong.json`).
2. `./config.json` no diretório atual, se existir.
3. `%APPDATA%\pong\config.json` (padrão quando `./config.json` não existe).

Se o arquivo ainda não existir, o `pong` inicia com configurações padrão e cria o arquivo automaticamente ao salvar alterações pela TUI.

Exemplo de `config.json`:

```json
{
  "domains": ["domain1.local", "domain2.local"],
  "domain_creds": ["", "pong-domain2"],
  "settings": {
    "refresh_interval_sec": 30,
    "idle_threshold_min": 5,
    "auto_refresh": true,
    "auto_ping_on_startup": true
  },
  "hosts": [
    {
      "hostname": "PC-001",
      "domain": "domain1.local",
      "note": "Recepção"
    },
    {
      "hostname": "SRV-PRINT",
      "domain": "domain2.local",
      "ping_only": true
    }
  ]
}
```

### Importação em massa (`.txt` / `.csv`)

Na TUI, acesse **Add → Import** (`a` depois `i`) e informe o caminho de um arquivo `.txt` ou `.csv`.

- Separadores aceitos: vírgula (`,`) ou ponto e vírgula (`;`).
- Linhas vazias, comentários iniciados por `#` e cabeçalho `hostname` são ignorados automaticamente.
- Formatos suportados por linha:
  - `hostname` *(usa o domínio padrão escolhido no modal, exceto se já for um FQDN com ponto)*
  - `hostname,domain`
  - `hostname,domain,note`

## Credenciais multi-domínio (Windows Credential Manager)

Por padrão, o `pong` executa `query user` usando o usuário Windows atual. Para consultar hosts em outro domínio (ou em um domínio sem relação de confiança), você pode armazenar credenciais no **Gerenciador de Credenciais do Windows**:

1. **Resolução automática:** se nenhum alvo explícito estiver configurado em `domain_creds`, o `pong` procura automaticamente por `<dominio>` e `*.<dominio>`.
2. **Alvo explícito:** você pode definir o nome exato do alvo em `domain_creds` (pela tela de **Settings** na TUI ou no `config.json`).

Salve a credencial como **Generic** via `cmdkey` (credenciais do tipo *Domain Password* podem não retornar a senha legível para a API do Windows):

```powershell
cmdkey /generic:domain2.local /user:DOMAIN2\usuario /pass:*
```

> Quando uma credencial é usada e o ping resolve o IP do host, o `pong` consulta o `query user` pelo IP para forçar autenticação NTLM sobre `IPC$`, evitando falhas de Kerberos entre domínios sem confiança.
