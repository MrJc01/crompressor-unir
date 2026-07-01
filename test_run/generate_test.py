import os

# Definições de tamanho
chunk_size = 128

# Cria blocos de teste distintos
# Bloco A: todos bytes 0xAA
block_A = bytes([0xAA] * chunk_size)
# Bloco B: todos bytes 0x55
block_B = bytes([0x55] * chunk_size)
# Bloco C: todos bytes 0x0F
block_C = bytes([0x0F] * chunk_size)

# Escreve arquivo de treino
os.makedirs("test_run/train_data", exist_ok=True)
with open("test_run/train_data/train.bin", "wb") as f:
    f.write(block_A)
    f.write(block_B)
    f.write(block_C)

# Cria dados de entrada para o pack
# Bloco 0: Bloco A (deve dar Direct)
# Bloco 1: Bloco B (deve dar Direct)
# Bloco 2: Bloco A ^ Bloco B (deve dar XOR: 0xAA ^ 0x55 = 0xFF)
# Bloco 3: Bloco C (deve dar Direct)
# Bloco 4: Bloco B ^ Bloco C (deve dar XOR: 0x55 ^ 0x0F = 0x5A)
# Bloco 5: Dados aleatórios (deve dar Raw Fallback)
block_XOR_AB = bytes([a ^ b for a, b in zip(block_A, block_B)])
block_XOR_BC = bytes([b ^ c for b, c in zip(block_B, block_C)])
block_random = os.urandom(chunk_size)

os.makedirs("test_run/input", exist_ok=True)
with open("test_run/input/target.bin", "wb") as f:
    f.write(block_A)      # 1. Direct
    f.write(block_B)      # 2. Direct
    f.write(block_XOR_AB) # 3. XOR (A ^ B)
    f.write(block_C)      # 4. Direct
    f.write(block_XOR_BC) # 5. XOR (B ^ C)
    f.write(block_random) # 6. Raw
print("Arquivos de teste e treino gerados com sucesso!")
