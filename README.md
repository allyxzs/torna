<div align="center">
  <img src="assets/logo.svg" alt="Logo do Torna" width="320" />
  <h3>É backup de verdade quando volta.</h3>
  <p>Ensaio de restauração de ZIP com manifesto, SHA-256 e relatório por arquivo.</p>
  <p><img src="https://img.shields.io/badge/versão-0.1.0-B9F76F?style=flat-square" alt="versão 0.1.0" /> <img src="https://img.shields.io/badge/Go-1.22%2B-18343B?style=flat-square&logo=go" alt="Go 1.22+" /> <img src="https://img.shields.io/badge/dependências-zero-18343B?style=flat-square" alt="sem dependências externas" /></p>
</div>

---

## Um backup que nunca foi restaurado ainda é uma pergunta

O **Torna** pega uma cópia ZIP e um **manifesto gerado da pasta original**, extrai os arquivos esperados em uma pasta temporária privada e compara tamanho e SHA-256. O relatório aponta arquivos verificados, ausentes, alterados, corrompidos e inesperados. A área de ensaio é removida ao terminar.

<div align="center"><img src="assets/demo.gif" alt="Demonstração ilustrada do fluxo de seleção, verificação e relatório" width="900" /></div>

### Uma resposta para cada arquivo

<div align="center"><img src="assets/dashboard.png" alt="Prévia ilustrada do painel de ensaio" width="900" /></div>

| Você tem | O Torna faz | Você recebe |
|:--|:--|:--|
| Pasta original | Gera um manifesto com tamanho e SHA-256 por arquivo | `manifesto.json` para guardar **separado** do ZIP |
| ZIP + manifesto | Ensaia a extração em área temporária e compara cada arquivo | Estado geral e detalhes por arquivo |
| Arquivo verificado | Copia apenas o item escolhido para um destino novo | Recuperação individual sem sobrescrever |

<div align="center"><img src="assets/report.png" alt="Prévia ilustrada de um ensaio com arquivo ausente" width="900" /></div>

> As imagens e o GIF são ilustrações do fluxo e da interface. O relatório real é calculado somente após você selecionar seus arquivos.

## Comece com o exemplo incluído

**Requisito:** Go 1.22 ou mais recente. O Torna usa apenas a biblioteca padrão.

```bash
go run ./cmd/torna verify -manifest examples/manifesto.json examples/backup.zip
```

O exemplo deve mostrar `OK · 2/2 arquivos verificados`. Para abrir o painel local:

```bash
go run ./cmd/torna serve
```

Abra **http://127.0.0.1:8743** e selecione [`backup.zip`](examples/backup.zip) e [`manifesto.json`](examples/manifesto.json). O botão **Ver demonstração** mostra apenas um relatório ilustrativo; ele não verifica arquivos.

## Seu próprio backup

Crie o manifesto a partir da **pasta original**, antes de perdê-la. Guarde esse JSON separado do backup para ter uma referência independente.

```bash
go run ./cmd/torna manifest -out manifesto.json ./minha-pasta
go run ./cmd/torna verify -manifest manifesto.json -json relatorio.json ./backup.zip
go run ./cmd/torna restore -manifest manifesto.json -file docs/guia.txt -out ./recuperado/guia.txt ./backup.zip
```

As opções vêm antes do caminho posicional. `verify` retorna erro quando o ensaio encontra problemas; isso permite uso em scripts e rotinas de monitoramento. `restore` recusa sobrescrever um destino já existente e exige que o arquivo corresponda ao manifesto.

## O que é conferido

- Caminhos inseguros (`../`, absolutos e separadores inesperados), links simbólicos e entradas repetidas são rejeitados.
- A extração é limitada a **10.000 entradas**, **200 MiB por arquivo** e **1 GiB no total**. O painel aceita upload de até **64 MiB**; o terminal aceita ZIPs maiores dentro dos limites de extração.
- Falhas de leitura, tamanho ou hash aparecem no relatório. Arquivos extras são sinalizados.
- O painel fica em `127.0.0.1` por padrão; o upload e o ensaio acontecem nesta máquina. Nada é enviado a uma API externa.

**Limite de confiança:** SHA-256 detecta diferenças em relação ao manifesto, mas não prova quem criou o backup ou o manifesto. Se ambos forem adulterados juntos, essa comparação não autentica a origem. O Torna também não substitui a validação de que um aplicativo consegue abrir e usar os dados recuperados.

## Estrutura

```text
cmd/torna/          CLI e servidor local
internal/restore/   manifesto, extração segura, comparação e recuperação
internal/ui/        painel web embutido no executável
examples/           backup, pasta e manifesto de demonstração
assets/             identidade visual e prévias ilustradas
```

## Verificações do projeto

```bash
go test ./...
go vet ./...
go build ./cmd/torna
```

<div align="center"><sub>Feito por <a href="https://github.com/allyxzs">allyxzs</a> · licença MIT · Torna v0.1.0</sub></div>
