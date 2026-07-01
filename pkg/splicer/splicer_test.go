package splicer

import (
	"bytes"
	"testing"
)

func TestCodebookAndDirectAssembler(t *testing.T) {
	c := NewCodebook(4)
	chunk1 := []byte{1, 2, 3, 4}
	chunk2 := []byte{5, 6, 7, 8}

	if !c.AddChunk(chunk1) {
		t.Fatal("Esperava adicionar o chunk1 com sucesso")
	}
	if !c.AddChunk(chunk2) {
		t.Fatal("Esperava adicionar o chunk2 com sucesso")
	}
	if c.AddChunk(chunk1) {
		t.Fatal("Não deveria adicionar duplicado")
	}

	direct := &DirectAssembler{}

	// Testa correspondência direta (sucesso)
	cc, ok := direct.Encode(c, chunk1)
	if !ok {
		t.Fatal("Deveria encontrar correspondência direta para chunk1")
	}
	if cc.AssemblerID != AssemblerDirect || cc.Index1 != 0 {
		t.Fatalf("Dados comprimidos inválidos: %+v", cc)
	}

	decoded, err := direct.Decode(c, cc)
	if err != nil {
		t.Fatalf("Erro ao decodificar: %v", err)
	}
	if !bytes.Equal(decoded, chunk1) {
		t.Fatalf("Dados decodificados não correspondem. Esperado %v, obtido %v", chunk1, decoded)
	}

	// Testa correspondência direta (falha para bloco desconhecido)
	unknown := []byte{9, 9, 9, 9}
	_, ok = direct.Encode(c, unknown)
	if ok {
		t.Fatal("Não deveria encontrar correspondência para um bloco desconhecido")
	}
}

func TestXorAssembler(t *testing.T) {
	c := NewCodebook(4)
	vA := []byte{1, 2, 3, 4}
	vB := []byte{5, 6, 7, 8}

	c.AddChunk(vA) // Index 0
	c.AddChunk(vB) // Index 1

	// Alvo: vA ^ vB = {1^5, 2^6, 3^7, 4^8} = {4, 4, 4, 12}
	target := []byte{4, 4, 4, 12}

	xorAsm := &XorAssembler{}

	// Testa correspondência combinatória XOR
	cc, ok := xorAsm.Encode(c, target)
	if !ok {
		t.Fatal("Deveria conseguir montar o bloco target combinando vA e vB do cérebro")
	}
	if cc.AssemblerID != AssemblerXOR {
		t.Fatalf("Esperava AssemblerID = %x, obtido %x", AssemblerXOR, cc.AssemblerID)
	}

	// Verifica se os índices batem com 0 e 1 (ou 1 e 0)
	if !((cc.Index1 == 0 && cc.Index2 == 1) || (cc.Index1 == 1 && cc.Index2 == 0)) {
		t.Fatalf("Esperava índices combinados {0, 1}, obtidos {%d, %d}", cc.Index1, cc.Index2)
	}

	// Testa decodificação
	decoded, err := xorAsm.Decode(c, cc)
	if err != nil {
		t.Fatalf("Falha na decodificação do XOR: %v", err)
	}
	if !bytes.Equal(decoded, target) {
		t.Fatalf("Bloco decodificado incorreto. Esperado %v, obtido %v", target, decoded)
	}
}

func TestRoundTripCompression(t *testing.T) {
	c := NewCodebook(4)
	vA := []byte{1, 2, 3, 4}
	vB := []byte{5, 6, 7, 8}

	c.AddChunk(vA) // Index 0
	c.AddChunk(vB) // Index 1

	// Arquivo simulado:
	// Bloco 1: vA (Direct, index 0)
	// Bloco 2: vA ^ vB (XOR, index 0 e 1)
	// Bloco 3: vB (Direct, index 1)
	// Bloco 4: Dados aleatórios (Raw Fallback)
	// Bloco 5: Fim curto (Raw Fallback)
	data := []byte{
		1, 2, 3, 4,
		4, 4, 4, 12,
		5, 6, 7, 8,
		99, 99, 99, 99,
		42, 42,
	}

	assemblers := []Assembler{
		&DirectAssembler{},
		&XorAssembler{},
	}

	// Comprime
	compressed, err := Pack(c, data, assemblers)
	if err != nil {
		t.Fatalf("Erro na compressão: %v", err)
	}

	if len(compressed) != 5 {
		t.Fatalf("Esperava 5 blocos comprimidos, obtidos %d", len(compressed))
	}

	// Valida os tipos de montadores escolhidos
	if compressed[0].AssemblerID != AssemblerDirect {
		t.Errorf("Bloco 1 deveria ser Direct, foi %x", compressed[0].AssemblerID)
	}
	if compressed[1].AssemblerID != AssemblerXOR {
		t.Errorf("Bloco 2 deveria ser XOR, foi %x", compressed[1].AssemblerID)
	}
	if compressed[2].AssemblerID != AssemblerDirect {
		t.Errorf("Bloco 3 deveria ser Direct, foi %x", compressed[2].AssemblerID)
	}
	if compressed[3].AssemblerID != AssemblerRaw {
		t.Errorf("Bloco 4 deveria ser Raw, foi %x", compressed[3].AssemblerID)
	}
	if compressed[4].AssemblerID != AssemblerRaw {
		t.Errorf("Bloco 5 deveria ser Raw, foi %x", compressed[4].AssemblerID)
	}

	// Descomprime
	decompressed, err := Unpack(c, compressed, assemblers)
	if err != nil {
		t.Fatalf("Erro na descompressão: %v", err)
	}

	if !bytes.Equal(decompressed, data) {
		t.Fatalf("Dados finais desalinhados. Esperado %v, obtido %v", data, decompressed)
	}
}
