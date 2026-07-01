# 🧬 crompressor-unir (CromSplicer Prototype)

O **crompressor-unir** é um protótipo experimental que implementa e valida o conceito de **Splicing Alternativo (ASQ - Alternative Splice Quantization)** aplicado a motores de compressão baseados em codebooks estáticos. 

Este projeto estende os princípios do [Crompressor Original](https://github.com/MrJc01/crompressor) e seu [Orquestrador](https://github.com/MrJc01/crompressor-orquestrador).

---

## 💡 A Analogia Biológica: Por que "Splicing"?

Na biologia molecular, o **Splicing Alternativo** permite que uma única sequência de DNA (um gene) seja montada e recombinada de formas diferentes para codificar múltiplas proteínas distintas (*isoformas*). 

Nos sistemas tradicionais de deduplicação (como CAS ou o Crompressor clássico), o mapeamento é rígido e linear (1-para-1). Se um bloco de dados não estiver presente exatamente igual no dicionário base (o cérebro), ele é classificado como "inédito" e armazenado cru, gerando overhead.

O **CromSplicer** resolve essa limitação introduzindo múltiplos **Montadores (Assemblers)** que interpretam e combinam os vetores do cérebro estático para reconstruir novos dados sem inflar o dicionário base.

---

## 🆚 Crompressor Clássico vs. Crompressor-Unir (CromSplicer)

A tabela abaixo compara as principais diferenças na manipulação de dados entre o motor clássico e a arquitetura de splicing:

| Característica | Crompressor Clássico (Original) | Crompressor-Unir (CromSplicer) |
| :--- | :--- | :--- |
| **Paradigma de Mapeamento** | **1-para-1 (Linear):** O bloco de entrada deve existir exatamente igual no cérebro. | **N-para-1 (Combinatório):** O bloco de entrada pode ser montado combinando vetores do cérebro ($V_A \oplus V_B$). |
| **Sensibilidade a Dados Novos** | **Alta:** Qualquer variação pequena nos dados impede o match e força a gravação bruta do bloco (Raw). | **Baixa:** Consegue representar dados inéditos desde que sejam o resultado de uma combinação lógica de vetores conhecidos. |
| **Tamanho do Cérebro (`.cromdb`)** | **Grande:** Requer dicionários massivos para cobrir todas as variações possíveis. | **Pequeno:** Dicionários compactos conseguem gerar um número exponencial de combinações em tempo de execução. |
| **Custo de CPU (Compressão)** | **Extremamente Baixo:** Apenas uma consulta hash $O(1)$ por bloco. | **Médio:** Requer uma varredura linear $O(N)$ para buscar combinações válidas de vetores. |
| **Custo de CPU (Descompressão)** | **Mínimo:** Reconstrução direta $O(1)$. | **Mínimo:** Reconstrução direta $O(1)$ (apenas executa a operação lógica como XOR). |

### Cenários de Uso Recomendados

*   **Crompressor Clássico:** Ideal para infraestruturas de larga escala com **alta redundância exata** de arquivos gigantescos. Excelente para imagens Docker, ISOs de Sistemas Operacionais e arquivos de logs brutos e padronizados de servidores.
*   **Crompressor-Unir (CromSplicer):** Ideal para cenários com **dados ruidosos, variáveis ou mutáveis** que compartilham padrões recorrentes. Excelente para sincronização de repositórios de código-fonte, atualizações incrementais, redes P2P de baixo consumo (onde a transmissão do cérebro de dicionário deve ser mínima) e simulações com transições de estado complexas.

---

## 📊 Fluxogramas de Arquitetura

### 1. Processo de Compressão (`pack`)

O compressor divide o arquivo de entrada em blocos estáticos e tenta representá-los usando a ordem de prioridade dos montadores:

```mermaid
flowchart TD
    Start([Início: Bloco de Entrada]) --> CDC[Tamanho do Bloco == ChunkSize?]
    CDC -- Não (Último Bloco Curto) --> Raw[Fallback: Raw Assembler]
    CDC -- Sim --> Direct{1. Direct Assembler: <br>Existe no cérebro?}
    
    Direct -- Sim (ID: 0x01) --> DirectWrite[Gravar Index1]
    Direct -- Não --> XOR{2. XOR Splicer: <br>Pode ser montado por vA ^ vB?}
    
    XOR -- Sim (ID: 0x02) --> XORWrite[Gravar Index1 & Index2]
    XOR -- Não --> Raw
    
    Raw -- ID: 0xFF --> RawWrite[Gravar Bytes Brutos]
    
    DirectWrite --> Next[Próximo Bloco]
    XORWrite --> Next
    RawWrite --> Next
    Next --> End([Fim do Fluxo])
```

### 2. Processo de Descompressão (`unpack`)

O descompactador lê a assinatura de cabeçalho do bloco e delega a reconstrução física ao montador correspondente em tempo constante:

```mermaid
flowchart TD
    Start([Início: Ler Chunk Comprimido]) --> ID{Verificar AssemblerID}
    ID -- 0x01 (Direct) --> Direct["Buscar Vetor[Index1] no cérebro"]
    ID -- 0x02 (XOR) --> XOR["Buscar Vetor[Index1] e Vetor[Index2] <br>e computar Vetor[Index1] ^ Vetor[Index2]"]
    ID -- 0xFF (Raw) --> Raw["Ler Bytes Brutos diretos do arquivo"]
    
    Direct --> Write[Gravar Bloco no Buffer de Saída]
    XOR --> Write
    Raw --> Write
    
    Write --> Next[Próximo Bloco]
    Next --> End([Fim da Reconstrução])
```

---

## 🧮 Funcionamento Matemático do XOR Splicer

O desafio algorítmico do XOR Splicer é encontrar de forma eficiente dois vetores $v_A$ e $v_B$ no cérebro tais que:

$$Bloco = v_A \oplus v_B$$

Testar todas as combinações possíveis de pares no cérebro teria complexidade $O(N^2)$, inviabilizando a performance de compressão. O CromSplicer resolve isso otimizando a relação lógica:

$$v_B = Bloco \oplus v_A$$

Durante a compressão de um bloco:
1. Iteramos sobre cada vetor $v_A$ presente no cérebro ($O(N)$).
2. Computamos o vetor alvo temporário: $alvo = Bloco \oplus v_A$.
3. Consultamos instantaneamente no mapa hash do cérebro se $alvo$ existe como um vetor válido $v_B$ ($O(1)$).
4. Se encontrado no índice $j$, salvamos a assinatura com os índices $[i, j]$.

Isso reduz a complexidade do algoritmo de busca combinatória de **quadrática $O(N^2)$** para **linear $O(N)$**.

---

## 🛠️ Instalação e Testes

Certifique-se de possuir o **Go (Golang) 1.18+** instalado em seu sistema.

```bash
# Clone e entre no repositório local
cd /home/j/Documentos/GitHub/crompressor-unir

# Execute os testes unitários do motor
go test -v ./...

# Compile o binário executável da CLI
go build -o crompressor-unir main.go
```

---

## 🚀 Guia de Comandos da CLI

### 1. Treinamento (`train`)
Varre um diretório com arquivos históricos e monta o dicionário estático (cérebro):
```bash
./crompressor-unir train -i ./caminho_amostras/ -o cérebro.cromdb --size 128
```
*   `-i`: Diretório com arquivos de treino (obrigatório).
*   `-o`: Nome do arquivo de saída `.cromdb` (padrão: `brain.cromdb`).
*   `--size`: Tamanho de bloco fixo em bytes (padrão: `128`).

### 2. Compressão (`pack`)
Compacta um arquivo usando um cérebro existente, ativando a montagem combinatória XOR para resolver blocos inéditos:
```bash
./crompressor-unir pack -i dados.bin -o dados.crom --codebook cérebro.cromdb
```

### 3. Restauração (`unpack`)
Descompacta o arquivo `.crom` garantindo a integridade bit-a-bit (lossless):
```bash
./crompressor-unir unpack -i dados.crom -o dados_restaurados.bin --codebook cérebro.cromdb
```

---

## 🔗 Projetos de Referência
*   **Repositório Core Go:** [MrJc01/crompressor](https://github.com/MrJc01/crompressor)
*   **Orquestrador Oficial:** [MrJc01/crompressor-orquestrador](https://github.com/MrJc01/crompressor-orquestrador)
*   **Portal da Comunidade:** [Crom.run](https://crom.run/)
