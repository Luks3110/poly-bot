package execution

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// Test private keys - NEVER use real private keys in tests.
// These are well-known test keys used only for unit testing.
const (
	// testPrivateKey is the well-known Foundry/Anvil test account #0.
	// Address: 0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266
	testPrivateKey = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

	// testPrivateKey2 is another test key with 0x prefix (Anvil test account #1)
	testPrivateKey2 = "0x59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d"

	// expectedAddress is the address derived from testPrivateKey
	expectedAddress = "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266"

	// Polygon mainnet chain ID
	polygonChainID = 137
)

func TestNewSigner(t *testing.T) {
	t.Run("valid key without prefix", func(t *testing.T) {
		signer, err := NewSigner(testPrivateKey)
		if err != nil {
			t.Fatalf("NewSigner() error = %v, want nil", err)
		}
		if signer == nil {
			t.Fatal("NewSigner() returned nil signer")
		}
	})

	t.Run("valid key with 0x prefix", func(t *testing.T) {
		signer, err := NewSigner(testPrivateKey2)
		if err != nil {
			t.Fatalf("NewSigner() error = %v, want nil", err)
		}
		if signer == nil {
			t.Fatal("NewSigner() returned nil signer")
		}
	})

	t.Run("valid key with 0X prefix (uppercase)", func(t *testing.T) {
		signer, err := NewSigner("0X" + testPrivateKey)
		if err != nil {
			t.Fatalf("NewSigner() error = %v, want nil", err)
		}
		if signer == nil {
			t.Fatal("NewSigner() returned nil signer")
		}
	})

	t.Run("empty key", func(t *testing.T) {
		_, err := NewSigner("")
		if err != ErrInvalidPrivateKey {
			t.Errorf("NewSigner() error = %v, want %v", err, ErrInvalidPrivateKey)
		}
	})

	t.Run("key too short", func(t *testing.T) {
		_, err := NewSigner("abcd1234")
		if err != ErrInvalidPrivateKey {
			t.Errorf("NewSigner() error = %v, want %v", err, ErrInvalidPrivateKey)
		}
	})

	t.Run("key too long", func(t *testing.T) {
		_, err := NewSigner(testPrivateKey + "abcd")
		if err != ErrInvalidPrivateKey {
			t.Errorf("NewSigner() error = %v, want %v", err, ErrInvalidPrivateKey)
		}
	})

	t.Run("invalid hex characters", func(t *testing.T) {
		// Replace some characters with non-hex chars
		invalidKey := "gg0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"
		_, err := NewSigner(invalidKey)
		if err != ErrInvalidPrivateKey {
			t.Errorf("NewSigner() error = %v, want %v", err, ErrInvalidPrivateKey)
		}
	})
}

func TestSignerAddress(t *testing.T) {
	signer, err := NewSigner(testPrivateKey)
	if err != nil {
		t.Fatalf("NewSigner() error = %v", err)
	}

	t.Run("Address returns correct address", func(t *testing.T) {
		addr := signer.Address()
		expected := common.HexToAddress(expectedAddress)
		if addr != expected {
			t.Errorf("Address() = %v, want %v", addr.Hex(), expected.Hex())
		}
	})

	t.Run("AddressHex returns checksummed address", func(t *testing.T) {
		addrHex := signer.AddressHex()
		// Address should be checksummed and match expected
		expected := common.HexToAddress(expectedAddress).Hex()
		if addrHex != expected {
			t.Errorf("AddressHex() = %v, want %v", addrHex, expected)
		}
	})

	t.Run("different keys produce different addresses", func(t *testing.T) {
		signer2, err := NewSigner(testPrivateKey2)
		if err != nil {
			t.Fatalf("NewSigner() error = %v", err)
		}

		if signer.Address() == signer2.Address() {
			t.Error("Different private keys should produce different addresses")
		}
	})
}

func TestSignerSign(t *testing.T) {
	signer, err := NewSigner(testPrivateKey)
	if err != nil {
		t.Fatalf("NewSigner() error = %v", err)
	}

	chainID := big.NewInt(polygonChainID)

	t.Run("sign legacy transaction", func(t *testing.T) {
		// Create a simple legacy transaction
		tx := types.NewTransaction(
			0,                                       // nonce
			common.HexToAddress("0x1234567890123456789012345678901234567890"), // to
			big.NewInt(1000000000000000000),         // value (1 ETH in wei)
			21000,                                   // gas limit
			big.NewInt(30000000000),                 // gas price (30 gwei)
			nil,                                     // data
		)

		signedTx, err := signer.Sign(tx, chainID)
		if err != nil {
			t.Fatalf("Sign() error = %v", err)
		}

		if signedTx == nil {
			t.Fatal("Sign() returned nil transaction")
		}

		// Verify the transaction is signed (has valid V, R, S)
		v, r, s := signedTx.RawSignatureValues()
		if r == nil || s == nil || v == nil {
			t.Error("Sign() transaction signature values are nil")
		}

		// Verify sender recovery
		signerAddr, err := types.Sender(types.NewEIP155Signer(chainID), signedTx)
		if err != nil {
			t.Fatalf("Failed to recover sender: %v", err)
		}
		if signerAddr != signer.Address() {
			t.Errorf("Recovered sender = %v, want %v", signerAddr.Hex(), signer.AddressHex())
		}
	})

	t.Run("sign nil transaction returns error", func(t *testing.T) {
		_, err := signer.Sign(nil, chainID)
		if err != ErrNilTransaction {
			t.Errorf("Sign(nil, chainID) error = %v, want %v", err, ErrNilTransaction)
		}
	})

	t.Run("sign with nil chainID returns error", func(t *testing.T) {
		tx := types.NewTransaction(
			0,
			common.HexToAddress("0x1234567890123456789012345678901234567890"),
			big.NewInt(0),
			21000,
			big.NewInt(30000000000),
			nil,
		)

		_, err := signer.Sign(tx, nil)
		if err != ErrNilChainID {
			t.Errorf("Sign(tx, nil) error = %v, want %v", err, ErrNilChainID)
		}
	})
}

func TestSignerSignDynamicFeeTx(t *testing.T) {
	signer, err := NewSigner(testPrivateKey)
	if err != nil {
		t.Fatalf("NewSigner() error = %v", err)
	}

	chainID := big.NewInt(polygonChainID)

	t.Run("sign EIP-1559 transaction", func(t *testing.T) {
		// Create an EIP-1559 dynamic fee transaction
		tx := types.NewTx(&types.DynamicFeeTx{
			ChainID:   chainID,
			Nonce:     0,
			GasTipCap: big.NewInt(1000000000),  // 1 gwei tip
			GasFeeCap: big.NewInt(30000000000), // 30 gwei max fee
			Gas:       21000,
			To:        toPtr(common.HexToAddress("0x1234567890123456789012345678901234567890")),
			Value:     big.NewInt(1000000000000000000), // 1 ETH
			Data:      nil,
		})

		signedTx, err := signer.SignDynamicFeeTx(tx, chainID)
		if err != nil {
			t.Fatalf("SignDynamicFeeTx() error = %v", err)
		}

		if signedTx == nil {
			t.Fatal("SignDynamicFeeTx() returned nil transaction")
		}

		// Verify the transaction is signed
		v, r, s := signedTx.RawSignatureValues()
		if r == nil || s == nil || v == nil {
			t.Error("SignDynamicFeeTx() transaction signature values are nil")
		}

		// Verify sender recovery
		signerAddr, err := types.Sender(types.NewLondonSigner(chainID), signedTx)
		if err != nil {
			t.Fatalf("Failed to recover sender: %v", err)
		}
		if signerAddr != signer.Address() {
			t.Errorf("Recovered sender = %v, want %v", signerAddr.Hex(), signer.AddressHex())
		}
	})

	t.Run("sign nil transaction returns error", func(t *testing.T) {
		_, err := signer.SignDynamicFeeTx(nil, chainID)
		if err != ErrNilTransaction {
			t.Errorf("SignDynamicFeeTx(nil, chainID) error = %v, want %v", err, ErrNilTransaction)
		}
	})

	t.Run("sign with nil chainID returns error", func(t *testing.T) {
		tx := types.NewTx(&types.DynamicFeeTx{
			ChainID:   chainID,
			Nonce:     0,
			GasTipCap: big.NewInt(1000000000),
			GasFeeCap: big.NewInt(30000000000),
			Gas:       21000,
			To:        toPtr(common.HexToAddress("0x1234567890123456789012345678901234567890")),
			Value:     big.NewInt(0),
		})

		_, err := signer.SignDynamicFeeTx(tx, nil)
		if err != ErrNilChainID {
			t.Errorf("SignDynamicFeeTx(tx, nil) error = %v, want %v", err, ErrNilChainID)
		}
	})
}

func TestSignerDeterministicSignatures(t *testing.T) {
	signer, err := NewSigner(testPrivateKey)
	if err != nil {
		t.Fatalf("NewSigner() error = %v", err)
	}

	chainID := big.NewInt(polygonChainID)

	// Create two identical transactions
	createTx := func() *types.Transaction {
		return types.NewTransaction(
			0,
			common.HexToAddress("0x1234567890123456789012345678901234567890"),
			big.NewInt(1000000000000000000),
			21000,
			big.NewInt(30000000000),
			nil,
		)
	}

	tx1 := createTx()
	tx2 := createTx()

	signedTx1, err := signer.Sign(tx1, chainID)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	signedTx2, err := signer.Sign(tx2, chainID)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	// Both should produce the same hash (deterministic signatures)
	if signedTx1.Hash() != signedTx2.Hash() {
		t.Error("Signing identical transactions should produce identical hashes")
	}
}

func TestSignerChainIDProtection(t *testing.T) {
	signer, err := NewSigner(testPrivateKey)
	if err != nil {
		t.Fatalf("NewSigner() error = %v", err)
	}

	// Create a transaction
	tx := types.NewTransaction(
		0,
		common.HexToAddress("0x1234567890123456789012345678901234567890"),
		big.NewInt(0),
		21000,
		big.NewInt(30000000000),
		nil,
	)

	// Sign with different chain IDs
	chainID1 := big.NewInt(1)   // Ethereum mainnet
	chainID137 := big.NewInt(137) // Polygon

	signedTx1, err := signer.Sign(tx, chainID1)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	// Need a fresh transaction for second signing
	tx2 := types.NewTransaction(
		0,
		common.HexToAddress("0x1234567890123456789012345678901234567890"),
		big.NewInt(0),
		21000,
		big.NewInt(30000000000),
		nil,
	)

	signedTx137, err := signer.Sign(tx2, chainID137)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	// Different chain IDs should produce different signatures (EIP-155 protection)
	if signedTx1.Hash() == signedTx137.Hash() {
		t.Error("Different chain IDs should produce different transaction hashes")
	}

	// Verify each can only be verified with correct chain ID
	sender1, err := types.Sender(types.NewEIP155Signer(chainID1), signedTx1)
	if err != nil {
		t.Fatalf("Failed to recover sender from chainID 1 tx: %v", err)
	}
	if sender1 != signer.Address() {
		t.Errorf("Sender recovery failed for chainID 1")
	}

	sender137, err := types.Sender(types.NewEIP155Signer(chainID137), signedTx137)
	if err != nil {
		t.Fatalf("Failed to recover sender from chainID 137 tx: %v", err)
	}
	if sender137 != signer.Address() {
		t.Errorf("Sender recovery failed for chainID 137")
	}
}

// toPtr returns a pointer to the given address (helper for DynamicFeeTx)
func toPtr(addr common.Address) *common.Address {
	return &addr
}
