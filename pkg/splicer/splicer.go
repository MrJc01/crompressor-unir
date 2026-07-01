package splicer

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const (
	MagicCromDB = "CROMDB"
	MagicCrom   = "CROMUN"
)

// Constantes dos Montadores
const (
	AssemblerDirect byte = 0x01
	AssemblerXOR    byte = 0x02
	AssemblerRaw    byte = 0xFF
)

// Codebook representa o "cérebro" estático (dicionário de vetores)
type Codebook struct {
	ChunkSize uint32
	Chunks    [][]byte
	LookupMap map[string]uint32 // Busca rápida O(1) de hashes para índices
}

// NewCodebook cria um novo cérebro com o tamanho de bloco especificado
func NewCodebook(chunkSize uint32) *Codebook {
	return &Codebook{
		ChunkSize: chunkSize,
		Chunks:    make([][]byte, 0),
		LookupMap: make(map[string]uint32),
	}
}

// AddChunk adiciona um novo vetor ao cérebro
func (c *Codebook) AddChunk(chunk []byte) bool {
	if len(chunk) != int(c.ChunkSize) {
		return false
	}
	h := sha256.Sum256(chunk)
	key := string(h[:])
	if _, exists := c.LookupMap[key]; exists {
		return false // Já existe no dicionário
	}
	index := uint32(len(c.Chunks))
	chunkCopy := make([]byte, len(chunk))
	copy(chunkCopy, chunk)
	c.Chunks = append(c.Chunks, chunkCopy)
	c.LookupMap[key] = index
	return true
}

// Save grava o cérebro em formato binário (.cromdb)
func (c *Codebook) Save(filePath string) error {
	file, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	// Escreve Magic (6 bytes)
	if _, err := file.WriteString(MagicCromDB); err != nil {
		return err
	}

	// Escreve ChunkSize (4 bytes)
	if err := binary.Write(file, binary.LittleEndian, c.ChunkSize); err != nil {
		return err
	}

	// Escreve quantidade de chunks (4 bytes)
	numChunks := uint32(len(c.Chunks))
	if err := binary.Write(file, binary.LittleEndian, numChunks); err != nil {
		return err
	}

	// Escreve os chunks sequencialmente
	for _, chunk := range c.Chunks {
		if _, err := file.Write(chunk); err != nil {
			return err
		}
	}

	return nil
}

// LoadCodebook carrega o cérebro de um arquivo (.cromdb)
func LoadCodebook(filePath string) (*Codebook, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	// Lê Magic
	magicBuf := make([]byte, len(MagicCromDB))
	if _, err := io.ReadFull(file, magicBuf); err != nil {
		return nil, err
	}
	if string(magicBuf) != MagicCromDB {
		return nil, errors.New("formato de cérebro inválido: magic header incompatível")
	}

	// Lê ChunkSize
	var chunkSize uint32
	if err := binary.Read(file, binary.LittleEndian, &chunkSize); err != nil {
		return nil, err
	}

	// Lê número de chunks
	var numChunks uint32
	if err := binary.Read(file, binary.LittleEndian, &numChunks); err != nil {
		return nil, err
	}

	c := NewCodebook(chunkSize)
	for i := uint32(0); i < numChunks; i++ {
		chunk := make([]byte, chunkSize)
		if _, err := io.ReadFull(file, chunk); err != nil {
			return nil, fmt.Errorf("falha ao ler chunk %d: %w", i, err)
		}
		c.Chunks = append(c.Chunks, chunk)
		h := sha256.Sum256(chunk)
		c.LookupMap[string(h[:])] = i
	}

	return c, nil
}

// CompressedChunk representa a unidade montada do arquivo final
type CompressedChunk struct {
	AssemblerID byte
	Index1      uint32
	Index2      uint32
	RawData     []byte // Usado apenas quando AssemblerID = AssemblerRaw
}

// Assembler define o comportamento de um montador contextual
type Assembler interface {
	ID() byte
	Name() string
	Encode(codebook *Codebook, block []byte) (CompressedChunk, bool)
	Decode(codebook *Codebook, cc CompressedChunk) ([]byte, error)
}

// DirectAssembler implementa a substituição direta 1-para-1
type DirectAssembler struct{}

func (d *DirectAssembler) ID() byte { return AssemblerDirect }
func (d *DirectAssembler) Name() string { return "Direct (1-to-1)" }

func (d *DirectAssembler) Encode(c *Codebook, block []byte) (CompressedChunk, bool) {
	h := sha256.Sum256(block)
	if idx, exists := c.LookupMap[string(h[:])]; exists {
		return CompressedChunk{
			AssemblerID: AssemblerDirect,
			Index1:      idx,
		}, true
	}
	return CompressedChunk{}, false
}

func (d *DirectAssembler) Decode(c *Codebook, cc CompressedChunk) ([]byte, error) {
	if cc.Index1 >= uint32(len(c.Chunks)) {
		return nil, fmt.Errorf("índice fora de alcance no cérebro: %d", cc.Index1)
	}
	return c.Chunks[cc.Index1], nil
}

// XorAssembler implementa a montagem combinatória 2-para-1 (VetorA ^ VetorB)
type XorAssembler struct{}

func (x *XorAssembler) ID() byte { return AssemblerXOR }
func (x *XorAssembler) Name() string { return "XOR Splicer (2-to-1)" }

func (x *XorAssembler) Encode(c *Codebook, block []byte) (CompressedChunk, bool) {
	// block = VetorA ^ VetorB => VetorB = block ^ VetorA
	// Procuramos se existe algum VetorA no cérebro que, sob XOR com o block, resulte em um VetorB também no cérebro.
	for i, vA := range c.Chunks {
		target := make([]byte, len(block))
		for k := 0; k < len(block); k++ {
			target[k] = block[k] ^ vA[k]
		}
		hTarget := sha256.Sum256(target)
		if j, exists := c.LookupMap[string(hTarget[:])]; exists {
			// Sucesso! Encontramos a combinação
			return CompressedChunk{
				AssemblerID: AssemblerXOR,
				Index1:      uint32(i),
				Index2:      j,
			}, true
		}
	}
	return CompressedChunk{}, false
}

func (x *XorAssembler) Decode(c *Codebook, cc CompressedChunk) ([]byte, error) {
	if cc.Index1 >= uint32(len(c.Chunks)) || cc.Index2 >= uint32(len(c.Chunks)) {
		return nil, fmt.Errorf("índices inválidos no cérebro: %d, %d", cc.Index1, cc.Index2)
	}
	vA := c.Chunks[cc.Index1]
	vB := c.Chunks[cc.Index2]
	
	block := make([]byte, len(vA))
	for i := 0; i < len(vA); i++ {
		block[i] = vA[i] ^ vB[i]
	}
	return block, nil
}

// RawAssembler lida com falhas de correspondência gravando o bloco bruto
type RawAssembler struct{}

func (r *RawAssembler) ID() byte { return AssemblerRaw }
func (r *RawAssembler) Name() string { return "Raw Fallback" }

func (r *RawAssembler) Encode(c *Codebook, block []byte) (CompressedChunk, bool) {
	return CompressedChunk{
		AssemblerID: AssemblerRaw,
		RawData:     block,
	}, true
}

func (r *RawAssembler) Decode(c *Codebook, cc CompressedChunk) ([]byte, error) {
	return cc.RawData, nil
}

// Pack comprime um fluxo de dados usando o cérebro fornecido e a cadeia de montadores
func Pack(c *Codebook, data []byte, assemblers []Assembler) ([]CompressedChunk, error) {
	var result []CompressedChunk
	blockSize := int(c.ChunkSize)

	for i := 0; i < len(data); i += blockSize {
		end := i + blockSize
		var block []byte
		isTail := false

		if end > len(data) {
			block = data[i:]
			isTail = true
		} else {
			block = data[i:end]
		}

		// Se for o último bloco e for menor que o ChunkSize, tratamos como Raw obrigatoriamente
		if isTail {
			rawAsm := &RawAssembler{}
			cc, _ := rawAsm.Encode(c, block)
			result = append(result, cc)
			continue
		}

		// Tenta codificar usando a prioridade dos montadores
		encoded := false
		for _, asm := range assemblers {
			if cc, ok := asm.Encode(c, block); ok {
				result = append(result, cc)
				encoded = true
				break
			}
		}

		// Fallback para Raw se nenhum montador conseguiu representar o bloco
		if !encoded {
			rawAsm := &RawAssembler{}
			cc, _ := rawAsm.Encode(c, block)
			result = append(result, cc)
		}
	}

	return result, nil
}

// Unpack reconstrói o fluxo original de dados a partir dos chunks comprimidos
func Unpack(c *Codebook, compressed []CompressedChunk, assemblers []Assembler) ([]byte, error) {
	// Mapeia montadores por ID para busca rápida
	asmMap := make(map[byte]Assembler)
	for _, asm := range assemblers {
		asmMap[asm.ID()] = asm
	}
	asmMap[AssemblerRaw] = &RawAssembler{}

	var buffer bytes.Buffer
	for i, cc := range compressed {
		asm, exists := asmMap[cc.AssemblerID]
		if !exists {
			return nil, fmt.Errorf("montador ID %x desconhecido no chunk %d", cc.AssemblerID, i)
		}
		block, err := asm.Decode(c, cc)
		if err != nil {
			return nil, fmt.Errorf("erro ao descompactar chunk %d: %w", i, err)
		}
		if _, err := buffer.Write(block); err != nil {
			return nil, err
		}
	}

	return buffer.Bytes(), nil
}

// WriteCompressedFile grava a lista de CompressedChunk em formato binário (.crom)
func WriteCompressedFile(filePath string, chunks []CompressedChunk) error {
	file, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	// Escreve Magic Header (6 bytes)
	if _, err := file.WriteString(MagicCrom); err != nil {
		return err
	}

	// Escreve número de blocos (4 bytes)
	numBlocks := uint32(len(chunks))
	if err := binary.Write(file, binary.LittleEndian, numBlocks); err != nil {
		return err
	}

	for _, cc := range chunks {
		// Escreve AssemblerID (1 byte)
		if err := binary.Write(file, binary.LittleEndian, cc.AssemblerID); err != nil {
			return err
		}

		switch cc.AssemblerID {
		case AssemblerDirect:
			// Grava Index1 (4 bytes)
			if err := binary.Write(file, binary.LittleEndian, cc.Index1); err != nil {
				return err
			}
		case AssemblerXOR:
			// Grava Index1 (4 bytes) e Index2 (4 bytes)
			if err := binary.Write(file, binary.LittleEndian, cc.Index1); err != nil {
				return err
			}
			if err := binary.Write(file, binary.LittleEndian, cc.Index2); err != nil {
				return err
			}
		case AssemblerRaw:
			// Grava tamanho dos dados brutos (4 bytes) e os dados brutos
			dataLen := uint32(len(cc.RawData))
			if err := binary.Write(file, binary.LittleEndian, dataLen); err != nil {
				return err
			}
			if _, err := file.Write(cc.RawData); err != nil {
				return err
			}
		}
	}

	return nil
}

// ReadCompressedFile carrega a lista de CompressedChunk de um arquivo (.crom)
func ReadCompressedFile(filePath string) ([]CompressedChunk, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	// Lê Magic
	magicBuf := make([]byte, len(MagicCrom))
	if _, err := io.ReadFull(file, magicBuf); err != nil {
		return nil, err
	}
	if string(magicBuf) != MagicCrom {
		return nil, errors.New("formato de arquivo inválido: magic header incompatível")
	}

	// Lê número de blocos
	var numBlocks uint32
	if err := binary.Read(file, binary.LittleEndian, &numBlocks); err != nil {
		return nil, err
	}

	chunks := make([]CompressedChunk, numBlocks)
	for i := uint32(0); i < numBlocks; i++ {
		var asmID byte
		if err := binary.Read(file, binary.LittleEndian, &asmID); err != nil {
			return nil, err
		}
		chunks[i].AssemblerID = asmID

		switch asmID {
		case AssemblerDirect:
			var idx1 uint32
			if err := binary.Read(file, binary.LittleEndian, &idx1); err != nil {
				return nil, err
			}
			chunks[i].Index1 = idx1
		case AssemblerXOR:
			var idx1, idx2 uint32
			if err := binary.Read(file, binary.LittleEndian, &idx1); err != nil {
				return nil, err
			}
			if err := binary.Read(file, binary.LittleEndian, &idx2); err != nil {
				return nil, err
			}
			chunks[i].Index1 = idx1
			chunks[i].Index2 = idx2
		case AssemblerRaw:
			var dataLen uint32
			if err := binary.Read(file, binary.LittleEndian, &dataLen); err != nil {
				return nil, err
			}
			raw := make([]byte, dataLen)
			if _, err := io.ReadFull(file, raw); err != nil {
				return nil, err
			}
			chunks[i].RawData = raw
		default:
			return nil, fmt.Errorf("ID de montador desconhecido no arquivo: %x", asmID)
		}
	}

	return chunks, nil
}
