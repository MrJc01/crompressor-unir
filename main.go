package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/MrJc01/crompressor-unir/pkg/splicer"
)

func main() {
	if len(os.Args) < 2 {
		printUsageAndExit()
	}

	subcommand := os.Args[1]
	switch subcommand {
	case "train":
		runTrain(os.Args[2:])
	case "pack":
		runPack(os.Args[2:])
	case "unpack":
		runUnpack(os.Args[2:])
	default:
		fmt.Printf("Comando desconhecido: %s\n", subcommand)
		printUsageAndExit()
	}
}

func printUsageAndExit() {
	fmt.Println("Uso: crompressor-unir <comando> [opções]")
	fmt.Println("\nComandos disponíveis:")
	fmt.Println("  train    Treina um cérebro (codebook) a partir de arquivos de treinamento")
	fmt.Println("  pack     Compacta um arquivo usando um cérebro treinado")
	fmt.Println("  unpack   Descompacta um arquivo .crom usando o cérebro correspondente")
	os.Exit(1)
}

func runTrain(args []string) {
	fs := flag.NewFlagSet("train", flag.ExitOnError)
	inputDir := fs.String("i", "", "Diretório com arquivos de treinamento")
	outputFile := fs.String("o", "brain.cromdb", "Caminho do arquivo do cérebro gerado")
	chunkSize := fs.Uint("size", 128, "Tamanho de cada bloco (chunk) em bytes")

	if err := fs.Parse(args); err != nil {
		fmt.Printf("Erro ao analisar argumentos de train: %v\n", err)
		os.Exit(1)
	}

	if *inputDir == "" {
		fmt.Println("Erro: O diretório de entrada (-i) é obrigatório.")
		fs.Usage()
		os.Exit(1)
	}

	fmt.Printf("🧠 Iniciando treinamento do cérebro com ChunkSize = %d bytes...\n", *chunkSize)
	start := time.Now()

	c := splicer.NewCodebook(uint32(*chunkSize))

	err := filepath.Walk(*inputDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		buf := make([]byte, *chunkSize)
		for {
			n, err := io.ReadFull(file, buf)
			if err != nil {
				if err == io.EOF || err == io.ErrUnexpectedEOF {
					break
				}
				return err
			}
			if uint32(n) == uint32(*chunkSize) {
				c.AddChunk(buf)
			}
		}
		return nil
	})

	if err != nil {
		fmt.Printf("Erro durante o processamento dos arquivos: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Total de vetores únicos mapeados no cérebro: %d\n", len(c.Chunks))

	if err := c.Save(*outputFile); err != nil {
		fmt.Printf("Erro ao salvar o cérebro: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Cérebro gravado com sucesso em: %s (Tempo: %v)\n", *outputFile, time.Since(start))
}

func runPack(args []string) {
	fs := flag.NewFlagSet("pack", flag.ExitOnError)
	inputFile := fs.String("i", "", "Arquivo que será compactado")
	outputFile := fs.String("o", "", "Arquivo comprimido final (.crom)")
	codebookFile := fs.String("codebook", "brain.cromdb", "Arquivo do cérebro treinado (.cromdb)")

	if err := fs.Parse(args); err != nil {
		fmt.Printf("Erro ao analisar argumentos de pack: %v\n", err)
		os.Exit(1)
	}

	if *inputFile == "" || *outputFile == "" {
		fmt.Println("Erro: Arquivo de entrada (-i) e saída (-o) são obrigatórios.")
		fs.Usage()
		os.Exit(1)
	}

	// Carrega cérebro
	fmt.Printf("Carregando cérebro: %s...\n", *codebookFile)
	c, err := splicer.LoadCodebook(*codebookFile)
	if err != nil {
		fmt.Printf("Erro ao carregar o cérebro: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Cérebro carregado. %d vetores de %d bytes disponíveis.\n", len(c.Chunks), c.ChunkSize)

	// Lê dados de entrada
	data, err := os.ReadFile(*inputFile)
	if err != nil {
		fmt.Printf("Erro ao ler o arquivo de entrada: %v\n", err)
		os.Exit(1)
	}
	originalSize := int64(len(data))

	fmt.Printf("Empacotando %s (%d bytes) usando montadores contextuais...\n", *inputFile, originalSize)
	start := time.Now()

	assemblers := []splicer.Assembler{
		&splicer.DirectAssembler{},
		&splicer.XorAssembler{},
	}

	compressed, err := splicer.Pack(c, data, assemblers)
	if err != nil {
		fmt.Printf("Erro durante a compressão: %v\n", err)
		os.Exit(1)
	}

	// Estatísticas dos montadores
	stats := make(map[byte]int)
	for _, cc := range compressed {
		stats[cc.AssemblerID]++
	}

	// Escreve arquivo comprimido
	if err := splicer.WriteCompressedFile(*outputFile, compressed); err != nil {
		fmt.Printf("Erro ao gravar arquivo compactado: %v\n", err)
		os.Exit(1)
	}
	duration := time.Since(start)

	// Tamanho comprimido final
	fi, err := os.Stat(*outputFile)
	if err != nil {
		fmt.Printf("Erro ao obter metadados do arquivo comprimido: %v\n", err)
		os.Exit(1)
	}
	compressedSize := fi.Size()

	reduction := 100.0 * (1.0 - float64(compressedSize)/float64(originalSize))

	fmt.Println("\n==================================================")
	fmt.Println("🚀 Resultados do Empacotamento CROMUN (Splicing)")
	fmt.Println("==================================================")
	fmt.Printf("Tamanho Original:      %d bytes\n", originalSize)
	fmt.Printf("Tamanho Comprimido:    %d bytes\n", compressedSize)
	fmt.Printf("Redução de Armazenamento: %.2f %%\n", reduction)
	fmt.Printf("Tempo de Execução:     %v\n", duration)
	fmt.Println("--------------------------------------------------")
	fmt.Println("Frequência de Uso dos Montadores:")
	fmt.Printf("  - Direct (1-to-1):   %d blocos\n", stats[splicer.AssemblerDirect])
	fmt.Printf("  - XOR Splicer (2-to-1): %d blocos\n", stats[splicer.AssemblerXOR])
	fmt.Printf("  - Raw Fallback:      %d blocos\n", stats[splicer.AssemblerRaw])
	fmt.Println("==================================================")
}

func runUnpack(args []string) {
	fs := flag.NewFlagSet("unpack", flag.ExitOnError)
	inputFile := fs.String("i", "", "Arquivo comprimido (.crom)")
	outputFile := fs.String("o", "", "Caminho do arquivo restaurado")
	codebookFile := fs.String("codebook", "brain.cromdb", "Arquivo do cérebro treinado (.cromdb)")

	if err := fs.Parse(args); err != nil {
		fmt.Printf("Erro ao analisar argumentos de unpack: %v\n", err)
		os.Exit(1)
	}

	if *inputFile == "" || *outputFile == "" {
		fmt.Println("Erro: Arquivo de entrada (-i) e saída (-o) são obrigatórios.")
		fs.Usage()
		os.Exit(1)
	}

	// Carrega cérebro
	c, err := splicer.LoadCodebook(*codebookFile)
	if err != nil {
		fmt.Printf("Erro ao carregar o cérebro: %v\n", err)
		os.Exit(1)
	}

	// Lê chunks comprimidos
	compressed, err := splicer.ReadCompressedFile(*inputFile)
	if err != nil {
		fmt.Printf("Erro ao ler arquivo comprimido: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Desempacotando %d blocos usando o cérebro...\n", len(compressed))
	start := time.Now()

	assemblers := []splicer.Assembler{
		&splicer.DirectAssembler{},
		&splicer.XorAssembler{},
	}

	decompressed, err := splicer.Unpack(c, compressed, assemblers)
	if err != nil {
		fmt.Printf("Erro ao descompactar: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(*outputFile, decompressed, 0644); err != nil {
		fmt.Printf("Erro ao gravar dados restaurados: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Arquivo restaurado com sucesso em: %s (Tempo: %v)\n", *outputFile, time.Since(start))
}
